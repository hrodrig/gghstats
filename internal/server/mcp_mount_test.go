package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewWithMCPHandlerAndHTMLDashboard(t *testing.T) {
	db := testStore(t)
	mcp := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	var h http.Handler
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				t.Fatalf("New panicked with MCPHandler + HTML routes: %v", rec)
			}
		}()
		h = New(Config{Store: db, MCPHandler: mcp, DisableMetrics: true})
	}()

	index := httptest.NewRecorder()
	h.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if index.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", index.Code)
	}

	mcpRec := httptest.NewRecorder()
	h.ServeHTTP(mcpRec, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if mcpRec.Code != http.StatusAccepted {
		t.Fatalf("POST /mcp status = %d, want 202", mcpRec.Code)
	}

	sseRec := httptest.NewRecorder()
	h.ServeHTTP(sseRec, httptest.NewRequest(http.MethodGet, "/mcp/sse", nil))
	if sseRec.Code != http.StatusAccepted {
		t.Fatalf("GET /mcp/sse status = %d, want 202", sseRec.Code)
	}
}
