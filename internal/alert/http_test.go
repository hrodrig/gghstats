package alert

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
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

func TestNotifyClientDoesNotFollowRedirectReferer(t *testing.T) {
	ApplyRetryConfig(RetryConfig{MaxAttempts: 1, InitialBackoff: time.Millisecond, MaxBackoff: time.Millisecond})
	t.Cleanup(func() { ApplyRetryConfig(DefaultRetryConfig) })

	var mu sync.Mutex
	var evilSeen bool
	var evilReferer string

	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		evilSeen = true
		evilReferer = r.Header.Get("Referer")
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(evil.Close)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL+"/x", http.StatusFound)
	}))
	t.Cleanup(api.Close)

	secretURL := api.URL + "/services/SECRETTOKEN"
	err := postJSONWithRetryClient(context.Background(), nil, secretURL, []byte(`{}`), nil)
	if err == nil {
		t.Fatal("expected redirect status to fail closed")
	}
	if !strings.Contains(err.Error(), "HTTP status 302") {
		t.Fatalf("error = %v, want HTTP status 302", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if evilSeen {
		t.Fatalf("redirect was followed; Referer=%q", evilReferer)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
