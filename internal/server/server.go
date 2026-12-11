package server

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hrodrig/gghstats/assets"
	"github.com/hrodrig/gghstats/internal/h2h"
	"github.com/hrodrig/gghstats/internal/i18n"
	"github.com/hrodrig/gghstats/internal/metrics"
	"github.com/hrodrig/gghstats/internal/store"
	"github.com/hrodrig/gghstats/internal/sync"
	"github.com/hrodrig/gghstats/internal/version"
	"github.com/hrodrig/gghstats/web"
	"github.com/prometheus/client_golang/prometheus"
)

// HealthzPath is the Kubernetes-style liveness/readiness probe path (public, no auth).
const HealthzPath = "/api/v1/healthz"

// indexCloneChartMaxDays limits how many calendar days of clone points we load for the index chart
// (full filtered repo list can span years of GitHub traffic data).
const indexCloneChartMaxDays = 120

// Config holds server configuration.
type Config struct {
	Store *store.Store
	// ReportVisibility is the server-side reporting boundary. Collection and
	// local storage are intentionally not affected by it.
	ReportVisibility store.ReportVisibility
	APIToken         string // if empty, API is disabled
	DisableMetrics   bool   // if true, omit /metrics and Prometheus HTTP metrics (see GGHSTATS_METRICS)
	// BadgePublic: when true (default), GET /api/v1/badge/* needs no auth (for README img embeds).
	BadgePublic bool
	// BadgeCacheMaxAge is Cache-Control max-age in seconds for badge SVG (default 300).
	BadgeCacheMaxAge int
	// PublicURL is optional base URL for embed snippets (e.g. https://gghstats.example.com); empty uses request Host.
	PublicURL string
	// SyncCoordinator serializes background and manual sync runs (nil disables sync API).
	SyncCoordinator *sync.Coordinator
	// SyncOnStartup indicates that an initial background sync is expected when
	// the database is empty. It is used only to make the first-run UI honest.
	SyncOnStartup bool
	// InitialSyncPending is set at startup when the visible database was empty
	// and a startup sync was scheduled. It remains true until that first run
	// finishes, even if partial repository rows have arrived.
	InitialSyncPending bool
	// MetricsRegistry, when set with metrics enabled, is used instead of a minimal registry (see NewMetricsRegistry).
	MetricsRegistry *prometheus.Registry
	// DomainMetrics refreshes store gauges on scrape when non-nil.
	DomainMetrics *metrics.Domain
	// ServerMetrics carries per-middleware metric vectors (rate limiter, whitelist, badges).
	// Created by serve.go and injected into middleware structs and badge handler.
	ServerMetrics *ServerMetrics
	// CustomCSSAbsPath, if non-empty, is the absolute path to a regular CSS file served at GET /theme/custom.css.
	CustomCSSAbsPath string
	// CustomCSSQuery is the cache-busting query for the layout link (e.g. "v=1715888123"); empty disables the link.
	CustomCSSQuery string
	// DefaultLocale is the fallback UI locale (GGHSTATS_DEFAULT_LOCALE, default en).
	DefaultLocale string
	// EnabledLocales lists UI locales offered in the language selector (GGHSTATS_ENABLED_LOCALES).
	EnabledLocales []string
	// CompactNumbers renders all large counts (stars, forks, views, clones) with
	// metric-style abbreviations (1.2k, 1.1M) instead of thousands separators
	// (GGHSTATS_COMPACT_NUMBERS, default false).
	CompactNumbers bool
	// UpstreamStaleDays is K for fleet stuck detection (GGHSTATS_UPSTREAM_STALE_DAYS).
	// Default 3 from serve; 0 disables detection entirely (D-12).
	UpstreamStaleDays int
	// UpstreamStaleBanner controls the index HTML warning when fleet stuck
	// (GGHSTATS_UPSTREAM_STALE_BANNER, default true). Does not gate JSON status (D-05/D-06).
	UpstreamStaleBanner bool
	// UpstreamStaleForce forces active fleet status for local dogfood without
	// GitHub (GGHSTATS_UPSTREAM_STALE_FORCE). Does not invent traffic day rows.
	UpstreamStaleForce bool
	// Settings is a redacted, read-only snapshot for the settings page. It must
	// never contain credentials, file paths, or raw proxy/alert configuration.
	Settings SettingsSnapshot
	// SettingsManager is the protected, allow-listed overlay for safe UI
	// preferences. It never owns credentials or infrastructure settings.
	SettingsManager *SettingsManager
	// LocalOnlySettings permits safe preference updates without an API token
	// only when the server is explicitly bound to a loopback address.
	LocalOnlySettings bool
	// RateLimiter, when non-nil, enables per-IP rate limiting (see GGHSTATS_RATE_LIMIT_* env vars).
	RateLimiter *RateLimiter
	// Whitelist, when non-nil, restricts access to whitelisted IPs on configured paths (see GGHSTATS_WHITELIST* env vars).
	Whitelist *Whitelist
	// TrustedProxies controls which TCP peers may supply client IP headers.
	TrustedProxies *TrustedProxies
	// HeadHTML is optional raw HTML injected just before </head> on every HTML page.
	HeadHTML template.HTML
	// ReverseProxyRules configures reverse-proxy mappings (see ReverseProxyRule).
	ReverseProxyRules []ReverseProxyRule
	// APIOnly skips HTML dashboard and SEO routes (GGHSTATS_API_ONLY).
	APIOnly bool
	// CORSOrigins is the Access-Control-Allow-Origin value for authenticated JSON APIs.
	// Empty means "*". Multiple origins are joined as a single allow-list check (see setAPICORS).
	CORSOrigins []string
	// CSPMode: "" defaults to enforce when HeadHTML is empty; "report-only" keeps
	// Content-Security-Policy-Report-Only; "enforce" sends Content-Security-Policy when HeadHTML is empty.
	CSPMode string
	// MCPHandler, when non-nil, is mounted at /mcp inside the middleware chain
	// (whitelist + rate limit) so the MCP endpoint cannot bypass those controls.
	MCPHandler http.Handler
}

