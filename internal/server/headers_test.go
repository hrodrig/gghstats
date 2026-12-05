package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := securityHeadersMiddleware(Config{}, inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got == "" {
		t.Error("missing Referrer-Policy")
	}
	if got := w.Header().Get("Content-Security-Policy"); got == "" {
		t.Error("missing enforcing CSP (default when HeadHTML empty)")
	}
	if got := w.Header().Get("Content-Security-Policy-Report-Only"); got != "" {
		t.Errorf("unexpected Report-Only CSP = %q", got)
	}
}

func TestSecurityHeadersCSPEnforce(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := securityHeadersMiddleware(Config{CSPMode: "enforce"}, inner)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("expected Content-Security-Policy")
	}
	if w.Header().Get("Content-Security-Policy-Report-Only") != "" {
		t.Fatal("did not expect Report-Only when enforce")
	}
}

func cspDirective(csp, name string) string {
	for _, part := range strings.Split(csp, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, name+" ") {
			return part
		}
	}
	return ""
}

func TestSecurityHeadersCSPNonceNoUnsafeInline(t *testing.T) {
	var ctxNonce string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxNonce = cspNonceFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	h := securityHeadersMiddleware(Config{CSPMode: "enforce"}, inner)

	nonces := map[string]bool{}
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		csp := w.Header().Get("Content-Security-Policy")
		if ctxNonce == "" {
			t.Fatal("expected nonce in request context")
		}
		script := cspDirective(csp, "script-src")
		style := cspDirective(csp, "style-src")
		if !strings.Contains(script, "'nonce-"+ctxNonce+"'") {
			t.Fatalf("script-src missing request nonce: %q", script)
		}
		if strings.Contains(script, "'unsafe-inline'") || strings.Contains(style, "'unsafe-inline'") {
			t.Fatalf("CSP must not allow unsafe-inline: %q", csp)
		}
		for _, host := range []string{"https://unpkg.com", "https://cdn.jsdelivr.net"} {
			if !strings.Contains(script, host) {
				t.Errorf("script-src missing %s: %q", host, script)
			}
		}
		nonces[ctxNonce] = true
	}
	if len(nonces) != 2 {
		t.Fatal("expected a distinct nonce per request")
	}
}

func TestInlineScriptsCarryNonce(t *testing.T) {
	db := testStore(t)
	if err := db.UpsertRepo("a/b", "x", 1, 0, 1, 0, 0, false, false, ""); err != nil {
		t.Fatal(err)
	}
	cfg := Config{CSPMode: "enforce", Store: db, DisableMetrics: true}
	srv := httptest.NewServer(New(cfg))
	defer srv.Close()
	for _, path := range []string{"/", "/h2h", "/a/b"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		_ = resp.Body.Close()
		csp := resp.Header.Get("Content-Security-Policy")
		script := cspDirective(csp, "script-src")
		i := strings.Index(script, "'nonce-")
		if i < 0 {
			t.Fatalf("%s: no nonce in CSP %q", path, csp)
		}
		nonce := strings.SplitN(script[i+len("'nonce-"):], "'", 2)[0]
		body := buf.String()
		if !strings.Contains(body, `<script nonce="`+nonce+`">`) {
			t.Errorf("%s: inline script missing nonce %q", path, nonce)
		}
		if strings.Contains(body, "<script>") {
			t.Errorf("%s: found inline <script> without nonce", path)
		}
	}
}

func TestSecurityHeadersCSPEnforceWithHeadHTML(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := securityHeadersMiddleware(Config{CSPMode: "enforce", HeadHTML: "<script></script>"}, inner)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Header().Get("Content-Security-Policy-Report-Only") == "" {
		t.Fatal("expected Report-Only when HeadHTML set")
	}
	if w.Header().Get("Content-Security-Policy") != "" {
		t.Fatal("enforce must not apply with HeadHTML")
	}
}

func TestLogMiddlewareRecordsStatus(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := logMiddleware(nil, inner)
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestLogMiddlewareLogsClientIPFromXFF(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	trusted := ParseTrustedProxies("10.0.0.0/8")
	h := logMiddleware(trusted, inner)
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	h.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	if !strings.Contains(out, `"ip":"203.0.113.50"`) {
		t.Fatalf("access log missing client ip from XFF: %s", out)
	}
}

func TestLogMiddlewareLogsPeerIPWithoutTrusted(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := logMiddleware(nil, inner)
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	h.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	if !strings.Contains(out, `"ip":"10.1.2.3"`) {
		t.Fatalf("access log should use peer when untrusted: %s", out)
	}
	if strings.Contains(out, `"ip":"203.0.113.50"`) {
		t.Fatalf("must not trust XFF without trusted proxies: %s", out)
	}
}

func TestHttpAccessLogLevel(t *testing.T) {
	cases := []struct {
		status int
		want   slog.Level
	}{
		{200, slog.LevelInfo},
		{301, slog.LevelInfo},
		{404, slog.LevelWarn},
		{418, slog.LevelWarn},
		{500, slog.LevelError},
		{503, slog.LevelError},
	}
	for _, tc := range cases {
		if got := httpAccessLogLevel(tc.status); got != tc.want {
			t.Errorf("httpAccessLogLevel(%d) = %v, want %v", tc.status, got, tc.want)
		}
	}
}
