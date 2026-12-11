package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hrodrig/gghstats/internal/alert"
	"github.com/hrodrig/gghstats/internal/collector"
	"github.com/hrodrig/gghstats/internal/demo"
	"github.com/hrodrig/gghstats/internal/github"
	"github.com/hrodrig/gghstats/internal/i18n"
	"github.com/hrodrig/gghstats/internal/metrics"
	"github.com/hrodrig/gghstats/internal/server"
	"github.com/hrodrig/gghstats/internal/store"
	"github.com/hrodrig/gghstats/internal/sync"
	"github.com/hrodrig/gghstats/internal/version"
	"github.com/prometheus/client_golang/prometheus"
)

type serveConfig struct {
	GithubToken         string
	DB                  string
	MCPEnabled          bool
	MCPMode             string
	MCPToken            string
	Host                string
	Port                string
	Filter              string
	IncludePrivate      bool
	ReportPrivate       bool
	APIToken            string
	SyncInterval        time.Duration
	SyncOnStartup       bool
	SyncWorkers         int
	OpenBrowser         bool
	BadgePublic         bool
	BadgeCacheMaxAge    int
	PublicURL           string
	HeadHTML            string
	ReverseProxyRules   string
	EnableCollector     bool
	EnableUpdateCheck   bool
	Demo                bool
	APIOnly             bool
	CompactNumbers      bool
	CORSOrigins         string
	CSPMode             string
	UpstreamStaleDays   int
	UpstreamStaleBanner bool
	DemoUpstreamStale   bool
	UpstreamStaleForce  bool
}

func applyServeEnvInt(varName, raw string, defaultVal int, valid func(int) bool, apply func(int)) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !valid(n) {
		slog.Warn("invalid env value, using default", "var", varName, "value", raw, "default", defaultVal)
		return
	}
	apply(n)
}

func applyServeEnvDuration(varName, raw string, defaultVal time.Duration, valid func(time.Duration) bool, apply func(time.Duration)) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	d, err := time.ParseDuration(raw)
	if err != nil || !valid(d) {
		slog.Warn("invalid env value, using default", "var", varName, "value", raw, "default", defaultVal)
		return
	}
	apply(d)
}

func loadServeConfig() serveConfig {
	cfg := serveConfig{
		GithubToken:      os.Getenv("GGHSTATS_GITHUB_TOKEN"),
		DB:               envOr("GGHSTATS_DB", defaultDBPath()),
		Host:             envOr("GGHSTATS_HOST", "127.0.0.1"),
		Port:             envOr("GGHSTATS_PORT", "8080"),
		Filter:           envOr("GGHSTATS_FILTER", "*"),
		IncludePrivate:   envBool("GGHSTATS_INCLUDE_PRIVATE", false),
		ReportPrivate:    envBool("GGHSTATS_REPORT_PRIVATE", false),
		APIToken:         os.Getenv("GGHSTATS_API_TOKEN"),
		SyncInterval:     1 * time.Hour,
		SyncOnStartup:    envBool("GGHSTATS_SYNC_ON_STARTUP", true),
		SyncWorkers:      4,
		OpenBrowser:      envBool("GGHSTATS_OPEN_BROWSER", false),
		BadgePublic:      envBool("GGHSTATS_BADGE_PUBLIC", true),
		BadgeCacheMaxAge: 300,
		PublicURL:        strings.TrimSpace(os.Getenv("GGHSTATS_PUBLIC_URL")),
		Demo:             envBool("GGHSTATS_DEMO", false),
	}

	applyServeEnvInt("GGHSTATS_BADGE_CACHE_SECONDS", os.Getenv("GGHSTATS_BADGE_CACHE_SECONDS"), cfg.BadgeCacheMaxAge, func(n int) bool { return n >= 0 }, func(n int) {
		cfg.BadgeCacheMaxAge = n
	})
	applyServeEnvDuration("GGHSTATS_SYNC_INTERVAL", os.Getenv("GGHSTATS_SYNC_INTERVAL"), cfg.SyncInterval, func(d time.Duration) bool { return d > 0 }, func(d time.Duration) {
		cfg.SyncInterval = d
	})
	applyServeEnvInt("GGHSTATS_SYNC_WORKERS", os.Getenv("GGHSTATS_SYNC_WORKERS"), cfg.SyncWorkers, func(n int) bool { return n > 0 }, func(n int) {
		cfg.SyncWorkers = n
	})

	cfg.HeadHTML = os.Getenv("GGHSTATS_HEAD_HTML")
	cfg.ReverseProxyRules = os.Getenv("GGHSTATS_REVERSE_PROXY_RULES")
	cfg.EnableCollector = envBool("GGHSTATS_ENABLE_COLLECTOR", false)
	cfg.EnableUpdateCheck = envBool("GGHSTATS_ENABLE_UPDATE_CHECK", true)
	cfg.APIOnly = envBool("GGHSTATS_API_ONLY", false)
	cfg.CompactNumbers = envBool("GGHSTATS_COMPACT_NUMBERS", false)
	cfg.CORSOrigins = os.Getenv("GGHSTATS_CORS_ORIGINS")
	cfg.CSPMode = strings.TrimSpace(os.Getenv("GGHSTATS_CSP"))
	cfg.UpstreamStaleDays = envUpstreamStaleDays()
	cfg.UpstreamStaleBanner = envBool("GGHSTATS_UPSTREAM_STALE_BANNER", true)
	cfg.DemoUpstreamStale = envBool("GGHSTATS_DEMO_UPSTREAM_STALE", false)
	cfg.UpstreamStaleForce = envBool("GGHSTATS_UPSTREAM_STALE_FORCE", false)

	return cfg
}

