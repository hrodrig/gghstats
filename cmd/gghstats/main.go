package main

import (
	"fmt"
	"os"

	"github.com/hrodrig/gghstats/contrib"
	"github.com/hrodrig/gghstats/internal/version"
)

const usage = `gghstats — GitHub Traffic Stats Collector

Usage:
  gghstats <command> [flags]
  gghstats --print-sample-config

Commands:
  serve    Start web dashboard with auto-sync scheduler
  run      Alias for serve (local convenience)
  fetch    Fetch traffic data from GitHub API and store locally
  report   Display traffic summary in the terminal
  export   Export traffic data to CSV
  backup   Snapshot the SQLite database (VACUUM INTO)
  restore  Replace the SQLite database from a backup file
  alert    Alert helpers (alert test = smoke-test sinks)
  repo     Manage dashboard pins and report policy (add/rm/ls/report)
  featured Curate the Featured showcase (add/rm/ls)
  mcp      Model Context Protocol server over the local SQLite DB (stdio/sse/http)
  version  Print version information

CLI flags (fetch/report/export):
  --repo   owner/repo      Repository (or GGHSTATS_REPO env var)
  --token  TOKEN           GitHub token (or GGHSTATS_GITHUB_TOKEN env var)
  --db     PATH            SQLite database path (default: platform config dir; see README)
  --output PATH            backup: destination file (required)
  --input  PATH            restore: backup file to copy from (required)

Alert smoke-test:
  gghstats alert test [--kind traffic|ops] [--sink slack|webhook|loki|smtp]
                       Uses GGHSTATS_ALERT_SINKS (ENABLED not required). Exit 4 on delivery failure.

Catalog (gghstats repo / gghstats featured — local SQLite, no GitHub token):
  repo add OWNER/REPO     Pin a repo to the dashboard (FILTER ∪ pins)
  repo rm  OWNER/REPO     Unpin a repo (error if not pinned)
  repo ls                 List pinned repos
	  repo report ls          List visibility/policy (--json, --visibility, --policy)
	  repo report set OWNER/REPO inherit|include|exclude
  featured add OWNER/REPO Add a repo to the Featured showcase (editorial; not on /)
  featured rm  OWNER/REPO Remove from the showcase (error if not present)
  featured ls             List showcase entries
  --db PATH               SQLite path (GGHSTATS_DB or platform default)
                          Names must be OWNER/REPO (letters/digits/._-); * and FILTER rejected.

MCP (gghstats mcp):
  --db PATH                SQLite path (GGHSTATS_DB or platform default)
  --mode ro|rw             Access mode (GGHSTATS_MCP_MODE; default ro)
  --transport T            stdio (default), sse, or http (GGHSTATS_MCP_TRANSPORT)
  --addr HOST:PORT         Listen address for sse/http (GGHSTATS_MCP_ADDR; default 127.0.0.1:8080)
  --token TOKEN            Bearer token for sse/http (GGHSTATS_MCP_TOKEN; required off-loopback)
  --report-private         Include private repos in MCP scope (GGHSTATS_REPORT_PRIVATE)
  --max-days N             Max date window in days (GGHSTATS_MCP_MAX_DAYS; default 366)
  --max-rows N             Max rows per tool call (GGHSTATS_MCP_MAX_ROWS; default 5000)
                          sse is served under /mcp/sse and /mcp/message; http under /mcp.

Server (gghstats serve or gghstats run):
  --port PORT              Listen port (overrides GGHSTATS_PORT; default 8080)
  --open                   Open the default browser when the server is ready
  --demo                   Sample data UI; no GitHub token (or GGHSTATS_DEMO=true)
  --mcp                    Mount Streamable HTTP MCP at /mcp (GGHSTATS_MCP; also --mcp-mode, --mcp-token)

Server env vars (serve):
  GGHSTATS_GITHUB_TOKEN        GitHub personal access token (required unless demo)
  GGHSTATS_DEMO                true = demo mode (sample data; no token / no sync)
  GGHSTATS_DB                  SQLite path (default: platform config dir — macOS ~/Library/Application Support/gghstats/, Linux ~/.config/gghstats/; see README Data directory)
  GGHSTATS_HOST                Bind address (default: 127.0.0.1; use 0.0.0.0 in Docker)
  GGHSTATS_PORT                Listen port (default: 8080)
  GGHSTATS_FILTER              Repo filter (default: * = all)
  GGHSTATS_INCLUDE_PRIVATE     Include private repos (default false; 1/true/yes/on)
  GGHSTATS_REPORT_PRIVATE      Include inherited private repos in reports (default false; unknown visibility remains hidden)
  GGHSTATS_SYNC_INTERVAL       Sync frequency (default: 1h)
  GGHSTATS_SYNC_ON_STARTUP     Run full sync before serving (default: true; false = use existing DB, sync later)
  GGHSTATS_SYNC_WORKERS        Concurrent repos per sync cycle (default: 4; same as --sync-workers)
  GGHSTATS_API_TOKEN           Protect /api/repos and /api/v1 dogfood routes (and badges when GGHSTATS_BADGE_PUBLIC=false)
  GGHSTATS_API_ONLY            Skip HTML + SEO routes; JSON/probes only (default false)
  GGHSTATS_CORS_ORIGINS        Allowed Origin list for JSON CORS (empty = *)
  GGHSTATS_CSP                 report-only (default) or enforce (when HEAD_HTML empty)
  GGHSTATS_BADGE_PUBLIC        Badge SVG public (default true; set false to require x-api-token)
  GGHSTATS_BADGE_CACHE_SECONDS Cache-Control max-age for badge SVG (default: 300)
  GGHSTATS_PUBLIC_URL          Optional public base URL (badges, /robots.txt, /sitemap.xml)
  GGHSTATS_OPEN_BROWSER        Open default browser on startup (default false; same as --open)
  GGHSTATS_LOG_LEVEL           Log level: debug, info (default), warn, error
  GGHSTATS_METRICS             Set to false to disable GET /metrics (Prometheus); default enabled
  GGHSTATS_METRICS_PER_REPO    Set to true to expose per-repo gauges (higher cardinality)
  GGHSTATS_CUSTOM_CSS          Optional .css path: overrides / extends neo-brutalist app.css (simpler UI, branding)
  GGHSTATS_DEFAULT_LOCALE      Dashboard default locale (default: en)
  GGHSTATS_ENABLED_LOCALES     Comma-separated UI locales (default: en,es,de)
  GGHSTATS_COMPACT_NUMBERS     Set true to render large counts abbreviated (1.2k, 1.1M) instead of thousands separators
  GGHSTATS_HEAD_HTML           Raw HTML injected just before </head> on every page (analytics, extra CSS)
  GGHSTATS_REVERSE_PROXY_RULES JSON array of reverse-proxy rules. See contrib/gghstats.env.example for format.
  GGHSTATS_ENABLE_COLLECTOR    Opt-in anonymous startup telemetry (default false)
  GGHSTATS_ENABLE_UPDATE_CHECK Set false to disable startup newer-release check (default true)
  GGHSTATS_WHITELIST           Comma-separated IPs/CIDRs allowed (empty = all)
  GGHSTATS_WHITELIST_PATHS     Path prefixes where whitelist applies (empty = all routes)
  GGHSTATS_RATE_LIMIT_ENABLED  Per-IP rate limit (default true; set false to disable)
  GGHSTATS_RATE_LIMIT_REQUESTS Requests per window (default: 120)
  GGHSTATS_RATE_LIMIT_PERIOD   Rate-limit window duration (default: 1m)
  GGHSTATS_RATE_LIMIT_BURST    Burst size (default: 20)
  GGHSTATS_ALERTS_ENABLED      Opt-in alerts (default false); require sinks when true
  GGHSTATS_ALERT_SINKS         JSON array of sinks: slack | webhook | loki (secrets via *_env)
  GGHSTATS_ALERT_RULES         JSON array of rules (evaluated after sync; empty until rules ship)

  Booleans accept 1/true/yes/on and 0/false/no/off. Full detail: man gghstats, README, contrib/gghstats.env.example.

Run 'gghstats <command> --help' for command-specific flags.`

