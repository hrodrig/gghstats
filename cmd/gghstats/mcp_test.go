package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestMCPTokenConfigured(t *testing.T) {
	if mcpTokenConfigured("") || mcpTokenConfigured("   ") {
		t.Fatal("empty/whitespace token must be unset")
	}
	if !mcpTokenConfigured("secret") {
		t.Fatal("non-empty token must be set")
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

func TestPrepareMCPHandlerRequiresTokenForRW(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if _, err := prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "rw", Host: "127.0.0.1"}, st); err == nil {
		t.Fatal("expected error for rw MCP without token even on loopback")
	}
	h, err := prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "rw", Host: "127.0.0.1", MCPToken: "secret"}, st)
	if err != nil || h == nil {
		t.Fatalf("rw with token should work: handler=%v err=%v", h, err)
	}
}

func TestMCPHTTPGuardRejectsForwardedWithoutToken(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h, err := prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "ro", Host: "127.0.0.1"}, st)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forwarded without token: got %d, want 401", rec.Code)
	}
}

func TestNewMCPHTTPServerTimeouts(t *testing.T) {
	srv := newMCPHTTPServer("127.0.0.1:0", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	if srv.ReadHeaderTimeout != 10*time.Second {
		t.Fatalf("ReadHeaderTimeout = %v, want 10s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 30*time.Second {
		t.Fatalf("ReadTimeout = %v, want 30s", srv.ReadTimeout)
	}
	if srv.WriteTimeout != 60*time.Second {
		t.Fatalf("WriteTimeout = %v, want 60s", srv.WriteTimeout)
	}
	if srv.IdleTimeout != 120*time.Second {
		t.Fatalf("IdleTimeout = %v, want 120s", srv.IdleTimeout)
	}
}

func TestServeMCPHTTPShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveMCPHTTP(ctx, "127.0.0.1:0", "", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		// Give ListenAndServe a moment to bind before cancel.
		time.Sleep(20 * time.Millisecond)
		select {
		case err := <-errCh:
			t.Fatalf("serveMCPHTTP exited early: %v", err)
		default:
			cancel()
			select {
			case err := <-errCh:
				if err != nil {
					t.Fatalf("shutdown error: %v", err)
				}
				return
			case <-time.After(5 * time.Second):
				t.Fatal("serveMCPHTTP did not shut down")
			}
		}
	}
	cancel()
	t.Fatal("serveMCPHTTP did not start in time")
}

func TestServeMCPTransport(t *testing.T) {
	if err := serveMCPTransport(context.Background(), nil, "bogus", "", ""); err == nil {
		t.Fatal("expected error for unsupported transport")
	}

	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := newMCPServer(st, false, store.ReportVisibility{}, mcpLimits{})

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveMCPTransport(ctx, srv, "http", "127.0.0.1:0", "")
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("http transport shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("http transport did not shut down")
	}

	ctx, cancel = context.WithCancel(context.Background())
	go func() {
		errCh <- serveMCPTransport(ctx, srv, "sse", "127.0.0.1:0", "")
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("sse transport shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sse transport did not shut down")
	}
}

func TestMCPAddTrackedRepoRejectsInvalidNames(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := newMCPServer(st, true, store.ReportVisibility{}, mcpLimits{})
	for _, bad := range []string{"../../user", "../user", "owner", "a/b/c", "bad/ name"} {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      "add_tracked_repo",
				"arguments": map[string]any{"repo": bad},
			},
		})
		resp := srv.HandleMessage(context.Background(), payload)
		raw, _ := json.Marshal(resp)
		if !strings.Contains(string(raw), `"isError":true`) {
			t.Fatalf("repo %q should be rejected: %s", bad, raw)
		}
	}
}

func TestPrepareMCPHandlerRequiresTokenOffLoopback(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if _, err := prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "ro", Host: "0.0.0.0"}, st); err == nil {
		t.Fatal("expected error for ro MCP on non-loopback without token")
	}
	h, err := prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "ro", Host: "127.0.0.1"}, st)
	if err != nil || h == nil {
		t.Fatalf("loopback without token should work: handler=%v err=%v", h, err)
	}
	h, err = prepareMCPHandler(serveConfig{MCPEnabled: true, MCPMode: "ro", Host: "0.0.0.0", MCPToken: "t"}, st)
	if err != nil || h == nil {
		t.Fatalf("non-loopback with token should work: err=%v", err)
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

	scope := store.ReportVisibility{}
	roSrv := newMCPServer(roStore, false, scope, mcpLimits{})
	if roSrv.GetTool("list_tracked_repos") == nil {
		t.Fatal("expected list_tracked_repos in RO mode")
	}
	if roSrv.GetTool("add_featured_repo") != nil {
		t.Fatal("did not expect add_featured_repo in RO mode")
	}

	rwSrv := newMCPServer(roStore, true, scope, mcpLimits{})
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

func TestMCPToolsRespectReportVisibility(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gghstats.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertRepoWithVisibility("acme/public", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertRepoWithVisibility("acme/private", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertRepoWithVisibility("acme/excluded", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.SetRepoReportPolicy("acme/excluded", store.ReportExclude); err != nil || !ok {
		t.Fatalf("SetRepoReportPolicy: ok=%v err=%v", ok, err)
	}

	srv := newMCPServer(st, false, store.ReportVisibility{}, mcpLimits{})
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "list_tracked_repos",
			"arguments": map[string]any{},
		},
	})
	resp := srv.HandleMessage(context.Background(), payload)
	raw, _ := json.Marshal(resp)
	body := string(raw)
	if !strings.Contains(body, "acme/public") {
		t.Fatalf("expected public repo in MCP output: %s", body)
	}
	if strings.Contains(body, "acme/private") || strings.Contains(body, "acme/excluded") {
		t.Fatalf("MCP leaked non-reportable repos: %s", body)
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

	srv := newMCPServer(st, true, store.ReportVisibility{}, mcpLimits{})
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
		t.Fatal("expected error for mcp on non-loopback without token")
	}
}
