# ADR 020 — Session IP persistence + trusted proxies

**Status:** Accepted (revised 2026-07-27)
**Date:** 2026-07-23
**Context:** API Service

> **Revision (2026-07-27) — Gin→Chi migration ([ADR-023](023-router-chi-over-gin.md)).**
> Gin's `engine.SetTrustedProxies` + `c.ClientIP()` is replaced by a hand-rolled
> `internal/api/middleware/realip` package that ports Gin's exact algorithm:
> parse the immediate peer from `RemoteAddr`; if untrusted, ignore
> `X-Forwarded-For` (spoofing blocked); if trusted, walk XFF **right-to-left**
> and return the first untrusted hop. The **loopback-only default**
> (`127.0.0.0/8`, `::1/128`) and the **fail-fast startup validation** of
> `TRUSTED_PROXIES` (via `ParseTrustedProxies`, surfaced through
> `router.Setup`'s error return) are preserved. Chi's `middleware.RealIP` was
> rejected — it checks only the immediate peer and takes the leftmost XFF,
> without the chained-proxy walk. Handlers read the resolved IP via
> `middleware.ClientIPFromContext(ctx)` instead of `c.ClientIP()`. A full
> spoofing/hop test matrix lives in `realip_test.go`; behavior is preserved.

> **Revision (2026-12-23, [ADR-083](083-workspace-ip-allowlist.md)).** The address now decides
> access too. All `X-Forwarded-For` lines are read, not only the first; `address:port` entries are
> understood; and an entry that isn't an address ends the walk instead of being skipped.

## Context

The `refresh_tokens` table has an `ip_address INET` column, but until this ADR
nothing ever wrote to it. `RefreshTokenService.Issue` accepted the client IP and
immediately discarded it (`_` parameter); `Rotate` threaded it through to `Issue`
for nothing. For a product whose stated differentiator is auditable access to
secrets, "who refreshed a session, from where" was unrecorded.

Separately, the IP that *would* have been recorded came from Gin's `ClientIP`,
which honors `X-Forwarded-For` according to the engine's trusted-proxy
configuration. Gin's default trusts everyone (`0.0.0.0/0`, `::/0`), so a client
could set `X-Forwarded-For` to anything and have that value recorded — and, once
the audit log is wired, logged as fact. Recording an attacker-controlled value
as the client address defeats the purpose of an audit field.

Two problems, one fix each: populate the column, and only believe `X-Forwarded-For`
from sources the operator has vouched for.

## Decision

Four decisions:

1. **Persist the client IP on every issued/rotated refresh token.** `Issue`
   parses the IP string to a `*netip.Addr` and stores it in
   `CreateRefreshTokenParams.IpAddress`. `Rotate` already forwards the IP to
   `Issue`, so rotation records it transitively. The handler passes
   `c.ClientIP()`.

2. **Malformed or empty IP stores NULL, never failing the request.** The IP is an
   audit field, not an auth check: a request with no resolvable address still
   issues a valid token; the row simply records no address. `parseIP` returns
   `nil` for `""` or an unparseable string rather than erroring. This keeps
   issuance robust (a bad `X-Forwarded-For` from an untrusted client, or a Unix
   socket peer, cannot block login).

3. **`netip`, not `net`.** sqlc generates the column as `*netip.Addr`
   (`internal/database/sqlc/models.go`), so parsing with `net/netip` avoids a
   conversion and matches the storage type directly.

4. **`TRUSTED_PROXIES` config, loopback-only by default.** A new config field
   `TrustedProxies []string` is parsed from the comma-separated `TRUSTED_PROXIES`
   env var; unset → `["127.0.0.0/8", "::1/128"]`. The router calls
   `engine.SetTrustedProxies(cfg.TrustedProxies)` so `ClientIP` honors
   `X-Forwarded-For` only from those addresses. A request not from a trusted
   proxy has its header ignored, so a client cannot spoof the audit IP. Behind a
   load balancer, the operator sets `TRUSTED_PROXIES` to the LB's address.

   Two sub-decisions:

   - **Fail fast on a bad entry.** `router.Setup` now returns an error;
     `SetTrustedProxies` validates each entry (IP or CIDR) and a malformed
     `TRUSTED_PROXIES` is a startup error, not a silent trust-everyone or
     trust-no-one fallback. `main` fatals on it.
   - **Parse the slice explicitly.** The env loader does not split
     comma-separated env strings into slices with the whitespace-trim and
     blank-collapse this field needs, so `parseTrustedProxies(os.Getenv(...))`
     reads and splits the value in `Load` (once, at startup) rather than per
     request. This is the fix the analysis (P4 #17) recommended for the CORS
     origins `os.Getenv`-per-request smell: read config values once at
     construction. (At the time of this ADR the loader was viper's
     `GetString`; ADR-022 later swapped to `caarlos0/env`, but the
     explicit-parse decision stands — neither loader's built-in splitting does
     the trimming.)

## Consequences

- **The audit field is populated.** Every refresh token issued at login or
  rotation records the requesting client IP; the mock store persists it too, so
  the behaviour is testable without a database.
- **The audit IP is not spoofable by default.** With the loopback-only default,
  only a local proxy's `X-Forwarded-For` is believed. Deployments behind a real
  proxy opt in explicitly via `TRUSTED_PROXIES`.
- **Misconfiguration is loud.** A typo in `TRUSTED_PROXIES` stops the server at
  startup with a clear error instead of degrading `ClientIP` silently.
- **`router.Setup` returns an error.** Touches the single caller (`main`).
- **Trade-off: the default trusts only loopback.** A deployment behind a reverse
  proxy that forgets to set `TRUSTED_PROXIES` will record the proxy's address,
  not the real client — a known, documented limitation with an explicit remedy,
  preferred over the unsafe (trust-all) default.

## Alternatives considered

- **Leave `ClientIP` trusting everyone (Gin default).** Rejected: an
  attacker-controlled `X-Forwarded-For` would populate the audit field,
  defeating its purpose.
- **Trust no one (empty list → `RemoteAddr` always).** Rejected: it loses the
  real client address behind any reverse proxy, making the audit field useless
  in the common deployment shape. The loopback default + operator override is
  the safe middle.
- **Validate proxy entries in `config.Load` rather than via `SetTrustedProxies`.**
   Rejected: duplicates Gin's validation. Gin already returns a precise error;
   surfacing it at startup (via `Setup`'s error return) is enough.
- **Make `TRUSTED_PROXIES` decode into `[]string` automatically.** Rejected: the
   env loader's built-in separator split does not do the whitespace-trim and
   blank-collapse this field needs, so the explicit `parseTrustedProxies` is
   simpler. (When this ADR was written the loader was viper with mapstructure,
   which needed a custom decoder hook for the same reason; ADR-022 swapped the
   library but reached the same conclusion.)

## Out of scope

- **The `audit_logs` table** (separate, future) will consume the same trusted
  `ClientIP`; this ADR only populates the refresh-token column and establishes
  the trusted-proxy posture.
- **IP-based rate limiting / geo blocking.** A future feature; the recorded IP
  enables it.
- **`SELECT ... FOR UPDATE`** and other concurrency hardening — unrelated to IP
  recording.

## References

- `docs/SECURITY.md` §3.2 (Refresh Token — Client IP & trusted proxies)
- [ADR 011 — Opaque-token module](011-opaque-token-module.md) — the opaque token
  whose row now records the client IP
- [ADR 017 — Atomic refresh rotation](017-atomic-refresh-rotation.md) — the
  `RefreshTokenStore` this ADR extends with `ip_address`
- Config: `apps/api/internal/config/config.go`; router
  `apps/api/internal/api/router/router.go`; service
  `apps/api/internal/service/refresh_token.go`
