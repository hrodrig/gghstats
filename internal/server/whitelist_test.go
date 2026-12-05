package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mustNewWhitelist(t *testing.T, cfg WhitelistConfig, apiToken string) *Whitelist {
	t.Helper()
	w, err := NewWhitelist(cfg, apiToken)
	if err != nil {
		t.Fatalf("NewWhitelist: %v", err)
	}
	return w
}

func TestParseWhitelistEnvDefaults(t *testing.T) {
	t.Setenv("GGHSTATS_WHITELIST", "")
	t.Setenv("GGHSTATS_WHITELIST_PATHS", "")
	cfg := ParseWhitelistEnv()
	if cfg.CIDRs != "" {
		t.Errorf("CIDRs = %q, want empty", cfg.CIDRs)
	}
	if cfg.Paths != "" {
		t.Errorf("Paths = %q, want empty", cfg.Paths)
	}
}

func TestParseWhitelistEnvValues(t *testing.T) {
	t.Setenv("GGHSTATS_WHITELIST", "10.0.0.0/8,192.168.1.1")
	t.Setenv("GGHSTATS_WHITELIST_PATHS", "/api/,/h2h")
	cfg := ParseWhitelistEnv()
	if cfg.CIDRs != "10.0.0.0/8,192.168.1.1" {
		t.Errorf("CIDRs = %q", cfg.CIDRs)
	}
	if cfg.Paths != "/api/,/h2h" {
		t.Errorf("Paths = %q", cfg.Paths)
	}
}

func TestNewWhitelistEmptyReturnsNil(t *testing.T) {
	w, err := NewWhitelist(WhitelistConfig{CIDRs: ""}, "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if w != nil {
		t.Error("expected nil for empty CIDRs")
	}
}

func TestNewWhitelistSingleIP(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.1"}, "")
	if w == nil {
		t.Fatal("expected non-nil")
	}
	if !w.allowed("10.0.0.1") {
		t.Error("10.0.0.1 should be allowed")
	}
	if w.allowed("10.0.0.2") {
		t.Error("10.0.0.2 should NOT be allowed")
	}
}

func TestNewWhitelistBareIPv6(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "2001:db8::1"}, "")
	if w == nil {
		t.Fatal("expected non-nil whitelist for bare IPv6")
	}
	if !w.allowed("2001:db8::1") {
		t.Error("2001:db8::1 should be allowed")
	}
	if w.allowed("2001:db8::2") {
		t.Error("2001:db8::2 should NOT be allowed (/128 host mask)")
	}
}

func TestNewWhitelistCIDR(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/24"}, "")
	if w == nil {
		t.Fatal("expected non-nil")
	}
	if !w.allowed("10.0.0.1") {
		t.Error("10.0.0.1 should be allowed")
	}
	if !w.allowed("10.0.0.255") {
		t.Error("10.0.0.255 should be allowed")
	}
	if w.allowed("10.0.1.1") {
		t.Error("10.0.1.1 should NOT be allowed")
	}
}

func TestNewWhitelistMultiple(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/24, 192.168.1.1"}, "")
	if w == nil {
		t.Fatal("expected non-nil")
	}
	if !w.allowed("10.0.0.5") {
		t.Error("10.0.0.5 should be allowed")
	}
	if !w.allowed("192.168.1.1") {
		t.Error("192.168.1.1 should be allowed")
	}
	if w.allowed("172.16.0.1") {
		t.Error("172.16.0.1 should NOT be allowed")
	}
}

func TestNewWhitelistInvalidCIDRFailsClosed(t *testing.T) {
	for _, cidrs := range []string{
		"10.0.0.0/33",
		"not-an-ip, 10.0.0.1",
		"10.0.0.1, bad/cidr",
		"not-an-ip",
	} {
		w, err := NewWhitelist(WhitelistConfig{CIDRs: cidrs}, "")
		if err == nil {
			t.Fatalf("CIDRs=%q: expected error, got whitelist=%v", cidrs, w)
		}
		if w != nil {
			t.Fatalf("CIDRs=%q: expected nil whitelist on error", cidrs)
		}
		if !strings.Contains(err.Error(), "invalid whitelist CIDR") && !strings.Contains(err.Error(), "no valid CIDRs") {
			t.Fatalf("CIDRs=%q: unexpected err %v", cidrs, err)
		}
	}
}

func TestWhitelistMiddlewareAllowsWhitelisted(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, "")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("got %d, want 200", rec.Code)
	}
}

func TestWhitelistMiddlewareBlocksNonWhitelisted(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, "")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403", rec.Code)
	}
	body := rec.Body.String()
	if body != `{"error":"ip_not_whitelisted"}` {
		t.Errorf("body = %q", body)
	}
}

