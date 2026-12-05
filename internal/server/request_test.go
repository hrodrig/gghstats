package server

import (
	"crypto/tls"
	"net/http"
	"testing"
)

func TestRequestScheme(t *testing.T) {
	trusted := ParseTrustedProxies("10.0.0.0/8")

	t.Run("tls", func(t *testing.T) {
		req := &http.Request{TLS: &tls.ConnectionState{}, RemoteAddr: "198.51.100.9:1"}
		if got := requestScheme(req, nil); got != "https" {
			t.Fatalf("requestScheme = %q, want https", got)
		}
		if !requestIsHTTPS(req, nil) {
			t.Fatal("requestIsHTTPS want true")
		}
	})

	t.Run("plain", func(t *testing.T) {
		req := &http.Request{RemoteAddr: "198.51.100.9:1"}
		if got := requestScheme(req, nil); got != "http" {
			t.Fatalf("requestScheme = %q, want http", got)
		}
		if requestIsHTTPS(req, nil) {
			t.Fatal("requestIsHTTPS want false")
		}
	})

	t.Run("untrusted peer ignores x-forwarded-proto", func(t *testing.T) {
		req := &http.Request{
			Header:     http.Header{"X-Forwarded-Proto": []string{"https"}},
			RemoteAddr: "198.51.100.9:1",
		}
		if got := requestScheme(req, trusted); got != "http" {
			t.Fatalf("requestScheme = %q, want http", got)
		}
	})

	t.Run("trusted peer honors https", func(t *testing.T) {
		req := &http.Request{
			Header:     http.Header{"X-Forwarded-Proto": []string{"https"}},
			RemoteAddr: "10.0.0.5:1",
		}
		if got := requestScheme(req, trusted); got != "https" {
			t.Fatalf("requestScheme = %q, want https", got)
		}
	})

	t.Run("trusted peer rejects garbage proto", func(t *testing.T) {
		req := &http.Request{
			Header:     http.Header{"X-Forwarded-Proto": []string{"ftp"}},
			RemoteAddr: "10.0.0.5:1",
		}
		if got := requestScheme(req, trusted); got != "http" {
			t.Fatalf("requestScheme = %q, want http", got)
		}
	})
}
