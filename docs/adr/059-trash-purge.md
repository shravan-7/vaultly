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
   with `status = 'trashed'` and `deleted_at` older than `older_than`, and
   refuses an `older_than` under a day (and a batch outside 1–1000). A
   compromised app can at worst purge what has been in the trash for over a
   day; the secrets themselves and everything not trashed are untouched.
3. **Only `vaultly_app` may call it.** The migration revokes `EXECUTE` from
   `PUBLIC`; `app-role.sql` grants it to `vaultly_app`.
4. **The record stays.** For each secret it inserts a `secret.purged` audit
   entry (actor `system`, the secret's label, when it was trashed), then
   deletes the secret; its versions and share links go by `ON DELETE
   CASCADE` (the version trigger allows a version to go with its secret).
   The secret's earlier audit history is untouched.
5. **A restore in progress wins.** Rows are taken `FOR UPDATE SKIP LOCKED`:
   a secret being restored is left for the next night, and a restore that
   arrives during a purge waits, then finds nothing (404).
6. **The worker runs it nightly** on `CRON_PURGE_SCHEDULE`, in batches of
   200 (one transaction each), with `TRASH_RETENTION_DAYS` (default 30,
   1–3650). Every scheduled job now logs its start, its result and its
   duration.

## Consequences

- Purged secrets are gone: there is no undo after the retention.
- Database backups still hold purged secrets until the backups themselves
  expire.
- Code: migration 000034, `internal/service/trash_purge.go`,
  `internal/jobs`, `scripts/db/app-role.sql`.
