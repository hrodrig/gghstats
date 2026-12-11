# Plan — v1.7.0

**Status:** **1.7.x patches shipped** — `v1.7.0` yanked 2026-12-05 (**do not install**). Hardening in **v1.7.1** / **v1.7.2**; Chart.js blank-canvas fix in **v1.7.3**; audit hygiene in **v1.7.4**; install, verify, and GitHub API base URL patch in **v1.7.5** (current pin). Feature band: [plan-v1.8.0.md](plan-v1.8.0.md).
**Issues (band):** [#86](https://github.com/hrodrig/gghstats/issues/86) · [#97](https://github.com/hrodrig/gghstats/issues/97) · [#124](https://github.com/hrodrig/gghstats/issues/124)  
**Constraint:** ~8k production installs — **zero silent history loss** on the identity track.

Parent: [ROADMAP.md](../ROADMAP.md) · Spec: [SPEC.md](../SPEC.md) · Prior band: [plan-v1.6.x.md](plan-v1.6.x.md).

Local GSD (not committed): `.planning/PRODUCTION-SAFETY-v1.7.0.md`, `.planning/ROADMAP.md`, `.planning/phases/`.

### Shipped vs. follow-up (as of the yank)

| Track | In the `v1.7.0` tag | Follow-up (**v1.7.1**) |
|-------|---------------------|-------------------------|
| **Identity (#86)** | `migrateV9`, alias 301s — **shipped incomplete** | Rename path, split-identity merge, sync write order (`#174`, `#185`) — in **1.7.1** |
| **MCP (#97)** | `gghstats mcp` + `/mcp` — **shipped without full auth/visibility** | Auth/visibility/limits/middleware (`#169`, `#184`) — in **1.7.1** |
| **MWG (#124)** | P1–P2 UI changes shipped | None required; P3–P4 optional in later bands |

---

## Band goal

Three parallel tracks, one release band:

| Track | Issue | Goal |
|-------|-------|------|
| **Identity** | [#86](https://github.com/hrodrig/gghstats/issues/86) | Traffic history survives renames/transfers via GitHub `repository_id`; reversible SQLite migrate |
| **MCP** | [#97](https://github.com/hrodrig/gghstats/issues/97) | Read-only MCP server (`stdio` + `sse`) so agents query local history without scraping HTML |
| **MWG web** | [#124](https://github.com/hrodrig/gghstats/issues/124) | Apply [Modern Web Guidance 1.0](https://developer.chrome.com/blog/modern-web-guidance-v1) to dashboard `web/` only (dialog/theme/motion/a11y) |

**Ship rule:** Identity is the **hard gate** for tagging 1.7.0 (data safety for ~8k). MCP MVP + MWG P1–P2 land in the same band (same tag preferred; if calendar slips, **1.7.x** patches immediately after — do not orphan the issues).

---

## Versioning

| Tag | Allowed |
|-----|---------|
| **1.6.9** | Historical rollback pin (pre-identity). |
| **1.7.0** | Identity (`migrateV9`) + MCP MVP + MWG P1–P2 — **yanked**. |
| **1.7.1–1.7.3** | Audit/identity/MCP harden + Chart.js canvas fix. |
| **1.7.4** | Audit hygiene patch (see below). No new product surface. |
| **1.7.5** | Install examples, strict `verify.sh` checksum match, and GitHub API base URL validation. Raises the `golang.org/x/net` floor to `v0.65.0`. No new product surface. **Current pin: 1.7.5**. |
| **1.7.x** | Further patches only if 1.7.3 needs a production fix. |
| **1.8+ / later** | Optional `migrateV10` PK rebuild / DROP TEXT; MCP write tools if ever |
| **2.0.0** | Line B — out of scope |

DX-check / doctor / keyboard / shareable URL from [plan-v1.6.x.md](plan-v1.6.x.md) may follow as **1.7.x** after the three tracks above are green.

---

## 1.7.4 audit hygiene

**v1.7.4** is the hygiene patch cut on 2026-12-10. **v1.7.3** remains the previous tagged release (2026-12-05).

`SECURITY.md` threat model landed on `develop` via [#224](https://github.com/hrodrig/gghstats/pull/224) and ships with 1.7.4.

Included in that patch (Sonet audit 2026-12-07, validated; **no P0**). Small confirmed items from the Fable audit of `develop` `1197789` (2026-12-10) join this slice. Validated Hermes items from `develop` `e76776d` also join this slice: SMTP cleartext refusal outside port 587, SMTP AUTH required when a username is set, and the demo-mode nil coordinator wait.

| Item | Why it is in 1.7.4 | Notes |
|------|--------------------|-------|
| `GGHSTATS_RATE_LIMIT_BURST` must be `>= 1` | Footgun: `0` makes `Allow()` always false | Default remains 20. Reconfirmed 2026-12-10. |
| `doGetWithRetry`: treat `ctx == nil` as background | Comment already claims this; `ctx.Err()` panics today if nil | Callers currently pass `context.Background()` |
| GitHub client: send `Authorization` only when the request host matches `BaseURL` | Defense in depth on absolute `Link` pagination | **Landed on `develop`** with `#229` / `#232` / `#233`. Ships with the next tag. |
| Reverse proxy: apply injected headers in `Rewrite`, not `Director` | A client `Connection` header can drop headers added in `Director` before they reach the backend | Strongest confirmed finding from 2026-12-10. Fix the debug log in the same change: it currently records the rewritten path as both `from` and `to`. |
| Redact `github_pat_` in GitHub client errors | Current regex covers only `gh[pousr]_` classic tokens | Keep the existing classic-token redaction. |
| Atomic Settings write | `saveLocked` uses `os.WriteFile`; a cut mid-write can leave corrupt JSON and fail the next load | Temp file + rename, mode `0600`. Presentation settings only. |
| Recover panics in `afterSync` | Alert evaluation runs without `recover`; a panic stops the process | Log the panic and keep serving. |
| Warn on invalid `GGHSTATS_MCP_MAX_DAYS` / `GGHSTATS_MCP_MAX_ROWS` | Invalid env values fall back to defaults with no log | Match the invalid-env warning already used by `serve`. CLI flags already reject non-positive values. |
| CHANGELOG `[Unreleased]` | `SECURITY.md`, the fixes above, and the `#229`–`#233` security follow-ups already on `develop` | Docs-only for #224 until the cut |
| SMTP: refuse cleartext on non-587 when STARTTLS is missing | `AllowPlaintext` was ignored outside port 587 | Same refusal as port 587. Local relays can still opt in with `allow_plaintext`. |
| SMTP: fail when a username is set and AUTH is missing | Auth was skipped and the message was delivered unauthenticated | Applies to every SMTP path that calls `smtpAuthenticate`. |
| Demo shutdown: skip `Coordinator.Wait` when sync is disabled | Demo mode leaves the coordinator nil, and listen failure or shutdown panicked | Return the listen or serve error instead. |

Out of 1.7.4 (track on [plan-v1.8.0.md](plan-v1.8.0.md)): limiter map cap / IPv6 `/64`, SQLite umask/`0600` before open, migrations in a transaction, reverse-proxy reserved prefixes + POST body cap, fuzz/property tests on auth+identity, MCP stream `WriteTimeout`, standalone MCP Bearer rate limit and loopback `Host`/`Origin` checks, Settings session revocation and a dedicated HMAC key, limiter `Shutdown` `sync.Once`, `Retry-After` vs `Period`, `SetMetrics` mutex, sync `lastError` redaction, stopping GitHub retries when the `X-RateLimit-Reset` / `Retry-After` wait is `>= MaxDelay`, and the Hermes/Mavis leftovers from `develop` `e76776d` listed on the 1.8 plan.

## 1.7.5 install, verify, and base URL

**v1.7.5** is the patch cut on 2026-12-11. **v1.7.4** remains the previous tagged release (2026-12-10).

| Item | Why it is in 1.7.5 | Notes |
|------|--------------------|-------|
| README install and verify examples | Examples still named the previous tag after the 1.7.4 cut | Pin, package, image, and verify examples name `v1.7.5`. The comparison table release label matches. |
| `scripts/verify.sh` exact checksum match | A missing checksum line could pass on `sha256sum` implementations that accept empty input | The artifact filename must match exactly. A missing line fails. |
| `GGHSTATS_GITHUB_API_BASE_URL` | A remote `http` API root could receive the token in cleartext | `https` is accepted for any host. `http` is accepted only for `localhost`, `127.0.0.1`, or `::1`. Invalid values fail closed in `fetch` and `serve`. |
| `golang.org/x/net` floor `v0.65.0` | The previous floor was `v0.62.0` | Includes the `v0.64.0` fixes for GO-2026-7051 and GO-2026-7052. |

Out of 1.7.5: optional cosign and the Grype digest stay on [#213](https://github.com/hrodrig/gghstats/issues/213). SMTP `skip_verify` scope, the CI patch-coverage minimum, the gocyclo threshold, and outdated modules stay on [plan-v1.8.0.md](plan-v1.8.0.md).

Not defects (do not schedule): Settings session issuance without a handler-local token check — `POST /api/v1/settings/session` is wrapped in `apiMiddleware` and requires `x-api-token`. Prefer `GGHSTATS_GITHUB_TOKEN` / `GGHSTATS_MCP_TOKEN` over `--token` / `--mcp-token` as operator guidance; keep the flags. Unescaped `owner/name` in GitHub paths stays defense in depth while `NormalizeRepoFullName` and GitHub-sourced names remain the inputs. Settings cookie `Secure: true` stays independent of `X-Forwarded-Proto`.

---

## Track A — Stable repo identity (#86)

### Non-negotiables (production)

| # | Rule |
|---|------|
| N1 | Auto `VACUUM INTO` `<db>.pre-v9.bak` via `Store.BackupTo` before v9 schema writes; never overwrite bak |
| N2 | **Expand/contract** — ADD columns + `repo_names`; **keep** `repo TEXT` PKs in 1.7.0 (no DROP) |
| N3 | Additive public contracts only (`repository_id` optional; `name` = canonical) |
| N4 | Refuse start if DB `user_version` > binary max |
| N5 | Bump `user_version=9` only after parity; failed migrate stays at 8 |
| N6 | Never merge history by name — exact `repository_id` only |
| N7 | Fix `syncRepo` name-before-meta **before** treating renames as solved |
| N8 | No merge to `main` / tag without explicit maintainer OK; dogfood ≥48h first |

Full contract: `.planning/PRODUCTION-SAFETY-v1.7.0.md`.

### Scope (#86)

| ID | Slice | Item | Effort | Notes |
|----|-------|------|--------|-------|
| **ID-03** | Schema | `migrateV9`: `github_id`, `id_confirmed`, fact `repo_id`, `repo_names`; provisional negatives; backup + refuse-newer | L | PR **A** |
| **ID-01** | Store | Dual-write name + `repo_id`; dual-read prefer `repo_id`; Store APIs keep `repo string` | L | PR **B** |
| **SYNC-01** | Sync | Metadata/identity **before** capturing `name`; rename / reuse / confirm | L | PR **C** — needs A+B |
| **ID-02** | API/UI | Canonical display; HTML 301; badges alias; additive JSON `repository_id` | M | PR **D** |
| **SYNC-02** | Upsert | replace daily views/clones; MAX for stars/referrers/paths | M | PR **E** — parallel after A |
| **DOC-01** | Docs | SPEC / README / CHANGELOG / man / #86 hygiene; upgrade + rollback | M | PR **F** |

### Identity PR order

| PR | Content | Merge alone? |
|----|---------|--------------|
| **A** | migrateV9 + backup + refuse-newer + parity tests | Yes |
| **B** | Store dual-read/write + identity helpers | Yes |
| **C** | `syncRepo` order + ResolveRepoIdentity | Needs A+B |
| **D** | API/UI alias + 301 | After C |
| **E** | SYNC-02 SPEC + Upsert | Parallel after A |
| **F** | Docs + #86 hygiene + VERSION prep | Last |

### Operator upgrade / rollback

**Before:** note tag (**v1.6.9**); stop writes if possible; optional manual backup; free disk ≥ **2×** DB.

**Upgrade:** deploy **v1.7.0** (Compose: `GGHSTATS_VERSION` + **pull** + **`up -d`**); first Open → `.pre-v9.bak` + migrateV9; logs show backup path + `provisional=M`; spot-check history + one sync.

**Rollback:** stop → restore `.pre-v9.bak` → pin **v1.6.9** → confirm `user_version=8`. Do not re-run 1.7.0 until fixed.

**Caveat:** After v9, older binaries refuse the DB. Rollback = restore bak + older image.

---

## Track B — MCP server (#97)

**Goal:** Agents query accumulated traffic via MCP without custom SQL or HTML scrape.

**Full design (flags, tools JSON, auth matrix, PR G1–G3, tests):** [plan-v1.7.0-mcp.md](plan-v1.7.0-mcp.md).

### Scope (#97)

| ID | Slice | Item | Effort | Notes |
|----|-------|------|--------|-------|
| **MCP-01** | CLI | `gghstats mcp` — **stdio** transport (default); logs → **stderr** only | M | PR **G** |
| **MCP-02** | Transport | **sse** transport + optional Bearer token (`--token` / env) | M | PR **G** or **G2** |
| **MCP-03** | Tools | Read-only: `list_tracked_repos`, `get_repo_summary`, `get_traffic_timeseries`, `get_top_referrers` | M | Respect report_policy / hidden |
| **MCP-04** | Safety | SQLite **read-only** open (`mode=ro`); no write tools in 1.7.0 | S | Must not fight sync writer |
| **MCP-DOC** | Docs | man / README / SPEC / CHANGELOG; Claude Desktop / Cursor config examples | S | With **F** or MCP PR |

### MCP constraints

- **New Go dep allowed** for this track only: official MCP Go SDK **or** `github.com/mark3labs/mcp-go` — pin version; `go mod tidy`; supply-chain review in PR.
- Identity track stays **no new deps**.
- Tools resolve repos via same identity helpers once Track A is in (prefer `repository_id` when present; accept `owner/name`).
- Do **not** expose hidden / report-excluded repos unless operator auth matches existing API rules.
- Out of 1.7.0: write/mutate tools, multi-DB fan-out, remote GitHub calls from MCP.

### MCP acceptance

- [ ] `gghstats mcp` stdio speaks valid MCP; smoke with a desktop client or MCP inspector
- [ ] sse mode serves tools behind token when configured
- [ ] Read-only DB path verified (sync can still write on another connection/process)
- [ ] stdout clean in stdio mode (no slog on stdout)

---

## Track C — Modern Web Guidance (#124)

**Scope root:** `web/templates/`, `web/static/app.css`, `web/static/app.js`, `contrib/themes/` only.  
**Out:** Go server, sync, store, packaging, marketing sites.

Sources: [MWG 1.0](https://developer.chrome.com/blog/modern-web-guidance-v1); local pointer under cursor-plans `Modern Web Guidance 1.0.txt`.

### Scope (#124)

| ID | Slice | Item | Effort | Notes |
|----|-------|------|--------|-------|
| **MWG-P1** | UI | Settings / sync-token modal + theme toggle vs `dialog` / `dark-mode` guides (focus, Esc, light-dismiss, labels) | M | PR **H** |
| **MWG-P2** | UI | `prefers-reduced-motion` in CSS + Chart.js animation options | S | PR **H** or **H2** |
| **MWG-P3** | UI | Modernize scan of `web/static` + templates; file only Baseline-safe follow-ups | S | May spill to 1.7.x |
| **MWG-P4** | UI | Optional `content-visibility` / offscreen chart panels | S | Optional / 1.7.x OK |
| **MWG-DOC** | Docs | Record keep-Bootstrap-modal vs `<dialog>`; motion + `color-scheme` decisions | S | Close #124 |

### MWG constraints

- No wholesale Bootstrap drop without Baseline + a11y proof.
- Keep CSP; never inject unsanitized HTML from custom CSS/themes.
- Identity UI bits (301 / “formerly …”) stay in Track A PR **D** — MWG PRs must not fight those templates; rebase after D if needed.

### MWG acceptance (close #124)

- [ ] Decisions documented (modal strategy, motion, theme/`color-scheme`)
- [ ] P1–P2 landed or explicitly deferred with rationale
- [ ] No regression: keyboard Settings + light/dark/midnight toggle

---

## Cross-track PR map

| PR | Track | Content |
|----|-------|---------|
| A–F | #86 | Identity (see above) |
| G | #97 | MCP stdio (+ sse/tools as one or split G2) |
| H | #124 | MWG P1–P2 (+ P3 if cheap) |
| F | #86+#97+#124 | Docs / VERSION prep — last before cut |

**Parallelism:** G and H can start after A (or even before) on topic branches; rebase onto develop after identity B/C if they touch Store/web. Prefer not to merge H into templates D is actively rewriting without coordination.

---

## Rollout stages (~8k)

| Stage | Who | Gate |
|-------|-----|------|
| S0 | CI + `make release-check` | Green (identity + MCP + web) |
| S1 | Maintainer dogfood ≥48h | History intact; rename test; MCP smoke; Settings/theme OK |
| S2 | Tag **v1.7.0** + GHCR | Explicit OK |
| S3 | gghstats-selfhosted pin + webs | After S2 green |
| S4 | Community | Release notes: identity rollback + MCP how-to + MWG notes |

---

## Design decisions (LOCKED)

### Identity (#86)

1. Expand/contract in 1.7.0 — keep TEXT keys.
2. Provisional negative `github_id` until sync confirm.
3. Merge only by exact `repository_id`.
4. SYNC-02: replace views/clones; MAX snapshots.
5. No new Go deps **on identity PRs**.
6. PK DROP deferred past 1.7.0.

### MCP (#97)

7. Read-only tools + read-only SQLite in 1.7.0.
8. Dual transport: stdio (default) + sse (optional auth).
9. One pinned MCP Go library; review in PR.

### MWG (#124)

10. Incremental PRs; Baseline-first; Bootstrap stays until proven swap.
11. Honor `prefers-reduced-motion`; tighten dialog/theme a11y before perf toys.

---

## Test gates (before merge to develop)

### Migration / identity

- [ ] Empty DB → v9; v8 fixture parity; pins/featured/hidden/policy preserved
- [ ] Interrupted migrate → still v8; bak not overwritten; refuse newer DB
- [ ] Rename continuous; name reuse no merge; allowlist stale → meta first
- [ ] Frozen upstream → no invented days
- [ ] Old name HTML 301; badge 200; JSON additive only

### MCP

- [ ] stdio protocol smoke; sse + token reject without token when required
- [ ] Tools omit hidden / non-report repos per policy
- [ ] No stdout pollution in stdio mode

### MWG

- [ ] Keyboard Settings path; Esc/light-dismiss behavior documented
- [ ] Reduced-motion: charts/CSS do not animate when preference set
- [ ] Theme toggle still sets light/dark/midnight correctly

### Regression

- [ ] `make lint` / `make test` / cover floor
- [ ] Store public signatures unchanged for callers

---

## Checklist

### #86 Identity

- [ ] PR A–F on develop
- [ ] Dogfood ≥48h (history + rename)

### #97 MCP

- [ ] PR G (stdio + tools; sse)
- [ ] Smoke with inspector / desktop client
- [ ] Docs examples

### #124 MWG

- [ ] PR H (P1–P2)
- [ ] Decisions written; #124 closable or leftover issues filed

### Release

- [ ] VERSION cut + release-check (user OK)
- [ ] PR develop→main + annotated tag (user OK)
- [ ] selfhosted + webs pin cascade
- [ ] Close or update #86 / #97 / #124

---

## Out of scope (1.7.0)

- DROP TEXT / rebuild PKs around `repo_id` only
- Multi-token / multi-account sync
- Online GitHub required during Open()/migrate
- Forced big-bang upgrade for all operators
- MCP write tools / mutating DB via agents
- Dropping Bootstrap wholesale
- MWG on marketing sites (`gghstats-com`)
- Line B

---

## Parking (later)

1. `migrateV10` PK rebuild once all `id_confirmed`
2. Multi-token sync
3. MWG P3–P4 leftovers as 1.7.x
4. DX config check / doctor (from 1.6.x plan)
5. Optional health JSON: `schema_version`, `identity_provisional_count`

---

*Updated 2026-11-21 — band = #86 + #97 + #124; ~8k production-safe identity gate*