func withCacheControl(directive string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", directive)
		next.ServeHTTP(w, r)
	})
}

// New returns an http.Handler with all routes configured.
func New(cfg Config) http.Handler {
	cfg = normalizeLocaleConfig(cfg)
	if cfg.RateLimiter != nil {
		cfg.RateLimiter.trusted = cfg.TrustedProxies
	}
	if cfg.Whitelist != nil {
		cfg.Whitelist.trusted = cfg.TrustedProxies
	}
	i18n.MustLoad()
	// Register per-middleware metric vectors before mounting routes so badge
	// handler can be wrapped with its own latency/counter metrics.
	if !cfg.DisableMetrics {
		reg := cfg.MetricsRegistry
		if reg == nil {
			reg = newMetricsRegistry()
			cfg.MetricsRegistry = reg
		}
		cfg.ServerMetrics = initMiddlewareMetrics(reg)
	}
	mux := http.NewServeMux()
	mountStaticRoutes(mux, mustFaviconFS(), cfg.CustomCSSAbsPath)
	mountAPIRoutes(mux, cfg)
	if !cfg.APIOnly {
		tmpl := template.Must(template.New("").Funcs(template.FuncMap{
			"dict": templateDict,
		}).ParseFS(web.TemplateFS, "templates/*.html"))
		mountHTMLRoutes(mux, cfg, tmpl)
	}
	if len(cfg.ReverseProxyRules) > 0 {
		mountReverseProxyRoutes(mux, cfg.ReverseProxyRules)
	}
	if cfg.MCPHandler != nil {
		mountMCPRoutes(mux, cfg.MCPHandler)
	}
	return finalizeHandler(cfg, mux)
}

// mountMCPRoutes registers Streamable HTTP MCP under /mcp with explicit
// methods. A methodless "/mcp" pattern conflicts with "GET /" on Go 1.22+
// ServeMux (matches more methods but a more specific path).
func mountMCPRoutes(mux *http.ServeMux, h http.Handler) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete, http.MethodOptions} {
		mux.Handle(method+" /mcp", h)
		mux.Handle(method+" /mcp/", h)
	}
}

func mustFaviconFS() fs.FS {
	favFS, err := fs.Sub(assets.FaviconsFS, "favicons")
	if err != nil {
		panic("assets/favicons: " + err.Error())
	}
	return favFS
}

func faviconAssetNames() []string {
	return []string{
		"favicon.ico",
		"favicon.svg",
		"favicon-16x16.png",
		"favicon-32x32.png",
		"apple-touch-icon.png",
		"android-chrome-192x192.png",
		"android-chrome-512x512.png",
	}
}

func mountStaticRoutes(mux *http.ServeMux, favFS fs.FS, customCSSPath string) {
	const cache = "no-cache, must-revalidate"
	for _, name := range faviconAssetNames() {
		n := name
		mux.Handle("GET /static/"+n, withCacheControl(cache, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, favFS, n)
		})))
	}
	mux.Handle("GET /static/manifest.json", withCacheControl(cache, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(favFS, "manifest.json")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		if _, err := w.Write(b); err != nil {
			slog.Error("write manifest.json", "error", err)
		}
	})))

	staticSub, _ := fs.Sub(web.StaticFS, "static")
	staticHandler := withCacheControl(cache, http.FileServer(http.FS(staticSub)))
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler))
	mux.Handle("GET /theme/custom.css", withCacheControl(cache, handleCustomCSSEndpoint(customCSSPath)))
}

func mountAPIRoutes(mux *http.ServeMux, cfg Config) {
	mux.HandleFunc("GET "+HealthzPath, handleHealthz(cfg))
	mux.HandleFunc("GET /api/repos", apiMiddleware(cfg.APIToken, handleAPIRepos(cfg)))
	mux.HandleFunc("GET /api/v1/repos/{owner}/{repo}", apiMiddleware(cfg.APIToken, handleAPIRepo(cfg)))
	mux.HandleFunc("GET /api/v1/repos/{owner}/{repo}/traffic", apiMiddleware(cfg.APIToken, handleAPIRepoTraffic(cfg)))
	mux.HandleFunc("GET /api/v1/repos/{owner}/{repo}/stars", apiMiddleware(cfg.APIToken, handleAPIRepoStars(cfg)))
	mux.HandleFunc("GET /api/v1/repos/{owner}/{repo}/popular", apiMiddleware(cfg.APIToken, handleAPIRepoPopular(cfg)))
	mux.HandleFunc("GET /api/v1/h2h", apiMiddleware(cfg.APIToken, handleAPIH2H(cfg)))
	mux.HandleFunc("GET /api/v1/charts/index-clones", apiMiddleware(cfg.APIToken, handleAPIIndexClonesChart(cfg)))
	mux.HandleFunc("GET /api/v1/featured", apiMiddleware(cfg.APIToken, handleAPIFeatured(cfg)))
	if cfg.SettingsManager != nil && (cfg.APIToken != "" || cfg.LocalOnlySettings) {
		mux.HandleFunc("POST /api/v1/settings", settingsMiddleware(cfg, handleSettingsUpdate(cfg)))
	}
	if cfg.APIToken != "" {
		mux.HandleFunc("POST /api/v1/settings/session", apiMiddleware(cfg.APIToken, handleSettingsSession(cfg)))
	}
	if cfg.SyncCoordinator != nil && cfg.APIToken != "" {
		mux.HandleFunc("GET /api/v1/sync", apiMiddleware(cfg.APIToken, handleAPISyncStatus(cfg)))
		mux.HandleFunc("POST /api/v1/sync", apiMiddleware(cfg.APIToken, handleAPISyncStart(cfg)))
	}
	badgeHandler := badgeMiddleware(cfg, handleBadge(cfg, cfg.Store))
	if sm := cfg.ServerMetrics; sm != nil {
		badgeHandler = wrapBadgeWithMetrics(badgeHandler, sm.BadgeRequests, sm.BadgeDuration)
	}
	mux.HandleFunc("GET /api/v1/badge/{owner}/{repo}", badgeHandler)
}