// errServeHelp is returned by parseServeFlags when -h/--help is requested.
// runServe treats it as a successful no-op so the help banner prints once
// and the process exits without starting the HTTP server, scheduler, or
// collector (otherwise the test/CLI would block in serveHTTP until ctx cancel).
var errServeHelp = errors.New("serve help requested")

func parseServeFlags(cfg *serveConfig, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: gghstats serve [flags]\n\n")
		fs.PrintDefaults()
		fmt.Fprintf(fs.Output(), "\nEnvironment variables apply when flags are omitted (see: gghstats --help).\n")
	}
	fs.StringVar(&cfg.Port, "port", cfg.Port, "HTTP listen port (overrides `GGHSTATS_PORT`; default 8080)")
	fs.IntVar(&cfg.SyncWorkers, "sync-workers", cfg.SyncWorkers, "Concurrent repos per sync cycle (overrides `GGHSTATS_SYNC_WORKERS`; default 4)")
	fs.BoolVar(&cfg.OpenBrowser, "open", cfg.OpenBrowser, "Open the default browser when the server is ready")
	fs.BoolVar(&cfg.Demo, "demo", cfg.Demo, "Run with sample data; no GitHub token (overrides `GGHSTATS_DEMO`)")
	fs.BoolVar(&cfg.DemoUpstreamStale, "demo-upstream-stale", cfg.DemoUpstreamStale, "With --demo: freeze traffic metric watermarks so upstream_stale banner fires (overrides `GGHSTATS_DEMO_UPSTREAM_STALE`)")
	fs.BoolVar(&cfg.UpstreamStaleForce, "upstream-stale-force", cfg.UpstreamStaleForce, "Force upstream_stale active for UI dogfood without GitHub (overrides `GGHSTATS_UPSTREAM_STALE_FORCE`)")
	mcpEnabled := envBool("GGHSTATS_MCP", false)
	mcpMode := envOr("GGHSTATS_MCP_MODE", "ro")
	mcpToken := envOr("GGHSTATS_MCP_TOKEN", "")
	fs.BoolVar(&cfg.MCPEnabled, "mcp", mcpEnabled, "Enable MCP Streamable HTTP endpoint at /mcp (overrides `GGHSTATS_MCP`)")
	fs.StringVar(&cfg.MCPMode, "mcp-mode", mcpMode, "MCP access mode when --mcp is enabled: ro or rw (overrides `GGHSTATS_MCP_MODE`)")
	fs.StringVar(&cfg.MCPToken, "mcp-token", mcpToken, "Optional Bearer token for /mcp (overrides `GGHSTATS_MCP_TOKEN`)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return errServeHelp
		}
		return err
	}
	if cfg.Demo {
		cfg.SyncOnStartup = false
		cfg.EnableUpdateCheck = false
		return nil
	}
	if cfg.GithubToken == "" {
		return fmt.Errorf("GGHSTATS_GITHUB_TOKEN is required (or use --demo / GGHSTATS_DEMO=true)")
	}
	return nil
}

