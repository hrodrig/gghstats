package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"github.com/hrodrig/gghstats/internal/server"
	"github.com/hrodrig/gghstats/internal/store"
	"github.com/hrodrig/gghstats/internal/version"
)

const (
	defaultMCPMaxDays       = 366
	defaultMCPMaxRows       = 5000
	defaultMCPReferrerLimit = 20
	maxMCPReferrerLimit     = 100
	mcpDateLayout           = "2006-01-02"
	mcpSSEBasePath          = "/mcp"
)

// mcpLimits bounds how much data a single MCP tool call may request.
type mcpLimits struct {
	MaxDays int // maximum inclusive date window (days) for time-range tools
	MaxRows int // maximum rows a tool may read or return
}

// withDefaults replaces non-positive fields with the package defaults.
func (l mcpLimits) withDefaults() mcpLimits {
	if l.MaxDays <= 0 {
		l.MaxDays = defaultMCPMaxDays
	}
	if l.MaxRows <= 0 {
		l.MaxRows = defaultMCPMaxRows
	}
	return l
}

// envPositiveInt parses a positive integer env var; empty or invalid values use fallback.
// Invalid non-empty values log a warning, matching serve env parsing.
func envPositiveInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		slog.Warn("invalid env value, using default", "var", key, "value", v, "default", fallback)
		return fallback
	}
	return n
}

// mcpOptions holds validated `gghstats mcp` flag values.
type mcpOptions struct {
	dbPath        string
	readWrite     bool
	transport     string
	addr          string
	token         string
	reportPrivate bool
	limits        mcpLimits
}

func parseMCPOptions(args []string) (mcpOptions, error) {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	dbPath := fs.String("db", envOr("GGHSTATS_DB", defaultDBPath()), "path to SQLite database")
	mode := fs.String("mode", envOr("GGHSTATS_MCP_MODE", "ro"), "access mode: ro (read-only) or rw (read-write)")
	transport := fs.String("transport", envOr("GGHSTATS_MCP_TRANSPORT", "stdio"), "transport: stdio, sse, or http")
	addr := fs.String("addr", envOr("GGHSTATS_MCP_ADDR", "127.0.0.1:8080"), "listen address for sse/http transport")
	token := fs.String("token", envOr("GGHSTATS_MCP_TOKEN", ""), "Bearer token for sse/http transport (required off-loopback)")
	reportPrivate := fs.Bool("report-private", envBool("GGHSTATS_REPORT_PRIVATE", false), "include private repos in MCP report scope")
	maxDays := fs.Int("max-days", envPositiveInt("GGHSTATS_MCP_MAX_DAYS", defaultMCPMaxDays), "maximum date window in days for time-range tools")
	maxRows := fs.Int("max-rows", envPositiveInt("GGHSTATS_MCP_MAX_ROWS", defaultMCPMaxRows), "maximum rows a tool may read or return")

	if err := fs.Parse(args); err != nil {
		return mcpOptions{}, err
	}

	m := strings.ToLower(strings.TrimSpace(*mode))
	if m != "ro" && m != "rw" {
		return mcpOptions{}, fmt.Errorf("invalid --mode %q: must be ro or rw", *mode)
	}
	t := strings.ToLower(strings.TrimSpace(*transport))
	if t != "stdio" && t != "sse" && t != "http" {
		return mcpOptions{}, fmt.Errorf("invalid --transport %q: must be stdio, sse, or http", *transport)
	}
	if *maxDays <= 0 {
		return mcpOptions{}, fmt.Errorf("invalid --max-days %d: must be > 0", *maxDays)
	}
	if *maxRows <= 0 {
		return mcpOptions{}, fmt.Errorf("invalid --max-rows %d: must be > 0", *maxRows)
	}
	if m == "rw" && !mcpTokenConfigured(*token) {
		return mcpOptions{}, fmt.Errorf("refusing to start MCP server in rw mode without --token")
	}
	if t != "stdio" && !isLoopbackAddr(*addr) && !mcpTokenConfigured(*token) {
		return mcpOptions{}, fmt.Errorf("refusing to start MCP server on non-loopback address %q without --token", *addr)
	}

	return mcpOptions{
		dbPath:        *dbPath,
		readWrite:     m == "rw",
		transport:     t,
		addr:          *addr,
		token:         *token,
		reportPrivate: *reportPrivate,
		limits:        mcpLimits{MaxDays: *maxDays, MaxRows: *maxRows},
	}, nil
}

