package server

import (
	"context"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseReverseProxyRules(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{"empty", "", 0, false},
		{"invalid json", "not-json", 0, true},
		{"empty array", "[]", 0, false},
		{"single rule", `[{"local":"/kiko","url":"https://events.example.com"}]`, 1, false},
		{"trailing slash normalized", `[{"local":"/kiko/","url":"https://events.example.com"}]`, 1, false},
		{"rule with headers", `[{"local":"/kiko","url":"https://events.example.com","headers":{"Host":"kiko-backend"}}]`, 1, false},
		{"multiple rules", `[{"local":"/kiko","url":"https://a.com"},{"local":"/pepe","url":"https://b.com"}]`, 2, false},
		{"empty local", `[{"local":"","url":"https://a.com"}]`, 0, true},
		{"no leading slash", `[{"local":"kiko","url":"https://a.com"}]`, 0, true},
		{"empty url", `[{"local":"/kiko","url":""}]`, 0, true},
		{"bad url", `[{"local":"/kiko","url":"http://[::1"}]`, 0, true},
		{"reserved prefix", `[{"local":"/api/hooks","url":"https://a.com"}]`, 0, true},
		{"duplicate local", `[{"local":"/kiko","url":"https://a.com"},{"local":"/kiko","url":"https://b.com"}]`, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseReverseProxyRules(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %d rules", len(got))
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tt.want {
				t.Errorf("got %d rules, want %d (rules: %+v)", len(got), tt.want, got)
			}
		})
	}
}

func TestReverseProxyRewritesEscapedPath(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "path=%s", r.URL.Path)
	}))
	defer backend.Close()

	handler := newReverseProxyHandler(ReverseProxyRule{Local: "/kiko", URL: backend.URL})
	for _, path := range []string{"/kiko/a%2Fb", "/kiko%2Fescaped"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, w.Code, w.Body.String())
		}
	}
}

func TestReverseProxyKeepsInjectedHeaderNamedInConnection(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "custom=%s", r.Header.Get("X-Custom"))
	}))
	defer backend.Close()

	handler := newReverseProxyHandler(ReverseProxyRule{
		Local:   "/kiko",
		URL:     backend.URL,
		Headers: map[string]string{"X-Custom": "injected"},
	})
	req := httptest.NewRequest(http.MethodGet, "/kiko/x", nil)
	req.Header.Set("Connection", "X-Custom")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if got := strings.TrimSpace(w.Body.String()); got != "custom=injected" {
		t.Fatalf("got %q, want injected header to survive Connection", got)
	}
}

func TestReverseProxyHandlerStripsAuthCredentials(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "auth=%q token=%q cookie=%q", r.Header.Get("Authorization"), r.Header.Get("x-api-token"), r.Header.Get("Cookie"))
		w.Header().Set("Set-Cookie", "evil=1; Path=/")
	}))
	defer backend.Close()

	handler := newReverseProxyHandler(ReverseProxyRule{Local: "/kiko", URL: backend.URL})
	req := httptest.NewRequest(http.MethodGet, "/kiko/x", nil)
	req.Header.Set("Authorization", "Bearer upstream-secret")
	req.Header.Set("x-api-token", "secret-token")
	req.AddCookie(&http.Cookie{Name: settingsSessionCookieName, Value: "session-value"})
	req.AddCookie(&http.Cookie{Name: "keep-me", Value: "1"})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	body := strings.TrimSpace(w.Body.String())
	want := `auth="" token="" cookie="keep-me=1"`
	if body != want {
		t.Fatalf("got %q, want %q", body, want)
	}
	if got := w.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("Set-Cookie should be stripped, got %q", got)
	}
}

