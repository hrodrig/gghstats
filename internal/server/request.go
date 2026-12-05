package server

import (
	"net"
	"net/http"
	"strings"
)

// requestScheme returns "https" or "http" from TLS or, when the peer is a
// trusted proxy, from X-Forwarded-Proto (first hop, http/https only).
func requestScheme(r *http.Request, trusted *TrustedProxies) string {
	if r.TLS != nil {
		return "https"
	}
	peer := peerIP(r.RemoteAddr)
	peerParsed := net.ParseIP(peer)
	if trusted != nil && !trusted.empty() && peerParsed != nil && trusted.ContainsIP(peerParsed) {
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			p := strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
			if p == "https" || p == "http" {
				return p
			}
		}
	}
	return "http"
}

func requestIsHTTPS(r *http.Request, trusted *TrustedProxies) bool {
	return requestScheme(r, trusted) == "https"
}
