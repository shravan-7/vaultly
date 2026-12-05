# ADR 029 — Wire the worker; scheduled purge of expired auth tokens

**Status:** Accepted
**Date:** 2026-12-05
**Context:** Worker / API Service

## Context

ADR-003 planned a worker binary sharing `internal/` with the API, running
asynq jobs from Redis. `cmd/worker` was a stub ("Milestone 8"). Meanwhile four
auth-token tables grew without bound: `refresh_tokens`,
`revoked_access_tokens`, `password_resets`, and `email_verification_tokens`.
Expired rows can never be used again. ADR-024 purged the access-token denylist
on every logout as a stopgap, "until the worker is wired."

## Decision

1. **Wire the worker with asynq (v0.26, maintained).** The real server uses
   `WORKER_CONCURRENCY` and the three weighted queues (`critical`, `default`,
   `low`) from the documented `WORKER_*` variables. A scheduler (UTC) enqueues
   periodic tasks. Startup fails fast on a bad database, Redis URL, or cron
   spec, and SIGINT/SIGTERM shut both down cleanly.

2. **`internal/jobs` owns task definitions.** It holds the task type names,
   queues, constructors, and the handler mux, so producers and the worker share
   one definition.

3. **First job: `maintenance:purge_expired_tokens`** on the `low` queue,
   scheduled by `CRON_PURGE_SCHEDULE` (default `0 2 * * *`).
   `TokenCleanupService` deletes `expires_at < now()` rows from all four tables
   and logs the counts. A failure returns an error, so asynq retries with
   backoff. Completed tasks are kept for `WORKER_TASK_RETENTION_HOURS`.

4. **The per-logout denylist purge moves here** (ADR-024 Decision 6), so
   logout is one write again.

5. **Reuse `CRON_PURGE_SCHEDULE`** rather than adding a variable. It was
   documented for "the purge job"; the soft-delete purge will join the same
   schedule when it exists.

## Consequences

- Token tables are bounded to about a day of expired rows, regardless of
  traffic.
- **The worker must run** for the purge to happen (`make dev-worker` locally;
  a separate container in production, per ADR-003). If it doesn't, nothing
  breaks: expired rows are inert, they just accumulate.
- A replay of a refresh token that is both revoked and expired now returns
  "invalid" instead of triggering reuse detection once the row is purged.
  That's harmless: an expired token can't be used, and the session it came
  from is already over.

## References

- ADR-003 (worker shares the codebase), ADR-024 (denylist), ADR-026 (Redis)
- ENV_VARS.md §3.10
- Code: `cmd/worker/main.go`, `internal/jobs/`, `internal/service/cleanup.go`,
  `internal/repository/postgres/cleanup_store.go`
- Test: `tests/integration/jobs_test.go` (real asynq + Redis + Postgres)