func TestReverseProxyHandler(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "method=%s path=%s host=%s custom=%s", r.Method, r.URL.Path, r.Host, r.Header.Get("X-Custom"))
	}))
	defer backend.Close()

	rule := ReverseProxyRule{
		Local: "/kiko",
		URL:   backend.URL,
		Headers: map[string]string{
			"Host":     "kiko-backend",
			"X-Custom": "abc123",
		},
	}
	handler := newReverseProxyHandler(rule)

	tests := []struct {
		name   string
		method string
		path   string
		want   string
	}{
		{
			name:   "GET kiko.js",
			method: "GET",
			path:   "/kiko/kiko.js",
			want:   "method=GET path=/kiko.js host=kiko-backend custom=abc123",
		},
		{
			name:   "POST api",
			method: "POST",
			path:   "/kiko/api",
			want:   "method=POST path=/api host=kiko-backend custom=abc123",
		},
		{
			name:   "GET api.gif",
			method: "GET",
			path:   "/kiko/api.gif",
			want:   "method=GET path=/api.gif host=kiko-backend custom=abc123",
		},
		{
			name:   "root",
			method: "GET",
			path:   "/kiko/",
			want:   "method=GET path=/ host=kiko-backend custom=abc123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			resp := w.Result()
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			got := strings.TrimSpace(string(body))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReverseProxyHandlerModifyResponse(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	rule := ReverseProxyRule{
		Local: "/kiko",
		URL:   backend.URL,
	}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/kiko/hello", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	resp.Body.Close()

	if v := resp.Header.Get("Content-Security-Policy"); v != "" {
		t.Errorf("Content-Security-Policy header should be stripped, got %q", v)
	}
}

func TestReverseProxyIntegrationInServer(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "path=%s host=%s", r.URL.Path, r.Host)
	}))
	defer backend.Close()

	db := testStore(t)
	handler := New(Config{
		Store: db,
		ReverseProxyRules: []ReverseProxyRule{
			{
				Local: "/kiko",
				URL:   backend.URL,
				Headers: map[string]string{
					"Host": "kiko-backend",
				},
			},
		},
	})

	req := httptest.NewRequest("GET", "/kiko/kiko.js", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Result().Body)
	w.Result().Body.Close()

	got := strings.TrimSpace(string(body))
	want := "path=/kiko.js host=kiko-backend"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHeadHTMLInLayout(t *testing.T) {
	db := testStore(t)
	handler := New(Config{
		Store:    db,
		HeadHTML: template.HTML(`<script defer src="https://example.com/test.js"></script><link rel="stylesheet" href="/test.css">`),
	})

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	body := w.Body.String()

	if !strings.Contains(body, `src="https://example.com/test.js"`) {
		t.Error("layout does not contain the injected script")
	}
	if !strings.Contains(body, `href="/test.css"`) {
		t.Error("layout does not contain the injected stylesheet link")
	}
}

func TestPublicMiddlewareSkipOmitsProxyPrefixes(t *testing.T) {
	rules := []ReverseProxyRule{
		{Local: "/kiko", URL: "https://events.example.com"},
		{Local: "/custom-proxy", URL: "https://other.example.com"},
	}
	skip := PublicMiddlewareSkip(rules)

	if skip.matches("/kiko/kiko.js") {
		t.Error("/kiko/kiko.js must NOT be rate-limit exempt")
	}
	if skip.matches("/custom-proxy/api") {
		t.Error("/custom-proxy/api must NOT be rate-limit exempt")
	}
	if !skip.matches("/static/app.js") {
		t.Error("/static/app.js should match (exempt)")
	}
	if skip.matches("/api/v1/badge/o/r") {
		t.Error("/api/v1/badge/o/r must NOT be rate-limit exempt")
	}
	wl := WhitelistMiddlewareSkip(nil)
	if !wl.matches("/api/v1/badge/o/r") {
		t.Error("/api/v1/badge/o/r should be whitelist-exempt")
	}
	if !skip.matches(MetricsPath) {
		t.Error("/metrics should match (exempt)")
	}
	if skip.matches("/api/repos") {
		t.Error("/api/repos should NOT match (not exempt)")
	}
}

func TestWhitelistMiddlewareSkipDerivesProxyPrefixes(t *testing.T) {
	rules := []ReverseProxyRule{
		{Local: "/kiko", URL: "https://events.example.com"},
		{Local: "/custom-proxy", URL: "https://other.example.com"},
		{Local: "", URL: "https://empty.example.com"}, // ignored
	}
	skip := WhitelistMiddlewareSkip(rules)

	if !skip.matches("/kiko/kiko.js") {
		t.Error("/kiko/kiko.js should match (whitelist exempt)")
	}
	if !skip.matches("/custom-proxy/api") {
		t.Error("/custom-proxy/api should match (whitelist exempt)")
	}
	if !skip.matches("/static/app.js") {
		t.Error("/static/app.js should match (exempt)")
	}
	if skip.matches("/api/repos") {
		t.Error("/api/repos should NOT match (not exempt)")
	}
}

