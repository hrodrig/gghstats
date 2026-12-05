package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/hrodrig/gghstats/internal/store"
	"github.com/hrodrig/gghstats/internal/version"
)

func cmdMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	dbPath := fs.String("db", envOr("GGHSTATS_DB", defaultDBPath()), "path to SQLite database")
	mode := fs.String("mode", envOr("GGHSTATS_MCP_MODE", "ro"), "access mode: ro (read-only) or rw (read-write)")
	transport := fs.String("transport", envOr("GGHSTATS_MCP_TRANSPORT", "stdio"), "transport: stdio, sse, or http")
	addr := fs.String("addr", envOr("GGHSTATS_MCP_ADDR", "127.0.0.1:8080"), "listen address for sse/http transport")
	token := fs.String("token", envOr("GGHSTATS_MCP_TOKEN", ""), "Bearer token for sse/http transport (required off-loopback)")
	reportPrivate := fs.Bool("report-private", envBool("GGHSTATS_REPORT_PRIVATE", false), "include private repos in MCP report scope")

	if err := fs.Parse(args); err != nil {
		return err
	}

	m := strings.ToLower(strings.TrimSpace(*mode))
	if m != "ro" && m != "rw" {
		return fmt.Errorf("invalid --mode %q: must be ro or rw", *mode)
	}
	t := strings.ToLower(strings.TrimSpace(*transport))
	if t != "stdio" && t != "sse" && t != "http" {
		return fmt.Errorf("invalid --transport %q: must be stdio, sse, or http", *transport)
	}

	readWrite := m == "rw"
	if t != "stdio" && !isLoopbackAddr(*addr) && !mcpTokenConfigured(*token) {
		return fmt.Errorf("refusing to start MCP server on non-loopback address %q without --token", *addr)
	}

	var (
		st  *store.Store
		err error
	)
	if readWrite {
		st, err = store.Open(*dbPath)
	} else {
		st, err = store.OpenReadOnly(*dbPath)
	}
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	scope := store.ReportVisibility{IncludePrivate: *reportPrivate}
	srv := newMCPServer(st, readWrite, scope)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return serveMCPTransport(ctx, srv, t, *addr, *token)
}

func mcpTokenConfigured(token string) bool {
	return strings.TrimSpace(token) != ""
}

func serveMCPTransport(ctx context.Context, srv *server.MCPServer, transport, addr, token string) error {
	switch transport {
	case "stdio":
		return server.ServeStdio(srv, server.WithStdioContextFunc(func(c context.Context) context.Context {
			return ctx
		}))
	case "sse":
		return serveMCPHTTP(ctx, addr, token, server.NewSSEServer(srv))
	case "http":
		return serveMCPHTTP(ctx, addr, token, server.NewStreamableHTTPServer(srv))
	default:
		return fmt.Errorf("unsupported transport %q", transport)
	}
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func newMCPHTTPHandler(st *store.Store, readWrite bool, token string, scope store.ReportVisibility) http.Handler {
	srv := newMCPServer(st, readWrite, scope)
	var h http.Handler = server.NewStreamableHTTPServer(srv)
	if mcpTokenConfigured(token) {
		h = bearerAuthMiddleware(strings.TrimSpace(token), h)
	}
	return h
}

func serveMCPHTTP(ctx context.Context, addr, token string, handler http.Handler) error {
	h := handler
	if mcpTokenConfigured(token) {
		h = bearerAuthMiddleware(strings.TrimSpace(token), handler)
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		fmt.Fprintf(os.Stderr, "gghstats mcp listening on %s\n", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutCtx)
	case err := <-errCh:
		return err
	}
}

func bearerAuthMiddleware(token string, next http.Handler) http.Handler {
	expected := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if len(got) != len(expected) || subtle.ConstantTimeCompare(got, expected) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newMCPServer(st *store.Store, readWrite bool, scope store.ReportVisibility) *server.MCPServer {
	srv := server.NewMCPServer(
		"gghstats",
		version.Version,
		server.WithToolCapabilities(false),
	)
	registerMCPReadOnlyTools(srv, st, scope)
	if readWrite {
		registerMCPReadWriteTools(srv, st)
	}
	return srv
}

func mcpRequireReportRepo(st *store.Store, scope store.ReportVisibility, repo string) (*store.RepoSummary, error) {
	summary, err := st.ReportRepoByName(scope, repo)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		return nil, fmt.Errorf("repository %q not found", repo)
	}
	return summary, nil
}

func registerMCPReadOnlyTools(srv *server.MCPServer, st *store.Store, scope store.ReportVisibility) {
	srv.AddTool(
		mcp.NewTool("list_tracked_repos",
			mcp.WithDescription("List report-visible tracked repositories with aggregated traffic totals."),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpListTrackedRepos(st, scope),
	)
	srv.AddTool(
		mcp.NewTool("get_repo_summary",
			mcp.WithDescription("Fetch aggregated historical totals and date extent for a report-visible repository."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpGetRepoSummary(st, scope),
	)
	srv.AddTool(
		mcp.NewTool("get_traffic_timeseries",
			mcp.WithDescription("Retrieve daily views and clones time series for a report-visible repository."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithString("start_date", mcp.Description("Start date (YYYY-MM-DD), defaults to 30 days ago.")),
			mcp.WithString("end_date", mcp.Description("End date (YYYY-MM-DD), defaults to today.")),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpGetTrafficTimeseries(st, scope),
	)
	srv.AddTool(
		mcp.NewTool("get_top_referrers",
			mcp.WithDescription("Retrieve historical referrer domains and view counts for a report-visible repository."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithString("start_date", mcp.Description("Start date (YYYY-MM-DD), defaults to 30 days ago.")),
			mcp.WithString("end_date", mcp.Description("End date (YYYY-MM-DD), defaults to today.")),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpGetTopReferrers(st, scope),
	)
	srv.AddTool(
		mcp.NewTool("list_featured_repos",
			mcp.WithDescription("List featured showcase repositories that are report-visible."),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpListFeaturedRepos(st, scope),
	)
}

func mcpListTrackedRepos(st *store.Store, scope store.ReportVisibility) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repos, err := st.ListReportRepos(scope, "total_views", "desc")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonToolResult(repos)
	}
}

func mcpGetRepoSummary(st *store.Store, scope store.ReportVisibility) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repo, err := req.RequireString("repo")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		summary, err := mcpRequireReportRepo(st, scope, repo)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		minDate, maxDate, hasExtent, err := st.TrafficDateExtentForRepo(repo)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonToolResult(map[string]any{
			"summary":    summary,
			"has_extent": hasExtent,
			"min_date":   minDate,
			"max_date":   maxDate,
		})
	}
}

func mcpGetTrafficTimeseries(st *store.Store, scope store.ReportVisibility) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repo, err := req.RequireString("repo")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if _, err := mcpRequireReportRepo(st, scope, repo); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		from, to := defaultDateRange(req.GetString("start_date", ""), req.GetString("end_date", ""))
		views, err := st.ViewsByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		clones, err := st.ClonesByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonToolResult(map[string]any{
			"repo":       repo,
			"start_date": from,
			"end_date":   to,
			"views":      views,
			"clones":     clones,
		})
	}
}

func mcpGetTopReferrers(st *store.Store, scope store.ReportVisibility) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repo, err := req.RequireString("repo")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if _, err := mcpRequireReportRepo(st, scope, repo); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		from, to := defaultDateRange(req.GetString("start_date", ""), req.GetString("end_date", ""))
		refs, err := st.ReferrersByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return jsonToolResult(map[string]any{
			"repo":       repo,
			"start_date": from,
			"end_date":   to,
			"referrers":  refs,
		})
	}
}

func mcpListFeaturedRepos(st *store.Store, scope store.ReportVisibility) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		featured, err := st.ListFeatured()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		out := featured[:0]
		for _, f := range featured {
			ok, err := st.ReportRepoByName(scope, f.Name)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if ok != nil {
				out = append(out, f)
			}
		}
		return jsonToolResult(out)
	}
}

