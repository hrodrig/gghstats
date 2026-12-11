# Changelog

All notable changes to this project are documented in this file.

Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
This project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.7.5] - 2026-12-11

### Security

- **GitHub API base URL:** `GGHSTATS_GITHUB_API_BASE_URL` accepts `https` for any host, and `http` only for loopback hosts, so a remote API root cannot receive the token in cleartext.
- **`golang.org/x/net` floor:** raise the `replace` pin from `v0.62.0` to `v0.65.0`, which includes the `v0.64.0` fixes for GO-2026-7051 and GO-2026-7052.

### Fixed

- **`scripts/verify.sh`:** require an exact checksum line for the artifact and fail when it is missing, including on `sha256sum` implementations that accept empty input.

### Documentation

- **Install examples:** README pin, package, image, and verify examples now name `v1.7.5`. The release checklist includes those examples.
- **Whitelist:** README states that an invalid `GGHSTATS_WHITELIST` entry fails closed at startup.

## [1.7.4] - 2026-12-10

### Security

- **Scanner gates:** `make security` and the Security workflow run pinned gosec, staticcheck, and gitleaks in addition to govulncheck, gocyclo, and Grype.
- **Go toolchain 1.27.4 → 1.27.5** in `go.mod` and in the container image (`golang:1.27.5-bookworm`). Clears standard-library advisories GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7038, and GO-2026-7037.
- **Reverse proxy injected headers:** outbound headers are applied in `Rewrite`, so a client `Connection` header cannot drop them before the backend request. Debug logs now record the original path as `from` and the rewritten path as `to`.
- **GitHub client redaction:** error text also masks fine-grained tokens (`github_pat_…`), not only classic `gh[pousr]_` tokens.

### Fixed

- **Rate-limit burst floor:** `GGHSTATS_RATE_LIMIT_BURST` values below 1 are ignored and the default burst of 20 is kept, so `0` no longer rejects every request with 429.
- **GitHub retry context:** `doGetWithRetry` treats a nil context as background, matching the documented contract.
- **Settings persistence:** presentation settings are written to a temp file and renamed into place, so an interrupted write does not leave truncated JSON.
- **Post-sync alerts:** a panic in the `afterSync` callback is logged and does not stop the process.
- **MCP limit env:** invalid `GGHSTATS_MCP_MAX_DAYS` and `GGHSTATS_MCP_MAX_ROWS` values log a warning and keep the defaults.
- **SMTP cleartext:** ports other than 587 refuse delivery when the server omits STARTTLS, unless `allow_plaintext` is set.
- **SMTP AUTH:** a configured username fails when the server does not advertise AUTH, instead of sending unauthenticated.
- **Demo shutdown:** listen failure or shutdown in demo mode returns the serve error instead of panicking on a nil sync coordinator.

- **Alert HTTP redirects (`#231`):** the default notify client does not follow `3xx` responses, so a webhook URL with a path secret is not sent as `Referer` to another host.
- **GitHub client PAT scope (`#229`):** refuse absolute pagination `Link` URLs and HTTP redirects outside the configured API origin; attach `Authorization` only when the request host matches `BaseURL` (GHE `/api/v3` same-origin Links still work).

### Fixed

- **GitHub pagination relative `Link` (`#232`):** join relative next-page paths so a GHE `/api/v3` prefix already present on the `Link` is not concatenated twice.
- **GitHub API origin compare (`#233`):** treat default ports (`:443` / `:80`) as equivalent to an omitted port when matching `BaseURL`.
- **Structured startup logs:** `logServerStartup` (and alert sink/rule counts) use slog attributes instead of `fmt.Sprintf` into the message (gosec G706).
- **Locale cookie:** document why `HttpOnly` is omitted — settings UI sets `gghstats_locale` from JS; preference is not secret (gosec G124).
- **JSON error encoding:** `writeJSONError` uses `json.Encoder` so dynamic `err.Error()` cannot break out of JSON into HTML (gosec G705).
- **Install checksum verify:** require an exact checksum line for the downloaded artifact; drop `sha256sum --ignore-missing` fail-open on Linux.
- **CI patch coverage gate (≥80%):** `tools/coverpatch` fails the workflow when changed coverable Go lines are below 80% (same pattern as pgwd). Codecov upload remains for PR comments; hard gate is the CI job.
- **MCP HTTP timeouts:** `serveMCPHTTP` now sets `ReadTimeout`/`WriteTimeout`/`IdleTimeout` to match the dashboard HTTP server (30s/60s/120s), not only `ReadHeaderTimeout`.

### Documentation

- **`SECURITY.md` (`#224`):** operator threat model, residual auth risks, and hardening checklist.
- **Plans:** record the 1.7.4 hygiene cut and the 1.8 leftovers from the 2026-12-06/07 audits, plus the validated 2026-12-10 audit split. The optional GitHub retry cutoff when the rate-limit wait is `>= MaxDelay` stays parked for 1.8 because it changes retry behavior. Validated Hermes and Mavis findings from `develop` `e76776d` ship the SMTP and demo-shutdown fixes in 1.7.4 and leave the remaining design and hygiene items for 1.8.

## [1.7.3] - 2026-12-05

### Fixed

- **Dashboard Chart.js canvases blank (`#220`):** `syncChartReducedMotion` set `Chart.defaults.animation` to `undefined` when reduced motion was off; Chart.js 4.4.x then threw during line updates and left index/repo/H2H charts empty (stats and SQLite history were fine). Use boolean `true`/`false` only; prefer `pointRadius: 0` over invalid `pointStyle: false`.

## [1.7.2] - 2026-12-05

Post-audit hardening after **v1.7.1** (Claude audit 2026-12-05, `#197`–`#212`).

### Fixed

- **`serve --mcp` with HTML dashboard (`#197`):** register `/mcp` with explicit HTTP methods so Go 1.22+ ServeMux no longer panics against `GET /`.
- **Whitelist fail-closed (`#198`):** invalid `GGHSTATS_WHITELIST` CIDR aborts `serve` instead of silently disabling the allowlist.
- **Alert webhook logs (`#199`):** strip `url.Error` request URLs so Slack/Discord/Teams webhook secrets are not logged on delivery failure.
- **Restore rollback copy (`#200`):** pre-restore `.bak` uses `VACUUM INTO` so dirty WAL contents are preserved before `-wal`/`-shm` are removed.
- **MCP rw token + forwarded guard (`#202`):** `--mcp-mode rw` always requires `--mcp-token`; tokenless `/mcp` rejects `X-Forwarded-For` / `Forwarded` (Settings posture).
- **Reverse proxy credentials (`#203`):** strip request `Authorization` and response `Set-Cookie` on proxied traffic (backends must be fully trusted).
- **MCP repo names (`#204`):** validate `owner/name` before tracked/featured mutations (reject path-like names).
- **API token scope + Compose bind (`#201`):** document that `GGHSTATS_API_TOKEN` is API-only (not the HTML dashboard); local Compose publishes `127.0.0.1` only; warn when `REPORT_PRIVATE` + non-loopback HTML.
- **Sync reliability (`#205`):** cancelable GitHub GETs; surface referrer/path/star persist errors; log repo+error on worker failure; wait for sync on shutdown.
- **GitHub client (`#206`):** Link pagination keeps absolute URLs (no GHE `/api/v3` doubling); retry secondary **403** when `Retry-After` is set.
- **Backup missing DB (`#207`):** `backup --db` fails if the source file does not exist (no empty DB / exit 0).
- **ListReportRepos (`#208`):** filter report visibility in SQL (no per-repo N+1).
- **Settings CSRF / Host (`#209`):** require `application/json` and matching `Origin` on Settings POST; reject non-loopback `Host` on loopback binds.
- **SMTP STARTTLS (`#210`):** attempt STARTTLS on non-587 ports when the server advertises it.
- **Rate-limit probes (`#211`):** `/api/v1/healthz` and badges share the rate limiter (still whitelist-exempt for embeds).
- **CSP default + HTML errors (`#212`):** default CSP enforce when HeadHTML is empty; generic HTML 500/400 bodies (details in logs).

## [1.7.1] - 2026-12-05

Follow-up after yanked **v1.7.0**. Install this tag (or later), not `v1.7.0`.

### Security

- **MCP HTTP auth + visibility + middleware (`#169`):** require `--token` off-loopback (including `ro`); default bind `127.0.0.1:8080`; scope tools through report visibility; mount `/mcp` inside whitelist/rate-limit chain.
- **MCP harden (`#184`):** `add_tracked_repo` preserves visibility (`RegisterRepoPreserveVisibility`); `--max-days`/`--max-rows` (+ env); SSE under `/mcp`; documented in help/man/`env.example`/SPEC.
- **XFF trusted-hop bypass (`#170`):** rightmost hop inside `GGHSTATS_TRUSTED_PROXIES` falls back to peer IP (no leftward walk past a trusted client).
- **Host-header SEO poisoning (`#172`):** absolute robots/sitemap/badge bases only from `GGHSTATS_PUBLIC_URL` (relative when unset).
- **`install.sh` verifies checksums + optional cosign (`#173`):** fail-closed SHA-256 against release `checksums.txt`; cosign verify-blob when available.
- **Settings session cookie always `Secure` (`#175`):** `X-Forwarded-Proto` honored only from trusted peers.
- **Packaging (`#179`):** systemd `User=gghstats` + hardening; env file mode `0640` (`root:gghstats`); nfpm pre/postinst create the system user.
- **SMTP (`#178`):** dial/TLS deadlines, context cancel, mandatory STARTTLS on submission (587).
- **Release / supply chain (`#186`):** tag must match `VERSION` on `main`; drop residual `COSIGN_EXPERIMENTAL`; `scripts/verify.sh` checks artifact SHA-256 + optional cosign keyless bundle (same OIDC identity as `install.sh`); README documents verify path, source SPDX/CycloneDX SBOMs, and image-SBOM limit (docker buildx).
- **`golang.org/x/net` floor (`#183`):** `go.sum` hashes for replace target; `make check-x-net-pin` fails closed when hashes or pin drift.
- **CSP (`#187`):** per-request script nonces (URL-safe); no `'unsafe-inline'` in `script-src` / `style-src`.

