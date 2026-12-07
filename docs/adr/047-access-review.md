# ADR 047 — Access review

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access grants), ADR-045 (access requests), ADR-046 (grant expiry), ADR-035 (audit log)

## Context

Milestone 3 records every access change in the audit log and keeps grants
in `vault_memberships`. Owners and admins still had no single view of who
can open what, and the audit log couldn't be narrowed to one vault or one
person.

## Decision

1. **The overview reads grants, not requests.** `GET /vault-access` lists
   live grants (unrevoked, unexpired, of live members to live vaults) with
   the request that made each one, if any. A direct grant and an approved
   request look the same. Owners and admins are listed apart, by role: they
   open every vault without a grant.

2. **Filters:** a vault, a person, and "expiring within N days". It is
   paged by offset like the other workspace lists, with a separate count
   under the same filters.

3. **My access** (`/vault-access/mine`) is open to everyone in the
   workspace and only ever returns the caller's own grants.

4. **Export** streams the filtered grants as CSV, reusing the audit
   export's formula defusing. It reads the first page, then records
   `vault.access_exported` (filters and row count), then writes, so a
   failure up to that point is a clean JSON error and every export is
   audited.

5. **Audit filters by vault and by person** read the events' own fields
   rather than a new column:
   - a vault: the vault's own events, or any event naming it as `vaultId`
     in metadata;
   - a person: their `member` events, or any event naming them as
     `userId`.

   `resource_type=vault_access` selects the `vault.access_*` events, which
   are recorded on their vault. No row is stored with that type.

## Consequences

- Metadata filters scan a workspace's log rather than use an index. The
  workspace and time filters keep that bounded. An expression index can
  follow if logs grow.
- System events (expiry) show "System" as their actor in the log.