func mountHTMLRoutes(mux *http.ServeMux, cfg Config, tmpl *template.Template) {
	mountSEORoutes(mux, cfg)
	repoHandler := handleRepoPage(cfg, cfg.Store, tmpl)
	indexHandler := handleIndex(cfg, cfg.Store, tmpl)
	trafficJSON := optionalAPITokenMiddleware(cfg.APIToken, handleRepoTrafficJSONExport(cfg))
	mux.HandleFunc("GET /export.jsonl", optionalAPITokenMiddleware(cfg.APIToken, handleIndexJSONLExport(cfg)))
	mux.HandleFunc("GET /settings", handleSettingsRoute(cfg, tmpl))
	mux.HandleFunc("GET /h2h", handleH2HPage(cfg, cfg.Store, tmpl))
	mux.HandleFunc("GET /featured", handleFeaturedPage(cfg, cfg.Store, tmpl))
	htmlNotFound := func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/") {
			writeJSONNotFound(w)
			return
		}
		lb := bindPageLocale(r, cfg)
		writeBrutalistNotFound(w, r, tmpl, cfg, lb.T("not_found.title"), lb.T("not_found.heading"), path, lb.T("not_found.detail"))
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			indexHandler(w, r)
			return
		}
		parts := strings.SplitN(strings.Trim(path, "/"), "/", 3)
		// Dispatched here (not a mux pattern) to avoid conflicting with GET /static/.
		if len(parts) == 3 && parts[2] == "traffic.json" &&
			parts[0] != "static" && parts[0] != "api" && parts[0] != "theme" && parts[0] != "h2h" {
			r.SetPathValue("owner", parts[0])
			r.SetPathValue("repo", parts[1])
			trafficJSON(w, r)
			return
		}
		if len(parts) == 2 && parts[0] != "static" && parts[0] != "api" && parts[0] != "theme" && parts[0] != "h2h" {
			r.SetPathValue("owner", parts[0])
			r.SetPathValue("repo", parts[1])
			repoHandler(w, r)
			return
		}
		htmlNotFound(w, r)
	})
}

func finalizeHandler(cfg Config, mux *http.ServeMux) http.Handler {
	var h http.Handler = mux
	rateSkip := PublicMiddlewareSkip(cfg.ReverseProxyRules)
	whitelistSkip := WhitelistMiddlewareSkip(cfg.ReverseProxyRules)
	if cfg.DisableMetrics {
		h = logMiddleware(cfg.TrustedProxies, mux)
	} else {
		reg := cfg.MetricsRegistry
		if reg == nil {
			reg = newMetricsRegistry()
		}
		mux.Handle("GET "+MetricsPath, metricsScrapeHandler(reg, cfg.DomainMetrics))
		h = logMiddleware(cfg.TrustedProxies, wrapWithHTTPMetrics(reg, mux))
		// Inject per-middleware metric vectors so RateLimiter and Whitelist
		// record decisions at the point of reject/accept.
		if cfg.RateLimiter != nil && cfg.ServerMetrics != nil {
			cfg.RateLimiter.SetRateLimitMetrics(cfg.ServerMetrics.RateLimitedRequests)
		}
		if cfg.Whitelist != nil && cfg.ServerMetrics != nil {
			cfg.Whitelist.SetWhitelistMetrics(cfg.ServerMetrics.WhitelistRequests)
		}
	}
	if cfg.Whitelist != nil {
		h = cfg.Whitelist.Middleware(h, whitelistSkip)
	}
	if cfg.RateLimiter != nil {
		h = cfg.RateLimiter.Middleware(h, rateSkip)
	}
	h = securityHeadersMiddleware(cfg, h)
	if cfg.LocalOnlySettings {
		h = loopbackHostGuard(h)
	}
	return h
}

// loopbackHostGuard rejects DNS-rebinding Host headers on loopback binds.
func loopbackHostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		switch strings.ToLower(host) {
		case "", "localhost", "127.0.0.1", "::1":
			next.ServeHTTP(w, r)
			return
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "forbidden host", http.StatusForbidden)
	})
}

// --- Middleware ---

func logMiddleware(trusted *TrustedProxies, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path != HealthzPath {
			attrs := []any{
				"method", r.Method,
				// Use a normalized route so request logs never become another
				// reporting surface for repository names (including excluded ones).
				"path", metricsRouteLabel(r),
				"status", rec.status,
				"ip", clientIP(r, trusted),
				"dur", time.Since(start).Round(time.Millisecond),
			}
			slog.Log(r.Context(), httpAccessLogLevel(rec.status), "http", attrs...)
		}
	})
}