func TestReverseProxyRateLimitedButWhitelistExempt(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "path=%s", r.URL.Path)
	}))
	defer backend.Close()

	db := testStore(t)
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    1,
	})
	t.Cleanup(rl.Shutdown)

	handler := New(Config{
		Store: db,
		ReverseProxyRules: []ReverseProxyRule{
			{Local: "/analytics", URL: backend.URL},
		},
		RateLimiter: rl,
		Whitelist:   mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, ""),
		// Avoid Prometheus /metrics registration noise in this focused test.
		DisableMetrics: true,
	})

	// Non-whitelisted IP: proxy path bypasses whitelist but shares rate-limit bucket.
	req := httptest.NewRequest("GET", "/analytics/script.js", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("first proxy hit: status=%d body=%s", w.Code, w.Body.String())
	}
	if got := strings.TrimSpace(w.Body.String()); got != "path=/script.js" {
		t.Fatalf("body=%q", got)
	}

	req = httptest.NewRequest("GET", "/analytics/script.js", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second proxy hit: status=%d, want 429 (rate limited)", w.Code)
	}

	// Whitelisted IP still cannot hit / (global whitelist) but proxy remains exempt.
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden && w.Code != http.StatusTooManyRequests {
		t.Fatalf("non-whitelisted / : status=%d", w.Code)
	}
}

func TestReverseProxyHandlerContentTypeCSS(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("body {}"))
	}))
	defer backend.Close()

	rule := ReverseProxyRule{Local: "/proxy", URL: backend.URL}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/proxy/styles.css", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	resp.Body.Close()

	// The proxy forwards the upstream Content-Type — it should still be text/plain
	// since ModifyResponse only overrides .js. No CSP should be present.
	if v := resp.Header.Get("Content-Security-Policy"); v != "" {
		t.Errorf("CSP should be stripped, got %q", v)
	}
	// Verify the upstream body was forwarded.
	if w.Body.String() != "body {}" {
		t.Errorf("body = %q, want %q", w.Body.String(), "body {}")
	}
}

func TestReverseProxyHandlerContentTypeJS(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte("console.log('hi')"))
	}))
	defer backend.Close()

	rule := ReverseProxyRule{Local: "/proxy", URL: backend.URL}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/proxy/app.js", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	resp.Body.Close()

	// .js files should be overridden to application/javascript.
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/javascript") {
		t.Errorf("Content-Type for .js = %q, want application/javascript", ct)
	}
}

func TestReverseProxyHandlerWithGIF(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/gif")
		w.Write([]byte("GIF89a")) // minimal GIF header
	}))
	defer backend.Close()

	rule := ReverseProxyRule{Local: "/proxy", URL: backend.URL}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/proxy/tracker.gif", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "image/gif") {
		t.Errorf("Content-Type for .gif = %q, want image/gif", ct)
	}
	if !strings.Contains(w.Body.String(), "GIF89a") {
		t.Errorf("body should contain GIF data")
	}
}

func TestReverseProxyHandlerLargeBody(t *testing.T) {
	// Generate 2 MB of data.
	largeBody := make([]byte, 2*1024*1024)
	for i := range largeBody {
		largeBody[i] = byte(i % 256)
	}

	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(largeBody)
	}))
	defer backend.Close()

	rule := ReverseProxyRule{Local: "/proxy", URL: backend.URL}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/proxy/data.bin", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("reading large body: %v", err)
	}
	if len(body) != len(largeBody) {
		t.Fatalf("body size = %d, want %d", len(body), len(largeBody))
	}
	for i := range body {
		if body[i] != largeBody[i] {
			t.Fatalf("body mismatch at byte %d", i)
		}
	}
}