### Fixed

- **Reverse-proxy rules fail-closed (`#171`):** validate `GGHSTATS_REVERSE_PROXY_RULES` at parse time (no startup panic).
- **Identity rename path (`#174` / `#86`):** `RenameRepo` uses live `pins`/`featured` tables and merges split identities; sync writes traffic under the post-rename name; `SetRepoGitHubID` merges on ID conflict.
- **Invalid serve env values warn (`#176`):** bad `GGHSTATS_SYNC_*` / badge cache ints/durations log a warning and keep defaults.
- **GitHub client (`#181`):** limit/redact error bodies; close retry response bodies; honor `Retry-After`.
- **Restore (`#182`):** validate source DB, keep rollback copy, remove WAL/SHM sidecars after rename.
- **`upstream_stale` (`#180`):** eligibility window is not a trailing wipe on long freezes.
- **Staleness watermark (`#185`):** empty successful GitHub windows no longer clear `latest_observed_date`.
- **Store/sync audit P1 (`#185`):** report-scoped fleet totals; overwrite live stars/forks/watchers (and star rebuild via `SetStar`); keep prior issues/PRs when PR listing fails; live DB dir `0700` / files `0600`; escaped SQLite `file:` DSN; iterative case-insensitive alias chains; cancelable sync `ctx`; restart-safe migrations v2–v4.
- **Audit P2 store/CI (`#187`):** referrer/path/view/clone upserts overwrite; `FilterFeatured` LIKE ESCAPE; collector hash without host/port; `RecordRepoAlias` rejects missing targets; workflow `concurrency:`; pinned `gocyclo` + `GOPROXY`; OpenBSD `/var/db/gghstats`; compose/`env.example` aligned.

### Changed

- **MCP `get_top_referrers` (`#184`):** returns aggregated `{referrer, count, uniques}` rows (sorted by views, `limit` default 20 / max 100) instead of per-day rows.

## [1.7.0] - 2026-12-05

> **YANKED** on GitHub (prerelease banner). Do not install. Use **v1.7.1** (or later). Tag kept for history — do not recreate `v1.7.0`.

### Added

- **Stable repository identity (`#86`):** `migrateV9` adds nullable unique `github_id` on `repos` and `repo_aliases`; `sync` detects renames/transfers by `repo.ID` and atomically migrates history across all tables; `/{owner}/{repo}` redirects known aliases with `301 Moved Permanently` when canonical repo is visible. *(Completed in **v1.7.1** / `#174`.)*
- **Native MCP server (`#97`):** `gghstats mcp` (`--mode ro|rw`, `--transport stdio|sse|http`, `--addr`, `--token`, `--db`) and optional `/mcp` Streamable HTTP endpoint in `gghstats serve` (`--mcp`, `--mcp-mode`, `--mcp-token` / `GGHSTATS_MCP*`). *(Hardened in **v1.7.1** / `#169`, `#184`.)*

### Changed

- **Dashboard UI Modern Web Guidance (`#124`):** aligned CSS `color-scheme` with `light`/`dark`/`midnight`, improved `sync-token-modal` ARIA attributes and `aria-invalid` error state, honored `prefers-reduced-motion` in CSS and Chart.js, and added `100dvh` + `content-visibility: auto` on chart cards.

### Fixed

- **Release & CI:** grouped `github/codeql-action/*` in `.github/dependabot.yml`, switched `cosign sign-blob` in `.goreleaser.yaml` to `--bundle`, excluded `.tmp-gocache/**` from `make grype`, and skipped local signing in `make test-release`.

## [1.6.10] - 2026-11-22

### Fixed