func cmdMCP(args []string) error {
	opts, err := parseMCPOptions(args)
	if err != nil {
		return err
	}

	var st *store.Store
	if opts.readWrite {
		st, err = store.Open(opts.dbPath)
	} else {
		st, err = store.OpenReadOnly(opts.dbPath)
	}
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	scope := store.ReportVisibility{IncludePrivate: opts.reportPrivate}
	srv := newMCPServer(st, opts.readWrite, scope, opts.limits)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return serveMCPTransport(ctx, srv, opts.transport, opts.addr, opts.token)
}

func mcpTokenConfigured(token string) bool {
	return strings.TrimSpace(token) != ""
}

func serveMCPTransport(ctx context.Context, srv *mcpserver.MCPServer, transport, addr, token string) error {
	switch transport {
	case "stdio":
		return mcpserver.ServeStdio(srv, mcpserver.WithStdioContextFunc(func(c context.Context) context.Context {
			return ctx
		}))
	case "sse":
		return serveMCPHTTP(ctx, addr, token, newMCPSSEHandler(srv))
	case "http":
		return serveMCPHTTP(ctx, addr, token, mcpserver.NewStreamableHTTPServer(srv))
	default:
		return fmt.Errorf("unsupported transport %q", transport)
	}
}

// newMCPSSEHandler serves the legacy SSE transport under /mcp/sse and
// /mcp/message only; root /sse and /message are not routed.
func newMCPSSEHandler(srv *mcpserver.MCPServer) http.Handler {
	return mcpserver.NewSSEServer(srv, mcpserver.WithStaticBasePath(mcpSSEBasePath))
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

func newMCPHTTPHandler(st *store.Store, readWrite bool, token string, scope store.ReportVisibility, limits mcpLimits) http.Handler {
	srv := newMCPServer(st, readWrite, scope, limits)
	var h http.Handler = mcpserver.NewStreamableHTTPServer(srv)
	h = mcpHTTPGuard(token, h)
	return h
}

// mcpHTTPGuard requires Bearer auth when a token is configured; without a
// token, rejects requests that look forwarded through a reverse proxy
// (same posture as local-only Settings).
func mcpHTTPGuard(token string, next http.Handler) http.Handler {
	h := next
	if mcpTokenConfigured(token) {
		h = bearerAuthMiddleware(strings.TrimSpace(token), h)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !mcpTokenConfigured(token) && mcpRequestLooksForwarded(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func mcpRequestLooksForwarded(r *http.Request) bool {
	return strings.TrimSpace(r.Header.Get("X-Forwarded-For")) != "" ||
		strings.TrimSpace(r.Header.Get("Forwarded")) != ""
}

func newMCPHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

func serveMCPHTTP(ctx context.Context, addr, token string, handler http.Handler) error {
	h := mcpHTTPGuard(token, handler)
	httpServer := newMCPHTTPServer(addr, h)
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

func newMCPServer(st *store.Store, readWrite bool, scope store.ReportVisibility, limits mcpLimits) *mcpserver.MCPServer {
	srv := mcpserver.NewMCPServer(
		"gghstats",
		version.Version,
		mcpserver.WithToolCapabilities(false),
	)
	registerMCPReadOnlyTools(srv, st, scope, limits.withDefaults())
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

func registerMCPReadOnlyTools(srv *mcpserver.MCPServer, st *store.Store, scope store.ReportVisibility, limits mcpLimits) {
	srv.AddTool(
		mcp.NewTool("list_tracked_repos",
			mcp.WithDescription("List report-visible tracked repositories with aggregated traffic totals (capped by --max-rows)."),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpListTrackedRepos(st, scope, limits),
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
			mcp.WithDescription(fmt.Sprintf("Retrieve daily views and clones time series for a report-visible repository (window up to %d days).", limits.MaxDays)),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithString("start_date", mcp.Description("Start date (YYYY-MM-DD), defaults to 30 days before end_date.")),
			mcp.WithString("end_date", mcp.Description("End date (YYYY-MM-DD), defaults to today.")),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpGetTrafficTimeseries(st, scope, limits),
	)
	srv.AddTool(
		mcp.NewTool("get_top_referrers",
			mcp.WithDescription(fmt.Sprintf("Retrieve top referrer domains (aggregated over the window) for a report-visible repository (window up to %d days).", limits.MaxDays)),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
			mcp.WithString("start_date", mcp.Description("Start date (YYYY-MM-DD), defaults to 30 days before end_date.")),
			mcp.WithString("end_date", mcp.Description("End date (YYYY-MM-DD), defaults to today.")),
			mcp.WithNumber("limit", mcp.Description(fmt.Sprintf("Maximum referrers to return (default %d, max %d).", defaultMCPReferrerLimit, maxMCPReferrerLimit)),
				mcp.DefaultNumber(defaultMCPReferrerLimit), mcp.Min(1), mcp.Max(maxMCPReferrerLimit)),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpGetTopReferrers(st, scope, limits),
	)
	srv.AddTool(
		mcp.NewTool("list_featured_repos",
			mcp.WithDescription("List featured showcase repositories that are report-visible (capped by --max-rows)."),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		mcpListFeaturedRepos(st, scope, limits),
	)
}

func mcpListTrackedRepos(st *store.Store, scope store.ReportVisibility, limits mcpLimits) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repos, err := st.ListReportRepos(scope, "total_views", "desc")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(repos) > limits.MaxRows {
			repos = repos[:limits.MaxRows]
		}
		return jsonToolResult(repos)
	}
}

// resolveMCPDateRange applies defaults (end = today, start = end - 30d), validates
// YYYY-MM-DD input, and rejects inverted or oversized (> maxDays inclusive) windows.
func resolveMCPDateRange(from, to string, maxDays int) (string, string, error) {
	to = strings.TrimSpace(to)
	if to == "" {
		to = time.Now().UTC().Format(mcpDateLayout)
	}
	end, err := time.Parse(mcpDateLayout, to)
	if err != nil {
		return "", "", fmt.Errorf("invalid end_date %q: use YYYY-MM-DD", to)
	}
	from = strings.TrimSpace(from)
	if from == "" {
		from = end.AddDate(0, 0, -30).Format(mcpDateLayout)
	}
	start, err := time.Parse(mcpDateLayout, from)
	if err != nil {
		return "", "", fmt.Errorf("invalid start_date %q: use YYYY-MM-DD", from)
	}
	if start.After(end) {
		return "", "", fmt.Errorf("start_date %s is after end_date %s", from, to)
	}
	days := int(end.Sub(start).Hours()/24) + 1
	if days > maxDays {
		return "", "", fmt.Errorf("date window of %d days exceeds the maximum of %d days (--max-days)", days, maxDays)
	}
	return from, to, nil
}

// mcpReferrerLimit reads and validates the optional limit argument.
func mcpReferrerLimit(req mcp.CallToolRequest) (int, error) {
	limit := req.GetInt("limit", defaultMCPReferrerLimit)
	if limit < 1 || limit > maxMCPReferrerLimit {
		return 0, fmt.Errorf("limit %d out of range: must be between 1 and %d", limit, maxMCPReferrerLimit)
	}
	return limit, nil
}

// mcpReferrerTotal is a referrer aggregated over the requested window.
type mcpReferrerTotal struct {
	Referrer string `json:"referrer"`
	Count    int    `json:"count"`
	Uniques  int    `json:"uniques"`
}

// topReferrers sums daily rows per referrer and returns the top n by count.
func topReferrers(rows []store.ReferrerRow, n int) []mcpReferrerTotal {
	byName := make(map[string]*mcpReferrerTotal)
	for _, r := range rows {
		t, ok := byName[r.Referrer]
		if !ok {
			t = &mcpReferrerTotal{Referrer: r.Referrer}
			byName[r.Referrer] = t
		}
		t.Count += r.Count
		t.Uniques += r.Uniques
	}
	out := make([]mcpReferrerTotal, 0, len(byName))
	for _, t := range byName {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Referrer < out[j].Referrer
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func mcpGetRepoSummary(st *store.Store, scope store.ReportVisibility) mcpserver.ToolHandlerFunc {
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

func mcpGetTrafficTimeseries(st *store.Store, scope store.ReportVisibility, limits mcpLimits) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repo, err := req.RequireString("repo")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		from, to, err := resolveMCPDateRange(req.GetString("start_date", ""), req.GetString("end_date", ""), limits.MaxDays)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if _, err := mcpRequireReportRepo(st, scope, repo); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		views, err := st.ViewsByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		clones, err := st.ClonesByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if rows := len(views) + len(clones); rows > limits.MaxRows {
			return mcp.NewToolResultError(fmt.Sprintf("result has %d rows, exceeding the maximum of %d (--max-rows); narrow the date window", rows, limits.MaxRows)), nil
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

func mcpGetTopReferrers(st *store.Store, scope store.ReportVisibility, limits mcpLimits) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		repo, err := req.RequireString("repo")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		limit, err := mcpReferrerLimit(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		from, to, err := resolveMCPDateRange(req.GetString("start_date", ""), req.GetString("end_date", ""), limits.MaxDays)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if _, err := mcpRequireReportRepo(st, scope, repo); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		refs, err := st.ReferrersByRange(repo, from, to)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(refs) > limits.MaxRows {
			return mcp.NewToolResultError(fmt.Sprintf("result has %d rows, exceeding the maximum of %d (--max-rows); narrow the date window", len(refs), limits.MaxRows)), nil
		}
		return jsonToolResult(map[string]any{
			"repo":       repo,
			"start_date": from,
			"end_date":   to,
			"limit":      limit,
			"referrers":  topReferrers(refs, limit),
		})
	}
}

func mcpListFeaturedRepos(st *store.Store, scope store.ReportVisibility, limits mcpLimits) mcpserver.ToolHandlerFunc {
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
		if len(out) > limits.MaxRows {
			out = out[:limits.MaxRows]
		}
		return jsonToolResult(out)
	}
}

func registerMCPReadWriteTools(srv *mcpserver.MCPServer, st *store.Store) {
	srv.AddTool(
		mcp.NewTool("add_featured_repo",
			mcp.WithDescription("Add a repository to the Featured showcase."),
			mcp.WithString("repo", mcp.Required(), mcp.Description("Repository in owner/name format.")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			repo, err := requireMCPRepoName(req)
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
			repo, err := requireMCPRepoName(req)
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
			repo, err := requireMCPRepoName(req)
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			desc := req.GetString("description", "")
			if err := st.RegisterRepoPreserveVisibility(repo, desc); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return jsonToolResult(map[string]any{"repo": repo, "added": true})
		},
	)
}

func requireMCPRepoName(req mcp.CallToolRequest) (string, error) {
	repo, err := req.RequireString("repo")
	if err != nil {
		return "", err
	}
	return server.NormalizeRepoFullName(repo)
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
	if m == "rw" && !mcpTokenConfigured(cfg.MCPToken) {
		return nil, fmt.Errorf("refusing to enable --mcp-mode rw without --mcp-token")
	}
	if !isLoopbackBindHost(cfg.Host) && !mcpTokenConfigured(cfg.MCPToken) {
		return nil, fmt.Errorf("refusing to enable /mcp on non-loopback host %q without --mcp-token", cfg.Host)
	}
	scope := store.ReportVisibility{IncludePrivate: cfg.ReportPrivate}
	limits := mcpLimits{
		MaxDays: envPositiveInt("GGHSTATS_MCP_MAX_DAYS", defaultMCPMaxDays),
		MaxRows: envPositiveInt("GGHSTATS_MCP_MAX_ROWS", defaultMCPMaxRows),
	}
	return newMCPHTTPHandler(db, m == "rw", cfg.MCPToken, scope, limits), nil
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

func jsonToolResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}
