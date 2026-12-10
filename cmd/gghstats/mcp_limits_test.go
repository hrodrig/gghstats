package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"

	"github.com/hrodrig/gghstats/internal/store"
)

func newMCPTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "gghstats.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// callMCPTool invokes a tool and returns the marshaled JSON-RPC response and
// whether the tool result is flagged as an error.
func callMCPTool(t *testing.T, srv *server.MCPServer, name string, args map[string]any) (string, bool) {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	})
	resp := srv.HandleMessage(context.Background(), payload)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	return body, strings.Contains(body, `"isError":true`)
}

func TestMCPAddTrackedRepoPreservesPrivateVisibility(t *testing.T) {
	st := newMCPTestStore(t)
	if err := st.UpsertRepoWithVisibility("acme/secret", "orig", 5, 0, 0, 0, 0, false, false, "", store.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	srv := newMCPServer(st, true, store.ReportVisibility{}, mcpLimits{})

	if body, isErr := callMCPTool(t, srv, "add_tracked_repo", map[string]any{"repo": "acme/secret", "description": "new"}); isErr {
		t.Fatalf("add_tracked_repo failed: %s", body)
	}

	states, err := st.ListRepoReportStates()
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 || states[0].GitHubVisibility != store.VisibilityPrivate {
		t.Fatalf("visibility changed: %#v", states)
	}
	if got, err := st.ReportRepoByName(store.ReportVisibility{}, "acme/secret"); err != nil || got != nil {
		t.Fatalf("private repo became reportable: %v, %v", got, err)
	}
	// Private repo stays visible once private reports are enabled, with metadata intact.
	got, err := st.ReportRepoByName(store.ReportVisibility{IncludePrivate: true}, "acme/secret")
	if err != nil || got == nil || got.Stars != 5 || got.Description != "new" {
		t.Fatalf("unexpected repo after add_tracked_repo: %#v, %v", got, err)
	}
}

func TestMCPAddTrackedRepoNewRepoNotPublic(t *testing.T) {
	st := newMCPTestStore(t)
	srv := newMCPServer(st, true, store.ReportVisibility{}, mcpLimits{})
	if body, isErr := callMCPTool(t, srv, "add_tracked_repo", map[string]any{"repo": "acme/new"}); isErr {
		t.Fatalf("add_tracked_repo failed: %s", body)
	}
	if got, err := st.ReportRepoByName(store.ReportVisibility{}, "acme/new"); err != nil || got != nil {
		t.Fatalf("new MCP-registered repo must not be reportable until sync: %v, %v", got, err)
	}
}

func TestResolveMCPDateRange(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		maxDays  int
		wantErr  bool
	}{
		{"exact max window", "2026-01-01", "2026-01-10", 10, false},
		{"one over max", "2026-01-01", "2026-01-11", 10, true},
		{"inverted", "2026-02-01", "2026-01-01", 366, true},
		{"bad start", "nope", "2026-01-01", 366, true},
		{"bad end", "2026-01-01", "01/02/2026", 366, true},
		{"defaults fit", "", "2026-03-31", 366, false},
		{"defaults exceed tiny max", "", "2026-03-31", 5, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := resolveMCPDateRange(tc.from, tc.to, tc.maxDays)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestMCPTimeseriesRejectsOversizedWindowAndRows(t *testing.T) {
	st := newMCPTestStore(t)
	if err := st.UpsertRepoWithVisibility("acme/pub", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	for d := 1; d <= 6; d++ {
		date := fmt.Sprintf("2026-01-%02d", d)
		if err := st.UpsertView("acme/pub", date, d, 1); err != nil {
			t.Fatal(err)
		}
		if err := st.UpsertClone("acme/pub", date, d, 1); err != nil {
			t.Fatal(err)
		}
	}
	scope := store.ReportVisibility{}

	srv := newMCPServer(st, false, scope, mcpLimits{MaxDays: 30, MaxRows: 5000})
	if body, isErr := callMCPTool(t, srv, "get_traffic_timeseries", map[string]any{
		"repo": "acme/pub", "start_date": "2025-01-01", "end_date": "2026-01-31",
	}); !isErr || !strings.Contains(body, "--max-days") {
		t.Fatalf("expected max-days rejection, got isErr=%v body=%s", isErr, body)
	}
	if body, isErr := callMCPTool(t, srv, "get_top_referrers", map[string]any{
		"repo": "acme/pub", "start_date": "2025-01-01", "end_date": "2026-01-31",
	}); !isErr || !strings.Contains(body, "--max-days") {
		t.Fatalf("expected referrers max-days rejection, got isErr=%v body=%s", isErr, body)
	}
	if body, isErr := callMCPTool(t, srv, "get_traffic_timeseries", map[string]any{
		"repo": "acme/pub", "start_date": "2026-01-01", "end_date": "2026-01-10",
	}); isErr {
		t.Fatalf("in-window request rejected: %s", body)
	}

	// 6 view rows + 6 clone rows = 12 > 10.
	tight := newMCPServer(st, false, scope, mcpLimits{MaxDays: 366, MaxRows: 10})
	if body, isErr := callMCPTool(t, tight, "get_traffic_timeseries", map[string]any{
		"repo": "acme/pub", "start_date": "2026-01-01", "end_date": "2026-01-10",
	}); !isErr || !strings.Contains(body, "--max-rows") {
		t.Fatalf("expected max-rows rejection, got isErr=%v body=%s", isErr, body)
	}
}

func TestMCPTopReferrersLimit(t *testing.T) {
	st := newMCPTestStore(t)
	if err := st.UpsertRepoWithVisibility("acme/pub", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 30; i++ {
		for _, date := range []string{"2026-01-01", "2026-01-02"} {
			if err := st.UpsertReferrer("acme/pub", date, fmt.Sprintf("ref%02d.example", i), i, 1); err != nil {
				t.Fatal(err)
			}
		}
	}
	srv := newMCPServer(st, false, store.ReportVisibility{}, mcpLimits{})
	base := map[string]any{"repo": "acme/pub", "start_date": "2026-01-01", "end_date": "2026-01-31"}
	with := func(limit any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		if limit != nil {
			m["limit"] = limit
		}
		return m
	}

	body, isErr := callMCPTool(t, srv, "get_top_referrers", with(nil))
	if isErr {
		t.Fatalf("default limit failed: %s", body)
	}
	if got := strings.Count(body, `referrer\"`); got != defaultMCPReferrerLimit {
		t.Fatalf("default limit returned %d referrers, want %d: %s", got, defaultMCPReferrerLimit, body)
	}
	if !strings.Contains(body, "ref30.example") || strings.Contains(body, "ref01.example") {
		t.Fatalf("expected top referrers by count: %s", body)
	}

	body, isErr = callMCPTool(t, srv, "get_top_referrers", with(3))
	if isErr || strings.Count(body, `referrer\"`) != 3 {
		t.Fatalf("limit=3: isErr=%v body=%s", isErr, body)
	}
	assertReferrerLimitBounds(t, srv, with)
}

func assertReferrerLimitBounds(t *testing.T, srv *server.MCPServer, with func(any) map[string]any) {
	t.Helper()
	for _, bad := range []any{0, -1, maxMCPReferrerLimit + 1} {
		if body, isErr := callMCPTool(t, srv, "get_top_referrers", with(bad)); !isErr || !strings.Contains(body, "limit") {
			t.Fatalf("limit=%v should be rejected: isErr=%v body=%s", bad, isErr, body)
		}
	}
	if body, isErr := callMCPTool(t, srv, "get_top_referrers", with(maxMCPReferrerLimit)); isErr {
		t.Fatalf("limit=max should be accepted: %s", body)
	}
}

func TestMCPReferrerRowCapRejected(t *testing.T) {
	st := newMCPTestStore(t)
	if err := st.UpsertRepoWithVisibility("acme/pub", "", 1, 0, 0, 0, 0, false, false, "", store.VisibilityPublic); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := st.UpsertReferrer("acme/pub", "2026-01-01", fmt.Sprintf("r%d", i), 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	srv := newMCPServer(st, false, store.ReportVisibility{}, mcpLimits{MaxDays: 366, MaxRows: 3})
	if body, isErr := callMCPTool(t, srv, "get_top_referrers", map[string]any{
		"repo": "acme/pub", "start_date": "2026-01-01", "end_date": "2026-01-02",
	}); !isErr || !strings.Contains(body, "--max-rows") {
		t.Fatalf("expected max-rows rejection: isErr=%v body=%s", isErr, body)
	}
}

func TestEnvPositiveIntInvalidUsesFallback(t *testing.T) {
	t.Setenv("GGHSTATS_MCP_MAX_DAYS", "nope")
	if got := envPositiveInt("GGHSTATS_MCP_MAX_DAYS", defaultMCPMaxDays); got != defaultMCPMaxDays {
		t.Fatalf("invalid env = %d, want default %d", got, defaultMCPMaxDays)
	}
	t.Setenv("GGHSTATS_MCP_MAX_ROWS", "0")
	if got := envPositiveInt("GGHSTATS_MCP_MAX_ROWS", defaultMCPMaxRows); got != defaultMCPMaxRows {
		t.Fatalf("zero env = %d, want default %d", got, defaultMCPMaxRows)
	}
	t.Setenv("GGHSTATS_MCP_MAX_DAYS", "12")
	if got := envPositiveInt("GGHSTATS_MCP_MAX_DAYS", defaultMCPMaxDays); got != 12 {
		t.Fatalf("valid env = %d, want 12", got)
	}
}

func TestParseMCPOptionsLimits(t *testing.T) {
	opts, err := parseMCPOptions([]string{"--db", "x.db"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.limits.MaxDays != 366 || opts.limits.MaxRows != 5000 {
		t.Fatalf("defaults = %+v, want 366/5000", opts.limits)
	}
	opts, err = parseMCPOptions([]string{"--db", "x.db", "--max-days", "30", "--max-rows", "100"})
	if err != nil || opts.limits.MaxDays != 30 || opts.limits.MaxRows != 100 {
		t.Fatalf("custom = %+v, err %v", opts.limits, err)
	}
	for _, args := range [][]string{
		{"--max-days", "0"},
		{"--max-days", "-5"},
		{"--max-rows", "0"},
	} {
		if _, err := parseMCPOptions(args); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestMCPSSEServedOnlyUnderMCPPrefix(t *testing.T) {
	st := newMCPTestStore(t)
	h := newMCPSSEHandler(newMCPServer(st, false, store.ReportVisibility{}, mcpLimits{}))
	ts := httptest.NewServer(h)
	defer ts.Close()

	for _, path := range []string{"/sse", "/message"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", path, resp.StatusCode)
		}
	}

	resp, err := http.Post(ts.URL+"/mcp/message", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		t.Fatal("/mcp/message should be routed by the SSE server")
	}
}
