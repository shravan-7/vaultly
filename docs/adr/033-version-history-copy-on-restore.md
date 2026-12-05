# ADR 033 — Version history: copy-on-restore, mutable labels

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service / Web

## Context

Slice 1.4 appends a version whenever a secret's values change (ADR-032).
Slice 1.5 lets users browse that history, read an old version, restore it,
and name versions.

## Decision

1. **Restore appends; it never rewinds.** Restoring version *k* decrypts it,
   re-seals the values with a fresh nonce, and appends them as version *n+1*,
   which becomes current. Existing rows are never modified or deleted, so the
   history stays a complete record of what the secret held and when.
   Re-sealing rather than copying the blob means no two versions share a
   ciphertext.

2. **Restore takes the same row lock as edits** (`LockForUpdate`), so an edit
   and a restore racing on one secret get consecutive version numbers.
   Restoring the version that's already current is a `409 conflict` (it would
   only duplicate it). Trashed secrets can't be restored to a version until
   they're out of the trash.

3. **Viewing is read-only.** `GET …/versions/{vid}?reveal=true` decrypts that
   version (same secret-bound associated data as every version) with
   `Cache-Control: no-store`, and changes nothing. Without `reveal` it returns
   metadata only. The history listing never reads ciphertext.

4. **The label is a version's one mutable attribute.** `PATCH
   …/versions/{vid}/label` sets a trimmed label of up to 64 characters; an
   empty label clears it (NULL). Values, number, author and timestamp are
   immutable.

5. **Authors are named.** History rows carry the creator's email (joined at
   read time), so the ledger reads as who-changed-what. In Milestone 1 that's
   always the owner; Milestone 2's members make it meaningful.

6. **Versions are reachable only through their secret.** Every query joins
   the secret and filters on its vault and workspace, so a version id under
   another secret (even the same user's) is 404.

## Consequences

- Version storage grows with every value change and restore. There is no
  pruning in v1; a retention policy can come with plan limits (Milestone 6).
- Slice 1.7 adds audit entries for viewing a version and for restores.

## References

- MILESTONES.md Slice 1.5; ADR-032; API_SPEC.md §10
- Code: `internal/service/secret_version.go`,
  `internal/api/handler/secret_version.go`, `sqlc/queries/secrets.sql`
- Web: `components/secrets/version-history.tsx`,
  `components/secrets/opened-sheet.tsx`