// httpAccessLogLevel maps HTTP status to slog level (4xx warn, 5xx error).
func httpAccessLogLevel(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

func apiMiddleware(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !tokenMatches(r.Header.Get("x-api-token"), token) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// optionalAPITokenMiddleware requires x-api-token only when token is configured
// (chart JSON download and index JSONL export). Empty token → public, still
// report-scoped in the handler.
func optionalAPITokenMiddleware(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token != "" && !tokenMatches(r.Header.Get("x-api-token"), token) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// --- Handlers ---

func handleHealthz(cfg Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		payload := map[string]interface{}{
			"status":         "ok",
			"upstream_stale": fleetUpstreamStaleStatus(cfg, time.Now().UTC()),
		}
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			slog.Error("encode healthz", "error", err)
		}
	}
}

func handleAPIRepos(cfg Config) http.HandlerFunc {
	db := cfg.Store
	return func(w http.ResponseWriter, r *http.Request) {
		sort, dir, query, page, perPage, paginate := parseAPIReposQuery(r)
		repos, err := loadFilteredIndexRepos(db, cfg.ReportVisibility, sort, dir, query)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "database error")
			return
		}

		totalStars, totalForks, totalClones, _, totalViews, _ := sumIndexKPIs(repos)
		items := repos
		resp := map[string]interface{}{
			"total_count":    len(repos),
			"total_stars":    totalStars,
			"total_forks":    totalForks,
			"total_views":    totalViews,
			"total_clones":   totalClones,
			"sort":           sort,
			"dir":            dir,
			"q":              query,
			"upstream_stale": fleetUpstreamStaleStatus(cfg, time.Now().UTC()),
		}
		if paginate {
			totalPages := indexTotalPages(len(repos), perPage)
			page = clampIndexPage(page, totalPages)
			_, _, items = indexReposPageSlice(repos, page, perPage)
			resp["page"] = page
			resp["per_page"] = perPage
			resp["total_pages"] = totalPages
		}
		resp["items"] = items

		w.Header().Set("Content-Type", "application/json")
		setAPICORS(w, r, cfg.CORSOrigins)
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			slog.Error("encode api repos", "error", err)
		}
	}
}

// parseAPIReposQuery mirrors index filters. Default sort stays total_views/desc (pre-0.11 API).
// Pagination applies only when page or per_page is present (compat: omit → return all items).
func parseAPIReposQuery(r *http.Request) (sort, dir, query string, page, perPage int, paginate bool) {
	q := r.URL.Query()
	sort = q.Get("sort")
	if sort == "" {
		sort = "total_views"
	}
	dir = q.Get("dir")
	if dir == "" {
		dir = "desc"
	}
	query = strings.TrimSpace(q.Get("q"))
	if !validIndexSorts[sort] {
		sort = "total_views"
	}
	if !validIndexDirs[dir] {
		dir = "desc"
	}
	paginate = q.Has("page") || q.Has("per_page")
	page = parsePositiveInt(q.Get("page"), 1)
	perPage = parsePositiveInt(q.Get("per_page"), defaultPerPage)
	if perPage > maxPerPage {
		perPage = maxPerPage
	}
	return sort, dir, query, page, perPage, paginate
}

type breadcrumb struct {
	Label string
	URL   string
}

type layoutData struct {
	localeBinder
	Title            string
	Version          string
	BootstrapVersion string // Bootstrap line (JS CDN + footer), e.g. 5.3.3
	StylesheetFile   string // main CSS under /static/ (go:embed), e.g. bootstrap.min.css
	Breadcrumbs      []breadcrumb
	Content          template.HTML
	PageID           string // index, h2h, repo, not_found — sidebar active state
	Query            string // current index search query, used by the matching JSONL export
	LocaleLinks      []localeLink
	JSI18n           template.JS
	// JSNumberFormat exposes locale + compact flag for Chart.js tick/tooltip formatting.
	JSNumberFormat template.JS
	// CustomStylesheetURL is set when GGHSTATS_CUSTOM_CSS points to a valid file (safe for href).
	CustomStylesheetURL template.URL
	// SyncUIEnabled shows the sidebar “Sync now” control (requires API token + coordinator).
	SyncUIEnabled bool
	// SyncScopeRepo when set scopes the sidebar sync to this owner/repo (repo detail pages).
	SyncScopeRepo string
	// ExportJSONLAuth marks the index JSONL export control as requiring x-api-token
	// (when GGHSTATS_API_TOKEN is set); the browser download path prompts for the token.
	ExportJSONLAuth bool
	// SettingsUIEnabled controls whether the Settings link is available in this deployment.
	SettingsUIEnabled bool
	// SettingsTokenRequired marks Settings links that need the browser token session flow.
	SettingsTokenRequired bool
	// ShowFeatured shows the "Featured" nav link (hidden when the showcase is empty).
	ShowFeatured bool
	// CanonicalURL is the preferred indexing URL (no lang/sort/pagination params on index).
	CanonicalURL    template.URL
	MetaDescription string
	RobotsNoindex   bool
	// HeadHTML is optional raw HTML injected just before </head> (e.g. analytics scripts).
	HeadHTML template.HTML
}

// templateDict builds a map for {{call .Tfmt "key" (dict "a" 1)}} in templates.
func templateDict(values ...interface{}) (map[string]string, error) {
	if len(values)%2 != 0 {
		return nil, fmt.Errorf("dict: expected even number of arguments")
	}
	m := make(map[string]string, len(values)/2)
	for i := 0; i < len(values); i += 2 {
		key, ok := values[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: key at index %d is not a string", i)
		}
		m[key] = fmt.Sprint(values[i+1])
	}
	return m, nil
}

func normalizeLocaleConfig(cfg Config) Config {
	if cfg.DefaultLocale == "" {
		cfg.DefaultLocale = i18n.DefaultLocale
	} else {
		cfg.DefaultLocale = i18n.NormalizeLocale(cfg.DefaultLocale)
	}
	if len(cfg.EnabledLocales) == 0 {
		cfg.EnabledLocales = []string{"en", "es", "de", "fr", "pt-br", "bg", "ru"}
	} else {
		for i, loc := range cfg.EnabledLocales {
			cfg.EnabledLocales[i] = i18n.NormalizeLocale(loc)
		}
	}
	return cfg
}

