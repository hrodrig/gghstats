package alert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// RetryConfig controls transient HTTP notify retries (5xx and network errors).
// Pattern shared with pgwd/groot notifiers.
type RetryConfig struct {
	MaxAttempts    int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

// DefaultRetryConfig matches pgwd/groot defaults.
var DefaultRetryConfig = RetryConfig{
	MaxAttempts:    3,
	InitialBackoff: time.Second,
	MaxBackoff:     10 * time.Second,
}

var (
	notifyRetry   = DefaultRetryConfig
	notifyHTTPCli = &http.Client{
		Timeout: 30 * time.Second,
		// Do not follow redirects: webhook URLs often embed secrets, and Go
		// would send the original URL as Referer to the Location host (#231).
		CheckRedirect: refuseAlertRedirect,
	}
)

func refuseAlertRedirect(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

// ApplyRetryConfig sets package-level retry behavior for outbound alert HTTP.
func ApplyRetryConfig(cfg RetryConfig) {
	if cfg.MaxAttempts < 1 {
		cfg.MaxAttempts = 1
	}
	if cfg.InitialBackoff <= 0 {
		cfg.InitialBackoff = time.Second
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 10 * time.Second
	}
	notifyRetry = cfg
}

// sanitizeURLError strips request URLs from *url.Error so webhook secrets in
// the path/query are not logged via slog when delivery fails. Nested url.Error
// values are unwrapped; the result is a plain error (no %w of url.Error).
func sanitizeURLError(err error) error {
	if err == nil {
		return nil
	}
	op := ""
	for {
		var ue *url.Error
		if !errors.As(err, &ue) {
			break
		}
		if ue.Op != "" {
			op = ue.Op
		}
		err = ue.Err
	}
	if op == "" {
		op = "http"
	}
	if err == nil {
		return fmt.Errorf("%s: request failed", op)
	}
	return fmt.Errorf("%s: %s", op, err.Error())
}

func postJSONWithRetryClient(ctx context.Context, client *http.Client, url string, body []byte, setHeaders func(*http.Request)) error {
	if client == nil {
		client = notifyHTTPCli
	}
	var lastErr error
	backoff := notifyRetry.InitialBackoff

	for attempt := 1; attempt <= notifyRetry.MaxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("create request: %w", sanitizeURLError(err))
		}
		req.Header.Set("Content-Type", "application/json")
		if setHeaders != nil {
			setHeaders(req)
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("send request: %w", sanitizeURLError(err))
		} else {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode < 300 {
				return nil
			}
			if resp.StatusCode < 500 {
				return fmt.Errorf("HTTP status %d", resp.StatusCode)
			}
			lastErr = fmt.Errorf("HTTP status %d", resp.StatusCode)
		}

		if attempt == notifyRetry.MaxAttempts {
			break
		}
		if !sleepCtx(ctx, backoff) {
			return lastErr
		}
		if backoff < notifyRetry.MaxBackoff {
			backoff *= 2
			if backoff > notifyRetry.MaxBackoff {
				backoff = notifyRetry.MaxBackoff
			}
		}
	}
	return lastErr
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
