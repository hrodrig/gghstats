# Plan — v1.8.0

**Status:** **Open** — planning; topic PRs → `develop` only. Current tagged pin is **v1.7.3**. A parked **v1.7.4** hygiene patch lives in [plan-v1.7.0.md](plan-v1.7.0.md) (hold until Thu/Fri 2026-12-10/11; ship still needs explicit OK). This band starts feature work after that hold.

Parent: [ROADMAP.md](../ROADMAP.md) · Spec: [SPEC.md](../SPEC.md) · Prior band: [plan-v1.7.0.md](plan-v1.7.0.md).

---

## Band goal

| Track | Issue | Goal |
|-------|-------|------|
| **Upstream stale / write-guard** | [#194](https://github.com/hrodrig/gghstats/issues/194) (ex-#80) | MVP detect/banner/alert shipped (1.6.3/1.6.4); finish **write-guard** (quarantine frozen API windows) on #194. |
| **Multi-account / identity follow-ups** | [#194](https://github.com/hrodrig/gghstats/issues/194) (ex-#86) | Optional multi-token / multi-account support and any `migrateV10` cleanup deferred from v1.7.0. |
| **Portfolio / insight candidates** | (new issues) | Scope RepoEasy-inspired Pri 1–3 (follow public repos, activity feed, referrer lifetime honesty); see below. |

---

## Leftovers carried in from the 2026-12-05 audit (P2)

These are **not** release blockers for the post-yank **1.7.x** line; track them here unless they land earlier on audit fix branches.

| Item | Status | Notes |
|------|--------|-------|
| **#194 write-guard** (ex-#80) | Open | `upstream_stale` MVP shipped; finish write-guard / quarantine on frozen windows. |
| **CSP nonces, upsert unification, `FilterFeatured` escaping, alias validation** | Closed (`#187`, shipped **1.7.1**) | See CHANGELOG 1.7.1. |
| **Workflow `concurrency:`, pinned `gocyclo`, forced `GOPROXY`** | Closed (`#187`, shipped **1.7.1**) | CI hygiene. |
| **BSD ports data layout** | Closed for OpenBSD paths (`#187`) | `testing/platforms` still uses `/var/lib/gghstats` for all hosts — revisit if BSD lab runs diverge. |
| **`env.example` vs `docker-compose.yml`** | Closed (`#187`) | Compose / env example aligned in 1.7.1. |
| **Supply-chain leftovers (`#213`)** | Open | Pin grype digest; stricter `install.sh` cosign; README MCP addr; smoke serve matrix — keep out of feature slices. |

## Leftovers from 2026-12-06/07 audits (not 1.7.3 blockers)

**v1.7.3** stays the pin. No new P0. Items below wait for 1.8 unless they are pulled into the parked **1.7.4** patch listed in [plan-v1.7.0.md](plan-v1.7.0.md).

| Item | Status | Notes |
|------|--------|-------|
| **Per-IP limiter map cap + IPv6 `/64` key** | Parked | Unbounded `sync.Map`; public bind + address rotation. Whitelist / loopback shrink the surface. |
| **SQLite `umask(077)` or pre-create `0600`** | Parked | `chmod 0600` runs after open/migrate; local race vs umask. Dir is already `0700`. |
| **Migrations + `PRAGMA user_version` in one transaction** | Parked | Current steps are idempotent (`IF NOT EXISTS` / `addColumnIfMissing`). Do this before `migrateV10` on #194. |
| **Reverse-proxy reserved prefixes + POST body cap** | Parked | Reserve `/h2h`, `/settings`, `/export.jsonl`, `/featured`, `/robots.txt`, and `/sitemap.xml`. `GET /h2h` vs `GET /h2h/` does **not** panic. Mounts are prefix-plus-slash, so exact app routes are not replaced today. Backends remain fully trusted (#203). Add proxy timeouts with the body cap. |
| **Fuzz / property tests on auth + identity middleware** | Parked | Grok 2026-12-06: freeze large-surface features; add tests. |
| **CORS `Vary: Origin` on allow-list miss** | Parked | Default CORS is `*`. OPTIONS / public SPA token stay out (SPEC: BFF). |
| **Badge width, `Shutdown` `sync.Once`, `Retry-After` vs `Period`** | Parked | Quality. Reconfirmed 2026-12-10: a second `Shutdown()` panics; `Retry-After` stays the fixed value `60`. |
| **Do not treat as defects** | Closed vs SPEC | CORS OPTIONS for a public SPA; cookie `Secure` via `X-Forwarded-Proto` (already always `Secure`); `/api/repos` without `page` returns all (SPEC §3.3). |

## Leftovers from the 2026-12-10 audit (not 1.7.4)

Validated against `develop` `1197789`. No confirmed critical auth bypass. Small patch items are listed on the parked **1.7.4** slice in [plan-v1.7.0.md](plan-v1.7.0.md). The rows below need a behavior choice or are quality work for this band.

| Item | Status | Notes |
|------|--------|-------|
| **MCP HTTP `WriteTimeout` of 60s cuts long streams** | Parked | Standalone `gghstats mcp` and `serve` both use 60s. Decide whether SSE / Streamable HTTP drops `WriteTimeout` or uses a longer idle limit. |
| **Standalone MCP has no Bearer attempt limit** | Parked | `gghstats mcp` does not rate-limit token checks. Mounted `/mcp` already sits behind the serve limiter when that limiter is enabled. |
| **Standalone loopback MCP `Host` / `Origin` checks** | Parked | Tokenless `mcpHTTPGuard` rejects only `X-Forwarded-For` / `Forwarded`. Loopback `serve` already applies `loopbackHostGuard` when Settings are local-only. Non-loopback MCP requires a token. |
| **Settings session revocation and HMAC key** | Parked | Cookie is a stateless HMAC, valid for 8 hours, keyed by the API token. Revocation today is API-token rotation. A captured cookie plus a weak token is the offline brute-force case. |
| **Coordinator `SetMetrics` mutex** | Parked | Assignment has no lock. Startup sets metrics before serving, so the race is narrow unless a later caller sets them again. |
| **Sync `lastError` redaction** | Parked | `GET /api/v1/sync` returns `err.Error()` and requires the API token. Redact token-shaped text before storing it. |
| **Per-IP limiter map cap** | Parked | Already listed above. Reconfirmed: idle entries expire after 5 minutes; there is no hard size cap. |
| **`isUnreachableErr` substring match** | Parked | Classification looks for fragments such as `timeout` and `eof` inside the error text. A match only sets the `Unreachable` label. Prefer typed network errors. |
| **Snapshot and delta errors stay non-fatal** | Parked | Referrer, path, `UpdateDeltasSince`, and featured-metadata failures are logged. The cycle can still finish with `ReposFailed == 0`. Views and clones failures already count against the repo. Decide whether these should affect success or stay logged. |
| **`net.Dialer.DualStack` is deprecated** | Parked | `makeHTTPClient` sets `DualStack: true`. Happy Eyeballs is already the default. No behavior change. |
| **Optional cap on MCP `rw` catalog growth** | Parked | `add_tracked_repo` and `add_featured_repo` validate `owner/name` and have no limit on how many repos can be added. `rw` already requires a token. A cap is optional operator protection. |
| **Collector hash wording** | Parked | The hash is SHA-256 of 8 booleans, truncated to 16 hex digits, so at most 256 inputs. The payload already sends those flags. The code comment says the hash is not reversible. Treat it as dedupe, not strong anonymization. Collector remains opt-in and off by default. |
| **Stop GitHub retries when the rate-limit wait is `>= MaxDelay`** | Parked | Left out of 1.7.4 because it changes retry behavior. Today `serverBackoffHint` ignores `X-RateLimit-Reset` / `Retry-After` when the wait is `>= MaxDelay` and falls back to exponential backoff with jitter, capped at `MaxDelay`. That can retry before GitHub's reset and spend quota. Stopping retries in that case needs a decision on the returned error and updated retry tests. |

## Leftovers from the 2026-12-10 Hermes and Mavis audits (not 1.7.4)

Validated against `develop` `e76776d`. Small SMTP and demo-shutdown fixes are listed on the parked **1.7.4** slice in [plan-v1.7.0.md](plan-v1.7.0.md). The rows below need a behavior choice, stay on **#213**, or are hygiene for this band. No new issue per finding.

| Item | Status | Notes |
|------|--------|-------|
| **`/metrics` scrape protection** | Parked | `/metrics` is public by documentation and exempt from whitelist and rate limit. Per-repo names appear only with `GGHSTATS_METRICS_PER_REPO=true`, and only for report-visible repos. Decide between a scrape token, the API token, or keeping edge protection. |
| **Snapshot and delta errors stay non-fatal** | Parked | Already listed above. Reconfirmed: referrer, path, star, `UpdateDeltasSince`, and `RecordTrafficMetricFailure` errors are logged, and the cycle can still finish with `ReposFailed == 0`. |
| **Alert engine coverage** | Parked | Core rule and sink paths already have tests. Add cases for the remaining delivery branches with the SMTP fixes. |
| **Reverse-proxy transport timeouts** | Parked | `http.DefaultTransport` has dial and TLS handshake timeouts and no `ResponseHeaderTimeout`. Track with the reverse-proxy body cap. The transport does not follow redirects. |
| **`X-Real-IP` trusted-set check** | Parked | A trusted peer's `X-Real-IP` is accepted even when that address is itself trusted. The `X-Forwarded-For` path already rejects a trusted hop. |
| **MCP forwarded check ignores `X-Real-IP`** | Parked | Tokenless `mcpHTTPGuard` treats `X-Forwarded-For` and `Forwarded` as forwarded. A proxy that sets only `X-Real-IP` does not trip that guard. Related to the standalone loopback `Host` / `Origin` checks above. |
| **`localhost` bind host** | Parked | `isLoopbackBindHost` recognizes loopback IPs only. `GGHSTATS_HOST=localhost` leaves local-only Settings off. |
| **Traffic download filename** | Parked | `Content-Disposition` uses the request repo name after the repo is found. Normal stored names cannot carry header separators. Validate with `NormalizeRepoFullName` as defense in depth. |
| **`addColumnIfMissing` identifiers** | Parked | Table and column names are interpolated. Current callers pass constants. Reject anything outside an identifier allowlist if the helper is reused. |
| **Star history writes** | Parked | Star history persists one autocommit write per star. Batch those writes in one transaction. |
| **Issue count fallback** | Parked | When the open-PR listing fails and no stored row exists, the combined open count is stored as issues. Persist an unknown state or expose the fallback. |
| **GitHub error body drain** | Parked | `readHTTPErrBody` reads at most 4 KiB and does not drain the rest, so the connection is not reused. |
| **Store error context** | Parked | Several store errors return without operation context. Wrap them with the operation and identifier. |
| **Boolean env parsers** | Parked | Rate-limit enable parsing, CLI `envBool`, and alert `envBool` disagree. Share one parser and warn on unrecognized non-empty values. |
| **Inline alert secrets** | Parked | SMTP and webhook inline secret fields are accepted outside tests. Reject or warn when they are set in operator config. |
| **SMTP `skip_verify` scope** | Parked | `skip_verify` is an operator opt-in and defaults to false. It is not limited to a lab environment. Decide whether a second explicit allow flag and a startup warning are required. |
| **Locale cookie annotation** | Parked | The locale cookie omits `HttpOnly` because the settings UI writes it from JavaScript. The scanner branch records that exception with `#nosec G124`. |
| **`golang.org/x/net` floor and outdated modules** | Parked | The replace floor stays `v0.62.0`. A newer module patch alone does not change the floor. Revisit with dependency updates when an advisory requires it. |
| **Patch coverage minimum in CI** | Parked | The CI job passes `-min=80`, matching `COVER_MIN_PERCENT` today. Read the Makefile value so the two gates cannot drift. |
| **gocyclo threshold** | Parked | The project gate stays `gocyclo -over 15`. Aligning with a stricter family threshold is optional hygiene. |
| **Supply-chain leftovers (`#213`)** | Open | Pin the Grype image by digest, and require cosign in `scripts/install.sh` and `scripts/verify.sh`. Already tracked on #213. |

## Product candidates (inspired by RepoEasy)

Inspiration only — MIT OSS peer [Siekwie/RepoEasy](https://github.com/Siekwie/RepoEasy) / [dev.to write-up](https://dev.to/siekwiedev/github-only-keeps-14-days-of-repo-traffic-i-built-an-open-source-tool-that-keeps-all-of-it-4jik). **Do not** copy their hosted freemium/Stripe model into this repo. Fit ideas to gghstats principles (single binary, SQLite, PAT-only, no in-tree SPA).

Priority for this band (or explicit defer with rationale):

| Pri | Candidate | Fit | Notes |
|-----|-----------|-----|-------|
| **1** | **Follow public repos you do not own** | Line C / catalog | Stars/forks/issues/releases/commits only — **no** traffic API. Useful for deps/competitors; complements H2H. Opt-in CLI + report visibility rules. |
| **2** | **Activity feed (HTML + optional JSON)** | Line A reuse | Surface spikes, star milestones, new referrers already computable from SQLite/alerts — “what happened this week” without new sinks. |
| **3** | **Referrer / path lifetime tiling copy** | Docs + honesty | RepoEasy’s “snapshot every day; sum every 14 days; label estimate” matches the GitHub API shape. Align UI/SPEC wording with that method (or document ours if different). |
| **4** | **Daily release-download snapshots** | New metric slice | Archive `release` asset download counts over time (GitHub keeps totals; history is ours). Keep API dogfood-sized. |
| **stretch** | **Repo health checklist** | Operator DX | README / license / topics / stale / CI glance — portfolio hygiene, not traffic core. |
| **stretch** | **Catalog tags / notes / pin-hide** | Catalog UX | Low cost; overlaps pins/Featured — design before schema churn. |
| **out of band** | Hosted demo without account / SaaS billing | Non-goal here | Belongs to marketing/hosted ops (e.g. get-gghstats), not the application binary. |
| **out of band** | Codeberg follow | Later | Nice-to-have after GitHub follow lands; no traffic there. |

## Exit criteria

- [ ] #194 write-guard closed or explicitly deferred with rationale
- [ ] #194 follow-ups (multi-token / `migrateV10`; spun from #86) scoped, or moved to a later band
- [ ] RepoEasy-inspired candidates above: at least **Pri 1–3** scoped into issues (or deferred with rationale); stretch items parked or cut
- [ ] 2026-12-06/07 audit leftovers above scoped, landed, or deferred with rationale
- [ ] 2026-12-10 audit leftovers above scoped, landed, or deferred with rationale
- [ ] 2026-12-10 Hermes and Mavis leftovers above scoped, landed, or deferred with rationale
- [ ] `plan ↔ ROADMAP ↔ SPEC ↔ CHANGELOG` in lockstep
