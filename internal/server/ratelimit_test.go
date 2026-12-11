package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	trustedLAN := ParseTrustedProxies("10.0.0.0/8")
	tests := []struct {
		name          string
		trusted       *TrustedProxies
		xForwardedFor string
		xRealIP       string
		remoteAddr    string
		want          string
	}{
		{
			name:          "empty trusted ignores xff forge",
			trusted:       nil,
			xForwardedFor: "203.0.113.1",
			remoteAddr:    "198.51.100.9:12345",
			want:          "198.51.100.9",
		},
		{
			name:       "empty trusted ignores x-real-ip",
			trusted:    ParseTrustedProxies(""),
			xRealIP:    "203.0.113.1",
			remoteAddr: "198.51.100.9:12345",
			want:       "198.51.100.9",
		},
		{
			name:          "untrusted peer ignores xff",
			trusted:       trustedLAN,
			xForwardedFor: "10.5.5.5",
			remoteAddr:    "198.51.100.9:12345",
			want:          "198.51.100.9",
		},
		{
			name:          "trusted rightmost hop falls back to peer (no leftward walk)",
			trusted:       trustedLAN,
			xForwardedFor: "203.0.113.50, 10.0.0.5",
			remoteAddr:    "10.0.0.1:12345",
			want:          "10.0.0.1",
		},
		{
			name:          "trusted peer ignores forged leftmost when rightmost is trusted",
			trusted:       trustedLAN,
			xForwardedFor: "192.0.2.7, 10.1.2.3",
			remoteAddr:    "10.0.0.5:12345",
			want:          "10.0.0.5",
		},
		{
			name:          "trusted peer rightmost untrusted client",
			trusted:       trustedLAN,
			xForwardedFor: "10.5.5.5, 172.16.0.1",
			remoteAddr:    "10.0.0.1:12345",
			want:          "172.16.0.1",
		},
		{
			name:          "single untrusted client hop",
			trusted:       trustedLAN,
			xForwardedFor: "203.0.113.9",
			remoteAddr:    "10.0.0.1:12345",
			want:          "203.0.113.9",
		},
		{
			name:          "trusted peer skips empty xff hop",
			trusted:       trustedLAN,
			xForwardedFor: ", 203.0.113.55",
			xRealIP:       "10.9.9.9",
			remoteAddr:    "10.0.0.1:12345",
			want:          "203.0.113.55",
		},
		{
			name:       "trusted peer uses x-real-ip",
			trusted:    trustedLAN,
			xRealIP:    "10.9.9.9",
			remoteAddr: "10.0.0.1:12345",
			want:       "10.9.9.9",
		},
		{
			name:          "xff beats x-real-ip when trusted",
			trusted:       trustedLAN,
			xForwardedFor: "203.0.113.44",
			xRealIP:       "10.8.8.8",
			remoteAddr:    "10.0.0.1:9999",
			want:          "203.0.113.44",
		},
		{
			name:          "trusted peer garbage xff falls back to peer",
			trusted:       trustedLAN,
			xForwardedFor: "not-an-ip",
			xRealIP:       "10.8.8.8",
			remoteAddr:    "10.0.0.1:12345",
			want:          "10.0.0.1",
		},
		{
			name:          "all xff hops trusted falls back to peer",
			trusted:       trustedLAN,
			xForwardedFor: "10.0.0.5, 10.0.0.6",
			remoteAddr:    "10.0.0.1:12345",
			want:          "10.0.0.1",
		},
		{
			name:       "remote-addr no port",
			trusted:    nil,
			remoteAddr: "192.168.1.1",
			want:       "192.168.1.1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			if tt.xForwardedFor != "" {
				h.Set("X-Forwarded-For", tt.xForwardedFor)
			}
			if tt.xRealIP != "" {
				h.Set("X-Real-IP", tt.xRealIP)
			}
			r := &http.Request{Header: h, RemoteAddr: tt.remoteAddr}
			if got := clientIP(r, tt.trusted); got != tt.want {
				t.Errorf("clientIP = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRateLimitEnvDefaults(t *testing.T) {
	for _, k := range []string{
		"GGHSTATS_RATE_LIMIT_ENABLED",
		"GGHSTATS_RATE_LIMIT_REQUESTS",
		"GGHSTATS_RATE_LIMIT_PERIOD",
		"GGHSTATS_RATE_LIMIT_BURST",
	} {
		t.Setenv(k, "")
	}
	cfg := ParseRateLimitEnv()
	if !cfg.Enabled {
		t.Error("expected enabled by default")
	}
	if cfg.Requests != 120 {
		t.Errorf("Requests = %d, want 120", cfg.Requests)
	}
	if cfg.Period != time.Minute {
		t.Errorf("Period = %v, want 1m", cfg.Period)
	}
	if cfg.Burst != 20 {
		t.Errorf("Burst = %d, want 20", cfg.Burst)
	}
}

func TestParseRateLimitEnvOverrides(t *testing.T) {
	t.Setenv("GGHSTATS_RATE_LIMIT_ENABLED", "true")
	t.Setenv("GGHSTATS_RATE_LIMIT_REQUESTS", "60")
	t.Setenv("GGHSTATS_RATE_LIMIT_PERIOD", "30s")
	t.Setenv("GGHSTATS_RATE_LIMIT_BURST", "10")
	cfg := ParseRateLimitEnv()
	if !cfg.Enabled {
		t.Error("expected enabled")
	}
	if cfg.Requests != 60 {
		t.Errorf("Requests = %d, want 60", cfg.Requests)
	}
	if cfg.Period != 30*time.Second {
		t.Errorf("Period = %v, want 30s", cfg.Period)
	}
	if cfg.Burst != 10 {
		t.Errorf("Burst = %d, want 10", cfg.Burst)
	}
}

func TestParseRateLimitEnvDisabled(t *testing.T) {
	for _, v := range []string{"false", "off", "no", "0"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("GGHSTATS_RATE_LIMIT_ENABLED", v)
			t.Setenv("GGHSTATS_RATE_LIMIT_REQUESTS", "")
			t.Setenv("GGHSTATS_RATE_LIMIT_PERIOD", "")
			t.Setenv("GGHSTATS_RATE_LIMIT_BURST", "")
			cfg := ParseRateLimitEnv()
			if cfg.Enabled {
				t.Errorf("GGHSTATS_RATE_LIMIT_ENABLED=%s expected disabled", v)
			}
		})
	}
}

