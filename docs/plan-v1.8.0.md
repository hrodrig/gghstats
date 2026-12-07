# Plan — v1.8.0

**Status:** **Open** — planning; topic PRs → `develop` only. Current tagged pin is **v1.7.3**. A parked **v1.7.4** hygiene patch lives in [plan-v1.7.0.md](plan-v1.7.0.md) (hold until Thu/Fri 2026-12-10/11). This band starts feature work after that hold.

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
| **Reverse-proxy reserved prefixes + POST body cap** | Parked | Reserve `/h2h`, `/settings`, `/export.jsonl`, `/featured`. `GET /h2h` vs `GET /h2h/` does **not** panic. Backends remain fully trusted (#203). |
| **Fuzz / property tests on auth + identity middleware** | Parked | Grok 2026-12-06: freeze large-surface features; add tests. |
| **CORS `Vary: Origin` on allow-list miss** | Parked | Default CORS is `*`. OPTIONS / public SPA token stay out (SPEC: BFF). |
| **Badge width, `Shutdown` `sync.Once`, `Retry-After` vs `Period`** | Parked | Quality. |
| **Do not treat as defects** | Closed vs SPEC | CORS OPTIONS for a public SPA; cookie `Secure` via `X-Forwarded-Proto` (already always `Secure`); `/api/repos` without `page` returns all (SPEC §3.3). |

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
- [ ] `plan ↔ ROADMAP ↔ SPEC ↔ CHANGELOG` in lockstep