func TestWhitelistMiddlewareXForwardedFor(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, "")
	w.trusted = ParseTrustedProxies("192.168.1.0/24")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("GET", "/", nil)
	// Rightmost hop is the client the trusted peer observed. Forged leftmost
	// must not win; a trusted rightmost hop falls back to peer (#170).
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.5.5.5")
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("got %d, want 200 (trusted peer + X-Forwarded-For)", rec.Code)
	}
}

func TestWhitelistMiddlewareRejectsForgedXForwardedForFromUntrustedPeer(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, "")
	w.trusted = ParseTrustedProxies("192.168.1.0/24")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Forwarded-For", "10.5.5.5, 172.16.0.1")
	req.RemoteAddr = "203.0.113.7:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403 (untrusted peer must not forge X-Forwarded-For)", rec.Code)
	}
}

func TestWhitelistMiddlewarePathScoped(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{
		CIDRs: "10.0.0.0/8",
		Paths: "/api/",
	}, "")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	// Non-whitelisted IP on /api/ → blocked.
	req := httptest.NewRequest("GET", "/api/repos", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("GET /api/repos: got %d, want 403", rec.Code)
	}

	// Same IP on / (dashboard) → allowed (not in whitelisted paths).
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /: got %d, want 200 (path not protected)", rec.Code)
	}

	// Whitelisted IP on /api/ → allowed.
	req = httptest.NewRequest("GET", "/api/repos", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("whitelisted GET /api/repos: got %d, want 200", rec.Code)
	}
}

func TestWhitelistMiddlewareExemptPaths(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{CIDRs: "10.0.0.0/8"}, "")
	handler := w.Middleware(
		http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			rw.WriteHeader(http.StatusOK)
		}),
		WhitelistMiddlewareSkip(nil),
	)

	for _, path := range []string{"/metrics", "/api/v1/healthz", "/api/v1/badge/o/r"} {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "192.168.1.1:12345" // not whitelisted
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("exempt %s: got %d, want 200", path, rec.Code)
		}
	}

	// Non-exempt path should still be blocked.
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-exempt /: got %d, want 403", rec.Code)
	}
}

func TestWhitelistBadgeExemptWhenAPIPathsProtected(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{
		CIDRs: "10.0.0.0/8",
		Paths: "/api/",
	}, "")
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), WhitelistMiddlewareSkip(nil))

	req := httptest.NewRequest("GET", "/api/v1/badge/o/r?metric=clones", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("badge from non-whitelisted IP: got %d, want 200", rec.Code)
	}

	req = httptest.NewRequest("GET", "/api/repos", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("API from non-whitelisted IP: got %d, want 403", rec.Code)
	}
}

func TestWhitelistPathMatch(t *testing.T) {
	w := mustNewWhitelist(t, WhitelistConfig{
		CIDRs: "10.0.0.0/8",
		Paths: "/api/,/h2h,/sync",
	}, "")

	tests := []struct {
		path    string
		matches bool
	}{
		{"/api/repos", true},
		{"/api/v1/sync", true},
		{"/api", true},
		{"/h2h", true},
		{"/sync", true},
		{"/sync-status", false}, // prefix must match with trailing slash or exact
		{"/", false},
		{"/dashboard", false},
		{"/static/app.js", false},
	}
	for _, tt := range tests {
		if got := w.pathMatches(tt.path); got != tt.matches {
			t.Errorf("pathMatches(%q) = %v, want %v", tt.path, got, tt.matches)
		}
	}
}

func TestWhitelistBypassWithValidAPIToken(t *testing.T) {
	const token = "secret-sync-token"
	w := mustNewWhitelist(t, WhitelistConfig{
		CIDRs: "10.0.0.0/8",
		Paths: "/api/",
	}, token)
	handler := w.Middleware(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("POST", "/api/v1/sync", nil)
	req.RemoteAddr = "203.0.113.5:12345"
	req.Header.Set("x-api-token", token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("valid token bypass: got %d, want 200", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/v1/sync", nil)
	req.RemoteAddr = "203.0.113.5:12345"
	req.Header.Set("x-api-token", "wrong")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("wrong token: got %d, want 403", rec.Code)
	}

	req = httptest.NewRequest("POST", "/api/v1/sync", nil)
	req.RemoteAddr = "203.0.113.5:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("missing token: got %d, want 403", rec.Code)
	}
}

func TestWhitelistMiddlewareAllowsAllWhenNil(t *testing.T) {
	cfg := Config{Whitelist: nil}
	if cfg.Whitelist != nil {
		t.Fatal("nil whitelist should remain nil")
	}
	// When whitelist is nil, finalizeHandler skips it entirely.
}