func logServerStartup(cfg serveConfig) {
	writeServeStartupBanner(os.Stderr, cfg)
	initServeLogging()
	lvl := "info"
	if v := os.Getenv("GGHSTATS_LOG_LEVEL"); v != "" {
		lvl = v
	}
	listenAddr := cfg.Host + ":" + cfg.Port
	metricsEnabled := envBool("GGHSTATS_METRICS", true)
	slog.Info("gghstats starting",
		"version", version.Version,
		"listen", listenAddr,
		"db", cfg.DB,
		"filter", cfg.Filter,
		"sync", cfg.SyncInterval.String(),
		"log", lvl,
		"metrics", metricsEnabled,
	)
}

func startCollector(cfg serveConfig) {
	helpURL := "https://github.com/hrodrig/gghstats/"
	if cfg.EnableCollector && cfg.EnableUpdateCheck {
		slog.Info("Anonymous metric collection and update check are enabled. " +
			"For details about collected data see " + helpURL + " " +
			"Thank you for supporting the gghstats project!")
		go collector.CollectWithUpdate(collectFeatures(cfg))
	} else if cfg.EnableCollector {
		slog.Info("Anonymous metric collection is enabled. " +
			"For details about collected data see " + helpURL + " " +
			"Thank you for supporting the gghstats project!")
		go collector.Collect(collectFeatures(cfg))
	} else if cfg.EnableUpdateCheck {
		slog.Info("Update check is enabled.")
		slog.Info("Anonymous metric collection is disabled. " +
			"Set GGHSTATS_ENABLE_COLLECTOR=true to help improve gghstats. " +
			"See " + helpURL)
		go collector.CheckUpdate()
	} else {
		slog.Info("Anonymous metric collection is disabled. " +
			"Set GGHSTATS_ENABLE_COLLECTOR=true to help improve gghstats. " +
			"See " + helpURL)
	}
}

// loadAlertSenders validates GGHSTATS_ALERTS_* (SPEC §8.5 fail-closed) and builds senders.
// Returns nil senders when alerts are disabled.
func loadAlertSenders() ([]alert.Sender, error) {
	enabled, sinks, err := alert.ConfigFromEnv(os.Getenv)
	if err != nil {
		return nil, fmt.Errorf("alert config: %w", err)
	}
	if !enabled {
		return nil, nil
	}
	senders := alert.BuildSenders(sinks, nil)
	slog.Info("alerts enabled", "sinks", len(senders))
	return senders, nil
}

func collectFeatures(cfg serveConfig) collector.ServeFeatures {
	return collector.ServeFeatures{
		BadgePublic:      cfg.BadgePublic,
		MetricsEnabled:   envBool("GGHSTATS_METRICS", true),
		MetricsPerRepo:   envBool("GGHSTATS_METRICS_PER_REPO", false),
		SyncOnStartup:    cfg.SyncOnStartup,
		HasAPIToken:      cfg.APIToken != "",
		HasPublicURL:     cfg.PublicURL != "",
		HasCustomCSS:     os.Getenv("GGHSTATS_CUSTOM_CSS") != "",
		RateLimitEnabled: server.ParseRateLimitEnv().Enabled,
		Port:             cfg.Port,
		Host:             cfg.Host,
	}
}

// cspEnforcedForStartup mirrors server CSP default: enforce when mode is empty/enforce
// and HeadHTML is empty; report-only keeps the old posture.
func cspEnforcedForStartup(cspMode, headHTML string) bool {
	mode := strings.ToLower(strings.TrimSpace(cspMode))
	if mode == "report-only" || mode == "report_only" {
		return false
	}
	if strings.TrimSpace(headHTML) != "" {
		return false
	}
	return mode == "" || mode == "enforce"
}