func main() {
	os.Exit(runCLI(os.Args))
}

type cliCmd func(args []string) error

var cliCommands = map[string]cliCmd{
	"serve":    runServe,
	"run":      runServe,
	"fetch":    runFetch,
	"report":   runReport,
	"export":   runExport,
	"backup":   runBackup,
	"restore":  runRestore,
	"alert":    runAlert,
	"repo":     runRepo,
	"featured": runFeatured,
	"mcp":      cmdMCP,
}

// runCLI runs the CLI and returns a process exit code (0 = success).
func runCLI(args []string) int {
	if len(args) >= 2 && isPrintSampleConfigArg(args[1]) {
		fmt.Print(contrib.SampleEnv())
		return 0
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		return 1
	}

	cmd := args[1]
	switch cmd {
	case "version":
		fmt.Printf("gghstats %s (commit: %s, built: %s)\n",
			version.Version, version.Commit, version.BuildDate)
		return 0
	case "--help", "-h", "help":
		fmt.Println(usage)
		return 0
	}

	run, ok := cliCommands[cmd]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n%s\n", cmd, usage)
		return 1
	}
	if err := run(args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return exitCodeOf(err)
	}
	return 0
}

func isPrintSampleConfigArg(s string) bool {
	return s == "--print-sample-config" || s == "-print-sample-config"
}