const (
	defaultPerPage          = 25
	maxPerPage              = 100
	defaultBootstrapVersion = "5.3.3"
	defaultStylesheetFile   = "bootstrap.min.css"
)

var (
	validIndexSorts = map[string]bool{
		"name": true, "stars": true, "forks": true,
		"total_views": true, "total_clones": true,
		"clones_1d": true, "clones_7d": true, "clones_30d": true,
	}
	validIndexDirs = map[string]bool{
		"asc": true, "desc": true,
	}
)

func fillLayoutDefaults(d layoutData) layoutData {
	if d.BootstrapVersion == "" {
		d.BootstrapVersion = defaultBootstrapVersion
	}
	if d.StylesheetFile == "" {
		d.StylesheetFile = defaultStylesheetFile
	}
	return d
}

// buildIndexListClonesChartPayload returns JSON (for Chart.js) of daily clone totals across repoNames,
// scoped to the last indexCloneChartMaxDays ending at the newest clone date in the DB.
func buildIndexListClonesChartPayload(db *store.Store, repoNames []string, locale string, compact bool) (aggCount int, js template.JS, stats, uniqueStats *cloneStatistics, err error) {
	js = template.JS("[]")
	if len(repoNames) == 0 {
		return 0, js, nil, nil, nil
	}
	minD, maxD, ok, err := db.CloneDateExtentForRepos(repoNames)
	if err != nil {
		return 0, js, nil, nil, err
	}
	if !ok {
		return 0, js, nil, nil, nil
	}
	from := minD
	if tMin, e1 := time.Parse("2006-01-02", minD); e1 == nil {
		if tMax, e2 := time.Parse("2006-01-02", maxD); e2 == nil {
			winStart := tMax.AddDate(0, 0, -indexCloneChartMaxDays)
			if tMin.Before(winStart) {
				from = winStart.Format("2006-01-02")
			}
		}
	}
	rows, err := db.AggregatedClonesByDayForRepos(repoNames, from, maxD)
	if err != nil {
		return 0, js, nil, nil, err
	}
	if len(rows) == 0 {
		return 0, js, nil, nil, nil
	}
	// Preserve calendar gaps for the index chart too. An absent aggregate row is
	// unknown/null, not a synthetic zero (partial per-repo coverage remains a
	// documented limitation of this fleet aggregate).
	b, err := json.Marshal(denseTrafficChart(rows, from, maxD))
	if err != nil {
		return 0, js, nil, nil, err
	}
	return len(rows), template.JS(b), // #nosec G203 -- json.Marshal chart payload
		calculateCloneStatistics(rows, locale, compact),
		calculateUniqueCloneStatistics(rows, locale, compact),
		nil
}

func parseIndexQueryParams(r *http.Request) (sort, dir, query string, page, perPage int) {
	sort = r.URL.Query().Get("sort")
	if sort == "" {
		sort = "total_clones"
	}
	query = strings.TrimSpace(r.URL.Query().Get("q"))
	dir = r.URL.Query().Get("dir")
	if dir == "" {
		dir = "desc"
	}
	page = parsePositiveInt(r.URL.Query().Get("page"), 1)
	perPage = parsePositiveInt(r.URL.Query().Get("per_page"), defaultPerPage)
	if perPage > maxPerPage {
		perPage = maxPerPage
	}
	// Whitelist: reject unknown sort/dir values (defence in depth; store also validates).
	if !validIndexSorts[sort] {
		sort = "total_clones"
	}
	if !validIndexDirs[dir] {
		dir = "desc"
	}
	return sort, dir, query, page, perPage
}

func loadFilteredIndexRepos(db *store.Store, scope store.ReportVisibility, sort, dir, query string) ([]store.RepoSummary, error) {
	repos, err := db.ListReportRepos(scope, sort, dir)
	if err != nil {
		return nil, err
	}
	if query != "" {
		repos = filterReposByName(repos, query)
	}
	return repos, nil
}

func repoNamesFromSummaries(repos []store.RepoSummary) []string {
	names := make([]string, len(repos))
	for i := range repos {
		names[i] = repos[i].Name
	}
	return names
}

func sumIndexKPIs(repos []store.RepoSummary) (stars, forks, clones, cloneUniques, views, viewUniques int) {
	for _, rp := range repos {
		stars += rp.Stars
		forks += rp.Forks
		clones += rp.TotalClones
		cloneUniques += rp.CloneUniques
		views += rp.TotalViews
		viewUniques += rp.TotalUniques
	}
	return stars, forks, clones, cloneUniques, views, viewUniques
}

func indexReposPageSlice(repos []store.RepoSummary, page, perPage int) (start, end int, pageSlice []store.RepoSummary) {
	total := len(repos)
	start = (page - 1) * perPage
	if start > total {
		start = total
	}
	end = start + perPage
	if end > total {
		end = total
	}
	return start, end, repos[start:end]
}

func indexTotalPages(total, perPage int) int {
	if total <= 0 {
		return 1
	}
	return (total + perPage - 1) / perPage
}

func clampIndexPage(page, totalPages int) int {
	if page > totalPages {
		return totalPages
	}
	return page
}

