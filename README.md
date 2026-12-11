# gghstats

[![Version](https://img.shields.io/badge/version-1.7.4-blue)](https://github.com/hrodrig/gghstats/releases)
[![Release](https://img.shields.io/github/v/release/hrodrig/gghstats)](https://github.com/hrodrig/gghstats/releases)
[![CI](https://github.com/hrodrig/gghstats/actions/workflows/ci.yml/badge.svg)](https://github.com/hrodrig/gghstats/actions)
[![codecov](https://codecov.io/gh/hrodrig/gghstats/graph/badge.svg)](https://codecov.io/gh/hrodrig/gghstats)
[![gghstats clones](https://gghstats.hermesrodriguez.com/api/v1/badge/hrodrig/gghstats?metric=clones)](https://gghstats.hermesrodriguez.com/hrodrig/gghstats)
[![Go 1.27.5](https://img.shields.io/badge/go-1.27.5-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![pkg.go.dev](https://pkg.go.dev/badge/github.com/hrodrig/gghstats)](https://pkg.go.dev/github.com/hrodrig/gghstats)
[![deps.dev](https://img.shields.io/badge/deps.dev-go%20module-blue)](https://deps.dev/go/github.com%2Fhrodrig%2Fgghstats)

**Repo:** [github.com/hrodrig/gghstats](https://github.com/hrodrig/gghstats) · **Releases:** [GitHub Releases](https://github.com/hrodrig/gghstats/releases) · **Spec:** [SPEC.md](SPEC.md) · **Operator:** [gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted) · **Live:** [gghstats.hermesrodriguez.com](https://gghstats.hermesrodriguez.com) · **Alt UI demo:** [xui.hermesrodriguez.com](https://xui.hermesrodriguez.com/) · **Changelog:** [CHANGELOG.md](CHANGELOG.md) · **Roadmap:** [ROADMAP.md](ROADMAP.md)

![gghstats — self-hosted GitHub traffic beyond the 14-day window](assets/gghstats-poster-devto.png)

Self-hosted dashboard and CLI for GitHub repository traffic stats. GitHub only keeps traffic for 14 days; `gghstats` keeps historical data indefinitely in SQLite.

If you want your **own self-hosted** deployment (Docker Compose, Traefik with TLS, Helm, optional Prometheus/Grafana/Loki), use the companion repo **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** — it lists the supported options and example manifests.

**Alternate frontends (API-only):** run `GGHSTATS_API_ONLY=true` and point any UI at the JSON API. Reference skin **[gghstats-xui](https://github.com/hrodrig/gghstats-xui)** ([live](https://xui.hermesrodriguez.com/); deploy: **[gghstats-xui-selfhosted](https://github.com/hrodrig/gghstats-xui-selfhosted)**). The built-in dashboard is one interface — the goal is **many** (yours included).

**Related tools (same maintainer):**
- **[gghstats-xui](https://github.com/hrodrig/gghstats-xui)** — reference Atlas Day/Night UI on API-only ([live](https://xui.hermesrodriguez.com/); deploy: [gghstats-xui-selfhosted](https://github.com/hrodrig/gghstats-xui-selfhosted))
- **[pgwd](https://github.com/hrodrig/pgwd)** — PostgreSQL connection watchdog ([live traffic](https://gghstats.hermesrodriguez.com/hrodrig/pgwd); deploy: [pgwd-selfhosted](https://github.com/hrodrig/pgwd-selfhosted))
- **[kzero](https://github.com/hrodrig/kzero)** — bastion-first declarative workload reset ([live traffic](https://gghstats.hermesrodriguez.com/hrodrig/kzero); deploy: [kzero-selfhosted](https://github.com/hrodrig/kzero-selfhosted))
- **[groot](https://github.com/hrodrig/groot)** — Kubernetes diagnostics archive ([live traffic](https://gghstats.hermesrodriguez.com/hrodrig/groot); deploy: [groot-selfhosted](https://github.com/hrodrig/groot-selfhosted))

**Releases:** [GitHub Releases](https://github.com/hrodrig/gghstats/releases) ship binaries (tarballs/zip + checksums). **Multi-arch** container images (`linux/amd64`, `linux/arm64`) are on [GHCR](https://github.com/hrodrig/gghstats/pkgs/container/gghstats) as `ghcr.io/hrodrig/gghstats:v<version>` (same `v` prefix as the Git tag, e.g. `v0.6.0`) and `:latest`. Pushing a `v*` tag on `main` triggers the [Release workflow](.github/workflows/release.yml) (GoReleaser). Day-to-day work happens on `develop` (see [Release workflow](#release-workflow)).

## Demo

**Live:** [gghstats.hermesrodriguez.com](https://gghstats.hermesrodriguez.com)

CLI walkthrough (Charm [VHS](https://github.com/charmbracelet/vhs)):

![gghstats CLI — help, version, serve, backup](docs/demo.gif)

Regenerate: `make install && PATH="$(go env GOPATH)/bin:$PATH" bash -c "vhs docs/demo.tape"` — see [docs/README.md](docs/README.md).

### Beyond GitHub’s 14-day Traffic tab

GitHub **Insights → Traffic** shows clones and views for a **rolling 14 days** only. Older daily data disappears from the UI unless you archive it yourself. **gghstats** syncs the same GitHub API into **SQLite** so you keep daily charts and totals for as long as you run it.

Same repository ([`hrodrig/gghstats`](https://github.com/hrodrig/gghstats)):

![GitHub Traffic — last 14 days only](assets/compare-github-traffic-14d.png)

*GitHub Insights → Traffic — rolling 14-day window (May 2026).*

![gghstats — daily history in SQLite](assets/compare-gghstats-history.png)

*Same repo on the [live demo](https://gghstats.hermesrodriguez.com/hrodrig/gghstats) — daily clones/views from first sync (Mar–May 2026). Totals differ from GitHub’s 14d rollup; see [Repository page charts](#repository-page-charts-clones--views).*

![GGHSTATS dashboard — repository metrics and neobrutalist UI](assets/gghstats-main.png)

## Table of contents

- [Demo](#demo)
  - [Beyond GitHub’s 14-day Traffic tab](#beyond-githubs-14-day-traffic-tab)
- [Features](#features)
  - [Compared to similar tools](#compared-to-similar-tools)
- [Repository page charts](#repository-page-charts-clones--views)
- [Quick start](#quick-start)
- [Install](#install)
- [Build](#build)
- [Web UI assets (developers)](#web-ui-assets-developers)
- [Usage](#usage)
- [MCP server (`gghstats mcp` and `/mcp`)](#mcp-server-gghstats-mcp-and-mcp)
- [Examples](#examples)
- [Configuration](#configuration)
- [Data directory (SQLite paths)](#data-directory-sqlite-paths)
- [Opt-in alerts](#opt-in-alerts)
- [Web UI languages (i18n)](#web-ui-languages-i18n)
- [Environment file](#environment-file)
- [Custom UI theme (optional)](#custom-ui-theme-optional)
- [HTTP API (JSON)](#http-api-json) · **[API consumer guide](docs/api.md)** (auth, examples, dogfood map)
- [Typical scenarios](#typical-scenarios)
- [Troubleshooting](#troubleshooting)
- [Release workflow](#release-workflow)
- [Security and quality](#security-and-quality)
- [Database](#database)
- [Community standards](#community-standards)
- [Acknowledgments](#acknowledgments)
- [License](#license)
- [Roadmap](ROADMAP.md) · [Spec (API & sync)](SPEC.md) · [API consumer guide](docs/api.md)

## Features

- **History beyond GitHub’s 14-day Traffic tab** — keep daily clones/views (and more) in SQLite for months/years instead of losing the window every two weeks
- **Collects** views, clones, referrers, popular paths, and star history from the GitHub API
- **Auto-discovers** repositories (or filter by org/repo rules) so you do not hand-list every repo
- **Scheduled + on-demand sync** — background interval plus Sync in the UI/API so the dashboard stays fresh without manual fetches
- **Web dashboard** with Chart.js graphs (stacked unique/count on the repo page)
- **Clone momentum (7d / 30d)** on each repo page — see velocity vs the previous window of the same length (same formula as H2H)
- **Head to Head (H2H)** at `/h2h` — compare two repos with weighted share scores (0–100, sum to 100); open *How the H2H score is calculated* on that page for the formula
- **SVG badges** — embed clones/views/stars in READMEs (`/api/v1/badge/…`); copy Markdown from the repo page
- **Web UI languages (i18n):** English (default), Spanish, German, French, Brazilian Portuguese, Bulgarian, and Russian — sidebar language selector, cookie `gghstats_locale`, env defaults (see [Web UI languages](#web-ui-languages-i18n))
- **Light/dark/midnight themes** in the sidebar, plus optional **custom CSS** (`GGHSTATS_CUSTOM_CSS` / [contrib/themes](contrib/themes/)) when you want to customize the dashboard further — built-in palettes and token reference in [docs/themes.md](docs/themes.md)
- **JSON API** for scripts and external UIs — start with **[docs/api.md](docs/api.md)** (examples + dogfood map); contracts in [SPEC.md](SPEC.md); optional **`GGHSTATS_API_ONLY`**
- **CLI** for one-shot `fetch` / `report` / `export` without running the full dashboard
- **Prometheus metrics** at `GET /metrics` — scrape sync health and HTTP traffic from Grafana/Alloy
- **Per-IP rate limit + optional IP whitelist** — blunt abuse on public demos without a reverse-proxy rewrite
- **Single binary + SQLite** — no external database; packages for Homebrew, `.deb`/`.rpm`, FreeBSD/OpenBSD (see [Install](#install))
- **Docker** on GHCR; production Compose / Helm / observability in **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**
- **Demo mode:** `gghstats serve --demo` (or `GGHSTATS_DEMO=true`) — try the UI with sample data, no GitHub token (sync, update check, and collector stay off)
- **Opt-in alerts:** Slack / webhook / Loki sinks + traffic, ops, and **star milestone** rules after sync; smoke-test with `gghstats alert test` (see [Opt-in alerts](#opt-in-alerts))
- **Backup / restore:** `gghstats backup --output …` / `gghstats restore --input …` — snapshot SQLite before upgrades or moves

### Compared to similar tools

Niche peers that **archive GitHub traffic beyond the 14-day window**. Not a full market survey (SaaS dashboards and one-off scripts omitted). **Fine-grained comparison** below focuses on the three closest traffic-archive peers: **[ghstats](https://github.com/vladkens/ghstats)**, **[git-clone-stats](https://github.com/taylorwilsdon/git-clone-stats)**, and **gghstats**. Also in the niche: **[gh-tracker](https://github.com/rayketcham-lab/gh-tracker)** (broader GitHub metrics, React + FastAPI) and **GitHub Traffic** (14-day UI only, no self-hosted archive).

All labels are a **snapshot (checked 2026-12-05)** — re-verify upstream stars, releases, and defaults before you depend on a peer.

#### Snapshot

| | **gghstats** | [ghstats](https://github.com/vladkens/ghstats) | [git-clone-stats](https://github.com/taylorwilsdon/git-clone-stats) |
|--|--------------|------------------------------------------------|---------------------------------------------------------------------|
| Runtime | Go 1.27, single binary | Rust, single binary | Python (PyPI / uv) |
| Release | **1.7.4** | v0.12.1 (Nov 2026) | v1.0.6 (Aug 2025) |
| GitHub stars (approx.) | ~8 | ~211 | ~35 |
| Storage | SQLite | SQLite | SQLite or Firestore |
| Container image | distroless nonroot, multi-arch | ~20 MB, non-root | ~150 MB, non-root (check upstream) |
| License | MIT | MIT | MIT |
| Maintenance | Very active (`0.7`→`1.7` in ~8 months) | Active (community PRs & releases) | Quiet (last release Aug 2025) |

#### What each measures

| Metric | **gghstats** | **ghstats** | **git-clone-stats** |
|--------|--------------|-------------|---------------------|
| Clones (count + uniques) | Yes | Yes | Yes |
| Views (count + uniques) | Yes | Yes | Yes |
| Referrers / popular paths | Yes | Yes | No |
| Star history (time series) | Yes (incremental) | Yes | Current count only |
| Issues / PRs / forks on dashboard | Partial (repo metadata) | Yes (issues + PRs) | Basic stars |
| Momentum 7d / 30d | Yes | — | — |
| Head-to-head (compare two repos) | Yes | — | — |

**ghstats** is the widest on repo metrics (issues/PRs). **gghstats** focuses on traffic + stars + comparison/momentum. **git-clone-stats** is the narrowest: clones/views/stars and badges.

#### Product and UX

| Capability | **gghstats** | **ghstats** | **git-clone-stats** |
|------------|--------------|-------------|---------------------|
| Web dashboard | Chart.js, neo-brutalist, light/dark | Own UI, tables + charts | Minimal HTML/JS, cards + charts |
| i18n | EN / ES / DE / FR / PT | — | — |
| README SVG badges | Yes (native) | — | Yes (shields.io style) |
| Demo without token | Yes (`--demo`) | — | — |
| Repo management in UI | Auto-discover + filter | Auto-discover + filter | **Add/remove in UI** |
| JSON API | Rich (repos, traffic, stars, popular, H2H, charts, sync) + **API-only mode** | `/api/repos` only | `/api/stats`, chart-data, badge |
| Prometheus | Yes (`/metrics`) | — | — |
| Alerts (Slack / webhook / Loki / SMTP) | Yes | — | — |
| Backup / restore CLI | Yes | — (volume only) | DB export/import |
| One-shot CLI | `fetch` / `report` / `export` / `backup` | Limited | `sync` + `server` |
| MCP server | Yes (`stdio`, `sse`, `/mcp`; `ro`/`rw`) | — | — |
| Rename-safe history | Yes (`github_id` + `301` aliases) | — | — |

#### Sync and filters

| | **gghstats** | **ghstats** | **git-clone-stats** |
|--|--------------|-------------|---------------------|
| Default interval | `1h` | Hourly cron (`0 59 * * * *`) | daily / weekly / biweekly |
| Parallel workers | Yes (pool, default 4) | Serial (simple design) | CLI sync / background |
| Filter syntax | `owner/*`, `!fork`, `!archived` | Very similar (`GHS_FILTER`) | Username + org + manual add in UI |
| Star history | Incremental (skip when count unchanged) | History sync | No historical series |
| Retries / rate limit | Backoff + jitter + `X-RateLimit-Reset` | Basic read timeout | Python implementation |
| Private repos | `GGHSTATS_INCLUDE_PRIVATE` | `GHS_INCLUDE_PRIVATE` | Token `repo` scope |

**gghstats** and **ghstats** filters are almost siblings (same problem, same `!fork` / `!archived` rules).

#### Security and ops

| | **gghstats** | **ghstats** | **git-clone-stats** |
|--|--------------|-------------|---------------------|
| Default bind | `127.0.0.1` (since 0.7) | `0.0.0.0` | Typical `0.0.0.0` / port flag |
| Trusted proxies | Yes (`GGHSTATS_TRUSTED_PROXIES`) | Not documented | No |
| Rate limit + IP whitelist | Yes | — | — |
| Security headers + CSP | Yes | Basic | Basic |
| HTTP server timeouts | Yes (configured) | API read timeout | — |
| Supply chain | Cosign + SBOM + coverage ≥80% | Small image | Multi-stage Docker |
| Native packaging | `.deb` / `.rpm` / Homebrew / FreeBSD / OpenBSD | Docker-first | PyPI + Docker + **App Engine** |
| Ops companion | **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** (Compose, Traefik, Helm, Grafana) | Compose in repo | Compose + GAE guide |

**gghstats** leads on hardening and server-grade packaging. **git-clone-stats** wins if you want **Firestore + Google App Engine** without running a VPS.

#### When to choose

**Choose gghstats if** you want a **1.0-stable** contract, full CLI, Prometheus, alerts, i18n, H2H/momentum, badges, MCP server, and demo mode; you deploy on a VPS or behind Traefik and care about trusted proxies, rate limits, distroless images, and Cosign; you prefer **Go** (single binary, no Python/Rust toolchain on the host); you want native packaging (Homebrew, deb/rpm, BSD ports) in addition to Docker.

**Choose ghstats if** you want the **lightest, most popular** niche option (~211 stars, ~20 MB image); dashboard + `/api/repos` + solid filters are enough; you prefer **Rust** and a deliberately minimal setup; you do not need badges, alerts, Prometheus, i18n, or repo comparisons.

**Choose git-clone-stats if** you live in **Python / PyPI / uv** and want `pip install` plus a `sync` / `server` CLI; you care about **Firestore** or **Google App Engine**; you want **repo management in the UI** (add/remove) rather than aggressive auto-discovery; shields.io badges and a minimal HTML front end without a build step are enough; you do not need referrers/paths, H2H, Prometheus, or gghstats-level hardening.

**Also consider:** **[gh-tracker](https://github.com/rayketcham-lab/gh-tracker)** for people/commits/releases breadth with a React UI; **GitHub Traffic** when 14 days in the GitHub UI is enough.

#### Relationship (honest)

- **gghstats** acknowledges **[ghstats](https://github.com/vladkens/ghstats)** as prior art in the same space (Rust, SQLite, traffic &gt;14d) and **[git-clone-stats](https://github.com/taylorwilsdon/git-clone-stats)** for badges and a minimal dashboard idea. **gghstats** is not a fork — independent **Go** code.
- **ghstats** is the adoption and minimalism benchmark in this niche.
- **gghstats** has invested most in **1.x product + ops + security** in a short window.
- **git-clone-stats** is the most **scriptable / cloud-friendly** of the three.

#### One-line summary

| Project | In one sentence |
|---------|-----------------|
| **gghstats** | Full Go dashboard/ops stack, self-hosted production-ready with a frozen **1.0** API contract. |
| **ghstats** | Minimal, popular **Rust** option: small container, traffic archive, little else. |
| **git-clone-stats** | **Python/PyPI** path with badges and a route to Firestore / App Engine. |

### Repository page charts (Clones & Views)

On each repository’s detail page, the **Clones** and **Views** bar charts are **stacked** from GitHub’s daily traffic API:

| Segment | Meaning | GitHub field |
|--------|---------|--------------|
| **Lower** (theme primary color) | Unique visitors or cloners that day | `uniques` |
| **Upper** (theme info color) | Total views or total clones that day | `count` |

Exact colors depend on light/dark theme (Bootstrap `--bs-primary` / `--bs-info`, overridden in the app’s neo-brutalist CSS). Chart **legends** (e.g. Unique / Count) follow the active UI locale. Use the tooltip on each bar for values.

### Traffic freshness and coverage

GitHub Traffic is a rolling response and can be late or temporarily incomplete.
For each repository and each independent metric (**views** and **clones**),
gghstats persists the last successful fetch time, latest observed UTC date,
latest response coverage, status, and last error in SQLite. The repository page
and traffic API therefore show one of: **Fresh**, **Delayed**, **Missing
completed days**, **Fetch failed**, or **Never synced**.

- A row explicitly returned by GitHub with `count: 0` is a **confirmed zero**.
- An absent date is **unknown**, never inferred as zero. Detail-chart payloads
  retain every UTC calendar date and encode unknown count/unique values as
  `null`, so Chart.js renders a gap rather than compressing or zero-filling it.
- Freshness and missing-day checks use completed **UTC** days only. The current
  UTC day is deliberately not considered missing because GitHub commonly
  publishes it late.
- A later GitHub response can revise a daily count; the successful response
  replaces that day’s stored traffic values and coverage atomically. A newer
  partial response cannot make an older cached row look confirmed inside its
  coverage window.
- Views and clones are fetched independently. If one fails, the successful
  sibling data remains stored, the failed metric exposes its error state, and
  the repo/run is not reported as fully successful.

### Why doesn’t the index chart show per-repo coverage?

The index aggregate chart is intentionally narrower: it can show totals from
repositories with different coverage and does **not** expose a per-repository
coverage matrix. Use an individual repository traffic chart and its freshness
state when completeness matters. Some established calculations (H2H momentum and
rolling aggregate counters) intentionally treat absent days as zero; that is
calculation semantics, not a statement that GitHub reported zero traffic.

[Back to top](#gghstats)

## Quick start

The steps below are a **minimal path** to install gghstats, run the dashboard once, and **try the UI** (repository list, charts, H2H, languages). They are **not** a production or server deployment.

### Demo mode (no GitHub token)

```bash
gghstats serve --demo --open
# or: GGHSTATS_DEMO=true gghstats run --open
```

Uses a separate sample dataset (`demo/alpha`, `demo/beta`, `demo/gamma`) when the DB is empty. Sync and update-check are disabled. For real traffic, unset demo and set `GGHSTATS_GITHUB_TOKEN`.

**Running gghstats on a VPS, with TLS, Traefik, Compose stacks, Helm, or observability** — use **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**. That repository owns production manifests, env layout (`GGHSTATS_HOST_DATA`), and operator docs; this repo ships the application binary and image only.

**gghstats has many configuration options** (repo filter, sync behavior, API token, locales, bind address, SQLite path, badges, metrics, optional theme, and more). Before running it for real data, read **[Configuration](#configuration)**, **[Environment file](#environment-file)**, and **[Token setup](#token-setup)** in detail. Use **[Install](#install)** for `.deb`, `.rpm`, or tarballs; use **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** when you outgrow these smoke-test commands.

### Homebrew (macOS / Linux)

```bash
brew install hrodrig/gghstats/gghstats
export GGHSTATS_GITHUB_TOKEN=ghp_xxx
gghstats run --open
```

**`run`** is an alias for **`serve`**; **`--open`** opens the default browser when the dashboard is ready. Background daemon on macOS: **[contrib/launchd/README.md](contrib/launchd/README.md)**. Linux packages install **[systemd](contrib/systemd/README.md)**.

Tap: [homebrew-gghstats](https://github.com/hrodrig/homebrew-gghstats). The cask is updated when a new [release](https://github.com/hrodrig/gghstats/releases) is published. Server deployment: **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

### Local binary (fastest try)

```bash
curl -fsSL https://raw.githubusercontent.com/hrodrig/gghstats/main/scripts/install.sh | sh
export GGHSTATS_GITHUB_TOKEN=ghp_xxx
gghstats run --open
```

Or extract a [Release](https://github.com/hrodrig/gghstats/releases) tarball, or `go install github.com/hrodrig/gghstats/cmd/gghstats@latest`. Pin a version: `VERSION=v1.7.4 curl -fsSL …/install.sh | sh` (skip yanked `v1.7.0`).

Open <http://localhost:8080> if you did not use **`--open`**. Data is stored under the [platform config directory](#data-directory-sqlite-paths) by default (override with `GGHSTATS_DB`). A first sync may take a while if the default filter includes many repositories — narrow `GGHSTATS_FILTER` in [Configuration](#configuration) when you move beyond this smoke test.

### Docker (one command, no clone — UI smoke test)

Quick validation only. **Production Docker / Compose / Traefik / Helm:** **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

```bash
docker run --rm -d \
  -e GGHSTATS_GITHUB_TOKEN=ghp_xxx \
  -e GGHSTATS_FILTER="your-github-user/*" \
  -e GGHSTATS_DB=/data/gghstats.db \
  -p 8080:8080 \
  -v gghstats-data:/data \
  --name gghstats \
  ghcr.io/hrodrig/gghstats:latest
```

Open <http://localhost:8080> to validate the interface. Named volume keeps SQLite history between restarts.

### Docker Compose (local development in this repo)

Builds the image from source — **not** the supported production path. For published-image Compose, Traefik + TLS, minimal/observability stacks, and **`GGHSTATS_HOST_DATA`**, use **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

```bash
cp .env.example .env
# Edit .env: set GGHSTATS_GITHUB_TOKEN (and optionally GGHSTATS_FILTER, GGHSTATS_PORT, etc.)
docker compose up -d --build
```

Open <http://localhost:8080>. The template [`.env.example`](.env.example) documents variables for the **Go binary** and this **dev-only** Compose file.

[Back to top](#gghstats)

## Install

**Quick install** — get the binary on your machine. **Configuration on a server, systemd, `.deb`/`.rpm` setup, Compose, Traefik, Helm, env files, and VPS deployment** are documented only in **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** ([`run/`](https://github.com/hrodrig/gghstats-selfhosted/tree/main/run), [`run/standalone/linux/`](https://github.com/hrodrig/gghstats-selfhosted/blob/main/run/standalone/linux/README.md) for Linux packages and systemd).

**One-liner (Linux, macOS, BSD — no Docker):**

```bash
curl -fsSL https://raw.githubusercontent.com/hrodrig/gghstats/main/scripts/install.sh | sh
```

Downloads the latest [release](https://github.com/hrodrig/gghstats/releases) archive for your OS/arch into `/usr/local/bin` (override with `BINDIR=~/bin`). Review [`scripts/install.sh`](scripts/install.sh) before piping to `sh`; pin with `VERSION=v1.7.4` (skip yanked `v1.7.0`).

**From source (recommended for developers):**

```bash
go install github.com/hrodrig/gghstats/cmd/gghstats@latest
```

This installs the binary to `$GOBIN` (default `$HOME/go/bin`). Ensure `$GOBIN` is on your `PATH`.

**Package managers and images:**

| Platform | Command / path |
|----------|----------------|
| **Homebrew (macOS / Linux)** | `brew install hrodrig/gghstats/gghstats` — [tap](https://github.com/hrodrig/homebrew-gghstats) |
| **Debian / Ubuntu** | `wget -q -O /tmp/gghstats.deb https://github.com/hrodrig/gghstats/releases/download/v1.7.4/gghstats_1.7.4_linux_amd64.deb && sudo dpkg -i /tmp/gghstats.deb` |
| **Fedora / RHEL / AlmaLinux / Rocky / Oracle Linux** | `sudo dnf install https://github.com/hrodrig/gghstats/releases/download/v1.7.4/gghstats_1.7.4_linux_amd64.rpm` |
| **Linux tarball** | `tar -xzf gghstats_*_linux_*.tar.gz` from [Releases](https://github.com/hrodrig/gghstats/releases); verify `checksums.txt` |
| **FreeBSD** | `gghstats_*_freebsd_*.tar.gz` on [Releases](https://github.com/hrodrig/gghstats/releases); port + developer guide [`contrib/freebsd/README.md`](contrib/freebsd/README.md) (`gmake` in repo, `make` in ports tree) |
| **OpenBSD** | `gghstats_*_openbsd_*.tar.gz` on [Releases](https://github.com/hrodrig/gghstats/releases); [`contrib/openbsd/README.md`](contrib/openbsd/README.md) and port [`contrib/openbsd/port/`](contrib/openbsd/port/) |
| **macOS / Windows archives** | `.tar.gz` / `.zip` on [Releases](https://github.com/hrodrig/gghstats/releases) |
| **OCI image** | `ghcr.io/hrodrig/gghstats:v1.7.4` or `:latest` (multi-arch) |

Replace `v1.7.4` and `amd64` with your [release](https://github.com/hrodrig/gghstats/releases) version and architecture (e.g. `arm64`). Do not use yanked `v1.7.0`.

**Verify a release artifact:**

```bash
sh scripts/verify.sh ./gghstats_1.7.4_linux_amd64.tar.gz   # or: VERSION=v1.7.4 sh scripts/verify.sh ./artifact
```

[`scripts/verify.sh`](scripts/verify.sh) downloads `checksums.txt` for the matching release and checks the artifact's SHA-256 (fail-closed). When [`cosign`](https://github.com/sigstore/cosign) is installed it also verifies `checksums.txt.sigstore.json` using the keyless identity of the release workflow (GitHub Actions OIDC for `hrodrig/gghstats`: issuer `https://token.actions.githubusercontent.com`, identity `https://github.com/hrodrig/gghstats/.github/workflows/release.yml@refs/tags/v<semver>`). `scripts/install.sh` runs the same checks.

**SBOMs:** each release ships source-tree SBOMs (`gghstats_<version>_sbom.spdx.json` and `gghstats_<version>_sbom.cyclonedx.json`, generated with syft). A container-image SBOM attestation is not published: GitHub-hosted runners use the docker buildx driver, which does not support attestations (`sbom: false` in `.goreleaser.yaml`).

After install, validate the UI locally:

```bash
export GGHSTATS_GITHUB_TOKEN=ghp_xxx
gghstats serve
```

Open <http://127.0.0.1:8080>. Variable semantics: [Configuration](#configuration) below. **Do not use this README for production deployment** — use **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

### Always-on (macOS)

To keep gghstats running after you log in (background sync + dashboard on **localhost**), use a **LaunchAgent** — there is **no** `brew services` stanza in the Homebrew cask yet.

1. Install the binary (`brew install hrodrig/gghstats/gghstats` or a [Release](https://github.com/hrodrig/gghstats/releases) archive).
2. Follow **[contrib/launchd/README.md](contrib/launchd/README.md)**: `~/.gghstats.env`, `gghstats-serve.sh` wrapper, plist in `~/Library/LaunchAgents/`, then `launchctl bootstrap`.

**Linux servers:** `.deb`/`.rpm` install a **systemd** unit — [`contrib/systemd/README.md`](contrib/systemd/README.md) and **`systemctl enable --now gghstats`**. Public TLS / Compose / Helm → **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

[Back to top](#gghstats)

## Build

```bash
git clone https://github.com/hrodrig/gghstats.git
cd gghstats
make build
make install          # installs to $HOME/go/bin by default; GOBIN=~/bin make install for another path
make install-man      # optional: MANDIR=/usr/share/man for system-wide man page
```

**Release (GitHub):** merge `develop` → `main`, tag `v*`, push — the [Release workflow](.github/workflows/release.yml) runs GoReleaser. Locally: `make release-check` then `make release` (requires [goreleaser](https://goreleaser.com) and tokens). Snapshot without publishing: `make snapshot` → `dist/`.

[Back to top](#gghstats)

### Web UI assets (developers)

Favicons and the [web app manifest](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Manifest) live under [`assets/favicons/`](assets/favicons/) and are embedded at build time via [`assets/embed.go`](assets/embed.go) (`go:embed favicons/*`). The HTTP server exposes each file under `/static/<filename>` (see table). Other UI assets (CSS, Bootstrap) remain under [`web/static/`](web/static/) via [`web/embed.go`](web/embed.go).

| File | Role |
|------|------|
| [`assets/favicons/favicon.svg`](assets/favicons/favicon.svg) | **Source artwork** (vector). Edit this when changing the mark; regenerate the raster files below. |
| [`assets/favicons/favicon-16x16.png`](assets/favicons/favicon-16x16.png) | PNG **16×16** (tabs, legacy). |
| [`assets/favicons/favicon-32x32.png`](assets/favicons/favicon-32x32.png) | PNG **32×32**. |
| [`assets/favicons/favicon.ico`](assets/favicons/favicon.ico) | Multi-size **ICO** (16 + 32). |
| [`assets/favicons/apple-touch-icon.png`](assets/favicons/apple-touch-icon.png) | **180×180** (iOS / “Add to Home Screen”). |
| [`assets/favicons/android-chrome-192x192.png`](assets/favicons/android-chrome-192x192.png) | **192×192** (PWA / Android). |
| [`assets/favicons/android-chrome-512x512.png`](assets/favicons/android-chrome-512x512.png) | **512×512** (PWA splash / install). |
| [`assets/favicons/manifest.json`](assets/favicons/manifest.json) | [Web app manifest](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Manifest) (`/static/manifest.json`; linked from `layout.html`). |
| [`assets/gghstats-main-theme-bootstrap-plain.png`](assets/gghstats-main-theme-bootstrap-plain.png) | **Documentation only:** screenshot of the optional **Bootstrap-plain** theme ([`contrib/themes/example-bootstrap-plain.css`](contrib/themes/example-bootstrap-plain.css)); not embedded in the binary or served by the app. |

**Regenerating rasters after you change `favicon.svg`:** from the repository root, with [librsvg](https://wiki.gnome.org/Projects/LibRsvg) (`rsvg-convert`) and [ImageMagick](https://imagemagick.org/) (`magick`) on your `PATH`:

```bash
SVG=assets/favicons/favicon.svg
rsvg-convert -w 16  -h 16  "$SVG" -o assets/favicons/favicon-16x16.png
rsvg-convert -w 32  -h 32  "$SVG" -o assets/favicons/favicon-32x32.png
rsvg-convert -w 180 -h 180 "$SVG" -o assets/favicons/apple-touch-icon.png
rsvg-convert -w 192 -h 192 "$SVG" -o assets/favicons/android-chrome-192x192.png
rsvg-convert -w 512 -h 512 "$SVG" -o assets/favicons/android-chrome-512x512.png
magick assets/favicons/favicon-16x16.png assets/favicons/favicon-32x32.png assets/favicons/favicon.ico
```

Commit everything under `assets/favicons/` together so all icons stay in sync.

[Back to top](#gghstats)

## Usage

### Server mode (recommended for local try-out)

```bash
export GGHSTATS_GITHUB_TOKEN="ghp_your_token"
gghstats serve
```

On a **VPS or production host**, run the published image via **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** instead of ad-hoc `gghstats serve` on the public internet.

Server behavior:

- Runs initial sync when database is empty
- Re-syncs on schedule (default `1h`)
- Serves dashboard on <http://localhost:8080>
- Stores data in the [platform config directory](#data-directory-sqlite-paths) when `GGHSTATS_DB` is unset
- Liveness/readiness: `GET /api/v1/healthz` → `{"status":"ok"}` (no auth; Kubernetes-style)
- SEO (per deployment): `GET /robots.txt`, `GET /sitemap.xml` (repo pages from SQLite; set **`GGHSTATS_PUBLIC_URL`** in production)
- Prometheus: `GET /metrics` (disable with `GGHSTATS_METRICS=false`)
- Listen port: `GGHSTATS_PORT` (default `8080`) or `gghstats serve --port <port>` (or `gghstats run --open` for local try)
- First stderr line on start: version, build date, `GOOS`/`GOARCH`, and listen address; it contains no token or token-derived fragment. Then slog uses `GGHSTATS_LOG_LEVEL` (default `info`). Every structured slog line is prefixed with `gghstats ` so it is easy to grep in shared log streams.

### CLI mode

```bash
gghstats fetch --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN"
gghstats report --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN"
gghstats export --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN" --output traffic.csv
```

#### Catalog (pins + Featured showcase)

`gghstats repo` and `gghstats featured` steward two local SQLite catalogs
(no GitHub token required): **pins** extend `GGHSTATS_FILTER` discovery
(`FILTER ∪ pins`), **featured** curates the `/featured` showcase without
touching `/` KPIs. Featured is a metadata vitrine, not a report surface:
catalog rows appear even when the name is not collected in `repos`.

```bash
gghstats repo add hrodrig/extra-one     # pin into the traffic set
gghstats featured add hrodrig/awesome-readme   # showcase on /featured
gghstats repo ls && gghstats featured ls
gghstats repo report ls
gghstats repo report ls --json --visibility unknown
gghstats repo report set hrodrig/extra-one exclude
```

### Report visibility

Collection (`GGHSTATS_INCLUDE_PRIVATE`, `GGHSTATS_FILTER`, pins, and manual
fetch) controls what is retained locally. Reporting is a separate, fail-closed
boundary: public repositories with `inherit` are shown; private repositories
need `GGHSTATS_REPORT_PRIVATE=true` or an explicit `include`; `unknown` is
hidden; and `exclude` always wins. Use `gghstats repo report set OWNER/REPO
inherit|include|exclude` to change a stored repository immediately. The policy
is applied server-side to pages, APIs, exports, badges, metrics, sitemap
repository URLs, H2H, and reporting alerts; excluded direct requests respond as
not found. Featured (`/featured`, `GET /api/v1/featured`) is not in this
boundary.

This change never deletes collected history. An excluded repository continues
to sync and remains in SQLite; changing it back to `include` makes its existing
history available immediately.

**Empty index after upgrade is expected.** Existing databases migrate to
`unknown` + `inherit`, so **no repository is report-visible until the next
sync** (or an explicit `include`). See [Upgrading to 1.5.0](#upgrading-to-150).

Full reference — semantics, `--db`/`GGHSTATS_DB`, metadata sync, nav
hide-when-empty, and troubleshooting — lives in
**[docs/catalog-and-featured.md](docs/catalog-and-featured.md)**.

### MCP server (`gghstats mcp` and `/mcp`)

`gghstats` exposes a native Model Context Protocol (MCP) server for querying historical SQLite traffic data:

- **Standalone (`gghstats mcp`):** supports `--transport stdio|sse|http` (default `stdio`), `--mode ro|rw` (default `ro`), `--addr` (default `:8080`), `--token`, and `--db`.
- **Embedded in `gghstats serve`:** pass `--mcp` (`GGHSTATS_MCP=true`) to mount Streamable HTTP at `/mcp` alongside the dashboard, with optional `--mcp-mode ro|rw` and `--mcp-token`.
- **RO vs RW:** `ro` (default) opens SQLite read-only and registers `list_tracked_repos`, `get_repo_summary`, `get_traffic_timeseries`, `get_top_referrers`, and `list_featured_repos`. `rw` adds `add_featured_repo`, `remove_featured_repo`, and `add_tracked_repo` (requires `--token` / `--mcp-token` when listening on non-loopback addresses).

**Connect via `stdio` (Cursor / Claude Desktop):**

```json
{
  "mcpServers": {
    "gghstats": {
      "command": "gghstats",
      "args": ["mcp", "--db", "/path/to/gghstats.db"]
    }
  }
}
```

**Connect via Streamable HTTP (`/mcp` in `gghstats serve`):**

```bash
GGHSTATS_MCP=true GGHSTATS_MCP_MODE=ro GGHSTATS_MCP_TOKEN="change-me" gghstats serve
```

Remote client config (when exposed behind TLS; see **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** for reverse-proxy and Compose details):

```json
{
  "mcpServers": {
    "gghstats": {
      "url": "https://gghstats.example.com/mcp",
      "headers": {
        "Authorization": "Bearer change-me"
      }
    }
  }
}
```

**Security notes:** keep `--mode ro` unless an agent needs to mutate tracked/featured repos; **`rw` always requires `--token` / `GGHSTATS_MCP_TOKEN`**. Never expose `/mcp` on a non-loopback interface without a token and TLS at your reverse proxy. Tokenless loopback `/mcp` rejects forwarded client headers (`X-Forwarded-For` / `Forwarded`).

[Back to top](#gghstats)

## Examples

### Start server with explicit DB path and interval

```bash
GGHSTATS_GITHUB_TOKEN=ghp_xxx \
GGHSTATS_DB=./data/gghstats.db \
GGHSTATS_SYNC_INTERVAL=30m \
gghstats serve
```

### Fetch/report/export for one repository

Use your repository as `owner/repo` (example below uses a placeholder).

```bash
gghstats fetch --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN"
gghstats report --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN" --days 14
gghstats export --repo your-github-user/my-app --token "$GGHSTATS_GITHUB_TOKEN" --days 30 --output traffic-30d.csv
```

Cells that come from GitHub (referrers, paths, page titles) are prefixed with a
single quote when they start with `=`, `+`, `-`, `@`, TAB or CR, so opening the
CSV in a spreadsheet cannot execute them (OWASP CSV Injection).

### Run pre-release checks (includes container scan)

```bash
make release-check
```

### Local release dry-run flow

Snapshot and test-release versions come from the repo **`VERSION`** file (for example `0.5.0` → artifacts `0.5.0-next`), not from the latest git tag.

```bash
make snapshot        # GoReleaser snapshot → dist/ (no Docker; no publish)
make test-release    # same version source; --skip=publish; still no Docker on snapshot
```

On a real release, push tag **`v<VERSION>`** (must match **`VERSION`**) so GoReleaser and CI use that semver.

[Back to top](#gghstats)

## Configuration

**Application reference** — what each `GGHSTATS_*` variable means (for `gghstats serve`, CLI, and API behavior).

**Operator implementation** (where to put env files, Compose, Traefik, Helm, systemd, `/etc/gghstats/gghstats.env`, `GGHSTATS_HOST_DATA`, upgrades, observability) → **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** only:

- [`run/common/.env.example`](https://github.com/hrodrig/gghstats-selfhosted/blob/main/run/common/.env.example) — production Compose env template  
- [`run/standalone/linux/README.md`](https://github.com/hrodrig/gghstats-selfhosted/blob/main/run/standalone/linux/README.md) — `.deb`/`.rpm`, systemd, bare-metal paths  
- [`run/docker-compose/`](https://github.com/hrodrig/gghstats-selfhosted/tree/main/run/docker-compose/) — minimal, Traefik, observability  
- [`run/kubernetes/`](https://github.com/hrodrig/gghstats-selfhosted/tree/main/run/kubernetes/) — Helm and manifests  

This repo’s [`.env.example`](.env.example) is for **local smoke tests** and **dev** `docker-compose.yml` in the gghstats clone only.

**Sample env file:** **`gghstats --print-sample-config > /etc/gghstats/gghstats.env`** writes the annotated template to stdout (same as [`contrib/gghstats.env.example`](contrib/gghstats.env.example)). Use when the example file is not on disk (e.g. Homebrew cask).

### Environment file (local try-out)

Copy [`.env.example`](.env.example) → `.env` in this repository when running `gghstats serve` on your laptop. **Servers:** use **gghstats-selfhosted**, not this file.

### Environment variables (serve)

| Variable | Default | Description |
| --- | --- | --- |
| `GGHSTATS_GITHUB_TOKEN` | (required) | GitHub personal access token |
| `GGHSTATS_DB` | platform config dir | SQLite database path (`GGHSTATS_DB` always wins). See [Data directory](#data-directory-sqlite-paths) |
| `GGHSTATS_HOST` | `127.0.0.1` | Bind address (localhost only on bare metal). **Production Compose** sets `0.0.0.0` in **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** |
| `GGHSTATS_PORT` | `8080` | Listen port |
| `GGHSTATS_FILTER` | `*` | Repo filter expression |
| `GGHSTATS_INCLUDE_PRIVATE` | `false` | Collect private repositories during discovery. This is storage/collection scope only; it does not make them report-visible. |
| `GGHSTATS_REPORT_PRIVATE` | `false` | Include inherited private repositories in reports. Collection is separate; unknown visibility remains hidden until refreshed or explicitly included. |
| `GGHSTATS_SYNC_INTERVAL` | `1h` | Sync frequency |
| `GGHSTATS_SYNC_ON_STARTUP` | `true` | Full sync when the process starts; set `false` to serve immediately using existing SQLite data |
| `GGHSTATS_SYNC_WORKERS` | `4` | Concurrent repos per sync cycle (same as `gghstats serve --sync-workers`) |
| `GGHSTATS_DEMO` | `false` | Sample-data UI; no GitHub token, sync, or update check (same as `gghstats serve --demo`) |
| `GGHSTATS_OPEN_BROWSER` | `false` | Open the default browser when the server is ready (same as `gghstats serve --open`) |
| `GGHSTATS_API_TOKEN` | (none) | If set, JSON API routes **and** HTML `GET /{owner}/{repo}/traffic.json` **and** `GET /export.jsonl` require matching `x-api-token`. **Does not** gate the HTML dashboard (`/`, `/h2h`, `/{owner}/{repo}`, …) or `/metrics` — use `GGHSTATS_WHITELIST`, a loopback/`127.0.0.1` publish bind, or `GGHSTATS_API_ONLY=true` for private data. If unset, authenticated JSON returns **404**, but `traffic.json` / `export.jsonl` stay public like other HTML report surfaces (still report-scoped). See [HTTP API (JSON)](#http-api-json) and [docs/api.md](docs/api.md). |
| `GGHSTATS_API_ONLY` | `false` | When true, skip HTML dashboard and SEO (`/robots.txt`, `/sitemap.xml`); JSON/probes still work |
| `GGHSTATS_CORS_ORIGINS` | `*` (empty) | Comma-separated allowed `Origin` values for authenticated JSON; empty = `*`. Warns at startup if API-only + `*` |
| `GGHSTATS_CSP` | enforce (when HeadHTML empty) | Default **enforce** when `GGHSTATS_HEAD_HTML` is empty; set `report-only` to keep the old posture. With `HEAD_HTML` set, enforce is ignored (startup warn) and Report-Only stays. The CSP uses a per-request script nonce and no `'unsafe-inline'`. |
| `GGHSTATS_BADGE_PUBLIC` | `true` | Set to `false` to require `x-api-token` on badge URLs (breaks `![…](url)` in GitHub READMEs unless you use a proxy) |
| `GGHSTATS_BADGE_CACHE_SECONDS` | `300` | `Cache-Control: max-age` for badge SVG responses |
| `GGHSTATS_PUBLIC_URL` | (none) | Optional public base URL for embed snippets, **`/sitemap.xml`**, **`/robots.txt`**, and alert dashboard links (e.g. `https://gghstats.example.com`); if unset, uses the request `Host`. On `localhost` / `127.0.0.1`, robots disallows crawling unless this is set |
| `GGHSTATS_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` (slog only; startup banner always prints) |
| `GGHSTATS_METRICS` | (enabled) | Set to `false` to disable `GET /metrics` |
| `GGHSTATS_MCP` | `false` | Enable MCP Streamable HTTP endpoint at `/mcp` in `gghstats serve` (same as `--mcp`) |
| `GGHSTATS_MCP_MODE` | `ro` | MCP access mode: `ro` (read-only) or `rw` (read-write) |
| `GGHSTATS_MCP_TOKEN` | (none) | Optional Bearer token for `/mcp` (required if `rw` on non-loopback host) |
| `GGHSTATS_METRICS_PER_REPO` | `false` | Set to `true` to expose per-repo Prometheus gauges (`owner`, `repo` labels) only for report-visible repositories; higher cardinality |
| `GGHSTATS_CUSTOM_CSS` | (none) | Optional **regular** `.css` file: loaded **after** built-in `app.css` at `/theme/custom.css` so you can tone down neo-brutalism or replace accents (see [Custom UI theme](#custom-ui-theme-optional)) |
| `GGHSTATS_DEFAULT_LOCALE` | `en` | Default **dashboard** language when no cookie, `?lang=`, or `Accept-Language` match (see [Web UI languages](#web-ui-languages-i18n)) |
| `GGHSTATS_ENABLED_LOCALES` | `en,es,de,fr,pt-br,bg,ru` | Comma-separated locales shown in the sidebar selector and accepted from `?lang=` / cookie |
| `GGHSTATS_RATE_LIMIT_ENABLED` | `true` | Set to `false` to disable per-IP rate limiting |
| `GGHSTATS_RATE_LIMIT_REQUESTS` | `120` | Requests per time window before limiting (per IP) |
| `GGHSTATS_RATE_LIMIT_PERIOD` | `1m` | Time window for rate limiting (Go duration, e.g. `30s`, `5m`) |
| `GGHSTATS_RATE_LIMIT_BURST` | `20` | Maximum burst of requests allowed before smoothing kicks in |
| `GGHSTATS_WHITELIST` | (none) | Comma-separated IPs/CIDRs allowed to access the server (empty = all allowed) |
| `GGHSTATS_WHITELIST_PATHS` | (none) | Comma-separated path prefixes where whitelist applies (empty = all routes) |
| `GGHSTATS_HEAD_HTML` | (none) | Raw HTML injected just before `</head>` on every page (analytics scripts, extra CSS, meta tags). See [`.env.example`](.env.example) |
| `GGHSTATS_REVERSE_PROXY_RULES` | (none) | JSON array of reverse-proxy rules: each rule maps a local path prefix to a remote backend, with optional header injection. See [`.env.example`](.env.example) for format |
| `GGHSTATS_ENABLE_COLLECTOR` | `false` | Set to `true` to enable anonymous startup telemetry. Sends only non-identifying boolean feature flags (no credentials, paths, or repo names). See [`.env.example`](.env.example) |
| `GGHSTATS_ENABLE_UPDATE_CHECK` | `true` | Set to `false` to disable the startup release check against the GitHub API (logs a warning when a newer gghstats version exists) |
| `GGHSTATS_ALERTS_ENABLED` | `false` | When `true`, evaluate alert rules after each sync (requires valid sinks) |
| `GGHSTATS_ALERT_SINKS` | (none) | JSON array of sinks: `slack`, `webhook`, `loki`, `smtp` (secrets via `*_env`). See [Opt-in alerts](#opt-in-alerts) |
| `GGHSTATS_ALERT_RULES` | (none) | JSON array of traffic and/or ops rules evaluated after sync |

### Data directory (SQLite paths)

**1.0 default:** the binary uses a platform-appropriate config directory when `GGHSTATS_DB` is unset:

| Platform | Default (unset `GGHSTATS_DB`) |
|----------|-------------------------------|
| Linux / FreeBSD / OpenBSD | `~/.config/gghstats/gghstats.db` (XDG via Go `os.UserConfigDir()`) |
| macOS | `~/Library/Application Support/gghstats/gghstats.db` |
| Fallback (no `HOME`) | `./data/gghstats.db` |

Parent directories are created automatically. **`GGHSTATS_DB` / `--db` always wins.**
For daemons, set an absolute path.

### Upgrading to 1.5.0

**Fail-closed reporting:** after you deploy **1.5.0**, migration v8 sets every
existing repository to `github_visibility=unknown` and `report_policy=inherit`.
Until GitHub visibility is refreshed, **the dashboard, reporting APIs, exports,
badges, metrics labels, sitemap repository URLs, and H2H look empty or 404** —
even though SQLite still holds all traffic history. Featured is not part of
that fail-closed empty window (see [1.5.1](#upgrading-to-151) if `/featured`
vanished on 1.5.0).

1. **Backup** before upgrade: `gghstats backup --output gghstats.db.pre-1.5.0`
   (or copy the DB file).
2. **Deploy** 1.5.0 and restart `serve`.
3. **Sync** so metadata can classify repos as `public` / `private`: leave
   `GGHSTATS_SYNC_ON_STARTUP=true` (default), wait for `GGHSTATS_SYNC_INTERVAL`,
   use the UI Sync button, or `POST /api/v1/sync` when an API token is set.
4. **Verify:** `gghstats repo report ls` (or
   `gghstats repo report ls --json --visibility unknown` for leftovers).
5. **Private repos** you want on reports: set `GGHSTATS_REPORT_PRIVATE=true`
   and/or `gghstats repo report set OWNER/REPO include`.

Details: [Report visibility](#report-visibility) and
[`docs/catalog-and-featured.md`](docs/catalog-and-featured.md).

### Upgrading to 1.5.1

**Featured showcase (#47):** 1.5.0 hid `/featured` (nav, HTML, API, sitemap URL)
unless each catalog name was a collected, report-visible `repos` row. That was
wrong — Featured is editorial metadata. **1.5.1** lists the catalog again. No
sync required for the vitrine. Fail-closed empty **dashboard** until the next
sync after 1.5.0 is unchanged.

**Upgrading from 0.11.x:** if you relied on the old unset default `./data/gghstats.db`, either set `GGHSTATS_DB` to that path (or an absolute path to the old file) or move/copy the database into the new platform directory. Docker / Compose / systemd / BSD packages that already set `GGHSTATS_DB` are unchanged.

| Context | Recommended `GGHSTATS_DB` | Notes |
|---------|---------------------------|--------|
| Local CLI / quick start | `./data/gghstats.db` | Created under the cwd |
| Linux systemd (`.deb`/`.rpm`) | `/var/lib/gghstats/gghstats.db` | See [`contrib/systemd/README.md`](contrib/systemd/README.md); also in [`contrib/gghstats.env.example`](contrib/gghstats.env.example) |
| FreeBSD / OpenBSD | `/var/db/gghstats/gghstats.db` | See BSD port READMEs under `contrib/` |
| macOS LaunchAgent | `$HOME/Library/Application Support/gghstats/gghstats.db` | See [`contrib/launchd/README.md`](contrib/launchd/README.md) |
| Docker / Compose | `/data/gghstats.db` (in-image) | Bind-mount host dir; [gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted) uses `GGHSTATS_HOST_DATA` |

**Override always wins:** `--db` / `GGHSTATS_DB` → never rely on the default for production.

### Opt-in alerts

Off by default. Contract: **[SPEC.md §8](SPEC.md)**. Delivery first (sinks); rules evaluate after each sync when enabled.

1. **Configure sinks** (secrets in env, referenced from JSON via `*_env`):

```bash
export GGHSTATS_SLACK_WEBHOOK_URL='https://hooks.slack.com/services/...'
export GGHSTATS_ALERT_SINKS='[{"type":"slack","webhook_url_env":"GGHSTATS_SLACK_WEBHOOK_URL"}]'
# Optional Loki:
# export GGHSTATS_LOKI_URL='https://loki.example.com/loki/api/v1/push'
# export GGHSTATS_ALERT_SINKS='[...,{"type":"loki","url_env":"GGHSTATS_LOKI_URL","labels":{"job":"gghstats"}}]'
# Optional SMTP (port 587 = STARTTLS; use_tls:true for 465):
# export GGHSTATS_SMTP_HOST=smtp.example.com
# export GGHSTATS_SMTP_PORT=587
# export GGHSTATS_SMTP_USER=alerts@example.com
# export GGHSTATS_SMTP_PASSWORD=...
# export GGHSTATS_SMTP_TO=you@example.com
# export GGHSTATS_ALERT_SINKS='[...,{"type":"smtp","host_env":"GGHSTATS_SMTP_HOST","port_env":"GGHSTATS_SMTP_PORT","user_env":"GGHSTATS_SMTP_USER","password_env":"GGHSTATS_SMTP_PASSWORD","to_env":"GGHSTATS_SMTP_TO"}]'
```

2. **Smoke-test** without starting `serve` or syncing:

```bash
gghstats alert test
gghstats alert test --kind ops --sink loki
gghstats alert test --sink smtp
# Exit 0 = delivered; 1 = config; 4 = delivery failure
```

3. **Enable rules** (examples in [`contrib/gghstats.env.example`](contrib/gghstats.env.example)):

```bash
export GGHSTATS_ALERTS_ENABLED=true
export GGHSTATS_ALERT_RULES='[
  {"repo":"owner/repo","metric":"clones","window":"1d","op":"gte","value":225,"debounce":"once_per_utc_day"},
  {"repo":"owner/repo","metric":"stars","milestones":[100,500],"fire":"once"},
  {"kind":"ops","event":"repo_fetch_failed","window":"this_sync","op":"gte","value":3,"level":"warn","debounce":"once_per_utc_day"}
]'
gghstats serve
```

| Rule kind | When it fires |
|-----------|----------------|
| **Traffic** | After a **successful** sync (clones/views thresholds, WoW drop, fleet lifetime, …) |
| **Milestones** | After a **successful** sync when `repos.stars` crosses each ladder rung (`metric=stars`, `milestones:[…]`); each threshold **fire-once** |
| **Ops** | After every sync attempt (`repo_fetch_failed`, `sync_failed`, `rate_limit`, `github_unreachable`) |

SMTP uses the same `GGHSTATS_ALERT_SINKS` array as other sinks (SPEC §8.5).
### Rate limiting

gghstats applies **per-IP token-bucket rate limiting** to all HTTP routes except `/metrics`, `/api/v1/healthz`, `/api/v1/badge/*`, and `/static/*`. When a client exceeds the limit the server returns `429 Too Many Requests` with a JSON body `{"error":"rate_limit_exceeded"}` and a `Retry-After: 60` header.

**Middleware order (outermost first):** IP whitelist → rate limiting → request logging → Prometheus HTTP metrics → route handlers.

**Always exempt** (no whitelist check, no rate limit): `/metrics`, `/api/v1/healthz`, **`/api/v1/badge/*`** (README embeds; GitHub and other proxies must fetch SVG without auth or throttling), and `/static/*`.

**Reverse-proxy paths** (`GGHSTATS_REVERSE_PROXY_RULES`): exempt from the **IP whitelist** only (so same-origin embeds keep working under a global whitelist). They **are rate-limited** like other public routes — the relay must not be unbounded.

**Defaults:** 120 requests per minute, burst of 20. For most dashboard browsing this is generous; adjust for high-traffic or protected deployments.

### Client IP behind reverse proxies

**Problem.** Rate limiting and the optional IP whitelist key off the client IP.
If gghstats is reachable without a trusted hop, a client can send
`X-Forwarded-For: ...` or `X-Real-IP: ...` and spoof that identity.

**Approach.** Set `GGHSTATS_TRUSTED_PROXIES` to the reverse proxy IP or CIDR.
gghstats trusts forwarded headers only when the TCP peer is in that list.
If the list is empty (default), those headers are ignored and the peer
`RemoteAddr` is used. When the peer is trusted, `X-Forwarded-For` is read
**right-to-left**, skipping hops that match the trusted set (proxies that
append leave the real client left of trusted hops; a forged leftmost prefix
is ignored). When rate limiting or a whitelist is active and the list is
empty, `gghstats serve` logs a startup warning so operators do not assume
forwarded headers are in effect.

**How to apply**

**A - Direct exposure** (host port or Docker `-p`, no reverse proxy): leave it unset.

```bash
# GGHSTATS_TRUSTED_PROXIES=
```

Forged `X-Forwarded-For` and `X-Real-IP` headers are ignored.

**B - Traefik / Caddy / nginx on a Docker network:** trust the proxy IP or bridge CIDR.

```bash
GGHSTATS_TRUSTED_PROXIES=172.16.0.0/12
```

Rate-limit buckets and whitelist checks use the real client from forwarded headers
once the proxy peer is trusted.

**C - Proxy on the host, app on localhost:** trust loopback only.

```bash
GGHSTATS_TRUSTED_PROXIES=127.0.0.1/32,::1/128
```

The local proxy can pass the real client IP while direct clients cannot spoof it.

Do **not** set `GGHSTATS_TRUSTED_PROXIES=0.0.0.0/0` or another over-broad CIDR.
That would trust forwarded headers from any peer and reopen header forgery.

```
# Tighten for a protected API-only instance
GGHSTATS_RATE_LIMIT_REQUESTS=60
GGHSTATS_RATE_LIMIT_PERIOD=1m
GGHSTATS_RATE_LIMIT_BURST=10

# Relax for a public dashboard with many concurrent viewers
GGHSTATS_RATE_LIMIT_REQUESTS=300
GGHSTATS_RATE_LIMIT_PERIOD=1m
GGHSTATS_RATE_LIMIT_BURST=50

# Disable entirely (e.g. when your reverse proxy handles it)
GGHSTATS_RATE_LIMIT_ENABLED=false
```

Inactive IPs are evicted from memory after 5 minutes of idle time.

### TCP listeners and MPTCP

Go 1.24+ enables [Multipath TCP](https://www.rfc-editor.org/rfc/rfc8684) by default on Linux listen sockets. MPTCP listeners are the exposure path for **CVE-2026-98432**, a use-after-free in the kernel's IPv4 TCP stack reachable before the connection is accepted. gghstats opts out at two levels:

- `godebug multipathtcp=0` in `go.mod`, so every socket the binary opens defaults to plain TCP;
- `net.ListenConfig.SetMultipathTCP(false)` on the dashboard listener, which a `GODEBUG` change in the environment cannot re-enable.

This hardens the process; it does not fix the kernel. Patch the host kernel (see your distribution's advisory). `serve` already binds `127.0.0.1` by default — keep it that way behind a reverse proxy when your scraper allows it, but note a loopback bind alone does **not** disable MPTCP. To confirm the build default:

```bash
go list -f '{{.DefaultGODEBUG}}' ./cmd/gghstats
```

The output must include `multipathtcp=0`. On a patched Linux host, `cat /proc/net/mptcp_net/mptcp` must not list the gghstats listener.

### IP whitelist

gghstats supports optional IP-based access control via `GGHSTATS_WHITELIST`. When set, only requests from matching IPs or CIDR ranges are allowed; all others receive `403 Forbidden` with `{"error":"ip_not_whitelisted"}`.

By default the whitelist applies to **all routes** except `/metrics`, `/api/v1/healthz`, **`/api/v1/badge/*`**, `/static/*`, and each reverse-proxy `local` prefix. Scope it to specific paths with `GGHSTATS_WHITELIST_PATHS` (comma-separated prefixes, e.g. `/api/,/h2h,/export.jsonl,/settings`). Paths not listed remain publicly accessible. Badge URLs stay public even when `/api/` is whitelisted.

When **`GGHSTATS_API_TOKEN`** is set, requests that include a matching **`x-api-token`** header bypass the IP whitelist on protected paths (the token is still validated by the API handler). This lets remote operators run **`POST /api/v1/sync`** from the dashboard without opening `/api/` to the whole internet.

```bash
# Internal network + VPN only
GGHSTATS_WHITELIST=10.0.0.0/8,172.16.0.0/12,192.168.1.0/24

# Protect only API and sync endpoints; dashboard stays public
GGHSTATS_WHITELIST=10.0.0.0/8
  GGHSTATS_WHITELIST_PATHS=/api/,/h2h
```

Single IPs without a CIDR mask are treated as `/32`. An invalid entry fails closed: `serve` exits instead of starting with a partial allowlist.

### Settings and browser preferences

The dashboard provides a protected `/settings` page with a redacted overview of
the running instance. It never displays credentials, database paths, or other
secret values. The only editable preferences are the default dashboard locale
and compact number formatting; both are stored in a separate local settings
file next to the configured database and take effect after saving without a
process restart.

When `GGHSTATS_API_TOKEN` is configured, opening **Settings** from the browser
prompts for that API token. The browser uses it to establish a short-lived,
HttpOnly settings session. The session cookie is opaque and does not contain the
raw token; the existing same-origin browser flow may retain the token in
`sessionStorage` for Sync and later Settings saves. This is the expected flow
for the Traefik/self-hosted deployment.

When no API token is configured, Settings is available only when gghstats is
bound to a loopback address such as `127.0.0.1`. Remote, unauthenticated
instances do not expose the Settings link. The API token is separate from the
GitHub token used to collect repository data.

### Web UI languages (i18n)

**Scope:** dashboard HTML and a small set of **browser UI strings** (sync modal, theme toggle label, chart legends). **Not** translated: HTTP API JSON, CLI output, structured logs, or embed badge SVG text.

**Shipped locales:** `en`, `es`, `de`, `fr`, `pt-br`, `bg`, `ru` (enable via `GGHSTATS_ENABLED_LOCALES`; default list includes all seven).

#### How the active locale is chosen

| Priority | Source |
| --- | --- |
| 1 | Query `?lang=es` (bookmarkable; sets cookie on response) |
| 2 | Cookie `gghstats_locale` (1 year, `Path=/`, `SameSite=Lax`) |
| 3 | `Accept-Language` header (first tag that matches an enabled locale) |
| 4 | `GGHSTATS_DEFAULT_LOCALE` |

Theme (light/dark) stays in **`localStorage`** (`gghstats-theme`); language uses the **cookie** so the first HTML response is already translated.

#### Operator examples

Spanish-first instance (no selector click required for new visitors):

```bash
GGHSTATS_DEFAULT_LOCALE=es
GGHSTATS_ENABLED_LOCALES=en,es,de
```

Force English for one visit: open `https://gghstats.example.com/?lang=en`.  
Permalink in Spanish: `https://gghstats.example.com/h2h?lang=es&a=owner/repoA&b=owner/repoB`.

Set **`GGHSTATS_DEFAULT_LOCALE`** and **`GGHSTATS_ENABLED_LOCALES`** in **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** (`run/common/.env.example`) for production instances.

#### Adding a new locale (contributors)

Example: **Portuguese (Brazil)** as `pt-br`.

1. **Copy the canonical file** (same key set as English):

   ```bash
   cp internal/i18n/locales/en.json internal/i18n/locales/pt-br.json
   ```

2. **Translate values only** — keep every key ID unchanged (`nav.repositories`, `h2h.help_p1`, …). Use `\"` inside JSON strings for embedded quotes (same as `en.json` / `es.json`).

3. **Leave formula lines in English** (copy verbatim from `en.json`):

   - `h2h.help_formula_share`
   - `h2h.help_formula_score`

   Prose around the formulas is translated; notation stays `share_A`, `score_A`, etc.

4. **Do not translate** technical placeholders: `owner/repo` in search fields, API field names, or repo names in charts.

5. **Enable the locale** in config:

   ```bash
   GGHSTATS_ENABLED_LOCALES=en,es,de,pt-br
   # optional default for a PT-BR-first install:
   GGHSTATS_DEFAULT_LOCALE=pt-br
   ```

   `GGHSTATS_DEFAULT_LOCALE` must appear in `GGHSTATS_ENABLED_LOCALES`.

6. **Optional code tweaks** (only when needed):

   | File | When |
   | --- | --- |
   | [`internal/i18n/i18n.go`](internal/i18n/i18n.go) `LangAttr` | Map locale code → BCP 47 for `<html lang="…">` (e.g. `pt-br` → `pt-BR`; already stubbed) |
   | [`internal/server/locale.go`](internal/server/locale.go) `buildLocaleLinks` | Short sidebar label (e.g. `pt-br` → `PT`); if omitted, the code uses `strings.ToUpper(code)` |

7. **Browser-only strings:** if you add keys used from `web/static/app.js`, append the key names to `jsI18nPayload` in [`internal/server/locale.go`](internal/server/locale.go) and translate them in **every** locale file.

8. **Verify key parity and tests:**

   ```bash
   go test ./internal/i18n/...
   ```

9. **Smoke-test in the browser:** `/?lang=pt-br`, `/h2h?lang=pt-br`, a repo page, 404 — confirm sidebar highlight and chart legends.

#### Key conventions

- Nested JSON flattened to dot keys: `nav.repositories`, `chart.legend_unique`.
- H2H help: **one key per paragraph** in JSON; shared formula lines stay English.
- Missing translation in a non-English locale → fallback to **English** for that key.

[Back to top](#gghstats)

### Custom UI theme (optional)

The shipped look is **neo-brutalist** on purpose—not every user or org wants heavy borders and loud chrome. If you prefer something **flatter, calmer, or closer to your brand**, you can supply your own CSS and keep the same binary and data layout.

**Production (Compose / `GGHSTATS_HOST_DATA`):** file placement and **`GGHSTATS_CUSTOM_CSS`** — **[gghstats-selfhosted — Custom UI theme](https://github.com/hrodrig/gghstats-selfhosted#custom-ui-theme-optional)**.

**Local try-out** (no rebuild):

1. Copy one of the **six official example themes** from [`contrib/themes/`](contrib/themes/README.md) (for the soft dashboard experiment use **`example-soft-dashboard.css`**; for a stock-Bootstrap feel use **`example-bootstrap-plain.css`**; or write your own CSS targeting `body.app-brutalist` and `html[data-bs-theme="dark"] body.app-brutalist`).
2. Set **`GGHSTATS_CUSTOM_CSS`** to the file path and restart **`gghstats serve`**. The layout adds `<link href="/theme/custom.css?…">` after `/static/app.css`.

**Bootstrap-plain example** ([`example-bootstrap-plain.css`](contrib/themes/example-bootstrap-plain.css) with `GGHSTATS_CUSTOM_CSS`): repository index in light mode — closer to stock Bootstrap (sans-serif, thin borders, no offset shadows):

![gghstats dashboard with Bootstrap-plain optional theme](assets/gghstats-main-theme-bootstrap-plain.png)

If the variable is set but the path is not a readable regular file, startup logs a **warning** and the UI stays default (no extra link).

### Token setup

Create a **GitHub personal access token** the app will use for [`/user/repos`](https://docs.github.com/en/rest/repos/repos#list-repositories-for-the-authenticated-user) and [repository traffic](https://docs.github.com/en/rest/metrics/traffic) (views, clones, referrers, paths) plus stars and related metadata.

1. Go to **[GitHub → Settings → Developer settings → Personal access tokens](https://github.com/settings/tokens)** (classic or fine-grained, see below).
2. Create the token and store it only in env / secret storage (`GGHSTATS_GITHUB_TOKEN`).

#### Classic tokens (“Generate new token (classic)”)

| Scope | When to use it |
| --- | --- |
| **`repo`** | **Recommended default** if you sync **private** repositories (`GGHSTATS_INCLUDE_PRIVATE=true`) or you hit **403** on traffic endpoints. Full `repo` covers private repos, traffic, and listing for repos your account can access (subject to GitHub’s own rules). |
| **`public_repo`** | Only **public** repositories and `GGHSTATS_INCLUDE_PRIVATE` is **not** `true`. Narrow with `GGHSTATS_FILTER` if needed. Traffic APIs require **push/admin** on each repo; for repos **you own**, this scope is often enough for public traffic. If traffic calls fail with **403**, switch to **`repo`**. |

Optional: **`read:org`** if you rely on organization membership to see org repos not returned by default (uncommon for a personal token on your own org).

#### Fine-grained tokens

Create at **[Fine-grained tokens](https://github.com/settings/personal-access-tokens)**. Pick the **resource owner** (user or org), then either **only selected repositories** or **all** this token may access. Grant **read-only** (or higher) permissions that allow:

- Listing and reading those repositories (metadata / contents as required by GitHub for your setup).
- Access to **traffic** metrics for each repo (GitHub’s permission names change over time; if sync logs show **403** on `/traffic/*`, widen repository permissions or use a **classic** token with **`repo`** for that account).

Fine-grained tokens **cannot** be mixed with classic scope names; follow GitHub’s UI for the minimum set that allows traffic reads on your repos.

#### References

- GitHub: [Authenticating to the REST API](https://docs.github.com/en/rest/authentication/authenticating-to-the-rest-api), [Repository traffic](https://docs.github.com/en/rest/metrics/traffic).

### Filter examples

Replace `your-github-user` with your GitHub username or organization, and `my-app` / `other-repo` / `legacy-repo` with your real repository names.

```bash
GGHSTATS_FILTER="your-github-user/*"
GGHSTATS_FILTER="your-github-user/my-app,your-github-user/other-repo"
GGHSTATS_FILTER="*,!fork"
GGHSTATS_FILTER="*,!archived"
GGHSTATS_FILTER="your-github-user/*,!fork,!archived"
GGHSTATS_FILTER="*,!your-github-user/legacy-repo"
```

### HTTP API (JSON)

gghstats exposes a **small read-only JSON surface** for probes, scripts, and **bring-your-own frontends**. There is **no** generic REST CRUD layer.

**Start here for clients:** **[docs/api.md](docs/api.md)** — authentication, CORS, request/response examples, and the dogfood map (index / repo / H2H). Normative status codes and sync rules: [SPEC.md](SPEC.md) §2–§3.

**Bring your own frontend:** set `GGHSTATS_API_ONLY=true` to disable the HTML dashboard and SEO routes. Protect the API with `GGHSTATS_API_TOKEN`; for browser SPAs use a BFF/proxy and set `GGHSTATS_CORS_ORIGINS` — do **not** put the token in a public bundle (startup warns if API-only + open CORS `*`).

Reference implementation: **[gghstats-xui](https://github.com/hrodrig/gghstats-xui)** (SvelteKit BFF) · live demo [xui.hermesrodriguez.com](https://xui.hermesrodriguez.com/) · operator manifests **[gghstats-xui-selfhosted](https://github.com/hrodrig/gghstats-xui-selfhosted)** (Compose / Helm). Fork that skin or ship your own UI — api-only exists to **encourage new interfaces** on the same JSON surface.

#### `GET /api/v1/healthz`

| | |
| --- | --- |
| **Purpose** | Liveness / readiness style probe (same path string as many Kubernetes configs). |
| **Auth** | None — **public**. |
| **Response** | **`200`** with body `{"status":"ok"}` and `Content-Type: application/json`. |

```bash
curl -sS http://localhost:8080/api/v1/healthz
# {"status":"ok"}
```

#### `GET /api/v1/badge/{owner}/{repo}`

| | |
| --- | --- |
| **Purpose** | shields.io-style **SVG badge** for embedding in a repository README (`![label](url)`). |
| **Auth** | **Public by default** (`GGHSTATS_BADGE_PUBLIC` unset or not `false`). Set `GGHSTATS_BADGE_PUBLIC=false` to require the same `x-api-token` as `/api/repos` (not usable from GitHub image embeds without a proxy). |
| **Response** | **`200`** `image/svg+xml` with `Cache-Control: public, max-age=…` (default 300s). |
| **Alias** | Same handler for `…/repo.svg`. |

**Query parameters:**

| Parameter | Values | Default |
| --- | --- | --- |
| `metric` | `clones`, `clones_30d`, `views`, `stars` | `clones` |
| `style` | `flat`, `flat-square` | `flat` |
| `label` | Custom left label (URL-encoded) | Metric name (`clones`, `clones 30d`, …) |

**Semantics** match the web UI / `GET /api/repos`: `clones` and `views` are lifetime sums in SQLite; `clones_30d` is the rolling 30-day UTC window; `stars` is the latest synced metadata value.

```bash
curl -sS 'http://localhost:8080/api/v1/badge/your-user/your-repo?metric=clones' -o /tmp/badge.svg
```

```markdown
[![gghstats clones](https://gghstats.example.com/api/v1/badge/your-user/your-repo?metric=clones)](https://gghstats.example.com/your-user/your-repo)
```

On each repository page, the **Embed badge** card builds this Markdown (metric selector + copy button). Optional **`GGHSTATS_PUBLIC_URL`** sets the host in snippets when the app sits behind a reverse proxy.

#### `GET /api/v1/repos/{owner}/{repo}/traffic`

| | |
| --- | --- |
| **Purpose** | Daily **clone** and **view** time series for one repository (for Grafana, scripts, or external charts). |
| **Auth** | Same as **`GET /api/repos`**: requires **`GGHSTATS_API_TOKEN`** and header **`x-api-token`**. Returns **`404`** when the API is disabled (token unset). |
| **CORS** | `GGHSTATS_CORS_ORIGINS` (empty = `*`) on success. |

**Query parameters:**

| Parameter | Meaning |
| --- | --- |
| `days` | Rolling window in **UTC calendar days**, inclusive of today. Default **`30`**. Use **`0`** for all dates stored in SQLite for this repo. Maximum **`3660`**. |

**Response (`200`):**

| Field | Type | Meaning |
| --- | --- | --- |
| `name` | string | `owner/repo` |
| `days` | number | Echo of the `days` query (after defaulting). |
| `from`, `to` | string | `YYYY-MM-DD` bounds used for the query (inclusive). |
| `clones` | array | Daily clone rows: `date`, `count`, `uniques` (GitHub traffic semantics). |
| `views` | array | Daily view rows: same shape. |

Missing days in the window are omitted (not zero-filled). Each metric also includes freshness metadata: fetch time, endpoint status, latest observed/completed UTC day, and missing completed days. Repository detail charts retain the UTC calendar: explicit `0` is confirmed zero traffic and an unreported day is rendered as a gap (`null`). H2H scoring and momentum intentionally retain their documented missing-day-as-zero calculation.

```bash
curl -sS -H "x-api-token: $GGHSTATS_API_TOKEN" \
  'http://localhost:8080/api/v1/repos/your-user/your-repo/traffic?days=30'
```

#### `POST /api/v1/sync` and `GET /api/v1/sync`

| | |
| --- | --- |
| **Purpose** | **Manual sync** with GitHub (same job as the scheduler): list repos, refresh metadata, pull traffic. |
| **Auth** | Same as **`GET /api/repos`**: **`GGHSTATS_API_TOKEN`** + **`x-api-token`**. Returns **`404`** when the API is disabled. |
| **Concurrency** | Only one sync runs at a time. **`POST`** while a run is active returns **`409`** with `sync_in_progress`. The scheduler skips its tick if a manual sync is running. |

**`POST /api/v1/sync`** — starts a background **full** sync (all repos matching `GGHSTATS_FILTER`); responds **`202 Accepted`** with `{"status":"started","scope":"all"}` when accepted.

**`POST /api/v1/sync?repo=owner/name`** — syncs **only that repository** (fast; does not wait for the full list). Response includes `"scope":"repo"` and `"repo":"owner/name"`.

**`GET /api/v1/sync`** — status JSON:

| Field | Meaning |
| --- | --- |
| `running` | `true` while a sync is in progress |
| `scope` | `all` or `repo` while running |
| `repo` | `owner/name` when `scope` is `repo` |
| `last_started_at`, `last_finished_at` | RFC3339 timestamps (UTC) of the last run |
| `last_error` | Non-empty if the last run failed |

```bash
# Sync all repos (respects GGHSTATS_FILTER)
curl -sS -X POST -H "x-api-token: $GGHSTATS_API_TOKEN" \
  http://localhost:8080/api/v1/sync

# Sync one repo only
curl -sS -X POST -H "x-api-token: $GGHSTATS_API_TOKEN" \
  'http://localhost:8080/api/v1/sync?repo=your-user/your-repo'

# Poll status
curl -sS -H "x-api-token: $GGHSTATS_API_TOKEN" \
  http://localhost:8080/api/v1/sync
```

When **`GGHSTATS_API_TOKEN`** is set, the sidebar shows **Sync all** on the index and **Sync this repo** on a repository page. The first click opens a modal to enter the token; it is stored in **`sessionStorage`** (same origin only). After a successful single-repo sync, the repo page reloads to refresh charts.

#### `GET /api/repos`

| | |
| --- | --- |
| **Purpose** | Snapshot of repositories in SQLite with aggregate counters (dogfood for the index page). |
| **Auth** | **Required** when `GGHSTATS_API_TOKEN` is set: send header **`x-api-token: <value>`**. If unset → **`404`**. |
| **CORS** | `GGHSTATS_CORS_ORIGINS` (empty = `*`). Keep the token secret; prefer a BFF for browser SPAs. |
| **Query** | `sort`, `dir`, `q` (name filter). Default sort **`total_views`/`desc`** (compat). Optional `page` / `per_page` (pagination only when either is set). |
| **Errors** | **`401`** `{"error":"unauthorized"}`; **`500`** on DB failures. |

**Response shape (`200`):** `total_count`, KPI totals, `sort`, `dir`, `q`, `items[]`; when paginating also `page`, `per_page`, `total_pages`.

**Each element of `items`** matches [`RepoSummary`](internal/store/store.go) JSON tags:

| Field | Type | Notes |
| --- | --- | --- |
| `name` | string | `owner/repo` |
| `description` | string | |
| `stars`, `forks`, `watchers`, `issues`, `prs` | number | From last GitHub metadata sync. |
| `fork` | boolean | |
| `parent_full_name` | string | Upstream if fork (may be empty / omitted). |
| `archived` | boolean | |
| `total_views`, `total_uniques` | number | Lifetime sums of daily GitHub **view** traffic stored in SQLite. |
| `total_clones`, `clone_uniques` | number | Lifetime sums of daily **clone** traffic. |
| `clones_1d` | number | Clone count for the **latest UTC day with data** among **today and yesterday** (GitHub often omits today's bucket until later). |
| `clones_7d` | number | Sum of daily clone counts in the **last 7 calendar days (UTC)**; missing days count as `0`. |
| `clones_30d` | number | Sum of daily clone counts in the **last 30 calendar days (UTC)**; missing days count as `0`. |

**Example request:**

```bash
curl -sS -H "x-api-token: $GGHSTATS_API_TOKEN" http://localhost:8080/api/repos
```

**Dogfood companions** (same auth/CORS; full examples in **[docs/api.md](docs/api.md)**; contracts in [SPEC.md](SPEC.md) §3.6–§3.10):

| Route | Purpose |
| --- | --- |
| `GET /api/v1/repos/{owner}/{repo}` | Summary + momentum 7d/30d |
| `GET /api/v1/repos/{owner}/{repo}/stars` | Star history series |
| `GET /api/v1/repos/{owner}/{repo}/popular` | Referrers + paths (14d) |
| `GET /api/v1/h2h?a=&b=&w=` | Head-to-head scores + charts |
| `GET /api/v1/charts/index-clones` | Aggregated index clones chart |

**Example response (truncated to one repo):**

```json
{
  "total_count": 1,
  "total_stars": 10,
  "total_forks": 2,
  "total_views": 150,
  "total_clones": 42,
  "items": [
    {
      "name": "your-github-user/my-app",
      "description": "Example",
      "stars": 10,
      "forks": 2,
      "watchers": 3,
      "issues": 1,
      "prs": 0,
      "fork": false,
      "archived": false,
      "total_views": 150,
      "total_uniques": 80,
      "total_clones": 42,
      "clone_uniques": 12,
      "clones_1d": 2,
      "clones_7d": 5,
      "clones_30d": 7
    }
  ]
}
```

#### `GET /metrics`

| | |
| --- | --- |
| **Purpose** | [Prometheus](https://prometheus.io/) text / OpenMetrics exposition for scraping. |
| **Auth** | None — public by default. Protect `/metrics` at the network edge (firewall, reverse proxy, or Traefik `!PathPrefix` rule). If you cannot restrict it, set `GGHSTATS_METRICS=false`. |
| **Disabled** | When `GGHSTATS_METRICS=false`, the route is omitted (returns **`404`**). |

**Domain series** (besides HTTP and Go runtime): `gghstats_repos_total`, `gghstats_db_size_bytes`, `gghstats_last_sync_timestamp_seconds`, `gghstats_sync_duration_seconds`, `gghstats_github_api_requests_total`, `gghstats_github_rate_limit_remaining`. Refreshed on each scrape and after each successful sync.

**Per-repo gauges** (optional, `GGHSTATS_METRICS_PER_REPO=true`): `gghstats_repo_stars`, `gghstats_repo_forks`, `gghstats_repo_clones`, `gghstats_repo_views`, `gghstats_repo_clones_1d`, `gghstats_repo_clones_7d`, `gghstats_repo_clones_30d` — same semantics as the dashboard **(1d)/(7d)/(30d)** columns and limited to report-visible repositories. `/metrics` contains no repository-identifying `GGHSTATS_FILTER` configuration label; useful operational metrics remain, but privacy takes precedence. Use with [gghstats-selfhosted observability](https://github.com/hrodrig/gghstats-selfhosted/tree/main/run/docker-compose/observability).

See [Security and quality](#security-and-quality) for the local tooling that scans this surface in CI.

[Back to top](#gghstats)

## Typical scenarios

Examples for **local** `gghstats serve` or CLI. **Production filter and sync defaults** on a server: set them in **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** (`run/common/.env.example` or [`run/standalone/linux/`](https://github.com/hrodrig/gghstats-selfhosted/blob/main/run/standalone/linux/README.md)).

### Track all repositories for one owner

```bash
export GGHSTATS_FILTER="your-github-user/*"
gghstats serve
```

### Exclude forks and archived repositories

```bash
export GGHSTATS_FILTER="your-github-user/*,!fork,!archived"
gghstats serve
```

### Protect API with token

Full field list, error codes, and probe endpoint are documented under **[HTTP API (JSON)](#http-api-json)**.

```bash
export GGHSTATS_API_TOKEN="my-api-token"
gghstats serve
curl -H "x-api-token: my-api-token" http://localhost:8080/api/repos
```

### Generate periodic CSV report

```bash
gghstats export --repo your-github-user/my-app --days 30 --output traffic-30d.csv
```

### Run always on macOS (LaunchAgent)

Keep sync and the UI running in the background on a Mac (single-user, **127.0.0.1**). Step-by-step: **[contrib/launchd/README.md](contrib/launchd/README.md)** — env file at **`~/.gghstats.env`**, wrapper script, LaunchAgent plist, **`launchctl bootstrap`**. Logs under **`~/Library/Logs/`**.

**Linux (VPS / bare metal):** install `.deb`/`.rpm`, edit **`/etc/gghstats/gghstats.env`**, then **`systemctl enable --now gghstats`** — see **[contrib/systemd/README.md](contrib/systemd/README.md)**.

[Back to top](#gghstats)

## Troubleshooting

### `GGHSTATS_GITHUB_TOKEN is required`

Set `GGHSTATS_GITHUB_TOKEN` in your shell or local `.env` before running `serve`. On a **server** (systemd, Compose): **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)**.

### Dashboard shows no repositories

- Wait for the initial sync to finish.
- Verify filter rules (`GGHSTATS_FILTER`) are not excluding all repos.
- Confirm [token scopes](#token-setup) allow listing repos and reading **traffic** (see **403** note there).

### Port `8080` already in use

Set another listen port via env or flag:

```bash
export GGHSTATS_PORT=9090
gghstats serve
# or: gghstats serve --port 9090
```

### API returns `401 unauthorized`

Confirm request header exactly matches configured token. For `404` on `/api/repos`, the API is disabled until you set `GGHSTATS_API_TOKEN` (see [HTTP API (JSON)](#http-api-json)).

```bash
curl -H "x-api-token: $GGHSTATS_API_TOKEN" http://localhost:8080/api/repos
```

### systemd / `.deb` / server deployment issues

See **[gghstats-selfhosted — Linux standalone](https://github.com/hrodrig/gghstats-selfhosted/blob/main/run/standalone/linux/README.md)** and [gghstats `contrib/systemd/README.md`](contrib/systemd/README.md) (unit file source only).

[Back to top](#gghstats)

## Release workflow

- Branch policy: day-to-day development on `develop`; **tagged releases** are cut from **`main`**.
- **`VERSION`** file: semantic version **without** `v` (for example `0.3.2`). Must match the static **Version** badge at the top of this README.
- **Git tags:** annotated tag **with** `v` prefix (for example `v0.3.2`), on the commit you want released.

### Default: publish from GitHub Actions (no local GoReleaser required)

Pushing a tag matching `v*` runs [`.github/workflows/release.yml`](.github/workflows/release.yml): `make release-check`, then `goreleaser release --clean` (GitHub release assets, **GHCR** image, `.deb`/`.rpm`, and an updated Homebrew cask on [homebrew-gghstats](https://github.com/hrodrig/homebrew-gghstats)). CI uses the automatic `GITHUB_TOKEN` for releases and the container registry.

**Local `make release`** (maintainers only — needs a GitHub token with release permissions):

```bash
export GITHUB_TOKEN="ghp_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
make release
```

```bash
# 1) On develop: land changes, bump version if needed
git checkout develop
make release-check                    # lint, test, cover (≥80%), security, docker-scan (Docker required)
make test-release                     # optional: dry-run GoReleaser (VERSION → *-next; no publish)

# 2) Update VERSION, README version badge, CHANGELOG; commit on develop

# 3) Merge into main (PR or fast-forward), then tag and push
git checkout main && git pull origin main
git merge --ff-only develop           # or: merge via GitHub PR
git push origin main

git tag -a v0.3.2 -m "Release 0.3.2"
git push origin v0.3.2                # triggers Release workflow — builds and publishes artifacts
```

For the **next** release after `0.5.2`, bump `VERSION`, update the badge and [CHANGELOG](CHANGELOG.md), then tag `main` with the matching `v*` tag.

### Optional: publish from your machine

If you run GoReleaser locally instead of relying on CI, checkout **`main`** at the tagged commit, export **`GITHUB_TOKEN`** (or **`GH_TOKEN`**) with `repo` and **packages** access to push GHCR, then:

```bash
make release                          # runs release-check then goreleaser release --clean
```

### Developer checklist

- Update **`CHANGELOG.md`** (move `[Unreleased]` into the new version section).
- Keep **`VERSION`** (no `v`), README **Version** badge, and [CHANGELOG](CHANGELOG.md) in sync; the OCI tag uses the same `v` prefix as the Git tag. Deployment image pins live in **gghstats-selfhosted**.
- Update **`contrib/man/man1/gghstats.1`** — `.TH` date and `gghstats v<VERSION>` (see **[AGENTS.md](AGENTS.md)** — Man page sync). Optional: `make install-man` and `man gghstats`.
- If shipping BSD ports: **`gmake port-freebsd-sync`** and/or **`gmake port-openbsd-sync`** after bumping **`VERSION`** (GNU make in repo root).
- Ensure **CI** and **Security** workflows are green before pushing the release tag.
- **Docker:** `Dockerfile` is for local `make docker-build` / `docker-scan`. **GoReleaser** uses **`Dockerfile.release`** (pre-built Linux binaries; same pattern as multi-arch release images). Runtime base is **`gcr.io/distroless/static-debian13:nonroot`** (static Go binary, no shell/package manager).

[Back to top](#gghstats)

## Security and quality

```bash
make tools
make lint
make test
make security
make release-check
```

Security tooling:

- `govulncheck`
- `gocyclo` (complexity gate)
- `gosec` (Go security checks)
- `staticcheck` (static analysis)
- `gitleaks` (secret scan of git history and tracked files)
- `grype` (filesystem image/source scanning)

[Back to top](#gghstats)

## Database

SQLite path comes from `GGHSTATS_DB`. Main tables: `repos`, `views`, `clones`, `referrers`, `paths`, `stars`, plus persisted `traffic_metric_state` / `traffic_metric_coverage` for per-metric freshness and coverage.

- Upserts are idempotent
- Startup migration uses `PRAGMA user_version`
- Migration v7 adds traffic freshness/coverage state. Migration v8 adds
  `repos.github_visibility` and `repos.report_policy` plus an index for report
  decisions. The upgrade is restart-safe; it does not delete traffic or other
  historical rows. Pre-v8 repository rows begin as `unknown` + `inherit` and
  are intentionally hidden until refreshed or explicitly included.

### Concurrency (reads while sync writes)

Clarification for operators and contributors — not a scalability guarantee.

- **WAL mode** is enabled when the database is opened (`?_journal_mode=WAL`), so the HTTP UI and API can **read** while the background sync **writes** daily traffic rows.
- **SQLite** allows many readers with WAL, but still **one writer at a time** per database file (not row-level locking like PostgreSQL).
- **At most one sync cycle** runs at a time (`sync.Coordinator`): scheduled, startup, and manual sync share that lock; a tick is skipped if a run is already in progress.
- **Single process, single DB file** is the intended deployment: one `gghstats serve` instance per `GGHSTATS_DB`. Do not point multiple writers at the same SQLite file.
- **Consistency during a long sync:** each repo is upserted independently; the index may briefly show a mix of old and new rows until the run finishes. There is no snapshot transaction across the whole repo list.
- **Pragmatic scope:** sync time is dominated by the **GitHub API**, not SQLite; typical self-hosted load (one dashboard, periodic sync) fits this model. Very high write concurrency or multi-instance writes would need extra tuning (for example `busy_timeout`) or a different store — out of scope for the default design.

### Sync serialization (coordinator)

Clarification — not a separate DB write lock.

- **`sync.Coordinator` uses a `sync.Mutex`** so only **one sync cycle** runs at a time (startup, scheduled tick, or `POST /api/v1/sync`). That is application-level **mutual exclusion between sync runs**, not a mutex around every `Upsert*`.
- **Inside a run**, `sync.Run` processes repos via a **bounded worker pool** (`GGHSTATS_SYNC_WORKERS` / `--sync-workers`, default **4**). Values below 1 collapse to serial. Per-repo failures are logged and counted; they do not abort the cycle.
- **SQLite** still enforces one writer at a time; the pool parallelizes GitHub I/O while DB writes share the connection pool. See **[SPEC.md](SPEC.md)** for the normative sync contract.

### GitHub API usage and rate limits

- **Authentication:** a **personal access token** via `GGHSTATS_GITHUB_TOKEN` (`Authorization: Bearer …` on REST calls). There is **no** GitHub App or OAuth flow in-tree.
- **Scheduler:** `GGHSTATS_SYNC_INTERVAL` (default **`1h`**) starts the next cycle only when the previous one finished; if a run is still in progress, the tick is **skipped** (`ErrInProgress`). Set **`GGHSTATS_SYNC_ON_STARTUP=false`** to skip the blocking full sync at process start (UI uses existing DB; trigger sync via the dashboard or `POST /api/v1/sync`).
- **Per repo**, a typical sync issues several requests (metadata, open PRs, views, clones, referrers, paths; optional stargazer history when star sync is enabled). Failures on individual endpoints are logged and the repo loop **continues** (`slog.Warn`, no abort of the whole run).
- **Star history (incremental):** after the first full stargazer pagination, later cycles **skip** when `stargazers_count` is unchanged, or fetch only **new** stars when the count grows. A drop in count triggers a full rebuild. This avoids O(n) stargazer pages every hour on large repos (see **[SPEC.md](SPEC.md)** §4.7). Cursor columns: `repos.last_seen_star_count`, `repos.last_starred_at`.
- **Retries:** the GitHub client retries **429**, rate-limit **403**, **5xx**, and network errors with exponential backoff and full jitter (default 4 attempts; honors `X-RateLimit-Reset` when advertised). See **[SPEC.md](SPEC.md)**.
- **Pragmatic scope:** for a personal or small-org PAT and hourly (or slower) sync, GitHub limits are usually enough. Very large repo lists or aggressive intervals can still hit limits — then increase the interval, narrow `GGHSTATS_FILTER`, or lower worker count.

[Back to top](#gghstats)

## Community standards

- Roadmap: [`ROADMAP.md`](ROADMAP.md) — priority lines and release bands to 1.x ([band plans](docs/plan-v0.9.x.md))
- Spec: [`SPEC.md`](SPEC.md) — normative HTTP/sync contracts · **API how-to:** [`docs/api.md`](docs/api.md)
- License: `LICENSE`
- Contributing: `CONTRIBUTING.md`
- Code of conduct: `CODE_OF_CONDUCT.md`
- Security policy: `SECURITY.md`
- Changelog: `CHANGELOG.md`
- CODEOWNERS: `.github/CODEOWNERS`

Thanks for using and contributing to `gghstats`.

[Back to top](#gghstats)

## Acknowledgments

Hats off to **[ghstats](https://github.com/vladkens/ghstats)** by [vladkens](https://github.com/vladkens): a self-hosted GitHub traffic dashboard in **Rust** that also keeps historical traffic beyond GitHub’s short default window, with SQLite and a small deployment story. `gghstats` is a separate **Go** implementation and design, but that project deserves credit as important prior work in the same problem space.

Thanks also to **[git-clone-stats](https://github.com/taylorwilsdon/git-clone-stats)** by [taylorwilsdon](https://github.com/taylorwilsdon): a self-hosted GitHub clone and traffic analytics stack in **Python** with SQLite (or Firestore), a minimal HTML/JS dashboard, and **shields.io-style badges** for README embeds. The badge endpoint and “copy Markdown” embed flow in `gghstats` follow a similar idea; this project is independent Go code, not a port.

Also in the same niche: **[gh-tracker](https://github.com/rayketcham-lab/gh-tracker)** (Python/FastAPI + React) — broader GitHub metrics archival beyond traffic alone. See [Compared to similar tools](#compared-to-similar-tools).

[Back to top](#gghstats)

## License

MIT
