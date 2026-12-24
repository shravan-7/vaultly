# ADR 085 — Deleted vaults and workspaces

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Worker / Web
**Amends:** ADR-031 decision 6 (soft delete), ADR-030
**Builds on:** ADR-039 (the app role deletes no secret), ADR-059 (the trash purge)

## Context

Deleting a vault or a workspace set `deleted_at` and nothing more. The app said its secrets were
gone. They stayed in the database, encrypted, for good, and nobody could bring them back: neither
deleted nor recoverable.

## Decision

1. **A deleted vault waits in the trash** for `TRASH_RETENTION_DAYS`, as a secret does. Whoever may
   delete vaults (owner, admins) sees it at `GET /vaults/deleted` and brings it back with
   `POST /vaults/{id}/restore`: its secrets, its own trash, and the grants that haven't ended since.
   If a live vault has its name by then, the restore is a 409 and one of them has to be renamed.
2. **A deleted workspace waits too.** Only its owner sees it and can restore it, with its vaults,
   members and settings, and only from an address its allowlist permits. Its name and slug are free
   meanwhile, so they may be taken. Restoring needs what deleting does: a second factor and recent
   re-verification.
3. **Then the secrets go.** `purge_deleted_vaults(older_than, batch_size)` deletes vaults that were
   deleted, or whose workspace was, before the cutoff, whole: secrets, versions, share links,
   grants, requests. It has the limits of `purge_trashed_secrets`: owned by the owner role, run
   only by `vaultly_app`, at least 24 hours, a bounded batch, rows being restored skipped. It
   records `secret.purged` for each secret and `vault.purged` for each vault.
   A vault with an export still stored waits until the export purge has deleted the file.
4. **The database guards the purge.** It trusts `deleted_at`, so a trigger on both tables stamps it
   for every role but the owner: a compromised app can't backdate a vault. Nor can it move something
   live to where the purge would take it: a vault never changes workspace, and a secret moves only
   to a live vault of its own workspace.
5. **A restore gives no access back that should have ended.** Deleting a vault or a workspace revokes
   its share links, as trashing a secret does (ADR-036). Restoring revokes any that are left, for
   ones deleted before this. Restoring a workspace also ends the memberships, grants and open invitations of people
   whose account was deleted meanwhile. Service account tokens work again with their workspace.
6. **A workspace's row and its audit log stay** after its vaults are purged. They hold no secret,
   and the log is what shows what happened. A workspace past the retention can't be restored, even
   if the purge hasn't run yet: it would come back empty the next morning.

## Consequences

- The first purge after upgrading deletes, for good, every vault deleted longer ago than the
  retention. The changelog says so, and how to look first.
- Backups still hold purged secrets until they expire themselves.
- Code: migration 000056, `internal/service/{vault,workspace,trash_purge}.go`,
  `apps/web/components/trash`.
