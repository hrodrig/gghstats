# Security Policy

## Supported Versions

We support the **latest release** and the active development branch with
security updates. We use [semantic versioning](https://semver.org/)
(MAJOR.MINOR.PATCH).

| Version | Supported |
| ------- | --------- |
| Latest release | :white_check_mark: |
| Older releases | :x: |

When a vulnerability is fixed, we release a new patch version. Please upgrade
to the latest release to receive security fixes.

**Do not install `v1.7.0`.** That tag was yanked the same day it shipped (MCP /
middleware / proxy issues). Use **`v1.7.3` or newer**.

## Reporting a Vulnerability

**Do not open a public issue** for security vulnerabilities.

- **Preferred:** Use [GitHub Security Advisories](https://github.com/hrodrig/gghstats/security/advisories/new) to report privately.
- **Alternative:** Contact the maintainer via [github.com/hrodrig](https://github.com/hrodrig) with:
  - clear description
  - impact
  - steps to reproduce

## What to expect

- We acknowledge your report as soon as possible.
- We investigate and work on a fix.
- For accepted reports, we coordinate disclosure and credit (unless you prefer anonymity).

---

## Threat model

Normative HTTP auth, middleware, and MCP rules live in **[SPEC.md](SPEC.md)**
(§2 surface, §2.1 CSP, §5.1 MCP). This section is the operator-facing summary.

### Assets

| Asset | Notes |
| ----- | ----- |
| SQLite database | Historical traffic, stars, referrers, featured/tracked lists, settings |
| GitHub PAT | `GGHSTATS_GITHUB_TOKEN` — used to call GitHub APIs; treat as secret |
| API / MCP tokens | Optional `GGHSTATS_API_TOKEN`, `GGHSTATS_MCP_TOKEN` |
| Alert sink credentials | Slack/Discord webhooks, SMTP, Loki tenant headers |
| HTML dashboard + JSON exports | May reveal private-repo traffic depending on report visibility |
| Prometheus `/metrics` | Process/sync gauges; **no app-level auth** |

### Trust boundaries

1. **Process host** — binary, DB files, env secrets (filesystem permissions matter:
   backup/restore use `0600` / `0700` where applicable).
2. **TCP listener** — default bind is **`127.0.0.1`**. Anything listening on a
   non-loopback address is intentionally public to that network unless edge
   controls intervene.
3. **Reverse proxy** — TLS termination and client IP; `X-Forwarded-For` /
   `X-Real-IP` are honored **only** when the TCP peer is in
   `GGHSTATS_TRUSTED_PROXIES` (right-to-left walk). Misconfiguration here
   recreates rate-limit / whitelist bypass.
4. **GitHub API** — external dependency; token scopes and rate limits bound
   sync power.
5. **Optional MCP client** — Cursor / other MCP hosts talking to `/mcp` or
   stdio; treated as a privileged local operator unless token + network
   controls say otherwise.
6. **Optional reverse-proxy rules** — `GGHSTATS_REVERSE_PROXY_RULES` same-origin
   embeds; whitelist-exempt prefixes still rate-limited (not an open relay).

### Actors and goals

| Actor | Goal | Primary mitigations |
| ----- | ---- | ------------------- |
| Internet stranger | Read traffic / scrape dashboard / abuse MCP | Loopback default; TLS at edge; whitelist; rate limit; API/MCP tokens; CSP + security headers |
| Client spoofing XFF | Bypass whitelist / rate limit | Trust proxies only; ignore client-supplied XFF otherwise |
| Compromised MCP client | Exfiltrate DB or mutate featured/tracked | `GGHSTATS_MCP_MODE=ro` default; token required for non-loopback HTTP/SSE; row/day caps |
| Stolen PAT | Call GitHub as the operator | Secrets outside git; rotate; prefer fine-grained PAT with least scope |
| Supply-chain tamper | Bad binary / image / install script | Distroless digests, Cosign, SBOM, checksummed `install.sh`, pinned Actions |

### Auth and visibility model (residual risks)

- **JSON API:** when `GGHSTATS_API_TOKEN` is set, handlers require
  `x-api-token` (constant-time compare). When unset, many JSON routes return
  **404** (not a substitute for network isolation).
- **HTML UI:** **not** gated by the API token. Exposure control is bind address,
  IP whitelist, rate limit, and/or `GGHSTATS_API_ONLY=true` (HTML off).
- **Report visibility:** private-repo data in HTML/exports follows
  `GGHSTATS_REPORT_PRIVATE` / settings — mis-set flags leak private traffic
  to anyone who can reach the UI.
- **MCP:** `ro` opens SQLite read-only; `rw` adds featured/tracked mutations.
  Bearer token is **required** for `http`/`sse` on non-loopback.
- **No GitHub App** yet — only PAT (classic or fine-grained).
- **`/metrics`:** restrict at the edge or set `GGHSTATS_METRICS=false`.

### In-process controls (as of 1.7.3+)

- Default bind `127.0.0.1`; optional IP whitelist (fail-closed on bad CIDR).
- Rate limiting with trusted-proxy–aware client identity.
- Security headers + CSP (enforce by default when `GGHSTATS_HEAD_HTML` is empty;
  per-request nonces for dashboard scripts).
- Kernel MPTCP disabled in the binary (`multipathtcp=0` / `SetMultipathTCP(false)`).
- CI gates: `gofmt`/`govet`/`gocyclo`, race tests, coverage ≥ 80%,
  `govulncheck`, gosec, staticcheck, gitleaks, Grype (dir + image), CodeQL; Dependabot for modules/Actions/Docker.

### Operator hardening checklist

1. Run **`v1.7.3+`** (never `v1.7.0`).
2. Prefer [gghstats-selfhosted](https://github.com/hrodrig/gghstats-selfhosted)
   (Traefik/Caddy/Nginx + TLS) for internet-facing deploys.
3. Set **`GGHSTATS_TRUSTED_PROXIES`** to the reverse-proxy CIDRs only.
4. Set **`GGHSTATS_API_TOKEN`** if any JSON/API client is used; do not put the
   token in a public SPA (use a BFF).
5. Keep MCP off in prod unless needed; if on: **loopback** and/or
   **`GGHSTATS_MCP_TOKEN`**, leave **`GGHSTATS_MCP_MODE=ro`** unless writes are
   required.
6. Use whitelist and/or private network for HTML; treat the dashboard as
   sensitive when private repos are included.
7. Patch the host kernel; keep image/binary pins current.
8. Store `.env` / tokens outside the repo; DB path on durable storage with
   tight permissions.

### Out of scope (for this document)

- Physical host compromise, malicious admin, or fully trusted LAN peers.
- Guarantees about GitHub’s own traffic API accuracy or retention.
- Browser XSS in third-party `GGHSTATS_HEAD_HTML` / custom CSS the operator injects
  (CSP may stay report-only when HeadHTML is set).

---

## Supply chain

- Release artifacts: checksums; optional Cosign verification via `install.sh`.
- Container images: distroless, non-root, multi-arch; digests preferred over
  floating tags.
- Go module floor: `replace golang.org/x/net => …` (see `go.mod` /
  `make check-x-net-pin`).
- Watch advisories for `modernc.org/sqlite` and the Go toolchain version in
  `go.mod` / `Dockerfile`.