func runServe(args []string) error {
	cfg := loadServeConfig()

	if err := parseServeFlags(&cfg, args); err != nil {
		if errors.Is(err, errServeHelp) {
			return nil
		}
		return err
	}

	logServerStartup(cfg)

	alertSenders, err := loadAlertSenders()
	if err != nil {
		return err
	}
	alertRules, err := alert.RulesFromEnv(os.Getenv)
	if err != nil {
		return fmt.Errorf("alert rules: %w", err)
	}

	db, err := store.Open(cfg.DB)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	if err := seedDemoIfEnabled(db, cfg); err != nil {
		return err
	}
	initialSyncPending, settingsManager, editableSettings, enabledLocales, err := loadEditableRuntimeSettings(cfg, db)
	if err != nil {
		return err
	}

	metricsReg, domainMetrics := setupMetrics(cfg, db)

	rateLimiter := setupRateLimiter()
	if rateLimiter != nil {
		defer rateLimiter.Shutdown()
	}

	trusted := server.ParseTrustedProxies(os.Getenv("GGHSTATS_TRUSTED_PROXIES"))
	whitelist, err := server.NewWhitelist(server.ParseWhitelistEnv(), cfg.APIToken)
	if err != nil {
		return fmt.Errorf("whitelist: %w", err)
	}
	server.WarnTrustedProxiesIfNeeded(trusted, rateLimiter != nil, whitelist != nil)
	corsOrigins := server.ParseCORSOrigins(cfg.CORSOrigins)
	warnAPIOnlyOpenCORS(cfg.APIOnly, corsOrigins)
	warnCSPEnforceWithHeadHTML(cfg.CSPMode, cfg.HeadHTML)
	warnOpenDashboardPrivateReports(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	coord, err := setupSyncCoordinator(ctx, cfg, db, domainMetrics, alertSenders, alertRules)
	if err != nil {
		return err
	}

	cssAbs, cssQuery := resolveCSSPath()

	reverseProxyRules, err := server.ParseReverseProxyRules(cfg.ReverseProxyRules)
	if err != nil {
		return fmt.Errorf("reverse proxy rules: %w", err)
	}
	mcpHandler, err := prepareMCPHandler(cfg, db)
	if err != nil {
		return err
	}

	// Start HTTP server
	handler := server.New(server.Config{
		Store:               db,
		ReportVisibility:    store.ReportVisibility{IncludePrivate: cfg.ReportPrivate},
		APIToken:            cfg.APIToken,
		SyncCoordinator:     coord,
		SyncOnStartup:       cfg.SyncOnStartup,
		InitialSyncPending:  initialSyncPending,
		BadgePublic:         cfg.BadgePublic,
		BadgeCacheMaxAge:    cfg.BadgeCacheMaxAge,
		PublicURL:           cfg.PublicURL,
		DisableMetrics:      !envBool("GGHSTATS_METRICS", true),
		MetricsRegistry:     metricsReg,
		DomainMetrics:       domainMetrics,
		CustomCSSAbsPath:    cssAbs,
		CustomCSSQuery:      cssQuery,
		DefaultLocale:       editableSettings.DefaultLocale,
		EnabledLocales:      enabledLocales,
		CompactNumbers:      editableSettings.CompactNumbers,
		UpstreamStaleDays:   cfg.UpstreamStaleDays,
		UpstreamStaleBanner: cfg.UpstreamStaleBanner,
		UpstreamStaleForce:  cfg.UpstreamStaleForce,
		SettingsManager:     settingsManager,
		LocalOnlySettings:   isLoopbackBindHost(cfg.Host),
		RateLimiter:         rateLimiter,
		TrustedProxies:      trusted,
		Whitelist:           whitelist,
		// #nosec G203 -- operator-configured head HTML
		HeadHTML:          template.HTML(cfg.HeadHTML),
		ReverseProxyRules: reverseProxyRules,
		APIOnly:           cfg.APIOnly,
		CORSOrigins:       corsOrigins,
		CSPMode:           cfg.CSPMode,
		MCPHandler:        mcpHandler,
		Settings: server.SettingsSnapshot{
			RuntimeMode:              map[bool]string{true: "Demo", false: "Production"}[cfg.Demo],
			Host:                     cfg.Host,
			Port:                     cfg.Port,
			DatabaseReady:            db != nil,
			GithubTokenConfigured:    cfg.GithubToken != "",
			APITokenConfigured:       cfg.APIToken != "",
			FilterAll:                strings.TrimSpace(cfg.Filter) == "" || strings.TrimSpace(cfg.Filter) == "*",
			IncludePrivate:           cfg.IncludePrivate,
			ReportPrivate:            cfg.ReportPrivate,
			SyncInterval:             cfg.SyncInterval.String(),
			SyncOnStartup:            cfg.SyncOnStartup,
			SyncWorkers:              cfg.SyncWorkers,
			SyncAvailable:            coord != nil,
			BadgePublic:              cfg.BadgePublic,
			MetricsEnabled:           envBool("GGHSTATS_METRICS", true),
			RateLimitEnabled:         rateLimiter != nil,
			WhitelistEnabled:         whitelist != nil,
			TrustedProxiesConfigured: trusted.Configured(),
			CORSConfigured:           len(corsOrigins) > 0,
			CSPEnforced:              cspEnforcedForStartup(cfg.CSPMode, cfg.HeadHTML),
			CustomCSSConfigured:      cssAbs != "",
			ReverseProxyConfigured:   len(reverseProxyRules) > 0,
			AlertsConfigured:         len(alertSenders) > 0 && len(alertRules) > 0,
			APIOnly:                  cfg.APIOnly,
			CompactNumbers:           editableSettings.CompactNumbers,
			DefaultLocale:            editableSettings.DefaultLocale,
			EnabledLocales:           enabledLocales,
		},
	})

	startCollector(cfg)

	addr := cfg.Host + ":" + cfg.Port
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	err = serveHTTP(ctx, srv, cfg, cancel)
	waitSyncCoordinator(coord)
	return err
}

func waitSyncCoordinator(coord *sync.Coordinator) {
	if coord == nil {
		return
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer waitCancel()
	if werr := coord.Wait(waitCtx); werr != nil {
		slog.Warn("sync did not finish before shutdown", "error", werr)
	}
}

func loadEditableRuntimeSettings(cfg serveConfig, db *store.Store) (bool, *server.SettingsManager, server.EditableSettings, []string, error) {
	initialSyncPending := false
	if !cfg.Demo && cfg.SyncOnStartup {
		visibleRepos, err := db.ReportRepoCount(store.ReportVisibility{IncludePrivate: cfg.ReportPrivate})
		if err != nil {
			return false, nil, server.EditableSettings{}, nil, fmt.Errorf("check initial database state: %w", err)
		}
		initialSyncPending = visibleRepos == 0
	}

	enabledLocales := i18n.EnvEnabledLocales()
	settingsPath := ""
	if cfg.DB != ":memory:" {
		settingsPath = cfg.DB + ".settings.json"
	}
	settingsManager, err := server.NewSettingsManager(settingsPath, server.EditableSettings{
		DefaultLocale:  i18n.EnvDefaultLocale(),
		CompactNumbers: cfg.CompactNumbers,
	}, enabledLocales)
	if err != nil {
		return false, nil, server.EditableSettings{}, nil, fmt.Errorf("load settings: %w", err)
	}
	return initialSyncPending, settingsManager, settingsManager.Snapshot(), enabledLocales, nil
}

func setupMetrics(cfg serveConfig, db *store.Store) (*prometheus.Registry, *metrics.Domain) {
	if !envBool("GGHSTATS_METRICS", true) {
		return nil, nil
	}
	return server.NewMetricsRegistry(server.MetricsRegistryConfig{
		Store:            db,
		DBPath:           cfg.DB,
		PerRepoEnabled:   envBool("GGHSTATS_METRICS_PER_REPO", false),
		ReportVisibility: store.ReportVisibility{IncludePrivate: cfg.ReportPrivate},
	})
}

func setupSyncCoordinator(ctx context.Context, cfg serveConfig, db *store.Store, domainMetrics *metrics.Domain, alertSenders []alert.Sender, alertRules []alert.RuleSpec) (*sync.Coordinator, error) {
	if cfg.Demo {
		slog.Info("demo mode: GitHub sync and update check disabled")
		return nil, nil
	}

	gh := github.NewClient(cfg.GithubToken)
	if err := applyOptionalGitHubBaseURL(gh); err != nil {
		return nil, err
	}
	if domainMetrics != nil {
		gh.SetMetrics(domainMetrics)
	}
	coord := sync.NewCoordinator(gh, db, sync.Options{
		IncludePrivate: cfg.IncludePrivate,
		Filter:         cfg.Filter,
		SyncStars:      true,
		Workers:        cfg.SyncWorkers,
	})
	coord.SetContext(ctx)
	if domainMetrics != nil {
		coord.SetMetrics(domainMetrics)
	}
	if len(alertSenders) > 0 && len(alertRules) > 0 {
		configureSyncAlerts(ctx, cfg, db, coord, alertSenders, alertRules)
	}
	go startScheduler(ctx, coord, cfg.SyncInterval, cfg.SyncOnStartup)
	return coord, nil
}

func configureSyncAlerts(ctx context.Context, cfg serveConfig, db *store.Store, coord *sync.Coordinator, senders []alert.Sender, rules []alert.RuleSpec) {
	publicURL := cfg.PublicURL
	coord.SetAfterSync(func(result sync.RunResult) {
		reportScope := store.ReportVisibility{IncludePrivate: cfg.ReportPrivate}
		failed := reportableFailedRepos(db, reportScope, result.FailedRepos)
		attempted, _ := db.ReportRepoCount(reportScope)
		snap := alert.SyncSnapshot{
			// Report alerts must not disclose failures from excluded collection.
			Success:            result.Success || len(failed) == 0,
			ReposAttempted:     attempted,
			ReposFailed:        len(failed),
			FailedRepos:        failed,
			Unreachable:        result.Unreachable,
			RateLimitRemaining: result.RateLimitRemaining,
		}
		ustale, err := store.DetectFleetUpstreamStale(db, reportScope, cfg.UpstreamStaleDays, time.Now().UTC(), snap.Success)
		if err != nil {
			slog.Error("alerts: detect upstream stale", "error", err)
		} else {
			snap.UpstreamStale = ustale.Active
			snap.UpstreamStaleSince = ustale.Since
		}
		alert.RunAllRules(ctx, alert.EvalConfig{
			DB:               db,
			ReportVisibility: reportScope,
			Rules:            rules,
			Senders:          senders,
			PublicURL:        publicURL,
		}, snap)
	})
	slog.Info("alerts: rules will evaluate after sync", "rules", len(rules))
}

func seedDemoIfEnabled(db *store.Store, cfg serveConfig) error {
	if !cfg.Demo {
		return nil
	}
	if err := demo.SeedIfEmpty(db); err != nil {
		return fmt.Errorf("demo seed: %w", err)
	}
	if cfg.DemoUpstreamStale {
		if err := demo.ApplyUpstreamStaleFreeze(db); err != nil {
			return fmt.Errorf("demo upstream_stale: %w", err)
		}
	}
	return nil
}

func isLoopbackBindHost(host string) bool {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func reportableFailedRepos(db *store.Store, scope store.ReportVisibility, names []string) []string {
	visible := make([]string, 0, len(names))
	for _, name := range names {
		repo, err := db.ReportRepoByName(scope, name)
		if err == nil && repo != nil {
			visible = append(visible, name)
		}
	}
	return visible
}

// listenTCP opens the dashboard listener with Multipath TCP explicitly disabled.
//
// Go 1.24+ enables MPTCP on Linux listen sockets by default (GODEBUG
// multipathtcp). MPTCP listeners are the exposure path behind CVE-2026-98432: a
// use-after-free in the Linux kernel IPv4 TCP stack, reachable before the
// process accepts the connection. The per-socket setting overrides GODEBUG, so
// an operator environment cannot re-enable MPTCP for this listener; the kernel
// still has to be patched. Elsewhere this is a no-op.
func listenTCP(addr string) (net.Listener, error) {
	if addr == "" {
		addr = ":http"
	}
	var lc net.ListenConfig
	lc.SetMultipathTCP(false)
	return lc.Listen(context.Background(), "tcp", addr)
}

// serveHTTP serves until ctx is cancelled or the listener fails.
// cancel stops the sync scheduler; callers must still defer their own cancel.
func serveHTTP(ctx context.Context, srv *http.Server, cfg serveConfig, cancel context.CancelFunc) error {
	errCh := make(chan error, 1)
	go func() {
		ln, lerr := listenTCP(srv.Addr)
		if lerr != nil {
			slog.Error("listen failed", "addr", srv.Addr, "error", lerr)
			errCh <- lerr
			return
		}
		logURL := serveDashboardURL(cfg.Host, cfg.Port)
		if cfg.Host == "0.0.0.0" || cfg.Host == "::" || cfg.Host == "[::]" {
			slog.Info("listening", "url", logURL, "bind", srv.Addr)
		} else {
			slog.Info("listening", "url", logURL)
		}
		if cfg.OpenBrowser {
			go func() {
				time.Sleep(300 * time.Millisecond)
				openBrowser(serveOpenURL(cfg.Host, cfg.Port, cfg.APIOnly))
			}()
		}
		err := srv.Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		cancel()
		return err
	case <-ctx.Done():
		slog.Info("shutting down...")
		cancel()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			<-errCh
			return err
		}
		return <-errCh
	}
}

func startScheduler(ctx context.Context, coord *sync.Coordinator, interval time.Duration, syncOnStartup bool) {
	if syncOnStartup {
		// Optional: full sync on startup so discovery matches the current filter without waiting for the interval.
		slog.Info("startup sync starting")
		if err := coord.Run(); err != nil {
			if errors.Is(err, sync.ErrInProgress) {
				slog.Warn("startup sync skipped", "reason", err)
			} else {
				slog.Error("startup sync failed", "error", err)
			}
		}
	} else {
		slog.Info("startup sync disabled", "hint", "set GGHSTATS_SYNC_ON_STARTUP=true or use POST /api/v1/sync")
	}

	// time.NewTicker panics when interval <= 0; loadServeConfig already rejects
	// non-positive durations, but keep a hard guard for direct callers/tests.
	if interval <= 0 {
		slog.Error("scheduler disabled: sync interval must be > 0", "interval", interval)
		<-ctx.Done()
		slog.Info("scheduler stopped")
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("scheduler stopped")
			return
		case <-ticker.C:
			slog.Info("scheduled sync starting")
			if err := coord.Run(); err != nil {
				if errors.Is(err, sync.ErrInProgress) {
					slog.Info("scheduled sync skipped", "reason", err)
				} else {
					slog.Error("scheduled sync failed", "error", err)
				}
			}
		}
	}
}

func resolveCSSPath() (cssAbs, cssQuery string) {
	cssAbs, cssQuery = server.ResolveCustomCSS(os.Getenv("GGHSTATS_CUSTOM_CSS"))
	if strings.TrimSpace(os.Getenv("GGHSTATS_CUSTOM_CSS")) != "" && cssAbs == "" {
		slog.Warn("GGHSTATS_CUSTOM_CSS ignored: path is missing or not a regular file",
			"GGHSTATS_CUSTOM_CSS", os.Getenv("GGHSTATS_CUSTOM_CSS"))
	}
	return
}

func setupRateLimiter() *server.RateLimiter {
	rlCfg := server.ParseRateLimitEnv()
	if !rlCfg.Enabled {
		return nil
	}
	rl := server.NewRateLimiter(rlCfg)
	slog.Info("rate limiter enabled",
		"requests", rlCfg.Requests,
		"period", rlCfg.Period,
		"burst", rlCfg.Burst,
	)
	return rl
}

func warnAPIOnlyOpenCORS(apiOnly bool, origins []string) {
	if apiOnly && server.CORSIsOpen(origins) {
		slog.Warn("API-only mode with open CORS (*): browser clients can call the API from any origin; do not embed GGHSTATS_API_TOKEN in a public SPA — use a BFF/proxy or set GGHSTATS_CORS_ORIGINS")
	}
}

func warnCSPEnforceWithHeadHTML(cspMode, headHTML string) {
	if strings.EqualFold(strings.TrimSpace(cspMode), "enforce") && strings.TrimSpace(headHTML) != "" {
		slog.Warn("GGHSTATS_CSP=enforce ignored while GGHSTATS_HEAD_HTML is set; using Content-Security-Policy-Report-Only")
	}
}

// warnOpenDashboardPrivateReports notes that GGHSTATS_API_TOKEN does not gate HTML
// pages; private report data on a non-loopback bind needs whitelist or API-only.
func warnOpenDashboardPrivateReports(cfg serveConfig) {
	if cfg.APIOnly || !cfg.ReportPrivate {
		return
	}
	if isLoopbackBindHost(cfg.Host) {
		return
	}
	slog.Warn("report-private HTML dashboard is reachable without GGHSTATS_API_TOKEN on non-loopback bind; use GGHSTATS_WHITELIST, bind 127.0.0.1, or GGHSTATS_API_ONLY=true")
}
