# ADR 039: The database enforces version history

**Status:** Accepted
**Date:** 2026-12-06
**Context:** API Service
**Amended by:** ADR-058 (the owner may re-encrypt `fields_enc` during master key rotation), ADR-059 (the trash purge function)

## Context

ADR-038 binds each sealed blob to its version, so a blob can't be moved to
another version. Two rollbacks remained open to anyone with database write
access, because each blob involved is a genuine one in its right place:

- pointing `secrets.current_version_id` back at an older version;
- renumbering versions so an old one looks newest.

Nothing in the app needs to do either. A version's values never change after
it is written, and restoring an old version appends a copy (ADR-033), so the
current version is always the newest. The guard can therefore be absolute,
like the audit log's (ADR-035).

## Decision

Migration 000017 adds two database invariants. They hold for every role
except the tables' owner and superusers, who can disable triggers. In
production the app connects as `vaultly_app`, which is neither
(`scripts/db/app-role.sql`).

1. **Versions are immutable.** A row trigger on `secret_versions` refuses
   any `UPDATE` that changes anything but `version_label`, the one
   user-editable name. It refuses `DELETE` unless the version's secret is
   already gone (the FK cascade). That is checked against the secret row,
   not the trigger depth, which a role could raise with triggers on its own
   temp tables (caught by the automated security review).

3. **The app role can't delete what it keeps a record of.**
   `scripts/db/app-role.sql` grants `vaultly_app` `DELETE` only on the
   four token tables the worker purges. Workspaces, vaults, secrets and
   share links are soft-deleted or revoked; versions and the audit log are
   immutable. So a secret can't be deleted and rebuilt from an old backup's
   rows. The role also gets no temp tables and no `CREATE` on the schema.

2. **The current version is the newest.** A deferred constraint trigger, on
   `secrets` (insert, or a change to `current_version_id`) and on
   `secret_versions` (insert), checks at commit that the secret's
   `current_version_id` is its highest-numbered version.
   - Deferring the check lets a secret and its first version, or a new
     version and the pointer to it, be written in either order within one
     transaction.

## Consequences

- A rollback or rewrite fails, by raising an exception, instead of silently
  serving old values. The app's own flows (create, edit, restore, label,
  trash, cascades) are unaffected.
- A future feature that really needs to rewrite versions (for example
  version retention, which would delete old versions) must be
  designed against these triggers. It should run as the owner, the way
  migrations do, or delete through the secret's cascade.
- Tests that model an attacker past the database's guard disable the
  immutability trigger inside one transaction (`bypassVersionImmutability`).

## References

- ADR-033 (copy-on-restore), ADR-035 (the same pattern for the audit log),
  ADR-038 (version-bound encryption); SECURITY.md §2.3; DATABASE_SCHEMA §4.10
- Code: `migrations/000017_secret_version_integrity.*`
- Tests: `tests/integration/version_integrity_test.go`, `sealing_test.go`