type indexTemplatePayload struct {
	localeBinder
	ShowingLine                string
	Repos                      []indexRepoRow
	Sort                       string
	Dir                        string
	Query                      string
	Page                       int
	PerPage                    int
	Total                      int
	From                       int
	To                         int
	KPIStars                   int
	KPIForks                   int
	KPIClones                  int
	KPICloneUniques            int
	KPIViews                   int
	KPIViewUniques             int
	PrevURL                    string
	NextURL                    string
	SortNameURL                string
	SortStarsURL               string
	SortForksURL               string
	SortClonesURL              string
	SortClones1dURL            string
	SortClones7dURL            string
	SortClones30dURL           string
	SortViewsURL               string
	ListClonesAggJSON          template.JS
	ListClonesAggCount         int
	ListCloneStats             *cloneStatistics
	ListUniqueCloneStats       *cloneStatistics
	InitialSyncRunning         bool
	InitialSyncFailed          bool
	UpstreamStaleBanner        bool
	UpstreamStaleActive        bool
	UpstreamStaleSince         string
	UpstreamStaleDaysStuck     int
	UpstreamStaleStuckRepos    int
	UpstreamStaleEligibleRepos int
	UpstreamStaleHelpURL       template.URL
}

func buildIndexTemplatePayload(
	reposPage []indexRepoRow,
	sort, dir, query string,
	page, perPage, total, start, end, totalPages int,
	kpiStars, kpiForks, kpiClones, kpiCloneUniques, kpiViews, kpiViewUniques int,
	listClonesAggJSON template.JS,
	listClonesAggCount int,
	listCloneStats *cloneStatistics,
	listUniqueCloneStats *cloneStatistics,
) indexTemplatePayload {
	data := indexTemplatePayload{
		Repos:                reposPage,
		Sort:                 sort,
		Dir:                  dir,
		Query:                query,
		Page:                 page,
		PerPage:              perPage,
		Total:                total,
		From:                 start + 1,
		To:                   end,
		KPIStars:             kpiStars,
		KPIForks:             kpiForks,
		KPIClones:            kpiClones,
		KPICloneUniques:      kpiCloneUniques,
		KPIViews:             kpiViews,
		KPIViewUniques:       kpiViewUniques,
		PrevURL:              buildIndexURL(sort, dir, query, page-1, perPage),
		NextURL:              buildIndexURL(sort, dir, query, page+1, perPage),
		SortNameURL:          buildSortURL("name", sort, dir, query, perPage),
		SortStarsURL:         buildSortURL("stars", sort, dir, query, perPage),
		SortForksURL:         buildSortURL("forks", sort, dir, query, perPage),
		SortClonesURL:        buildSortURL("total_clones", sort, dir, query, perPage),
		SortClones1dURL:      buildSortURL("clones_1d", sort, dir, query, perPage),
		SortClones7dURL:      buildSortURL("clones_7d", sort, dir, query, perPage),
		SortClones30dURL:     buildSortURL("clones_30d", sort, dir, query, perPage),
		SortViewsURL:         buildSortURL("total_views", sort, dir, query, perPage),
		ListClonesAggJSON:    listClonesAggJSON,
		ListClonesAggCount:   listClonesAggCount,
		ListCloneStats:       listCloneStats,
		ListUniqueCloneStats: listUniqueCloneStats,
	}
	if total == 0 {
		data.From = 0
	}
	if page <= 1 {
		data.PrevURL = ""
	}
	if page >= totalPages {
		data.NextURL = ""
	}
	return data
}

