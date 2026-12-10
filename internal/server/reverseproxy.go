package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// ReverseProxyRule defines a single reverse-proxy mapping.
type ReverseProxyRule struct {
	// Local is the local path prefix that triggers the proxy (e.g. "/kiko").
	Local string `json:"local"`
	// URL is the remote backend base URL (e.g. "https://events.example.com").
	URL string `json:"url"`
	// Headers are additional headers injected into each proxied request
	// (e.g. {"Host": "kiko-backend"}).
	Headers map[string]string `json:"headers,omitempty"`
}

var reverseProxyReservedPrefixes = []string{"/static", "/api", "/assets", "/mcp", "/theme", "/metrics"}

// ParseReverseProxyRules parses a JSON array of ReverseProxyRule from raw.
// Returns nil, nil when raw is empty. Invalid rules return a descriptive error
// (fail-closed; never panic later at mount time).
func ParseReverseProxyRules(raw string) ([]ReverseProxyRule, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var rules []ReverseProxyRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	seen := make(map[string]struct{}, len(rules))
	for i := range rules {
		if err := validateReverseProxyRule(&rules[i], i, seen); err != nil {
			return nil, err
		}
	}
	return rules, nil
}

func validateReverseProxyRule(rule *ReverseProxyRule, index int, seen map[string]struct{}) error {
	local := strings.TrimSpace(rule.Local)
	if local == "" {
		return fmt.Errorf("rule[%d]: local path is required", index)
	}
	if !strings.HasPrefix(local, "/") {
		return fmt.Errorf("rule[%d]: local path %q must start with /", index, local)
	}
	if local == "/" {
		return fmt.Errorf("rule[%d]: local path cannot be /", index)
	}
	if strings.HasSuffix(local, "/") {
		local = strings.TrimRight(local, "/")
		if local == "" {
			return fmt.Errorf("rule[%d]: local path cannot be /", index)
		}
	}
	for _, reserved := range reverseProxyReservedPrefixes {
		if local == reserved || strings.HasPrefix(local, reserved+"/") {
			return fmt.Errorf("rule[%d]: local path %q collides with reserved prefix %s", index, local, reserved)
		}
	}
	if _, ok := seen[local]; ok {
		return fmt.Errorf("rule[%d]: duplicate local path %q", index, local)
	}
	seen[local] = struct{}{}

	rawURL := strings.TrimSpace(rule.URL)
	if rawURL == "" {
		return fmt.Errorf("rule[%d]: url is required", index)
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("rule[%d]: invalid url %q: %w", index, rawURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("rule[%d]: url scheme must be http or https, got %q", index, u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("rule[%d]: url %q is missing a host", index, rawURL)
	}

	rule.Local = local
	rule.URL = u.String()
	return nil
}

// mountReverseProxyRoutes registers reverse-proxy handlers for each rule.
func mountReverseProxyRoutes(mux *http.ServeMux, rules []ReverseProxyRule) {
	for _, rule := range rules {
		handler := newReverseProxyHandler(rule)
		// Register for GET and POST (most common for analytics). Go 1.22+
		// ServeMux needs explicit methods to avoid conflict with "GET /".
		mux.Handle("GET "+rule.Local+"/", handler)
		mux.Handle("POST "+rule.Local+"/", handler)
		slog.Info("reverse proxy mounted",
			"local", rule.Local,
			"backend", rule.URL,
			"headers", fmt.Sprintf("%v", mapKeys(rule.Headers)),
		)
	}
}

func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// newReverseProxyHandler creates an http.Handler that reverse-proxies requests
// matching the given rule, injecting extra headers.
func newReverseProxyHandler(rule ReverseProxyRule) http.Handler {
	backendURL, err := url.Parse(rule.URL)
	if err != nil {
		// ParseReverseProxyRules already validated; keep a non-panic fallback.
		slog.Error("reverse proxy URL unexpectedly invalid", "url", rule.URL, "error", err)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "reverse proxy misconfigured", http.StatusBadGateway)
		})
	}
	prefix := rule.Local

	proxy := httputil.NewSingleHostReverseProxy(backendURL)
	// Rewrite runs after hop-by-hop headers are removed, so a client
	// Connection header cannot drop headers injected for the backend.
	proxy.Director = nil
	proxy.Rewrite = func(pr *httputil.ProxyRequest) {
		from := pr.In.URL.Path
		pr.Out.URL.Scheme = backendURL.Scheme
		pr.Out.URL.Host = backendURL.Host
		pr.Out.Host = backendURL.Host

		// Strip the local prefix so the backend receives the original path.
		// e.g. /kiko/kiko.js  →  /kiko.js, /kiko/api → /api
		trimmed := strings.TrimPrefix(pr.Out.URL.Path, prefix)
		if !strings.HasPrefix(trimmed, "/") {
			trimmed = "/" + trimmed
		}
		pr.Out.URL.Path = trimmed
		if pr.Out.URL.RawPath != "" {
			pr.Out.URL.RawPath = strings.TrimPrefix(pr.Out.URL.RawPath, prefix)
			if !strings.HasPrefix(pr.Out.URL.RawPath, "/") {
				pr.Out.URL.RawPath = "/" + pr.Out.URL.RawPath
			}
		}

		// Never forward gghstats credentials to the upstream backend.
		stripProxyAuthHeaders(pr.Out)

		// Inject extra headers.
		for k, v := range rule.Headers {
			pr.Out.Header.Set(k, v)
		}

		slog.Debug("reverse proxy request",
			"method", pr.Out.Method,
			"from", from,
			"to", trimmed,
			"backend", backendURL.Host,
		)
	}

	// Override the outgoing Host header so extra headers like "Host=kiko-backend"
	// take effect (http.Transport uses req.Host, not req.Header["Host"]).
	if rule.Headers != nil {
		proxy.Transport = &headerOverrideTransport{
			extra: rule.Headers,
			base:  http.DefaultTransport,
		}
	}

	// Hide backend CSP (embeds under the gghstats origin), drop Set-Cookie so a
	// backend cannot mint cookies on this origin, and fix JS MIME types.
	proxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Content-Security-Policy")
		resp.Header.Del("Set-Cookie")
		if strings.HasSuffix(resp.Request.URL.Path, ".js") {
			resp.Header.Set("Content-Type", "application/javascript; charset=utf-8")
		}
		return nil
	}

	return proxy
}

// stripProxyAuthHeaders removes credentials that must not reach backends.
func stripProxyAuthHeaders(req *http.Request) {
	req.Header.Del("Authorization")
	req.Header.Del("X-Api-Token")
	req.Header.Del("x-api-token")

	cookies := req.Cookies()
	if len(cookies) == 0 {
		return
	}
	req.Header.Del("Cookie")
	kept := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c.Name == settingsSessionCookieName {
			continue
		}
		kept = append(kept, c.Name+"="+c.Value)
	}
	if len(kept) > 0 {
		req.Header.Set("Cookie", strings.Join(kept, "; "))
	}
}

// headerOverrideTransport wraps http.DefaultTransport and overrides the
// outgoing Host header when present in extra headers.
type headerOverrideTransport struct {
	extra map[string]string
	base  http.RoundTripper
}

func (t *headerOverrideTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if v, ok := t.extra["Host"]; ok {
		req.Host = v
	}
	return t.base.RoundTrip(req)
}
