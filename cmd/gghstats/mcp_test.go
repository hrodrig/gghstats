package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/hrodrig/gghstats/internal/store"
)

func TestIsLoopbackAddr(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:8080", true},
		{"localhost:8080", true},
		{"[::1]:8080", true},
		{":8080", false},
		{"0.0.0.0:8080", false},
	}
	for _, tc := range tests {
		if got := isLoopbackAddr(tc.addr); got != tc.want {
			t.Errorf("isLoopbackAddr(%q) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestBearerAuthMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := bearerAuthMiddleware("secret-token", next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token: got %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid token: got %d, want 200", rec.Code)
	}
}

func TestMCPServerModesAndReadOnlyStore(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	rwStore, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := rwStore.UpsertRepo("owner/repo", "desc", 10, 2, 1, 0, 0, false, false, ""); err != nil {
		t.Fatalf("UpsertRepo: %v", err)
	}
	rwStore.Close()

	roStore, err := store.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatalf("store.OpenReadOnly: %v", err)
	}
	defer roStore.Close()

	roSrv := newMCPServer(roStore, false)
	if roSrv.GetTool("list_tracked_repos") == nil {
		t.Fatal("expected list_tracked_repos in RO mode")
	}
	if roSrv.GetTool("add_featured_repo") != nil {
		t.Fatal("did not expect add_featured_repo in RO mode")
	}

	rwSrv := newMCPServer(roStore, true)
	if rwSrv.GetTool("add_featured_repo") == nil {
		t.Fatal("expected add_featured_repo in RW mode")
	}
	if rwSrv.GetTool("remove_featured_repo") == nil {
		t.Fatal("expected remove_featured_repo in RW mode")
	}
	if rwSrv.GetTool("add_tracked_repo") == nil {
		t.Fatal("expected add_tracked_repo in RW mode")
	}
}

func TestMCPToolsEndToEndAndWrapHandler(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	if err := st.UpsertRepo("owner/repo", "desc", 10, 2, 1, 0, 0, false, false, ""); err != nil {
		t.Fatalf("UpsertRepo: %v", err)
	}

	srv := newMCPServer(st, true)
	ctx := context.Background()

	callTool := func(name string, args map[string]any) {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": args,
			},
		})
		resp := srv.HandleMessage(ctx, payload)
		if resp == nil {
			t.Fatalf("%s: nil response", name)
		}
	}

	callTool("list_tracked_repos", map[string]any{})
	callTool("get_repo_summary", map[string]any{"repo": "owner/repo"})
	callTool("get_traffic_timeseries", map[string]any{"repo": "owner/repo"})
	callTool("get_top_referrers", map[string]any{"repo": "owner/repo"})
	callTool("list_featured_repos", map[string]any{})
	callTool("add_featured_repo", map[string]any{"repo": "owner/repo"})
	callTool("remove_featured_repo", map[string]any{"repo": "owner/repo"})
	callTool("add_tracked_repo", map[string]any{"repo": "owner/other", "description": "other"})

	// Test wrapMCPHandler
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h, err := wrapMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "ro", Host: "127.0.0.1"}, st, base)
	if err != nil {
		t.Fatalf("wrapMCPHandler: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTeapot {
		t.Fatalf("base route: got %d, want 418", rec.Code)
	}

	mcpReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader([]byte(`{}`)))
	mcpRec := httptest.NewRecorder()
	h.ServeHTTP(mcpRec, mcpReq)
	if mcpRec.Code == http.StatusTeapot {
		t.Fatalf("/mcp route should not fall through to base handler")
	}

	if _, err := wrapMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "invalid", Host: "127.0.0.1"}, st, base); err == nil {
		t.Fatal("expected error for invalid mcp-mode")
	}
	if _, err := wrapMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "rw", Host: "0.0.0.0"}, st, base); err == nil {
		t.Fatal("expected error for rw on non-loopback without token")
	}
}
