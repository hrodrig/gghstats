package alert

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSanitizeURLErrorDropsWebhookURL(t *testing.T) {
	secret := "https://hooks.slack.com/services/T00/B00/SECRETTOKEN"
	ue := &url.Error{Op: "Post", URL: secret, Err: errors.New("connection refused")}
	got := sanitizeURLError(ue).Error()
	if strings.Contains(got, "SECRETTOKEN") || strings.Contains(got, secret) {
		t.Fatalf("sanitized error still leaks URL: %q", got)
	}
	if !strings.Contains(got, "connection refused") {
		t.Fatalf("expected underlying error preserved, got %q", got)
	}
}

func TestPostJSONWithRetryClientRedactsURLOnDoError(t *testing.T) {
	ApplyRetryConfig(RetryConfig{MaxAttempts: 1, InitialBackoff: time.Millisecond, MaxBackoff: time.Millisecond})
	t.Cleanup(func() { ApplyRetryConfig(DefaultRetryConfig) })

	secret := "https://hooks.example/services/SECRETTOKEN"
	cli := &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, &url.Error{Op: "Post", URL: secret, Err: errors.New("dial tcp: i/o timeout")}
		}),
	}
	err := postJSONWithRetryClient(context.Background(), cli, secret, []byte(`{}`), nil)
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	if strings.Contains(msg, "SECRETTOKEN") || strings.Contains(msg, secret) {
		t.Fatalf("error leaks webhook URL: %q", msg)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
