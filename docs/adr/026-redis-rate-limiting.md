# ADR 026 — Wire Redis; rate-limit the auth endpoints

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service

## Context

`REDIS_URL` has been required config since the start, but nothing connected to
it. The architecture gives Redis three jobs: the asynq job queue, rate limiting
(PRD §17, `ulule/limiter/v3` with a Redis store), and WebSocket pub/sub. Only
one has a consumer today. The unauthenticated auth endpoints exist, and
SECURITY.md already relied on rate limiting for them: it is the stated
mitigation for register's inherent account-existence signal (§3.6), and it is
the only brake on credential guessing and reset-email bombing.

## Decision

1. **Connect at startup, check in readiness.** `database.NewRedis` parses
   `REDIS_URL` with `REDIS_MAX_RETRIES` / `REDIS_POOL_SIZE` and pings once, so a
   bad URL or password is a startup error, like the database. `/readyz` pings
   Postgres and Redis.

2. **Per-IP fixed-window limit on the unauthenticated auth endpoints.**
   `RATE_LIMIT_AUTH_RPM` (default 10/min, PRD §17) is one budget shared by
   register, login, password-reset request and confirm, email-verification
   request, and verify-email. The response carries `X-RateLimit-*` headers;
   going over returns `429 rate_limit_exceeded` with `Retry-After`. The key is
   the RealIP-resolved client IP (ADR-020): IPv4 per address, **IPv6 per
   /64**, since one client typically controls a whole /64 and could rotate
   through 2^64 addresses. `/auth/refresh` and `/auth/logout` are excluded:
   they need high-entropy tokens, and the web client refreshes on every page
   load.

3. **Our own ~30-line counter instead of `ulule/limiter/v3` (a PRD deviation).**
   The library's last release, v3.11.2, is from May 2023. Its module also
   requires gin (which ADR-023 removed) and fasthttp. A fixed window is one
   atomic `MULTI { INCR; EXPIRE NX }` on go-redis v9, which the codebase needs
   anyway. `ratelimit.RedisStore` implements the `middleware.RateLimitStore`
   port, so swapping in a sliding-window or library store later only touches
   the adapter. The PRD's observable behavior (limits, headers, 429) is
   unchanged.

4. **Degrade, don't drop.** If Redis errors, `ratelimit.FallbackStore` counts
   in an in-process `MemoryStore` instead, so the limit becomes per instance
   rather than disappearing. Redis is retried on every request, so recovery is
   immediate. Each fallback request logs a warning, and `/readyz` reports the
   outage. Only if the fallback also errors (it can't today) does the
   middleware let a request through. Rejected: failing closed, because a Redis
   outage would then take sign-in down. Plain fail-open was the first version
   of this PR; a security review flagged that it drops the protection exactly
   when an attacker can cause or wait for an outage.

5. **E2E isolation.** `cmd/e2edb -redis` gives the E2E API logical DB 15,
   flushed per run, so its 127.0.0.1 traffic never spends the dev API's budget.

## Consequences

- **The API now needs Redis to start.** Development already runs it
  (`make dev-infra`), and CI's E2E job has a Redis service. The integration
  suite starts one with testcontainers.
- **Fixed windows allow bursts at a window boundary**: up to 2× the limit
  across two adjacent seconds. That's acceptable for abuse protection at
  10/min. A sliding window is a store-only change if needed.
- **Per-instance during an outage:** with N instances, an attacker gets up to
  N × the limit until Redis returns.
- **Shared NAT** (an office or a carrier), or an IPv6 /64 shared by several
  users, shares one budget. 10/min per IP is
  the PRD's figure. Revisit with per-account lockouts (SECURITY.md threat
  model) if real users hit it.
- **No per-account limit yet.** Distributed guessing against one email from
  many IPs is not throttled. That belongs with the brute-force lockouts.
- **Still not using Redis:** the asynq job queue (the worker has no jobs yet)
  and the PRD's per-user, plan-based limits for authenticated endpoints (they
  need workspaces and plans).

## References

- PRD §17 (Rate Limiting); SECURITY.md §3.6–3.7; ENV_VARS.md §3.3
- [ADR 020 — Session IP / trusted proxies](020-session-ip-trusted-proxies.md)
- [ADR 023 — chi over gin](023-router-chi-over-gin.md)
- Code: `internal/database/redis.go`, `internal/ratelimit/redis.go`, `internal/api/middleware/ratelimit.go`
