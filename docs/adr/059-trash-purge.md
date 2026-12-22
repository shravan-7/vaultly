# ADR 059 — The trash purge

**Status:** Accepted
**Date:** 2026-12-14
**Context:** Worker (Slice 6.5)
**Amends:** ADR-039 (the app role deletes no secret: one function may)
**Builds on:** ADR-035 (append-only audit log), ADR-056 decision 9

## Context

Trashing a secret is a soft delete: it stays restorable, with its versions
and share links. Nothing ever deleted it, so the trash grew forever. The
worker connects as `vaultly_app`, which ADR-039 denies `DELETE` on
`secrets` so a compromised app can't destroy what it keeps a record of.
Granting that `DELETE` would undo the guarantee; running the purge as the
owner would put the owner's credentials in the worker.

## Decision

1. **One owner-defined function does the purge:**
   `purge_trashed_secrets(older_than interval, batch_size int)` (migration
   000034). It is `SECURITY DEFINER`, so it runs with the owner's rights,
   with `search_path` fixed to `pg_catalog, public, pg_temp` and every
   table schema-qualified, so a caller can't redirect what it touches.
2. **It can't be used to empty the trash early.** It deletes only secrets
   with `status = 'trashed'` and `deleted_at` before a cutoff of
   `now() - older_than`, and refuses a cutoff less than a day ago (checked
   on the cutoff itself: intervals mixing months and days, such as
   `1 month -31 days`, compare as a day or more but land later). Since
   migration 000049 that day is 24 hours, as a day follows the session's
   time zone, which any role may set (ADR-076). It also
   refuses a batch outside 1–1000.
3. **The trash time is the database's.** The function trusts
   `secrets.deleted_at`, which the app role could otherwise write. A
   `BEFORE INSERT OR UPDATE` trigger (`secrets_trash_time`) sets it for
   every role but the owner: the time of the write (`clock_timestamp()`, not the transaction start) when a secret is trashed, unchanged
   while it stays trashed, NULL otherwise. So a compromised app can't
   backdate a secret into the purge.

   What a compromised app can still do, plainly: the retention is the
   caller's argument, so it can purge anything trashed over a day ago, even
   inside `TRASH_RETENTION_DAYS`; and it can trash any secret (as a person
   with the permission can) and have it purged a day later. That leaves at
   least a day to notice and restore, a `secret.purged` audit entry per
   secret, and the backups. Holding the retention in the database, where
   the app can't change it, would close the first part; the one-day floor
   was judged enough for now.
4. **Only `vaultly_app` may call it.** The migration revokes `EXECUTE` from
   `PUBLIC`; `app-role.sql` grants it to `vaultly_app`.
5. **The record stays.** For each secret it inserts a `secret.purged` audit
   entry (actor `system`, the secret's label, when it was trashed), then
   deletes the secret; its versions and share links go by `ON DELETE
   CASCADE` (the version trigger allows a version to go with its secret).
   The secret's earlier audit history is untouched.
6. **A restore in progress wins.** Rows are taken `FOR UPDATE SKIP LOCKED`:
   a secret being restored is left for the next night, and a restore that
   arrives during a purge waits, then finds nothing (404).
7. **The worker runs it nightly** on `CRON_PURGE_SCHEDULE`, in batches of
   200 (one transaction each, at most 30 minutes a night), with `TRASH_RETENTION_DAYS` (default 30,
   1–3650). Every scheduled job now logs its start, its result and its
   duration.

## Consequences

- Purged secrets are gone: there is no undo after the retention.
- Database backups still hold purged secrets until the backups themselves
  expire.
- Code: migration 000034, `internal/service/trash_purge.go`,
  `internal/jobs`, `scripts/db/app-role.sql`.