func registerMCPReadWriteTools(srv *server.MCPServer, st *store.Store) {
	srv.AddTool(
		mcp.NewTool("add_featured_repo",
			mcp.WithDescription("Add a repository to the Featured showcase."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			repo, err := req.RequireString("repo")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			if err := st.AddFeatured(repo); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return jsonToolResult(map[string]any{"featured": repo, "added": true})
		},
	)

	srv.AddTool(
		mcp.NewTool("remove_featured_repo",
			mcp.WithDescription("Remove a repository from the Featured showcase."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			repo, err := req.RequireString("repo")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			removed, err := st.RemoveFeatured(repo)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return jsonToolResult(map[string]any{"featured": repo, "removed": removed})
		},
	)

	srv.AddTool(
		mcp.NewTool("add_tracked_repo",
			mcp.WithDescription("Register a repository in the tracked repos table."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithString("description", mcp.Description("Optional repository description.")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			repo, err := req.RequireString("repo")
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			desc := req.GetString("description", "")
			if err := st.UpsertRepo(repo, desc, 0, 0, 0, 0, 0, false, false, ""); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return jsonToolResult(map[string]any{"repo": repo, "added": true})
		},
	)
}

// prepareMCPHandler validates MCP serve flags and returns the /mcp handler to
// mount on the server mux (inside whitelist + rate-limit middleware).
func prepareMCPHandler(cfg serveConfig, db *store.Store) (http.Handler, error) {
	if !cfg.MCPEnabled {
		return nil, nil
	}
	m := strings.ToLower(strings.TrimSpace(cfg.MCPMode))
	if m != "ro" && m != "rw" {
		return nil, fmt.Errorf("invalid --mcp-mode %q: must be ro or rw", cfg.MCPMode)
	}
	if !isLoopbackBindHost(cfg.Host) && !mcpTokenConfigured(cfg.MCPToken) {
		return nil, fmt.Errorf("refusing to enable /mcp on non-loopback host %q without --mcp-token", cfg.Host)
	}
	scope := store.ReportVisibility{IncludePrivate: cfg.ReportPrivate}
	return newMCPHTTPHandler(db, m == "rw", cfg.MCPToken, scope), nil
}

// wrapMCPHandler is kept for unit tests that exercise routing without server.New.
func wrapMCPHandler(cfg serveConfig, db *store.Store, base http.Handler) (http.Handler, error) {
	mcpHandler, err := prepareMCPHandler(cfg, db)
	if err != nil {
		return nil, err
	}
	if mcpHandler == nil {
		return base, nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/") {
			mcpHandler.ServeHTTP(w, r)
			return
		}
		base.ServeHTTP(w, r)
	}), nil
}

func defaultDateRange(from, to string) (string, string) {
	now := time.Now().UTC()
	if strings.TrimSpace(to) == "" {
		to = now.Format("2006-01-02")
	}
	if strings.TrimSpace(from) == "" {
		from = now.AddDate(0, 0, -30).Format("2006-01-02")
	}
	return from, to
}

func jsonToolResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}