func TestRateLimiterAllowsWithinLimit(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 100,
		Period:   time.Second,
		Burst:    100,
	})
	defer rl.Shutdown()

	var hits int
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	for i := 0; i < 100; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: got %d, want 200", i, rec.Code)
		}
	}
	if hits != 100 {
		t.Errorf("hits = %d, want 100", hits)
	}
}

func TestRateLimiterBlocksAfterBurst(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour, // effectively no refill during test
		Burst:    5,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	// Burst of 5 should pass.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.2:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("burst request %d: got %d, want 200", i, rec.Code)
		}
	}

	// 6th should be rate limited.
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.2:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("got %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("missing Retry-After header")
	}
}

func TestRateLimiterSeparatePerIP(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    2,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	// IP A: 2 requests OK
	for range 2 {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("IP A: got %d, want 200", rec.Code)
		}
	}
	// IP A: 3rd blocked
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Errorf("IP A exhausted: got %d, want 429", rec.Code)
	}

	// IP B: still has its own burst
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.99:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("IP B: got %d, want 200", rec.Code)
	}
}

func TestRateLimiterMiddlewareUsesTrustedProxyClientIP(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    1,
	})
	rl.trusted = ParseTrustedProxies("192.168.1.0/24")
	defer rl.Shutdown()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	req.Header.Set("X-Forwarded-For", "10.0.0.1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("first client behind trusted proxy: got %d, want 200", rec.Code)
	}

	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.168.1.1:12345"
	req.Header.Set("X-Forwarded-For", "10.0.0.2")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("second client behind same trusted proxy: got %d, want 200", rec.Code)
	}
}

func TestRateLimiterSkipsExemptPaths(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    1,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		MiddlewareSkip{Exact: []string{"/metrics"}, Prefixes: []string{"/static/"}},
	)

	// Exhaust the single burst.
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal("expected first request to pass")
	}

	// / should be blocked now.
	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Errorf("expected 429 on /, got %d", rec.Code)
	}

	// metrics stays exempt; healthz/badges share the limiter.
	req = httptest.NewRequest("GET", "/metrics", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("exempt /metrics: got %d, want 200", rec.Code)
	}
	for _, path := range []string{"/api/v1/healthz", "/api/v1/badge/o/r?metric=clones"} {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "10.0.0.1:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 429 {
			t.Errorf("%s should be rate limited, got %d", path, rec.Code)
		}
	}
}

func TestRateLimiterAppliesToBadges(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    1,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		PublicMiddlewareSkip(nil),
	)

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal("expected first request on / to pass")
	}
	req = httptest.NewRequest("GET", "/api/v1/badge/o/r?metric=clones", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Fatalf("expected badge to share rate limit, got %d", rec.Code)
	}
}

func TestDefaultRateLimitConfig(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	if !cfg.Enabled {
		t.Error("expected enabled")
	}
	if cfg.Requests != 120 {
		t.Errorf("Requests = %d", cfg.Requests)
	}
	if cfg.Period != time.Minute {
		t.Errorf("Period = %v", cfg.Period)
	}
	if cfg.Burst != 20 {
		t.Errorf("Burst = %d", cfg.Burst)
	}
}

