package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
)

type cspNonceKey struct{}

// cspNonceBytes is the entropy of each per-request CSP nonce (128 bits).
const cspNonceBytes = 16

// buildCSP returns the dashboard Content-Security-Policy for one response.
// Inline <script> tags in templates must carry nonce="{{.CSPNonce}}"; known CDN
// hosts match layout.html (Chart.js, Luxon, Bootstrap). The templates use no
// inline <style> elements or style="" attributes, so style-src needs no
// 'unsafe-inline' (Bootstrap and Chart.js only touch styles through the CSSOM).
func buildCSP(nonce string) string {
	return "default-src 'self'; " +
		"script-src 'self' 'nonce-" + nonce + "' https://unpkg.com https://cdn.jsdelivr.net; " +
		"style-src 'self' https://fonts.googleapis.com; " +
		"font-src 'self' https://fonts.gstatic.com; " +
		"img-src 'self' data:; " +
		"connect-src 'self'; " +
		"frame-ancestors 'none'; " +
		"base-uri 'self'; " +
		"form-action 'self'"
}

// newCSPNonce returns a fresh random base64 nonce, or "" if the system CSPRNG fails.
func newCSPNonce() string {
	b := make([]byte, cspNonceBytes)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	// RawURLEncoding avoids +/ and = so html/template does not entity-escape
	// the attribute value (StdEncoding "+" becomes &#43; and breaks CSP match).
	return base64.RawURLEncoding.EncodeToString(b)
}

// cspNonceFromContext returns the per-request CSP nonce set by securityHeadersMiddleware.
func cspNonceFromContext(ctx context.Context) string {
	n, _ := ctx.Value(cspNonceKey{}).(string)
	return n
}

// securityHeadersMiddleware sets a conservative baseline for browser responses.
func securityHeadersMiddleware(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		nonce := newCSPNonce()
		applyCSPHeaders(h, cfg, nonce)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), cspNonceKey{}, nonce)))
	})
}

func applyCSPHeaders(h http.Header, cfg Config, nonce string) {
	csp := buildCSP(nonce)
	mode := strings.ToLower(strings.TrimSpace(cfg.CSPMode))
	headHTML := strings.TrimSpace(string(cfg.HeadHTML))
	// Default to enforce when HeadHTML is empty; explicit report-only keeps the old posture.
	enforce := mode == "enforce" || (mode == "" && headHTML == "")
	if mode == "report-only" || mode == "report_only" {
		enforce = false
	}
	if enforce && headHTML != "" {
		// Custom HeadHTML may inject arbitrary scripts; stay report-only.
		h.Set("Content-Security-Policy-Report-Only", csp)
		return
	}
	if enforce {
		h.Set("Content-Security-Policy", csp)
		return
	}
	h.Set("Content-Security-Policy-Report-Only", csp)
}