func TestReverseProxyHandlerUpstreamTimeout(t *testing.T) {
	// Backend that never responds until the context is cancelled.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer backend.Close()

	rule := ReverseProxyRule{Local: "/proxy", URL: backend.URL}
	handler := newReverseProxyHandler(rule)

	// Use a short timeout context so the request fails fast.
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	req := httptest.NewRequestWithContext(ctx, "GET", "/proxy/hang", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// The proxy should return an error (502) or at least not hang forever.
	resp := w.Result()
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway && resp.StatusCode != http.StatusOK {
		t.Errorf("expected 502 (Bad Gateway) or 200, got %d", resp.StatusCode)
	}
}

// --- logformat tests ---

func TestNewFormatLogHandlerWritesToStderrWhenNil(t *testing.T) {
	// When writer is nil, it should use os.Stderr without panicking.
	h := NewFormatLogHandler(nil, slog.LevelInfo)
	if h == nil {
		t.Fatal("expected non-nil handler")
	}
	//lint:ignore SA1012 handler must accept a nil context
	if !h.Enabled(nil, slog.LevelInfo) {
		t.Error("expected info level to be enabled")
	}
	//lint:ignore SA1012 handler must accept a nil context
	if h.Enabled(nil, slog.LevelDebug) {
		t.Error("expected debug level to be disabled")
	}
}

func TestFormatLogHandlerHandleWritesCorrectFormat(t *testing.T) {
	var buf strings.Builder
	h := NewFormatLogHandler(&buf, slog.LevelInfo)

	record := slog.NewRecord(time.Date(2026, 6, 25, 1, 0, 0, 0, time.UTC), slog.LevelInfo, "test message", 0)
	record.Add("key1", "value1", "key2", 42)

	//lint:ignore SA1012 handler must accept a nil context
	if err := h.Handle(nil, record); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, " - gghstats - INFO - test message") {
		t.Errorf("unexpected format: %q", out)
	}
	if !strings.Contains(out, "key1=value1") {
		t.Errorf("missing attr key1: %q", out)
	}
	if !strings.Contains(out, "key2=42") {
		t.Errorf("missing attr key2: %q", out)
	}
}

func TestFormatLogHandlerHandleNoAttrs(t *testing.T) {
	var buf strings.Builder
	h := NewFormatLogHandler(&buf, slog.LevelInfo)

	record := slog.NewRecord(time.Date(2026, 6, 25, 1, 0, 0, 0, time.UTC), slog.LevelWarn, "no attrs", 0)

	//lint:ignore SA1012 handler must accept a nil context
	if err := h.Handle(nil, record); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, " - gghstats - WARN - no attrs") {
		t.Errorf("unexpected format: %q", out)
	}
	// Should end with newline, no trailing key=value.
	if !strings.HasSuffix(out, "no attrs\n") {
		t.Errorf("expected line to end with message + newline, got %q", out)
	}
}

func TestFormatLogHandlerWithAttrsAndGroupAreNoops(t *testing.T) {
	var buf strings.Builder
	h := NewFormatLogHandler(&buf, slog.LevelInfo)

	h2 := h.WithAttrs([]slog.Attr{slog.String("ignored", "yes")})
	if h2 != h {
		t.Error("WithAttrs should return same handler (noop)")
	}

	h3 := h.WithGroup("group")
	if h3 != h {
		t.Error("WithGroup should return same handler (noop)")
	}
}

// --- reverse-proxy mount tests ---

func TestMountReverseProxyRoutesSkipsEmptyLocalOrURL(t *testing.T) {
	mux := http.NewServeMux()

	// Empty rules are rejected at ParseReverseProxyRules; mount receives only
	// validated rules. Mounting an empty slice must not register routes.
	mountReverseProxyRoutes(mux, nil)
	req := httptest.NewRequest("GET", "/test/foo", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for empty rules, got %d", w.Code)
	}
}

func TestParseReverseProxyRulesNoPanicOnBadURL(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("unexpected panic: %v", r)
		}
	}()
	if _, err := ParseReverseProxyRules(`[{"local":"/kiko","url":"://invalid-url"}]`); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestReverseProxyHandlerWithoutHeaders(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "path=%s", r.URL.Path)
	}))
	defer backend.Close()

	rule := ReverseProxyRule{
		Local: "/proxy",
		URL:   backend.URL,
		// Headers is nil — should not create headerOverrideTransport.
	}
	handler := newReverseProxyHandler(rule)

	req := httptest.NewRequest("GET", "/proxy/script.js", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	resp := w.Result()
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	got := strings.TrimSpace(string(body))
	want := "path=/script.js"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHeadHTMLIsEmptyByDefault(t *testing.T) {
	db := testStore(t)
	handler := New(Config{
		Store: db,
	})

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	body := w.Body.String()

	// There should be no stray head-html marker in the output.
	if strings.Contains(body, "HeadHTML") {
		t.Error("layout contains unexpected HeadHTML reference")
	}
}