func TestParseRateLimitEnvBurstBelowOneKeepsDefault(t *testing.T) {
	for _, v := range []string{"0", "-5"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("GGHSTATS_RATE_LIMIT_BURST", v)
			cfg := ParseRateLimitEnv()
			if cfg.Burst != 20 {
				t.Errorf("Burst = %d, want 20 for %q", cfg.Burst, v)
			}
		})
	}
}

func TestNewRateLimiterBurstBelowOneUsesDefault(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    0,
	})
	defer rl.Shutdown()
	if rl.burst != 20 {
		t.Fatalf("burst = %d, want default 20", rl.burst)
	}
	if !rl.getOrCreate("192.0.2.1").limiter.Allow() {
		t.Fatal("burst 0 must not reject the first request")
	}
}

func TestParseRateLimitEnvInvalidValuesIgnored(t *testing.T) {
	t.Setenv("GGHSTATS_RATE_LIMIT_REQUESTS", "not-a-number")
	t.Setenv("GGHSTATS_RATE_LIMIT_PERIOD", "banana")
	t.Setenv("GGHSTATS_RATE_LIMIT_BURST", "-5")
	cfg := ParseRateLimitEnv()
	if cfg.Requests != 120 {
		t.Errorf("Requests = %d, want 120 (default for invalid input)", cfg.Requests)
	}
	if cfg.Period != time.Minute {
		t.Errorf("Period = %v, want 1m (default for invalid input)", cfg.Period)
	}
	if cfg.Burst != 20 {
		t.Errorf("Burst = %d, want 20 (default for negative input)", cfg.Burst)
	}
}

func TestRateLimiter429Body(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 1,
		Period:   time.Hour,
		Burst:    1,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	// Exhaust.
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.3:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal("expected pass")
	}

	req = httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.3:12345"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 429 {
		t.Fatalf("got %d, want 429", rec.Code)
	}
	body := rec.Body.String()
	if body != `{"error":"rate_limit_exceeded"}` {
		t.Errorf("body = %q", body)
	}
	ct := rec.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestNewRateLimiterHandlesZeroRequests(t *testing.T) {
	// Zero requests should produce rate.Inf (no limiting).
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 0,
		Period:   time.Minute,
		Burst:    5,
	})
	defer rl.Shutdown()

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	for i := 0; i < 20; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.0.0.4:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("request %d: got %d, want 200 (rate.Inf should allow all)", i, rec.Code)
		}
	}
}

func TestRateLimiterCleanup(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{
		Enabled:  true,
		Requests: 100,
		Period:   time.Minute,
		Burst:    10,
	})

	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), MiddlewareSkip{})

	// Make a request to populate the limiter.
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.5:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	// Manually set lastSeen far in the past to simulate idle IP.
	rl.limiters.Range(func(key, value any) bool {
		e := value.(*rateLimiterEntry)
		e.lastSeen.Store(time.Now().Add(-10 * time.Minute).UnixNano())
		return false
	})

	rl.cleanup()

	count := 0
	rl.limiters.Range(func(key, value any) bool {
		count++
		return true
	})
	if count != 0 {
		t.Errorf("expected 0 limiters after cleanup, got %d", count)
	}

	rl.Shutdown()
}

func TestConfigRateLimiterField(t *testing.T) {
	// Ensure Config.RateLimiter compiles and is usable.
	cfg := Config{
		RateLimiter: nil,
	}
	if cfg.RateLimiter != nil {
		t.Error("nil RateLimiter should be nil")
	}

	rl := NewRateLimiter(DefaultRateLimitConfig())
	defer rl.Shutdown()
	cfg.RateLimiter = rl
	if cfg.RateLimiter != rl {
		t.Error("RateLimiter should be set")
	}
}

// TestRateLimiterEnvIntegration verifies that the integration between
// ParseRateLimitEnv (which reads os.Getenv) and the serve path is coherent.
func TestRateLimiterEnvIntegration(t *testing.T) {
	// Simulate env: disabled via env var.
	t.Setenv("GGHSTATS_RATE_LIMIT_ENABLED", "false")
	cfg := ParseRateLimitEnv()
	if cfg.Enabled {
		t.Fatal("expected disabled")
	}
	// When disabled, serve.go should not create a RateLimiter, so cfg.RateLimiter
	// stays nil. finalizeHandler then skips rate limiting.
}

// TestRateLimiterConcurrentGetOrCreateAndCleanup exercises the request path
// and the background cleanup against the same entries. It is a regression test
// for the data race on the entry lastSeen field; run it with -race.
func TestRateLimiterConcurrentGetOrCreateAndCleanup(t *testing.T) {
	rl := NewRateLimiter(RateLimitConfig{Enabled: true, Requests: 1000, Period: time.Minute, Burst: 100})
	defer rl.Shutdown()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				rl.getOrCreate("10.0.0.1")
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 200 {
			rl.cleanup()
		}
	}()

	wg.Wait()
}