- **Index clone ranks (#126):** equal `total_clones` share a competition rank so ordinals never invert when table order among ties differs from the name tie-breaker; `ORDER BY total_clones` is stable with a secondary `name` key. Rank ordinals follow the UI locale (`1st` / `1.º` / `#n`).
- **Select caret + mobile KPI labels (#127):** stop overwriting Bootstrap's `form-select` caret with a full `background` shorthand (label and chevron stay on one line); tighten KPI letter-spacing on narrow viewports so labels like `REPOSITORIES` do not break mid-word.
- **Settings 401 + H2H formatting (#128):** Settings auth page shows the admin-required message once and a clear "Enter admin token" CTA (modal still collects the token). H2H relative margin uses `%` instead of misleading `pts`; metrics comparison values use locale thousands separators.
- **Neobrutalist / a11y polish (#129):** outline buttons and badge Copy match hard-edge controls; footer operational status uses green (`--brutal-ok`); sticky full-height sidebar; midnight search placeholder contrast; Featured descriptions strip `:emoji:` shortcodes; single `<h1>` on Featured/H2H with `<main>` landmark (no nested `contentinfo`).

### Security

- **`GET /export.jsonl` optional token:** when `GGHSTATS_API_TOKEN` is set, the index JSONL export requires matching `x-api-token` (same rule as `traffic.json`). The sidebar Export control prompts for the token like chart JSON download. Export builds and writes one repository at a time instead of materializing the full dump in memory.
- **Trusted-proxy `X-Forwarded-For`:** with `GGHSTATS_TRUSTED_PROXIES` set, client IP walks the header right-to-left and skips trusted hops, so a forged leftmost prefix cannot bypass rate limit or IP whitelist.
- **Reverse-proxy paths are rate-limited:** `GGHSTATS_REVERSE_PROXY_RULES` `local` prefixes stay IP-whitelist exempt (same-origin embeds) but share the per-IP rate limiter so the relay is not unbounded. `/metrics` remains scrape-friendly with no app auth — restrict at the edge or set `GGHSTATS_METRICS=false`.
- **CSP production guidance:** document `GGHSTATS_CSP=enforce` for public deployments when `GGHSTATS_HEAD_HTML` is empty (enforce is ignored while HeadHTML is set).
- **CI/supply-chain pins:** GitHub Actions pinned by commit SHA; GoReleaser `v2.20.3`, govulncheck `v1.10.0` (Go 1.27-compatible; older pins panic in SSA), Grype `v0.122.1` (no floating `@latest` / `:latest`); Dockerfile base images pinned by digest; Dependabot covers `github-actions` and `docker` in addition to `gomod`.
- **Backup file mode:** SQLite backups and restore temps use `0600`; backup/db parent dirs `0700`.

## [1.6.9] - 2026-11-20

### Security

- **Multipath TCP disabled on Linux:** Go 1.24+ enables MPTCP on listen sockets by default, the exposure path for **CVE-2026-98432** (IPv4 TCP use-after-free in the Linux kernel). `go.mod` now sets `godebug multipathtcp=0` and the dashboard listener calls `SetMultipathTCP(false)`, so the setting cannot be re-enabled from the environment. Patching the kernel remains the actual fix.
- **Go toolchain 1.27.3 → 1.27.4** in `go.mod` and in the container image (`golang:1.27.4-bookworm`).

## [1.6.8] - 2026-10-27

### Security

- **Packaged data directory:** the `.deb`/`.rpm` now ship `/var/lib/gghstats` (`type: dir`, mode `0755`). systemd does not create `WorkingDirectory`, so the packaged service failed to start on a package install (manual installs were unaffected).
- **CSV formula injection:** exported CSV cells that come from GitHub (referrer, path, title) are prefixed with a single quote when they start with `=`, `+`, `-`, `@`, TAB or CR, so a spreadsheet cannot execute them (OWASP CSV Injection).
- **API token comparison:** the `x-api-token` header is compared with `crypto/subtle.ConstantTimeCompare` on every route that accepts it (API JSON, `traffic.json`, badges, Settings, IP whitelist bypass) instead of `==`.
- **Rate limiter race:** the per-IP `lastSeen` field is accessed atomically; the request path and the background cleanup no longer race on it.
- **Badge label cap:** the `label` query parameter of `/api/v1/badge/*` is capped at 64 bytes, so a crafted label can no longer inflate the rendered SVG.
- **Reverse-proxy credentials:** hop-by-hop credentials are stripped when forwarding through the reverse proxy.
- **Local-only Settings:** Settings mutations that require a local client are denied when the request arrives via a reverse proxy / forwarded headers.

### Fixed

- **`scope=all_repos` with a window other than `lifetime` is now rejected at startup.** Such a rule evaluated to zero and never fired without reporting anything. SPEC §8.2 defines `scope=all_repos` only for `window=lifetime`; the combination now fails startup with an explicit error. Operators using it must switch to `scope=each_repo` or `window=lifetime`.
- **Go toolchain 1.27.2 → 1.27.3** in `go.mod` and in the container image, adding margin over the 1.27.2 stdlib fix for GO-2026-6612.
- **Non-positive sync intervals** are rejected at serve startup.
- **Whitelist IPv6 host masks** are parsed correctly (no longer treating host bits as network).

### Changed

- **Dependencies:** `github.com/prometheus/client_golang` 1.24.1 → 1.25.0 (with matching `client_model`, `common`, `procfs` and `protobuf` updates).
- **The `golang.org/x/net` floor is now a `replace` directive** (`replace golang.org/x/net => golang.org/x/net v0.60.0`) instead of a `require` line. `go mod tidy` drops a `require` for a module whose packages are not imported, so the old pin did not survive a tidy and CI silently re-added it on every run. `make check-x-net-pin` now verifies the floor and fails when it is missing instead of editing `go.mod`.

## [1.6.7] - 2026-10-14

### Security

- **Go toolchain 1.26.6 → 1.27.2:** the 1.26.6 stdlib (`net/http`, `net/textproto`) carried GO-2026-6612 (Critical) and several High CVEs (GO-2026-6603/6605/6607/6608/6609/6610/6611/6613/6617). Rebuilding with 1.27.2 clears them from the shipped binary and container image. `golang.org/x/net` pin stays at v0.57.0.

### Changed

- **Docs:** cross-link the reference Atlas UI (**[gghstats-xui](https://github.com/hrodrig/gghstats-xui)**) and its operator manifests for the API-only frontend story, plus the live demo link.

## [1.6.6] - 2026-10-07

### Security

- Keep the explicit **`golang.org/x/net v0.57.0`** pin after Dependabot module bumps (`go mod tidy` can drop it; CI `check-x-net-pin` / AGENTS policy).

### Changed

- **Dependencies:** `modernc.org/sqlite` 1.59.0 → 1.60.1 (and matching `modernc.org/libc` / `golang.org/x/sys` updates).

## [1.6.5] - 2026-09-30

### Fixed

- **Stars over time chart (#91):** X-axis uses calendar time (not equal-width categories); series pads to today with the Stars KPI when history lags; star sync **heals** with a full stargazer rebuild when the SQLite series is behind the cursor/KPI.

## [1.6.4] - 2026-09-29

### Changed

- **OPS-upstream-stale banner UX:** index/repo copy shows `stuck`/`eligible` counts (already on healthz JSON) so partial thaw — lifetime KPIs moving while the fleet majority remains stuck — is not mistaken for a false alarm. SPEC §4.8 documents active thresholds (≥3 stuck and ≥50% of eligible).

## [1.6.3] - 2026-09-28

### Added

- **OPS-upstream-stale (#80):** fleet freeze detect → `upstream_stale` (`since`, `days_stuck`) on healthz/JSON; optional banner (`GGHSTATS_UPSTREAM_STALE_BANNER`); ops alert `upstream_stale` debounce once/episode. [#208852](https://github.com/orgs/community/discussions/208852) = docs evidence only.
- **Dogfood:** `--demo-upstream-stale` / `--upstream-stale-force` (and matching env).

### Documentation

- Short env/man/SPEC pointers; operator runbooks belong in **gghstats-selfhosted**.

## [1.6.2] - 2026-09-27

### Fixed

- **Search empty-state vs empty catalog (#73, #75):** index and Featured show distinct copy when `?q=` has no matches instead of the empty-catalog / empty-showcase operator hints (`gghstats fetch` / `featured add`).

### Changed

- **Dependencies:** `modernc.org/sqlite` v1.58.0 → v1.59.0. `golang.org/x/net` pin retained at v0.57.0.

### Documentation

- **plan-v1.6.x:** band plan + ROADMAP / docs index; DOC-auth / DOC-idx / DOC-faq (index chart coverage matrix); OPS-1d dogfood recheck (GitHub/sync lag, not a store bug).

## [1.6.1] - 2026-09-12

### Fixed

- **Featured card chips readable in Midnight/Dark (#60):** the stars badge, fork badge, and empty-state command chip now use theme-aware classes (`app-featured-stars` / `app-featured-fork-badge` / `app-featured-empty-cmd`) styled from `--brutal-*` tokens instead of Bootstrap subtle/body-secondary utilities that did not flip with `data-bs-theme`.
- **Dark theme table header contrast (#62):** `.app-brutalist .table-light` now anchors `--bs-table-color` and `--bs-table-color-state` to `--brutal-text` so dark-mode table headers stay readable (thanks @AcTePuKc).

### Changed

- **Dependencies:** `golang.org/x/time` v0.15.0 → v0.16.0; `modernc.org/sqlite` v1.57.0 → v1.58.0 (SQLite 3.53.4 — includes the journal-rollback data-integrity fix). `golang.org/x/net` pin retained at v0.57.0.

### Documentation

- **Built-in theme palettes (#61):** new `docs/themes.md` documents the light/dark/midnight token→hex tables with visible swatches and the component contract; linked from the root README and `contrib/themes/README.md`.

## [1.6.0] - 2026-09-09

### Added

- **Responsive dashboard UX (#46):** collapsible sidebar rail, light/dark/midnight theme cycle, language control with autonyms, and mobile offcanvas nav polish (including close-button fix, #56).
- **Gated Settings page (#46):** `GET /settings` for allow-listed presentation preferences; API-token gate (or loopback-only when unbound to a token); browser path via Sync-style token modal → short-lived HttpOnly HMAC session cookie; ops detail without secret values.
- **Locales:** Bulgarian (`bg`) and Russian (`ru`, experimental) enabled by default with chart/settings keys; existing locales updated for Settings/UI strings.
- **Optional soft dashboard skin:** `contrib/themes/example-soft-dashboard.css` for `GGHSTATS_CUSTOM_CSS` (neo-brutalist `app.css` remains the default).

### Changed

- **Compact numbers live:** chart/number formatting reads the live SettingsManager snapshot so `CompactNumbers` takes effect after save without restart.

### Fixed

- **Settings token modal label:** primary button shows **Continue** for Settings (Sync keeps **Save & sync**).
- **Mobile sidebar close (#56):** header X closes the offcanvas; avoid Bootstrap `data-bs-dismiss` console error on `offcanvas-lg`.

## [1.5.2] - 2026-09-08

### Fixed

- **robots.txt does not disallow `traffic.json` (#52):** public `robots.txt` now emits `Disallow: /*/traffic.json` and `Disallow: /*/*/traffic.json` so token-gated chart JSON downloads are reported as blocked-by-robots rather than 401. The repo-page download link also carries `rel="nofollow"`.

## [1.5.1] - 2026-08-30

### Fixed

- **Featured showcase is not a report surface (#47):** `/featured`, `GET /api/v1/featured`, nav, and the sitemap `/featured` URL use the catalog (`FilterFeatured` / `FeaturedCount`) again. Report visibility still applies to traffic/dashboard routes only. A vitrine entry no longer needs a collected `repos` row.

## [1.5.0] - 2026-08-30

### Changed

- **Important for operators (fail-closed reporting):** after upgrading to **1.5.0**, existing SQLite rows migrate to `github_visibility=unknown` + `report_policy=inherit`. **Repositories stay hidden from the dashboard, APIs, exports, badges, and other report surfaces until the next sync** (startup sync when `GGHSTATS_SYNC_ON_STARTUP=true`, the scheduled interval, UI Sync, or `POST /api/v1/sync`). This is expected — **traffic history is not deleted**. After sync records `public`/`private` (or you run `gghstats repo report set OWNER/REPO include`), report-visible repos reappear. See [README — Upgrading to 1.5.0](README.md#upgrading-to-150) and [Report visibility](README.md#report-visibility).

### Added

- **Traffic freshness / coverage:** per-metric (`views` / `clones`) persisted fetch state and coverage bounds from the GitHub payload; statuses `fresh` / `delayed` / `missing` / `failed` / `never` on the repo page and traffic API; detail charts use `null` gaps for omitted days (explicit `0` stays confirmed zero); independent views/clones fetch. See `docs/plan-v1.5.0.md` (F-fresh).
- **Report visibility:** `repos.github_visibility` + `repos.report_policy` with precedence `exclude > include > inherit`; `GGHSTATS_REPORT_PRIVATE`; CLI `gghstats repo report ls/set`; report surfaces fail closed (indistinguishable 404). Collection (`GGHSTATS_INCLUDE_PRIVATE` / filter / pins) stays separate from reporting. See `docs/plan-v1.5.0.md` (V-vis).
- **Report inventory JSON (V-json):** `gghstats repo report ls --json` emits a JSON array of `{name,github_visibility,report_policy}`; optional `--visibility` / `--policy` filters for fail-closed post-upgrade scripting.
- **Chart gap legend (U-legend):** repo detail traffic charts show a localized note that chart gaps mean GitHub omitted the day and `0` is confirmed zero traffic.
- **Chart JSON download (X-chart):** repo page downloads chart-aligned clones/views JSON (`GET /{owner}/{repo}/traffic.json`); API dogfood via `GET …/traffic?dense=1` (or `download=1` for attachment). Default sparse traffic JSON unchanged. Download requires `x-api-token` only when `GGHSTATS_API_TOKEN` is set.

## [1.4.0] - 2026-08-29

### Added

- **Sitemap `/featured`:** when the Featured showcase is non-empty, `/sitemap.xml` includes the public `/featured` URL (same indexability rules as `/` and `/h2h`). Empty catalog unchanged.
- **Featured JSON dogfood:** `GET /api/v1/featured` lists showcase metadata (`sort`/`dir`/`q`/`page`/`per_page`, same as HTML). No traffic fields. Documented in SPEC §3.11 and `docs/api.md`.

### Changed

- **Unique cloners / viewers UX (U1):** index KPI cards and repo stats show uniques as the primary figure with clone/view **events** secondary; table columns use `Unique / clones` and `Unique / views`. Labels clarify GitHub daily-unique sums (not lifetime machines).

### Fixed

- **Locale-aware chart and stats numbers (#22):** Chart.js y-axis ticks and tooltips (index, repo, H2H) mirror `i18n.FormatCount` using the page locale and `GGHSTATS_COMPACT_NUMBERS`. The daily clone statistics panel formats floats with locale separators (`FormatFloat`) and ints via `FormatCount` instead of raw `strconv.FormatFloat`.
- **JSONL export filename UTC stamp (#23):** `Content-Disposition` uses `gghstats-export-YYYYMMDD-HHMM.jsonl` (UTC) instead of a fixed `gghstats-export.jsonl`.
- **Daily clone statistics help (#24):** each stat label exposes a native `title` tooltip (Option B) with definition + value interpretation in all five locales (`en`/`es`/`de`/`fr`/`pt-br`); keyboard-focusable via `tabindex` / `aria-label`.
- **Rank column header (#25):** repositories table header `index.col_clone_rank_share` is `Rank` / `Ranking` / `Rang` across locales (cell format unchanged).

## [1.3.0] - 2026-08-24

### Added

- **Index clone statistics + ranking + JSONL export:** `/` gains a selectable **Daily clone statistics** panel (mean, median, population variance, population standard deviation, minimum, maximum, nearest-rank P95) for total clones and unique cloners, a second **Unique** line on the Clones over time chart, a **`# - %`** column showing each repository's total-clone rank and share of the current filtered list, and an **Export JSONL** control that downloads each matching repository's summary, traffic history, referrers, paths, and stars. Statistics, ranking, and export honor the current search filter; the API response and SQLite schema are unchanged. Translations added across all five locales.

## [1.2.0] - 2026-08-22

### Added

- **Metric count formatting:** thousands separators (locale-aware) and an opt-in compact mode (`GGHSTATS_COMPACT_NUMBERS=true`) that renders star/view/clone counts as `1.2k` / `34.5k` / `1.1M` (base 1000) across the dashboard.
- **Featured showcase pagination + search + sort:** `/featured` now honors `page`, `per_page`, `q`, `sort`, and `dir` query params (same pattern as the index), with a search bar, an **Order / Name / Stars** sort toolbar, and top/bottom pagination bars. `FilterFeatured` does the filtering/ordering/paging in SQL (whitelisted sort columns, `LIMIT/OFFSET`) and returns the total match count.

### Changed

- **`GGHSTATS_COMPACT_NUMBERS`** env var documented in `contrib/gghstats.env.example` and the `gghstats.1` man page (ENVIRONMENT section).

### Fixed

- **Featured intro copy** rewording applied across all five locales (en/es/de/fr/pt-br).

## [1.1.0] - 2026-08-22

### Added

- **Catalog CLI** (`repo`, `featured`): `add`/`rm`/`ls` steward two local SQLite catalogs without a GitHub token. `repo add` unions a pin into the traffic set (`GGHSTATS_FILTER ∪ pins`); `featured add` curates editorial showcase entries that do not appear on `/`.
- **Pins + Featured schema** (migration **v6**): `pins` and `featured` tables; existing `repos` traffic rows unchanged.
- **Featured showcase page** (`/featured`): neo-brutalist grid of cards with upstream description, star count, fork badge, and GitHub link. Metadata (description/stars) refreshes on sync without traffic calls.
- **Sidebar `Featured` link**: shown only when the showcase is non-empty (hidden for empty catalog and in `GGHSTATS_API_ONLY`); i18n `nav.featured`/`meta.featured` for en/es/de/fr/pt-br.

## [1.0.1] - 2026-07-31

### Changed

- **Dependencies:** bump `modernc.org/sqlite` to **v1.55.0** (Dependabot #13).
- **Dependencies:** bump `github.com/prometheus/client_golang` to **v1.24.1**.
- **Dependencies:** restore explicit `golang.org/x/net` **v0.57.0** pin after Dependabot/`go mod tidy` (CI `make check-x-net-pin`).

### Docs

- **README:** refresh peer-comparison snapshot and maintenance notes for the 1.0 line.

## [1.0.0] - 2026-07-26

### Changed

- **Stable default SQLite path:** the binary default is now platform-appropriate:
  Linux / FreeBSD / OpenBSD `~/.config/gghstats/gghstats.db` (XDG via `os.UserConfigDir()`),
  macOS `~/Library/Application Support/gghstats/gghstats.db`.
  Falls back to `./data/gghstats.db` when `HOME` or `os.UserConfigDir()` is unavailable.
  `GGHSTATS_DB` / `--db` always wins. Parent directories are created automatically.
  **Upgrade:** if you used the old unset default (`./data/gghstats.db`), set `GGHSTATS_DB` to that path or move the file into the new platform directory.
- **Access logs:** include effective client `ip` (same `clientIP` + `GGHSTATS_TRUSTED_PROXIES` rules as rate limit / whitelist). Behind a reverse proxy with trusted peers set, logs show the public client address from `X-Forwarded-For` / `X-Real-IP` instead of only the proxy peer.

### Fixed

- **Alerts `dash` URL:** link to HTML repo page `/{owner}/{repo}` (matches UI/sitemap). Was wrongly `{PUBLIC_URL}/repo/...` → 404.

### Stable

- **SPEC freeze:** documented API surface (routes, JSON fields, CLI data ops, Prometheus metrics, env vars) is frozen for the 1.x line. Additive fields allowed in minor releases; breaking changes require a major bump (2.0).

## [0.11.0] - 2026-07-23

### Added

- **API-only mode (API1):** `GGHSTATS_API_ONLY=true` skips the HTML dashboard and SEO routes (`/robots.txt`, `/sitemap.xml`); JSON API, healthz, badges, and metrics still work as configured.
- **Dogfood JSON (API2):** additive routes for external UIs — extend `GET /api/repos` with `sort`/`dir`/`q`/`page`/`per_page`; `GET /api/v1/repos/{owner}/{repo}` (summary + momentum); `.../stars`; `.../popular`; `GET /api/v1/h2h`; `GET /api/v1/charts/index-clones`.
- **API consumer guide:** [docs/api.md](docs/api.md) — auth, CORS, curl/JSON examples, dogfood map (index / repo / H2H), TypeScript sketch.
- **CORS (API3):** `GGHSTATS_CORS_ORIGINS` (comma list; empty = `*` for compat). Startup warn when API-only + open CORS (`*`) — do not embed the API token in a public SPA.
- **CSP (SEC3):** default `Content-Security-Policy-Report-Only` baseline; `GGHSTATS_CSP=enforce` when `GGHSTATS_HEAD_HTML` is empty (otherwise warn and stay report-only).
- **Dogfood contract test (API5):** `TestDogfoodContract_APIOnly` rebuilds index + repo + H2H via documented endpoints under API-only.
- **API tests:** handler coverage for dogfood routes (auth, 400/404, pagination, H2H snake_case); startup warn tests for API-only+open CORS and CSP enforce+HeadHTML.
- **H2H JSON:** `h2h.Result` / related structs use snake_case JSON tags for API responses.

### Changed

- **SPEC / README / man / env.example:** document API-only, new routes, CORS, CSP; ROADMAP and `docs/plan-v0.11.x.md` updated (SEC1/SEC2 remain in **0.10.2**; webhooks/leaderboard deferred).
- **SYNC+:** post-sync referrer/path delta updates are date-scoped (`UpdateDeltasSince` with one-day lookback) instead of full-table every cycle.
- **PATH:** confirm 0.10 soft-land closed; binary default remains `./data/gghstats.db` until v1.0.0 XDG/platform default.
- **`--open` / `GGHSTATS_OPEN_BROWSER`:** under `GGHSTATS_API_ONLY`, open `/api/v1/healthz` instead of `/` (no HTML dashboard).
- **docs/api.md CORS:** document allow-list behavior when the request has no `Origin` (first configured origin).

## [0.10.2] - 2026-07-22

### Security

- **Trusted proxies (SEC1):** `GGHSTATS_TRUSTED_PROXIES` now gates trust of `X-Forwarded-For` / `X-Real-IP`; when the list is empty (default), gghstats ignores those headers and uses the TCP peer for rate limiting and IP whitelist decisions. `gghstats serve` warns at startup when rate limiting or IP whitelist is active without trusted proxies configured.
- **HTTP server timeouts (SEC2):** `http.Server` now sets `ReadHeaderTimeout=10s`, `ReadTimeout=30s`, `WriteTimeout=60s`, and `IdleTimeout=120s`.
- **deps:** bump pinned `golang.org/x/net` `v0.55.0` → `v0.57.0` (GO-2026-5942 / CVE-2026-46600 SVCB/HTTPS RR panic in `dns/dnsmessage`; also pulls newer transitive `x/sys`).
- **Release bar:** statement coverage must be **≥ 80%** (`make cover`); enforced by `make release-check` and CI (SPEC §6.1).

### Changed

- **Breaking:** unconditional trust of `X-Forwarded-For` / `X-Real-IP` has been removed. Deployments behind a reverse proxy must set `GGHSTATS_TRUSTED_PROXIES` to the proxy IP or CIDR so rate limiting and IP whitelist see the real client.
- **Docs:** README, sample env, man page, SPEC, and release plans now explain the trusted-proxy problem, operator setup situations, and the new timeout defaults.
- **README:** remove inactive Go Report Card badge.

## [0.10.1] - 2026-07-18

### Added

- **Star growth milestones (A2+):** `GGHSTATS_ALERT_RULES` entries with `metric=stars` and `milestones:[100,500]` fire once per threshold after a successful sync (`repos.stars`); debounce key per rung via SQLite `alert_debounce` (SPEC §8.3).
- **SMTP alert sink (A2+sink):** `type=smtp` in `GGHSTATS_ALERT_SINKS` (host/port/user/password/to via `*_env`; STARTTLS on 587, optional `use_tls` for implicit TLS); `gghstats alert test --sink smtp` (SPEC §8.5; pattern from groot email notifier).

### Changed

- **deps:** `modernc.org/sqlite` 1.53.0 → 1.54.0 (keep `golang.org/x/net v0.55.0` pin).
- **docs:** drop star-history.com chart (token wall); expand related-tools cross-links (pgwd, kzero, groot); move thin leaderboard stretch to 0.11.x.

## [0.10.0] - 2026-07-17

### Added

- **Incremental star history sync:** persist `last_seen_star_count` / `last_starred_at` on `repos`; skip stargazer pagination when the count is unchanged; fetch only new stars when it grows; full rebuild if the count drops. Documents why in SPEC §4.7 and README sync notes.
- **docs/plan-v0.10.x:** band checklist only (what to implement); alert **product rules** in **SPEC §8** (target behavior).
- **SPEC §8:** traffic + **ops/sync-health** alerts (failure counts, levels warn/crit); sinks **slack / webhook / loki**; milestones/SMTP as 0.10.1+.
- **Alert sinks (`internal/alert`):** Slack Incoming Webhook, generic webhook (discord/teams/generic), Loki push — pgwd-style HTTP retry + Sender fan-out; `GGHSTATS_ALERTS_ENABLED` / `GGHSTATS_ALERT_SINKS` validated at serve startup (fail closed).
- **`gghstats alert test`:** synthetic smoke-test to configured sinks (`--kind traffic|ops`, `--sink` filter); exit **4** on delivery failure (SPEC §8.8). Does not require `ALERTS_ENABLED`.
- **Traffic alert rules:** parse `GGHSTATS_ALERT_RULES`; evaluate after successful sync (`Coordinator.SetAfterSync`); absolute/floor/WoW/lifetime + debounce (`once_per_utc_day` / `once`) via SQLite `alert_debounce`.
- **Ops alert rules:** `repo_fetch_failed`, `sync_failed` (consecutive), `rate_limit`, `github_unreachable` with warn/crit levels; sync `RunResult` feeds post-sync evaluation. Star milestones still A2+.
- **SPEC §8.8:** `gghstats alert test` smoke-test contract (before real rules; family: pgwd `-force-notification`, groot/kzero `notify test`).

### Changed

- **gocyclo:** split `metricValue` / `CanonicalText` helpers; share sync star-history HTTP fixtures so `make security` stays under `-over 15`.
- **getPaginatedCtx:** drop redundant `*[]Star` type assert; always unmarshal into `dest`.
- **HTTP access log:** `http` slog level by status (Info below 400, Warn 4xx, Error 5xx).
- **docs/plan-v0.10.x:** mark QW leftovers done.
- **README:** Data directory soft-land (recommended absolute paths per platform; binary default still `./data/gghstats.db` until v1.0 XDG — short XDG Base Directory note); Opt-in alerts operator section + env table rows; Features bullets for alerts and demo (collector/update-check off).
- **contrib:** path notes in `gghstats.env.example`, systemd + launchd docs, man `GGHSTATS_DB`.
- **docs/plan-v0.10.x:** mark A2 + PATH docs done.
- **serveHTTP:** wait on `context` (`signal.NotifyContext` in `runServe`) instead of raw `signal.Notify`; ListenAndServe failures return an error instead of `os.Exit(1)` from a goroutine.
- **Serve env booleans:** `loadServeConfig` / metrics flags use `envBool` (`1`/`true`/`yes`/`on` and `0`/`false`/`no`/`off`), including `GGHSTATS_INCLUDE_PRIVATE`, collector, badge public, and metrics toggles.
- **`gghstats --help`:** document missing serve env vars (`SYNC_WORKERS`, `INCLUDE_PRIVATE`, badge cache, collector/update-check, whitelist, rate limit, locales).
- **README env table:** add `GGHSTATS_SYNC_WORKERS` and `GGHSTATS_DEMO`.
- **SPEC §5:** document `fetch`, `report`, and `export` alongside backup/restore.
- **README comparison table:** expand vs ghstats, git-clone-stats, gh-tracker, and GitHub Traffic; more operator-facing rows (maintenance, CLI, badges, i18n, metrics breadth, ops manifests); ToC link under Features.
- **README Features:** add missing product capabilities with short “what it solves” blurbs (history >14d, sync, momentum, badges, themes, Prometheus, rate limit/whitelist, packaging).
- **ROADMAP / band plans:** post-0.9 park of filtered leftover QW and sync notes into [plan-v0.10.x.md](docs/plan-v0.10.x.md); dogfood contract + CORS warn into [plan-v0.11.x.md](docs/plan-v0.11.x.md); Line A / “next” text updated after 0.9 ship.
- **storeStarHistory:** sort GitHub’s newest-first stargazer list ascending before writing daily cumulative totals.

### Fixed

- **CHANGELOG:** add missing `[0.7.10]` and `[0.7.6]` sections so footer compare links are not orphaned.

## [0.9.0] - 2026-07-12

### Added

- **Repo page trends:** clone momentum (7d / 30d) on the repository detail page, reusing `internal/h2h` (`Momentum7d` / `Momentum30d`) with the same percent formatting as H2H.
- **`gghstats backup` / `gghstats restore`:** snapshot SQLite with `VACUUM INTO` (`--output`); restore by file copy (`--input` onto `--db` / `GGHSTATS_DB`). Stop `serve` before restore if the DB is in use.
- **Demo mode:** `gghstats serve --demo` / `GGHSTATS_DEMO=true` seeds sample repos (`demo/alpha|beta|gamma`) when the DB is empty; no GitHub token, sync, or update check.
- **Security headers baseline:** `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy` on all HTTP responses.
- **SRI** for Chart.js 4.4.1, Luxon 3.5.0, and chartjs-adapter-luxon 1.3.1 (pinned unpkg URLs + `integrity`).
- **Access logs:** `http` slog lines include `status`.
- **README comparison table** vs niche peers; **`internal/collector/README.md`** documents opt-in telemetry.
- **ROADMAP.md** and **SPEC.md:** product direction and normative HTTP API / sync contracts (aligned with worker pool and GitHub retries).
- **docs/plan-v0.9.x.md**, **plan-v0.10.x.md**, **plan-v0.11.x.md**, **plan-v1.0.0.md:** scoped band plans (exit criteria + checklists).
- **docs/README.md:** index for band plans and VHS terminal demo.
- **docs/demo.tape** / **docs/demo.gif:** Charm VHS CLI walkthrough (embedded in README Demo).

### Changed

- **Container runtime:** switch from Alpine 3.24 to **`gcr.io/distroless/static-debian13:nonroot`** (`Dockerfile` + `Dockerfile.release`, same pattern as groot). Builder uses `golang:1.26.5-bookworm` with `CGO_ENABLED=0`. Default in-image `GGHSTATS_DB=/data/gghstats.db`.
- **ROADMAP.md / docs/plan-v0.11.x.md:** 0.11.x primary goal is **API-only mode** + JSON dogfood (Line D); webhooks moved to stretch / 1.1+. Name stays gghstats.
- **ROADMAP.md:** release bands to 1.x with links to per-band plans under `docs/`; priority lines A–D.
- **README Database / sync notes:** document worker pool and GitHub client retries (was still describing serial sync and no backoff).
- **docs/plan-v0.9.x.md:** band checklist complete (trends, backup, demo, comparison, quick wins).

### Fixed

- **CHANGELOG compare link:** `[Unreleased]` pointed at `v0.8.1...HEAD` (was still `v0.8.0...HEAD` during the 0.9 cycle).

## [0.8.1] - 2026-07-09

### Fixed

- **Go toolchain:** Bump `go.mod` and Dockerfile to **1.26.5** (was `go.mod` 1.26.4 / image `golang:1.26.4-alpine`). Fixes **GO-2026-4970** (High, stdlib; `make docker-scan`) and **GO-2026-5856** (`crypto/tls` ECH privacy leak; `govulncheck` in CI).

## [0.8.0] - 2026-06-26

### Added

- **`data-gghstats-role` semantic HTML attributes:** stable DOM anchors (`sidebar`, `header`, `content`, `footer`, `kpi-card`, `kpi-value`, `stat-card`, `stat-value`, `repo-title`, `fork-label`, `chart-card`, `error-panel`, `error-code`, `nav`) added to dashboard templates. CustomCSS (`GGHSTATS_CUSTOM_CSS`) can target these without depending on Bootstrap utility classes that change between major versions.
- **`gghstats_rate_limited_requests_total{status}`:** counter of rate-limiter outcomes (`allowed` | `blocked`). Helps operators tune `GGHSTATS_RATE_LIMIT_*` and alert on systematic 429s from misconfigured proxies.
- **`gghstats_whitelist_requests_total{status}`:** counter of whitelist decisions (`allowed` | `blocked`). Surfaces whether `GGHSTATS_WHITELIST` is blocking legitimate traffic or silently allowing everything.
- **`gghstats_badge_requests_total{status}` + `gghstats_badge_duration_seconds{status}`:** per-badge-outcome counter and latency histogram (`ok`, `not_found`, `error`, `unauthorized`, `bad_request`). Previously badge requests were only visible in the generic HTTP metrics.
- **Cosign keyless signing:** checksums.txt and container images (`ghcr.io/hrodrig/gghstats:vX.Y.Z`) signed via Sigstore OIDC. Verify with `cosign verify-blob --certificate-identity ... --certificate-oidc-issuer ... checksums.txt`.
- **SBOM (SPDX + CycloneDX):** source-level software bill of materials per release (`gghstats_vX.Y.Z_sbom.spdx.json` + `.cyclonedx.json`). Generated via syft, attached to every GitHub release.

### Changed

- **HTTP transport (GitHub client):** set explicit `MaxIdleConnsPerHost=4`, `MaxIdleConns=16`, `IdleConnTimeout=90s` on the `http.Transport`. Avoids redundant TLS handshakes when 4 sync workers hit `api.github.com` in parallel.
- **SQLite connection pool:** `db.SetMaxOpenConns(4)`, `db.SetMaxIdleConns(2)`, `db.SetConnMaxIdleTime(5m)`. Prevents unbounded pool growth under HTTP bursts while keeping WAL's reader parallelism.
- **SQLite PRAGMA `synchronous=NORMAL`:** add `_pragma=synchronous(NORMAL)` to the DSN. Trades a small crash-safety window (last few transactions can roll back on power loss) for ~2x faster WAL writes; safe for a single-host self-hosted dashboard.

### Fixed

- **SQLite DSN:** switched to `_pragma=...` for all PRAGMAs (`busy_timeout`, `journal_mode`, `synchronous`). The legacy `_busy_timeout=5000` parameter in `modernc.org/sqlite` was silently ignored — the busy timeout was 0 in practice, exposing sync writes to `SQLITE_BUSY` under contention. The 5s wait now actually applies.

### Added

- **`gghstats_github_rate_limit_reset_seconds{resource}`:** gauge populated from the GitHub `X-RateLimit-Reset` header. Lets dashboards plot "minutes until rate-limit reset" via `time() - metric`.
- **`gghstats_sync_repos_processed_total{status}`:** counter of repositories processed per sync cycle, by outcome (`success` = all steps OK, `error` = at least one step failed). Independent of `gghstats_sync_errors_total{kind}` (per-step classifier).

## [0.7.13] - 2026-06-26

### Added

- **`--sync-workers` / `GGHSTATS_SYNC_WORKERS`:** configurable worker pool size for the sync cycle (default 4). Concurrency between repositories keeps large accounts within the GitHub REST rate budget while remaining well below the secondary rate limit.
- **`gghstats_sync_errors_total{kind}`:** Prometheus counter that classifies sync failures by step (`worker`, `repo_meta`, `open_prs`, `views`, `clones`, `referrers`, `paths`, `stargazers`). Useful for dashboards in `gghstats-selfhosted`.
- **Exponential-backoff retries with full jitter:** GitHub API calls retry on HTTP 429, 403 (rate-limited), 5xx, and network errors. Honors `X-RateLimit-Reset` when the API advertises a near-future reset. Default 4 attempts, 1s base, 60s cap. Disable with `client.SetRetry(github.RetryConfig{})`.

### Changed

- **Sync loop is now concurrent:** `internal/sync.Run` dispatches repos through a bounded worker pool instead of serial `for`. Existing single-repo `fetch` command is unchanged.
- **SQLite DSN:** added `_busy_timeout=5000` so brief lock contention during sync writes surfaces as a wait rather than `SQLITE_BUSY`.

### Fixed

- **Large-account sync time:** sync now scales with `min(repos, workers)` HTTP round-trips instead of `repos * 7` sequential requests, removing the silent Secondary Rate Limit cliff for accounts with 200+ repositories.

## [0.7.11] - 2026-06-25

### Added

- **Head HTML injection (`GGHSTATS_HEAD_HTML`):** arbitrary HTML injected just before `</head>` on every dashboard page. Enables first-party analytics, extra CSS, meta tags, etc., without modifying templates.
- **Reverse proxy rules (`GGHSTATS_REVERSE_PROXY_RULES`):** JSON array of `{local, url, headers}` mappings that mount reverse proxies on the same HTTP server. Each rule serves a local path prefix from a remote backend, bypassing CSP and mixed-content issues.
- **Anonymous usage collector** (`internal/collector/`): opt-in telemetry package (disabled by default). Collects anonymous feature-flag hashes on startup (no credentials, paths, or repo names). Set `GGHSTATS_ENABLE_COLLECTOR=true` to enable.
- **Update check (`GGHSTATS_ENABLE_UPDATE_CHECK`):** checks GitHub API for newer gghstats releases on startup; logs a warning when a newer version is found. Enabled by default; set `false` to disable.

### Changed

- **`kikolog.go` → `logformat.go`:** renamed internal log handler from `kikoHandler`/`NewKikoLogHandler` to `formatHandler`/`NewFormatLogHandler`; app name moved to `version.AppName`.
- **`PublicMiddlewareSkip()`:** now accepts `[]ReverseProxyRule` and derives proxy prefix exemptions dynamically instead of hardcoding `/kiko/`. Without this, any `local` path other than `/kiko/` would be blocked by rate-limit or whitelist middleware.
- **Log format:** cleaned up to consistently use ` - ` separators (e.g. `gghstats - INFO - message`) without padding artifacts.

### Fixed

- **Reverse-proxy middleware exemption:** `/kiko/` was hardcoded in `PublicMiddlewareSkip`; any rule with a different `local` path got rate-limited or whitelist-blocked. Now all configured `ReverseProxyRule.Local` paths are dynamically added to the skip list.
- **ModifyResponse CSP stripping:** verified for `.css`, `.gif`, and `.js` content types; large body streaming and upstream timeout tested.

### Security

- **Reverse proxy CSP sanitisation:** backend `Content-Security-Policy` headers are stripped from proxied responses, preventing the upstream analytics backend from controlling the dashboard's CSP.

## [0.7.10] - 2026-06-25

### Fixed

- **Whitelist + sync:** release tag for whitelist/sync interaction fix (see `v0.7.10`).

## [0.7.9] - 2026-06-16

### Added

- **`gghstats --print-sample-config`** — writes annotated env template to stdout (same as `contrib/gghstats.env.example`); documented in README.

### Fixed

- **Docker image build:** whitelist **`contrib/`** in `.dockerignore` for embedded sample env template.

## [0.7.8] - 2026-06-15

### Fixed

- **README badge embeds:** exempt `/api/v1/badge/*` from per-IP rate limiting and IP whitelist (with `/metrics` and `/api/v1/healthz`). Fixes broken `![…](badge)` images when `GGHSTATS_WHITELIST_PATHS` includes `/api/` or GitHub/camo proxies share one client IP bucket.

### Changed

- **Docs:** sync README version badge and install examples to **0.7.8**; note badge routes in middleware section; man page and env examples.
- **Docker release image:** Alpine **3.24** in `Dockerfile.release` (aligned with local `Dockerfile`).

## [0.7.7] - 2026-06-14

### Added

- **IP whitelist:** restrict access by client IP/CIDR with `GGHSTATS_WHITELIST` and `GGHSTATS_WHITELIST_PATHS`. Non-matching IPs receive 403. Scoped to specific paths (e.g. protect only `/api/`) or all routes. Exempts `/metrics` and `/api/v1/healthz`.

### Security

- **Query parameter sanitization:** `sort` and `dir` parameters in `parseIndexQueryParams` are now validated against a whitelist of known values. Invalid values fall back to safe defaults (`total_clones` / `desc`). The store layer already enforced this; server-side validation adds defence in depth.

### Changed

- **Docs:** clarify `/metrics` is public by default and should be protected at the network edge.
- **Docs:** add middleware chain order to rate limiting section.
- Bump **`modernc.org/sqlite`** from 1.51.0 to 1.52.0 (SQLite 3.53.2; Dependabot #8).

## [0.7.6] - 2026-06-14

### Added

- **IP whitelist** initial release (`GGHSTATS_WHITELIST` / `GGHSTATS_WHITELIST_PATHS`); refined in later 0.7.x notes.

## [0.7.5] - 2026-06-14

### Added

- **`scripts/install.sh`:** one-liner install from GitHub releases (`curl -fsSL https://raw.githubusercontent.com/hrodrig/gghstats/main/scripts/install.sh | sh`).
- **Per-IP rate limiting:** protects the HTTP server from abuse with a configurable token-bucket middleware. Enabled by default (120 req/min, burst 20). Skipped for `/metrics` and `/api/v1/healthz`. Configure via `GGHSTATS_RATE_LIMIT_*` env vars; set `GGHSTATS_RATE_LIMIT_ENABLED=false` to disable.

### Security

- Rate limiting mitigates M7 from the professionalism audit (no protection on `POST /api/v1/sync`).

## [0.7.4] - 2026-06-10

### Added

- HTML **`<link rel="canonical">`** and **`<meta name="description">`** on dashboard pages (uses **`GGHSTATS_PUBLIC_URL`** when set). Index canonical is `/` without `lang` / sort / pagination; **404** pages get **`noindex`**.

### Changed

- **GoReleaser:** `nfpms.builds` → `nfpms.ids` (removes deprecation warning).
- Go toolchain **1.26.4** (Docker builder `golang:1.26.4-alpine`).

### Security

- Go **1.26.4**: **CVE-2026-42504** (`mime` encoded-word DoS, via Prometheus `expfmt`) and **CVE-2026-27145** (`crypto/x509` hostname verification); rebuild required.

## [0.7.3] - 2026-05-29

### Added

- **`GET /robots.txt`** and **`GET /sitemap.xml`**: per-deployment SEO (uses **`GGHSTATS_PUBLIC_URL`** when set; localhost gets `Disallow: /` and an empty sitemap).

### Changed

- Bump pinned **`golang.org/x/net`** to **v0.55.0** (transitive **`x/crypto`**; Snyk noise reduction).

### Fixed

- H2H **Compare** button uses the same orange CTA style as **Search** in light mode (`app-repo-search-submit`).

## [0.7.2] - 2026-05-29

### Changed

- Bump **`modernc.org/sqlite`** to **v1.51.0** (Dependabot; manual merge — not PR #5).

### Security

- Keep explicit **`golang.org/x/net v0.45.0`** pin (Snyk / 0.7.1 fix). Dependabot PR #5 would have dropped the pin and resolved **v0.43.0** via Prometheus; do not merge bot sqlite-only bumps without re-adding **`x/net`**.

## [0.7.1] - 2026-05-25

### Security

- Bump transitive **`golang.org/x/net`** to **v0.45.0** (HTTP/2 infinite-loop fix; via Prometheus client).
- Bump transitive **`golang.org/x/sys`** to **v0.44.0** (Windows `NewNTUnicodeString` overflow fix; via `modernc.org/sqlite`).

### Changed

- **FreeBSD port:** replace incorrect **`NO_ARCH=yes`** with **`ONLY_FOR_ARCHS= amd64 aarch64`** (matches GoReleaser **`freebsd`** amd64/arm64 tarballs; same pattern as pgwd).
- **`make release-check`:** always runs **`docker-scan`** (same as pgwd); removed opt-in **`STRICT_RELEASE=1`** gate.

## [0.7.0] - 2026-05-24

### Added

- **FreeBSD:** `contrib/freebsd/` port (Makefile, pkg-plist, `rc.d/gghstats`, README developer guide, PORT-RELEASE); GoReleaser **`freebsd`** archives; **`gmake dist-freebsd`** / **`gmake port-freebsd-sync`** (GNU make; BSD `make` for `/usr/ports` only).
- **OpenBSD:** `contrib/openbsd/` (rc.d, `gghstats-serve`, `port/` with `files/` + PLIST, README, PORT-RELEASE); GoReleaser **`openbsd`** archives; **`gmake dist-openbsd`** / **`gmake port-openbsd-sync`** (`OPENBSD_ARCH` default `amd64`). Port installs **`gghstats-serve`** required by rc.d.
- **`contrib/BSD-PORTS-STEP-BY-STEP.md`:** end-to-end guide (tarball → port → install) for FreeBSD and OpenBSD newcomers.
- **AGENTS.md:** man page sync checklist before release (keep `contrib/man/man1/gghstats.1` aligned with `VERSION` and env/CLI).
- **`.deb`/`.rpm` maintainer scripts:** `contrib/deb/prerm.sh` (stop/disable `gghstats.service` on remove) and `contrib/deb/postrm.sh` (remove `/etc/gghstats` on **purge**; SQLite under `/var/lib/gghstats` is kept).
- **systemd (Linux):** `contrib/systemd/gghstats.service`, `contrib/gghstats.env.example` → `/etc/gghstats/gghstats.env`, and [contrib/systemd/README.md](contrib/systemd/README.md). **.deb/.rpm** install the unit to `/lib/systemd/system/`.
- **macOS (launchd):** `contrib/launchd/` — wrapper script, LaunchAgent plist template, and README for always-on local use.
- **CLI local UX:** `gghstats run` (alias for `serve`); **`--open`** and **`GGHSTATS_OPEN_BROWSER`** open the default browser when the dashboard is ready.
- **README Install:** package-manager table, separate **Build** section, **Always-on (macOS)**, and **Debian / Ubuntu** + **AlmaLinux / Fedora / RHEL** install notes.
- **README demo:** side-by-side screenshots — GitHub Traffic (14 days) vs gghstats historical SQLite charts; ecosystem links to **pgwd** / **pgwd-selfhosted**.
- **Docs:** Install/Quick start = quick commands only; **systemd**, Debian/RHEL package setup, and deployment guides moved to **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** (`run/standalone/linux/`, `run/docker-compose/`, `run/common/`).
- **Alpine (OpenRC):** `contrib/openrc/gghstats.initd` and README; linux release tarballs include `share/openrc/gghstats.initd`.
- **Platform tests:** Ansible support for **Alpine** (`platform_vars/alpine.yml`, OpenRC in `gghstats_daemon` / uninstall); unified **`gghstats_package_source`** docs (`local` / `auto` / `release`).

### Changed

- **Default bind address:** `gghstats serve` listens on **`127.0.0.1`** (localhost only) instead of `0.0.0.0`. Set **`GGHSTATS_HOST=0.0.0.0`** if you need LAN access without a reverse proxy. Docker Compose in this repo and **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** still set `GGHSTATS_HOST=0.0.0.0` for containers.

## [0.6.4] - 2026-05-21

### Added

- **Sidebar sync status i18n:** localized “no sync yet” / last sync messages in all enabled locales.
- **Homebrew:** official tap [`hrodrig/homebrew-gghstats`](https://github.com/hrodrig/homebrew-gghstats) — `brew install hrodrig/gghstats/gghstats`; cask updated automatically on each release.
- **Linux packages:** `.deb` and `.rpm` via GoReleaser `nfpms`; `contrib/man/man1/gghstats.1` and `make install-man`.
- **README quick start:** Homebrew, local binary download, and one-line `docker run`.

### Changed

- **H2H score subline:** only the leading repo shows a margin line (`lead_margin`); ties or small deltas show the interval label only.
- **Release workflow:** publishes Homebrew cask updates to the tap repo on each tagged release.

## [0.6.3] - 2026-05-21

### Fixed

- **German (de) UI:** complete pass on leftover English — H2H title **Direktvergleich (H2H)**, **Repositorien** labels, footer **Motor**, chart legend **Eindeutig**, embed **Badge einbetten**, and related copy (formulas in the score help remain English, same as other locales).

### Added

- **`internal/i18n` tests:** locale resolution, env helpers, and H2H localization helpers — statement coverage back above **86%** project-wide (`make cover`).

## [0.6.2] - 2026-05-21

### Added

- **UI locales:** French (`fr`) and Brazilian Portuguese (`pt-br`); sidebar **EN | ES | DE | FR | PT** when enabled.
- Default **`GGHSTATS_ENABLED_LOCALES`:** `en,es,de,fr,pt-br`.

## [0.6.1] - 2026-05-21

### Fixed

- **Locale cookie:** set `Secure` on `gghstats_locale` (CodeQL `go/cookie-secure-not-set` / alert #5).
- **Server:** shared `requestScheme()` for HTTPS detection (`TLS` / `X-Forwarded-Proto`), reused by badge base URL logic.

## [0.6.0] - 2026-05-20

### Added

- **Web UI i18n:** English (default), Spanish, and German via JSON locales under `internal/i18n/locales/`.
- **Language selector** in the sidebar (EN | ES | DE); preference stored in cookie `gghstats_locale` (theme stays in `localStorage`).
- **Locale resolution:** `?lang=` → cookie → `Accept-Language` → `GGHSTATS_DEFAULT_LOCALE`.
- **`GGHSTATS_ENABLED_LOCALES`** and **`GGHSTATS_DEFAULT_LOCALE`** environment variables.
- **README:** [Web UI languages (i18n)](README.md#web-ui-languages-i18n) — operator examples and a step-by-step guide to add a locale (e.g. `pt-br`).

### Changed

- **H2H** metric labels, suggestions, and chart titles are localized with the rest of the UI.
- **Chart legends** (Unique / Count, index clones series) and repo chart titles follow the active locale via server + `window.gghstatsI18n`.
- **H2H help formulas** (`share_A`, `score_A`, …) stay in English in all locales; surrounding paragraphs are translated.

## [0.5.2] - 2026-05-20

### Fixed

- **H2H momentum chart:** pad the daily calendar from the clone fetch start so repos with sparse traffic (recent spike only) still get a rolling momentum series; align chart card heights across clones, views, and momentum.

### Changed

- **H2H momentum chart:** dual Y-axes when scales differ (e.g. large positive vs negative %); always use separate axes on the momentum chart.
- **H2H copy:** document that very high momentum % (prior window near zero + recent spike) is expected, not a calculation error.

## [0.5.0] - 2026-05-19

### Added

- **Head to Head (H2H):** compare two repositories at `/h2h` with weighted share scores (7d / 30d / all time), metrics table, Chart.js charts, and an in-page explanation of how scores are calculated.
- **`GGHSTATS_SYNC_ON_STARTUP`:** set `false` (or `0` / `no` / `off`) to skip the blocking full sync when the process starts; default `true`. Scheduled sync and manual `POST /api/v1/sync` are unchanged.

### Changed

- **Repository detail:** chart card headers, legends, tooltips, and canvas labels include the repository name (e.g. `Clones - owner/repo`).

## [0.4.0] - 2026-05-18

### Added

- **Prometheus domain metrics** on `GET /metrics`: `gghstats_repos_total`, `gghstats_db_size_bytes`, `gghstats_last_sync_timestamp_seconds`, `gghstats_sync_duration_seconds`, `gghstats_github_api_requests_total`, `gghstats_github_rate_limit_remaining`. Refreshed on scrape and after each successful sync.
- **Optional per-repo gauges** (`GGHSTATS_METRICS_PER_REPO=true`): `gghstats_repo_stars`, `_forks`, `_clones`, `_views`, `_clones_1d`, `_clones_7d`, `_clones_30d` (aligned with dashboard windows).

## [0.3.2] - 2026-05-17

### Fixed

- **`clones_1d` / index (1d) column:** use the latest UTC day with clone data among **today and yesterday** instead of **today only**. GitHub traffic often omits the current UTC bucket until later, which made **(1d)** show `0` despite activity in **(7d)** / **(30d)**.
- **Sync:** persist traffic dates with explicit **UTC** when upserting daily views/clones.

## [0.3.1] - 2026-05-17

### Changed

- **Embed badge:** Markdown snippet and live preview link to the repository page (clickable badge), consistent with the README badge pattern.

## [0.3.0] - 2026-05-16

### Added

- **Badges (shields-style SVG):** `GET /api/v1/badge/{owner}/{repo}` with `metric` (`clones`, `clones_30d`, `views`, `stars`), optional `.svg` suffix, `Cache-Control`, and public-by-default auth (`GGHSTATS_BADGE_PUBLIC=false` requires `x-api-token`). Repo detail page: **Embed badge** block with preview and **Copy** Markdown. README **Acknowledgments** credit [git-clone-stats](https://github.com/taylorwilsdon/git-clone-stats) for the badge embed pattern.
- **Traffic time series API:** `GET /api/v1/repos/{owner}/{repo}/traffic?days=30` (same auth as `/api/repos`) returns daily `clones` and `views` rows (`date`, `count`, `uniques`). `days=0` returns all stored history; default `days` is 30 (UTC calendar window).
- **Manual sync:** `POST /api/v1/sync` and `GET /api/v1/sync` (same auth as `/api/repos`) trigger or inspect a background GitHub sync; only one run at a time (scheduler skips if busy). Optional `?repo=owner/name` syncs a single repository. Sidebar **Sync all** / **Sync this repo** when `GGHSTATS_API_TOKEN` is set (token via modal, stored in browser sessionStorage).

### Changed

- **README:** live **gghstats** clone badge for `hrodrig/gghstats` (served from the [public demo](https://gghstats.hermesrodriguez.com); requires demo on **≥ 0.3.0** with the repo synced).
- **Web index (`/`):** table columns reordered to **Name | Stars | Forks | Views | Clones | (1d) | (7d) | (30d)**. Clone windows **(1d)** (today UTC) and **(7d)** (last 7 calendar days) are new; **(30d)** keeps the same 30-day sum as before. All three windows are sortable.
- **`GET /api/repos`:** `clones_1d` and `clones_7d` on each repo summary (same UTC window semantics as the index).

## [0.2.1] - 2026-05-17

### Changed

- Bump **modernc.org/sqlite** from v1.47.0 to v1.50.1 (bundled SQLite **3.53.x**), with upstream fixes for pre-update hooks, `Deserialize`, allocator ownership, `Exec` with `RETURNING`, VFS reads, and related hardening (see [modernc.org/sqlite changelog](https://gitlab.com/cznic/sqlite/-/blob/master/CHANGELOG.md)).

## [0.2.0] - 2026-05-16

### Added

- **Optional custom UI theme:** **`GGHSTATS_CUSTOM_CSS`** — path to a regular `.css` file on disk for operators who want a **simpler or custom look** than the default neo-brutalist UI; served at **`GET /theme/custom.css`** and linked **after** `app.css`. Invalid paths log a warning. **Official example gallery:** five starters under [`contrib/themes/`](contrib/themes/README.md) (including a **Bootstrap-plain** look and documentation screenshot).

## [0.1.7] - 2026-05-16

### Added

- **Web index (`/`):** **Clones (30d)** column — sum of daily clone counts from GitHub traffic for the last 30 calendar days (UTC); days without a row count as 0. Sortable; default index sort remains **total clones descending**.

## [0.1.6] - 2026-05-11

### Changed

- Go toolchain **1.26.3** (stdlib fixes reported by vulnerability scanners for 1.26.2); Docker builder `golang:1.26.3-alpine`.
- Docker runtime images (`Dockerfile`, `Dockerfile.release`): **Alpine 3.22** with `apk upgrade` for patched base packages (including Busybox) vs prior 3.21.
- **`Dockerfile` builder:** set `GOPROXY` / `GOSUMDB` so `go mod download` does not fail when the host forwards an invalid or empty `GOPROXY` into the build.

## [0.1.5] - 2026-05-03

### Added

- **Web index (`/`):** **Clones over time** line chart (Chart.js) to the right of the repository table — daily **clone counts** summed across every repo in the current list and search filter (same scope as KPI totals; not only the current page). Data window: up to the last **120** days with clone rows in SQLite.

## [0.1.4] - 2026-04-13

### Changed

- Go toolchain **1.26.2** (addresses stdlib CVEs reported by scanners for 1.26.1); Docker builder image `golang:1.26.2-alpine`.
- **Security** workflow: run Grype via `docker run anchore/grype:latest --pull=always` (same pattern as `make docker-scan`), replacing `curl | sh` install.
- **Docker** runtime image (`Dockerfile`, `Dockerfile.release`): on Alpine 3.21, run `apk update`, install `ca-certificates`, then `apk upgrade` so OpenSSL/base packages pick up security revisions from the Alpine 3.21 repository at build time.
- **Makefile:** `docker run` for Grype uses `--pull=always` (including the `grype` / `dir:.` fallback) so `anchore/grype:latest` is not a stale local cache.
- **`make grype` / `grype dir:.`:** exclude `./dist/**` and `./gghstats` (Grype/Syft glob rules) so scans do not treat locally built binaries (older embedded Go in buildinfo) as the project stdlib version.

## [0.1.3] - 2026-04-04

### Fixed

- CLI `export` and `report`: `--days` and `--output` parse correctly when passed with the subcommand (single `FlagSet` per command).
- Docker image build: include `assets/` in the build context (`.dockerignore` whitelist).

### Added

- Codecov upload in CI; broadened unit tests (CLI dispatch, fetch/serve paths, store, server, report).
- Optional `GGHSTATS_GITHUB_API_BASE_URL` for GitHub Enterprise or integration tests (see `.env.example`).

### Changed

- Dependency updates (including Prometheus client); `govulncheck` reports no known vulnerabilities.

## [0.1.2] - 2026-04-02

### Added

- Prometheus `GET /metrics` endpoint (`gghstats_*` HTTP metrics, build info, Go/process collectors); optional disable via `GGHSTATS_METRICS=false`.

### Changed

- Production Compose, Helm chart, and observability documentation moved to the **[gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)** repository so application versioning stays independent of infrastructure changes.

## [0.1.1] - 2026-04-02

### Changed

- Web UI: Search button uses theme-specific orange tokens (`--brutal-search-cta`) so light mode no longer shows the primary red accent; hover/active states keep the same fill color.

## [0.1.0] - 2026-03-29

### Added

- Self-hosted dashboard and CLI for GitHub repository traffic stats (views, clones, referrers, paths, stars) with SQLite history beyond GitHub’s 14-day window.
- Web UI, JSON API, and CLI (`fetch`, `export`, `report`).
- Docker / Compose / Helm deployment examples; multi-arch images on GHCR via GoReleaser (`dockers_v2`, `Dockerfile.release`).
- Community standard files: `LICENSE`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, GitHub issue/PR templates.
- Release and quality tooling: `VERSION`-driven releases, `snapshot` / `test-release` / `release`, `govulncheck`, `gocyclo`, `grype`; GitHub Actions for CI, security scans, CodeQL, and tag-triggered release.

### Changed

- Project naming and module path finalized as `gghstats` (binary, Docker image, `GGHSTATS_*` environment variables).
- Toolchain and build base image aligned to Go **1.26.1**.

[Unreleased]: https://github.com/hrodrig/gghstats/compare/v1.7.5...HEAD
[1.7.5]: https://github.com/hrodrig/gghstats/compare/v1.7.4...v1.7.5
[1.7.4]: https://github.com/hrodrig/gghstats/compare/v1.7.3...v1.7.4
[1.7.3]: https://github.com/hrodrig/gghstats/compare/v1.7.2...v1.7.3
[1.7.2]: https://github.com/hrodrig/gghstats/compare/v1.7.1...v1.7.2
[1.7.1]: https://github.com/hrodrig/gghstats/compare/v1.7.0...v1.7.1
[1.7.0]: https://github.com/hrodrig/gghstats/compare/v1.6.10...v1.7.0
[1.6.10]: https://github.com/hrodrig/gghstats/compare/v1.6.9...v1.6.10
[1.6.9]: https://github.com/hrodrig/gghstats/compare/v1.6.8...v1.6.9
[1.6.8]: https://github.com/hrodrig/gghstats/compare/v1.6.7...v1.6.8
[1.6.7]: https://github.com/hrodrig/gghstats/compare/v1.6.6...v1.6.7
[1.6.6]: https://github.com/hrodrig/gghstats/compare/v1.6.5...v1.6.6
[1.6.5]: https://github.com/hrodrig/gghstats/compare/v1.6.4...v1.6.5
[1.6.4]: https://github.com/hrodrig/gghstats/compare/v1.6.3...v1.6.4
[1.6.3]: https://github.com/hrodrig/gghstats/compare/v1.6.2...v1.6.3
[1.6.2]: https://github.com/hrodrig/gghstats/compare/v1.6.1...v1.6.2
[1.6.1]: https://github.com/hrodrig/gghstats/compare/v1.6.0...v1.6.1
[1.6.0]: https://github.com/hrodrig/gghstats/compare/v1.5.2...v1.6.0
[1.5.2]: https://github.com/hrodrig/gghstats/compare/v1.5.1...v1.5.2
[1.5.1]: https://github.com/hrodrig/gghstats/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/hrodrig/gghstats/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/hrodrig/gghstats/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/hrodrig/gghstats/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/hrodrig/gghstats/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/hrodrig/gghstats/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/hrodrig/gghstats/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/hrodrig/gghstats/compare/v0.11.0...v1.0.0
[0.11.0]: https://github.com/hrodrig/gghstats/compare/v0.10.2...v0.11.0
[0.10.2]: https://github.com/hrodrig/gghstats/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/hrodrig/gghstats/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/hrodrig/gghstats/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/hrodrig/gghstats/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/hrodrig/gghstats/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/hrodrig/gghstats/compare/v0.7.11...v0.8.0
[0.7.11]: https://github.com/hrodrig/gghstats/compare/v0.7.10...v0.7.11
[0.7.10]: https://github.com/hrodrig/gghstats/compare/v0.7.9...v0.7.10
[0.7.9]: https://github.com/hrodrig/gghstats/compare/v0.7.8...v0.7.9
[0.7.8]: https://github.com/hrodrig/gghstats/compare/v0.7.7...v0.7.8
[0.7.7]: https://github.com/hrodrig/gghstats/compare/v0.7.6...v0.7.7
[0.7.6]: https://github.com/hrodrig/gghstats/compare/v0.7.5...v0.7.6
[0.7.5]: https://github.com/hrodrig/gghstats/compare/v0.7.4...v0.7.5
[0.7.4]: https://github.com/hrodrig/gghstats/compare/v0.7.3...v0.7.4
[0.7.3]: https://github.com/hrodrig/gghstats/compare/v0.7.2...v0.7.3
[0.7.2]: https://github.com/hrodrig/gghstats/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/hrodrig/gghstats/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/hrodrig/gghstats/compare/v0.6.4...v0.7.0
[0.6.4]: https://github.com/hrodrig/gghstats/compare/v0.6.3...v0.6.4
[0.6.3]: https://github.com/hrodrig/gghstats/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/hrodrig/gghstats/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/hrodrig/gghstats/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/hrodrig/gghstats/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/hrodrig/gghstats/compare/v0.5.0...v0.5.2
[0.5.0]: https://github.com/hrodrig/gghstats/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/hrodrig/gghstats/compare/v0.3.2...v0.4.0
[0.3.2]: https://github.com/hrodrig/gghstats/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/hrodrig/gghstats/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/hrodrig/gghstats/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/hrodrig/gghstats/releases/tag/v0.2.1
[0.2.0]: https://github.com/hrodrig/gghstats/releases/tag/v0.2.0
[0.1.7]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.7
[0.1.6]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.6
[0.1.5]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.5
[0.1.4]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.4
[0.1.3]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.3
[0.1.2]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.2
[0.1.1]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.1
[0.1.0]: https://github.com/hrodrig/gghstats/releases/tag/v0.1.0
