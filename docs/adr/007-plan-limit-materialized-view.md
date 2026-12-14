# ADR 007 — Plan Limit Checking: Materialized View with 5-Minute Refresh

**Status:** Superseded by ADR-056 (open source, no plans)
**Date:** 2026-05-16
**Context:** API Service

## Context

Plan limits (vault count, secret count, member count, etc.) must be enforced on every resource-creation request. The implementation choice is between running a COUNT query on each request or using a cached/pre-computed value.

## Decision

Use a PostgreSQL **materialized view** (`workspace_usage`) refreshed every 5 minutes by the worker service's cron scheduler. The `PlanGuardMiddleware` reads from this view — a simple `SELECT` by `workspace_id`, not a COUNT query.

## Alternatives Considered

### Real-time COUNT query per request

- **Pros:** Always accurate — no lag.
- **Cons:** A COUNT query on `secrets` or `vault_memberships` for every resource-creation request adds latency proportional to table size; at scale, this becomes a meaningful overhead on hot creation paths.

### Redis counter per workspace

- **Pros:** Fast reads; can be incremented atomically.
- **Cons:** Risk of drift between Redis and Postgres if a counter increment fails (e.g. after a successful DB insert but before the Redis INCR); requires careful cache invalidation logic; adds operational complexity.

### Application-level in-memory cache

- **Pros:** Fastest reads.
- **Cons:** Not shared across multiple API instances; invalidation is complex.

## Rationale

The materialized view approach:

- Uses PostgreSQL natively — no extra cache layer, no drift risk.
- `REFRESH MATERIALIZED VIEW CONCURRENTLY` does not block reads during refresh.
- The 5-minute eventual consistency is explicitly acceptable — a user hitting a limit may briefly create one extra resource before the view refreshes. This is a known, bounded, and acceptable tradeoff.
- The `workspace_usage` view is a single point of truth for all plan enforcement — easy to reason about and audit.

## Consequences

- Plan limits are eventually consistent (up to 5-minute lag).
- The `CONCURRENTLY` refresh requires a unique index on `workspace_id` in the materialized view.
- If the worker is down, the usage view will become stale. The API should log a warning if `refreshed_at` is more than 10 minutes old.

## References

- Workspace usage view: `apps/api/migrations/000016_workspace_usage_view.up.sql`
- Plan guard middleware: `apps/api/internal/api/middleware/plan_guard.go`
- Refresh scheduler: `apps/api/internal/worker/scheduler/scheduler.go`
