# ADR 035 — Append-only audit log, recorded with the change

**Status:** Accepted. Amended by ADR-076: entries can have a retention
**Date:** 2026-12-05
**Context:** API Service / Database / Web

## Context

Slice 1.7 adds the audit log the product promises ("every opening is
logged"). SECURITY.md §9 asked for append-only rows enforced at the database
permission level, and for system events to carry `actor_email = "system"`.
Two questions were open: how a single application role can be stopped from
rewriting history, and how to make sure no change (or opening) happens
without its record.

## Decision

1. **The database enforces append-only.** A row trigger refuses `UPDATE`
   and `DELETE`, and a statement trigger refuses `TRUNCATE`, whatever
   privileges the role holds. Two narrow exceptions (tightened in migration
   000014 after the post-merge review):
   - The users FK's own `ON DELETE SET NULL`: only `actor_id` → NULL, every
     other column unchanged, and only as that referential action (it runs as
     a nested trigger, `pg_trigger_depth() > 1`). Deleting a user can't be
     blocked by their history; the `actor_email` snapshot keeps the record
     readable. The same update issued directly is refused.
   - A deliberate door: `SET LOCAL vaultly.audit_purge = 'on'` inside a
     transaction allows `DELETE` and `TRUNCATE`, for a future retention job
     and test resets, but only when both the current role and the login
     role (`session_user`) have the table owner's privileges (migration
     000016). The login check matters: a FK cascade, such as deleting a
     workspace, runs as the owner, so a `current_user` check alone would let
     the app role purge history through it. Nothing in the app sets the flag.

   **What this does and doesn't stop.** It stops application bugs and any
   role that isn't the table's owner, even one granted `UPDATE`/`DELETE`.
   It can't stop the owner or a superuser: they can disable or drop the
   triggers. So the guarantee against a compromised app depends on the app
   not connecting as the owner. Production must run migrations as the owner
   role and connect the API and worker as a separate non-superuser role with
   only `INSERT, SELECT` on `audit_logs` (SECURITY.md §9). The role setup
   is `apps/api/scripts/db/app-role.sql`. In development the
   app connects as the owner, so there the trigger is a guard against
   mistakes, not against an attacker.

2. **A change and its record commit together.** Services record inside the
   same `RunInTx` as the change (the audit store is tx-aware), so a failed
   record rolls the change back. Workspace creation runs one transaction per
   slug attempt, because a unique violation aborts the transaction it happens
   in.

3. **No opening without its record.** A reveal (current or old version)
   decrypts, records `secret.viewed` / `secret.version_viewed`, and only then
   returns the values. If recording fails, the reveal fails.

4. **What is recorded.**
   - `secret.created`, `.updated` (which metadata changed; whether values
     changed, and the version), `.viewed`, `.deleted`, `.restored`,
     `.version_viewed`, `.version_restored`, `.version_labeled`.
   - `secret.expired`: a system event (no actor, shown as `system`) the
     daily expiry job records for each secret it expires, in the same
     transaction as the status change.
   - `vault.created`, `.updated`, `.deleted`.
   - `workspace.created`, `.renamed`, `.deleted`.
   - Each entry carries: actor id, an email snapshot taken at insert, the
     resource id and label, the client IP (the trusted RealIP), the user agent
     (≤ 512 chars), and metadata.

   Metadata never contains secret values. Metadata-only reads (lists, the
   history, a version without `reveal`) aren't recorded: they aren't openings.
   Share-link events arrive with Slice 1.8.

5. **Keyset cursor pagination.** Newest first, ordered by `(created_at, id)`
   on `(workspace_id, created_at DESC, id DESC)`. The cursor is an opaque
   base64url of the last row's timestamp and id, so it's stable under
   concurrent inserts and never uses OFFSET. `created_at` uses
   `clock_timestamp()`, so entries within one transaction still order. Filters:
   actor, action, resource type and id, and a `[from, to)` range.

6. **Export is a direct CSV download for now.** The spec'd background job
   (`POST /audit-logs/export` → S3 → email) needs S3 and email, which don't
   exist yet (Milestone 6). `GET /audit-logs/export` streams the filtered log
   as CSV (≤ 10,000 rows) with the same filters. Cells that start with
   `= + - @` are prefixed with `'` so spreadsheets don't run them as formulas.

7. **Web.** The ledger (newest first) uses infinite scroll with a "Load older
   entries" fallback, filters, and the CSV export.
   - Action badges follow DESIGN.md's red rule: openings and deletions,
     irreversible facts, are red; creations and restores are indigo; edits
     are neutral.
   - Resources link back to the vault or secret while they can still be
     opened.

## Consequences

- Audit rows are never physically deleted (since ADR-076: unless the
  operator sets `AUDIT_RETENTION_DAYS`). This is PRD §4's decision, not
  a gap. The free plan *shows* only the last 30 days and Pro shows
  everything, so the 30-day view is a query window that arrives with plan
  enforcement (Milestone 6), not a deletion job. If table size ever
  matters, the answer is time-based partitioning or archiving, not
  deleting history. The purge door is kept for test resets and any future
  owner-run archive.
- Milestone 3 (members) adds role-based visibility: members see only their
  own events.

## References

- MILESTONES.md Slice 1.7; SECURITY.md §9; API_SPEC.md §13;
  DATABASE_SCHEMA §4.13
- Code: `migrations/000012_audit_logs.*`, `migrations/000014_audit_guard_tighten.*`, `internal/service/audit.go`,
  `internal/repository/postgres/audit_store.go`,
  `internal/api/handler/audit.go`, `internal/api/middleware/requestinfo.go`
- Web: `components/audit/`, `lib/audit/`, `services/audit.ts`
