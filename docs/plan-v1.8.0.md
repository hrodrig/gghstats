# Plan — v1.8.0

**Status:** **Open** — planning; topic PRs → `develop` only. Starts after **v1.7.1** (the patch that replaces the yanked `v1.7.0`; see [plan-v1.7.0.md](plan-v1.7.0.md)).

Parent: [ROADMAP.md](../ROADMAP.md) · Spec: [SPEC.md](../SPEC.md) · Prior band: [plan-v1.7.0.md](plan-v1.7.0.md).

---

## Band goal

| Track | Issue | Goal |
|-------|-------|------|
| **Upstream stale / write-guard** | [#194](https://github.com/hrodrig/gghstats/issues/194) (ex-#80) | MVP detect/banner/alert shipped (1.6.3/1.6.4); finish **write-guard** (quarantine frozen API windows) on #194. |
| **Multi-account / identity follow-ups** | [#194](https://github.com/hrodrig/gghstats/issues/194) (ex-#86) | Optional multi-token / multi-account support and any `migrateV10` cleanup deferred from v1.7.0. |

---

## Leftovers carried in from the 2026-12-05 audit (P2)

These are **not** release blockers for v1.7.1; track them here unless they land earlier on the `fix/audit-*` branches.

| Item | Status | Notes |
|------|--------|-------|
| **#194 write-guard** (ex-#80) | Open | `upstream_stale` MVP shipped; finish write-guard / quarantine on frozen windows. |
| **CSP nonces, upsert unification, `FilterFeatured` escaping, alias validation** | In progress (`#187`) | Landing in `[Unreleased]`; verify and close. |
| **Workflow `concurrency:`, pinned `gocyclo`, forced `GOPROXY`** | In progress (`#187`) | CI hygiene; no user-facing impact. |
| **BSD ports data layout** | In progress (`#187`) | OpenBSD aligned with FreeBSD (`/var/db/gghstats`, `/var/log/gghstats.log`); `testing/platforms` still uses `/var/lib/gghstats` for all hosts — revisit if BSD lab runs diverge. |
| **`env.example` vs `docker-compose.yml`** | In progress (`#187`) | Compose passes the core vars; the rest are documented in `contrib/gghstats.env.example`. |

## Exit criteria

- [ ] #194 write-guard closed or explicitly deferred with rationale
- [ ] #194 follow-ups (multi-token / `migrateV10`; spun from #86) scoped, or moved to a later band
- [ ] `plan ↔ ROADMAP ↔ SPEC ↔ CHANGELOG` in lockstep
