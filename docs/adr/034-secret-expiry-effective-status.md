# ADR 034 — Secret expiry: effective status plus a daily job

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service / Worker / Web

## Context

Slice 1.6 asks for a daily job (00:00 UTC) that flips secrets past their
`expires_at` to `status = 'expired'`. Done alone, a secret that expires at
09:00 would read as `active` for up to a day, and the status filter would lie
for that long.

## Decision

1. **Reads use the effective status.** An `active` secret whose `expires_at`
   has passed is reported as `expired` at once (`service.EffectiveStatus`),
   and the list's `status` filter matches on the same expression in SQL.
   Clients never see a stale `active`.

2. **The daily job persists it.** `maintenance:expire_secrets` (default
   queue) runs on `CRON_EXPIRY_CHECK_SCHEDULE` (default `0 0 * * *`, UTC):
   one `UPDATE` sets `status = 'expired'` on every active secret past its
   date, using the partial `secrets_expires_at_idx`. It's idempotent, leaves
   `updated_at` alone (nobody edited the secret), and logs the count. A
   failure returns an error, so asynq retries it. Persisting matters for what
   comes next: access requests (Milestone 3) and expiry emails (Milestone 5)
   key off the stored status.

3. **Expired secrets stay readable.** Expiry is a status, not a lock: reveal,
   versions and edits keep working. Setting a new future date (or clearing
   it) re-opens an expired secret, and restoring one from the trash returns it
   as `expired` if its date passed meanwhile.

4. **Expiry dates must be in the future when set.** The web picker chooses a
   calendar day and expires the secret at the end of that local day. An
   unchanged past date on an expired secret isn't re-sent on edit, so editing
   other fields still works.

5. **Tag autocomplete is workspace-wide.** `GET /tags` returns the tags in
   use across the workspace (untrashed secrets in live vaults) with counts,
   most used first, capped at 200, so tags are reused across vaults instead
   of drifting into near-duplicates.

## Consequences

- The worker must run for stored statuses to catch up. If it doesn't, nothing
  user-visible is wrong, because reads use the effective status.
- Expiry warnings (email, WebSocket) are deferred to Milestone 5/7.

## References

- MILESTONES.md Slice 1.6; ADR-029 (worker); ENV_VARS.md §3.10
- Code: `internal/service/expiry.go`, `internal/jobs/jobs.go`,
  `cmd/worker/main.go`, `sqlc/queries/secrets.sql`
- Web: `components/secrets/secret-list.tsx`, `secret-form.tsx`,
  `secret-detail.tsx`, `tag-input.tsx`