func handleIndex(cfg Config, db *store.Store, tmpl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			lb := bindPageLocale(r, cfg)
			writeBrutalistNotFound(w, r, tmpl, cfg, lb.T("not_found.title"), lb.T("not_found.heading"), r.URL.Path, lb.T("not_found.detail"))
			return
		}

		sort, dir, query, page, perPage := parseIndexQueryParams(r)
		repos, err := loadFilteredIndexRepos(db, cfg.ReportVisibility, sort, dir, query)
		if err != nil {
			slog.Error("index repos", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		editable, _ := effectiveEditableSettings(cfg)
		listClonesAggCount, listClonesAggJSON, listCloneStats, listUniqueCloneStats, err := buildIndexListClonesChartPayload(
			db, repoNamesFromSummaries(repos), localeFromRequest(r, cfg), editable.CompactNumbers,
		)
		if err != nil {
			slog.Error("index clones chart", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		kpiStars, kpiForks, kpiClones, kpiCloneUniques, kpiViews, kpiViewUniques := sumIndexKPIs(repos)
		rankedRepos := rankIndexReposByTotalClones(repos, localeFromRequest(r, cfg))
		total := len(repos)
		start, end, reposPage := indexRepoRowsPageSlice(rankedRepos, page, perPage)
		totalPages := indexTotalPages(total, perPage)
		page = clampIndexPage(page, totalPages)

		lb := bindPageLocale(r, cfg)
		data := buildIndexTemplatePayload(
			reposPage, sort, dir, query, page, perPage, total, start, end, totalPages,
			kpiStars, kpiForks, kpiClones, kpiCloneUniques, kpiViews, kpiViewUniques,
			listClonesAggJSON, listClonesAggCount, listCloneStats, listUniqueCloneStats,
		)
		data.localeBinder = lb
		data.ShowingLine = lb.Tfmt("index.showing", map[string]string{
			"from":  strconv.Itoa(data.From),
			"to":    strconv.Itoa(data.To),
			"total": strconv.Itoa(data.Total),
		})
		if query == "" && cfg.SyncCoordinator != nil && cfg.InitialSyncPending {
			st := cfg.SyncCoordinator.Status()
			switch {
			case st.LastFinishedAt == nil:
				data.InitialSyncRunning = true
			case st.LastError != "":
				data.InitialSyncFailed = true
			}
		}
		ustale := fleetUpstreamStaleStatus(cfg, time.Now().UTC())
		data.UpstreamStaleBanner = cfg.UpstreamStaleBanner
		data.UpstreamStaleActive = ustale.Active
		data.UpstreamStaleSince = ustale.Since
		data.UpstreamStaleDaysStuck = ustale.DaysStuck
		data.UpstreamStaleStuckRepos = ustale.StuckRepos
		data.UpstreamStaleEligibleRepos = ustale.EligibleRepos
		data.UpstreamStaleHelpURL = template.URL(UpstreamStaleCommunityHelpURL)

		content := executeTemplate(tmpl, "index", data)
		renderLayout(w, r, tmpl, cfg, layoutData{
			Title:   lb.T("index.title"),
			PageID:  "index",
			Query:   query,
			Version: version.Version,
			Content: content,
		})
	}
}

func parsePositiveInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func buildSortURL(targetSort, currentSort, currentDir, query string, perPage int) string {
	nextDir := "desc"
	if currentSort == targetSort && currentDir == "desc" {
		nextDir = "asc"
	}
	return buildIndexURL(targetSort, nextDir, query, 1, perPage)
}

func buildIndexURL(sort, dir, query string, page, perPage int) string {
	if page < 1 {
		page = 1
	}
	q := url.Values{}
	q.Set("sort", sort)
	q.Set("dir", dir)
	if query != "" {
		q.Set("q", query)
	}
	q.Set("page", strconv.Itoa(page))
	q.Set("per_page", strconv.Itoa(perPage))
	return "/?" + q.Encode()
}

func filterReposByName(repos []store.RepoSummary, query string) []store.RepoSummary {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return repos
	}
	result := make([]store.RepoSummary, 0, len(repos))
	for _, repo := range repos {
		if strings.Contains(strings.ToLower(repo.Name), query) {
			result = append(result, repo)
		}
	}
	return result
}

func handleRepoPage(cfg Config, db *store.Store, tmpl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner := r.PathValue("owner")
		repo := r.PathValue("repo")
		fullName := owner + "/" + repo

		summary, err := db.ReportRepoByName(cfg.ReportVisibility, fullName)
		if err != nil {
			slog.Error("handler error", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if summary == nil {
			if canonical, ok, err := db.ResolveRepoAlias(fullName); err == nil && ok {
				if canonSummary, _ := db.ReportRepoByName(cfg.ReportVisibility, canonical); canonSummary != nil {
					http.Redirect(w, r, "/"+canonical, http.StatusMovedPermanently)
					return
				}
			}
			lb := bindPageLocale(r, cfg)
			// Do not echo a requested repository name into an HTML not-found body:
			// excluded and absent repositories deliberately have the same response.
			writeBrutalistNotFound(w, r, tmpl, cfg, lb.T("not_found.repo_title"), lb.T("not_found.repo_heading"), "", lb.T("not_found.repo_detail"))
			return
		}

		from := time.Now().UTC().AddDate(0, 0, -365).Format("2006-01-02")
		to := time.Now().UTC().Format("2006-01-02")

		views, _ := db.ViewsByRange(fullName, from, to)
		clones, _ := db.ClonesByRange(fullName, from, to)
		viewsFreshness, clonesFreshness, freshErr := repoTrafficFreshness(db, fullName, time.Now().UTC())
		if freshErr != nil {
			http.Error(w, freshErr.Error(), http.StatusInternalServerError)
			return
		}
		stars, _ := db.StarsByRepo(fullName)
		referrers, _ := db.PopularReferrers(fullName, 14)
		paths, _ := db.PopularPaths(fullName, 14)

		// Detail charts keep the UTC calendar continuous. Pointer values encode a
		// confirmed explicit zero as 0 and an unreported day as JSON null.
		viewsChart, chartErr := denseTrafficChartWithCoverage(db, fullName, "views", from, to, views)
		if chartErr != nil {
			http.Error(w, chartErr.Error(), http.StatusInternalServerError)
			return
		}
		clonesChart, chartErr := denseTrafficChartWithCoverage(db, fullName, "clones", from, to, clones)
		if chartErr != nil {
			http.Error(w, chartErr.Error(), http.StatusInternalServerError)
			return
		}
		viewsJSON, _ := json.Marshal(viewsChart)
		clonesJSON, _ := json.Marshal(clonesChart)
		starsJSON, _ := json.Marshal(stars)

		var momentum7d, momentum30d string
		var momentum7dUp, momentum30dUp bool
		if m, err := h2h.LoadRepoMetrics(db, fullName); err != nil {
			slog.Warn("repo page momentum", "repo", fullName, "error", err)
		} else if m != nil {
			momentum7d = h2h.FormatMomentumPct(m.Momentum7d)
			momentum30d = h2h.FormatMomentumPct(m.Momentum30d)
			momentum7dUp = m.Momentum7d >= 0
			momentum30dUp = m.Momentum30d >= 0
		}

		lb := bindPageLocale(r, cfg)
		ustale := fleetUpstreamStaleStatus(cfg, time.Now().UTC())
		data := struct {
			localeBinder
			Repo                       *store.RepoSummary
			BadgeBaseURL               string
			ViewsJSON                  template.JS
			ClonesJSON                 template.JS
			ViewsFreshness             trafficFreshness
			ClonesFreshness            trafficFreshness
			StarsJSON                  template.JS
			Referrers                  []store.PopularItem
			Paths                      []store.PopularItem
			ChartClonesTitle           string
			ChartViewsTitle            string
			ChartStarsTitle            string
			SyncRepoAria               string
			TrafficJSONURL             string
			TrafficJSONAuth            bool
			Momentum7d                 string
			Momentum30d                string
			Momentum7dUp               bool
			Momentum30dUp              bool
			HasMomentum                bool
			UpstreamStaleBanner        bool
			UpstreamStaleActive        bool
			UpstreamStaleSince         string
			UpstreamStaleDaysStuck     int
			UpstreamStaleStuckRepos    int
			UpstreamStaleEligibleRepos int
			UpstreamStaleHelpURL       template.URL
		}{
			localeBinder:               lb,
			Repo:                       summary,
			BadgeBaseURL:               publicBaseURL(r, cfg.PublicURL),
			ViewsJSON:                  template.JS(viewsJSON),  // #nosec G203 -- json.Marshal chart payload
			ClonesJSON:                 template.JS(clonesJSON), // #nosec G203 -- json.Marshal chart payload
			ViewsFreshness:             viewsFreshness,
			ClonesFreshness:            clonesFreshness,
			StarsJSON:                  template.JS(starsJSON), // #nosec G203 -- json.Marshal chart payload
			Referrers:                  referrers,
			Paths:                      paths,
			ChartClonesTitle:           lb.Tfmt("repo.chart_clones", map[string]string{"repo": fullName}),
			ChartViewsTitle:            lb.Tfmt("repo.chart_views", map[string]string{"repo": fullName}),
			ChartStarsTitle:            lb.Tfmt("repo.chart_stars", map[string]string{"repo": fullName}),
			SyncRepoAria:               lb.Tfmt("common.sync_repo_aria", map[string]string{"repo": fullName}),
			TrafficJSONURL:             "/" + fullName + "/traffic.json",
			TrafficJSONAuth:            cfg.APIToken != "",
			Momentum7d:                 momentum7d,
			Momentum30d:                momentum30d,
			Momentum7dUp:               momentum7dUp,
			Momentum30dUp:              momentum30dUp,
			HasMomentum:                momentum7d != "" && momentum30d != "",
			UpstreamStaleBanner:        cfg.UpstreamStaleBanner,
			UpstreamStaleActive:        ustale.Active,
			UpstreamStaleSince:         ustale.Since,
			UpstreamStaleDaysStuck:     ustale.DaysStuck,
			UpstreamStaleStuckRepos:    ustale.StuckRepos,
			UpstreamStaleEligibleRepos: ustale.EligibleRepos,
			UpstreamStaleHelpURL:       template.URL(UpstreamStaleCommunityHelpURL),
		}

		content := executeTemplate(tmpl, "repo", data)
		ld := layoutData{
			Title:       fullName,
			PageID:      "repo",
			Version:     version.Version,
			Breadcrumbs: []breadcrumb{{Label: lb.T("nav.repositories"), URL: "/"}, {Label: fullName, URL: ""}},
			Content:     content,
		}
		if cfg.SyncCoordinator != nil && cfg.APIToken != "" {
			ld.SyncScopeRepo = fullName
		}
		renderLayout(w, r, tmpl, cfg, ld)
	}
}

type notFoundContentData struct {
	localeBinder
	Heading string
	Path    string
	Detail  string
}

func writeJSONNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprint(w, `{"error":"not_found"}`)
}

func writeBrutalistNotFound(w http.ResponseWriter, r *http.Request, tmpl *template.Template, cfg Config, layoutTitle, heading, path, detail string) {
	// Render every not-found page against a neutral URL. Besides canonical tags,
	// layout controls (such as locale links) otherwise echo an excluded request.
	renderRequest := r.Clone(r.Context())
	renderURL := *r.URL
	renderURL.Path = "/"
	renderURL.RawPath = ""
	renderURL.RawQuery = ""
	renderRequest.URL = &renderURL
	lb := bindPageLocale(r, cfg)
	content := executeTemplate(tmpl, "not_found", notFoundContentData{
		localeBinder: lb,
		Heading:      heading,
		Path:         path,
		Detail:       detail,
	})
	renderLayoutStatus(w, renderRequest, tmpl, cfg, layoutData{
		Title:       layoutTitle,
		PageID:      "not_found",
		Version:     version.Version,
		Breadcrumbs: []breadcrumb{{Label: layoutTitle, URL: ""}},
		Content:     content,
	}, http.StatusNotFound)
}

func renderLayout(w http.ResponseWriter, r *http.Request, tmpl *template.Template, cfg Config, data layoutData) {
	renderLayoutStatus(w, r, tmpl, cfg, data, http.StatusOK)
}

func renderLayoutStatus(w http.ResponseWriter, r *http.Request, tmpl *template.Template, cfg Config, data layoutData, status int) {
	maybeSetLocaleCookie(w, r, cfg)
	data = mergeLayoutLocale(r, cfg, data)
	if cfg.CustomCSSQuery != "" {
		data.CustomStylesheetURL = template.URL("/theme/custom.css?" + cfg.CustomCSSQuery) // #nosec G203 -- query is a server-generated cache key
	}
	if cfg.SyncCoordinator != nil && cfg.APIToken != "" {
		data.SyncUIEnabled = true
	}
	data.SettingsUIEnabled = cfg.APIToken != "" || cfg.LocalOnlySettings
	data.SettingsTokenRequired = cfg.APIToken != ""
	data.ExportJSONLAuth = cfg.APIToken != ""
	if cfg.Store != nil {
		if n, err := cfg.Store.FeaturedCount(); err == nil && n > 0 {
			data.ShowFeatured = true
		}
	}
	data = fillLayoutDefaults(data)
	data = applyLayoutSEO(r, cfg, data)
	data.HeadHTML = cfg.HeadHTML
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		slog.Error("render layout", "error", err)
	}
}

func executeTemplate(tmpl *template.Template, name string, data interface{}) template.HTML {
	var buf strings.Builder
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		slog.Error("render template", "name", name, "error", err)
		return template.HTML("<p>Error rendering page</p>")
	}
	return template.HTML(buf.String()) // #nosec G203 -- html/template already escaped the rendered fragment
}
