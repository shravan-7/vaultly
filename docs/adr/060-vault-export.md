# ADR 060 — Vault export

**Status:** Accepted
**Date:** 2026-12-14
**Context:** API and worker (Slice 6.6)
**Builds on:** ADR-040 (sealed email), ADR-051 (re-verification), ADR-057 (the exports volume), ADR-058 (key derivation)

## Context

Teams need to take their secrets out of Vaultly: to migrate, to back up a
vault on their own terms, or to load a project's environment. An export
holds every value in a vault, so it's as sensitive as the vault itself, and
it has to work on a single self-hosted machine as well as with object
storage.

## Decision

1. **Two formats.**
   - *Encrypted ZIP* (default): every secret not in the trash, as
     `secrets.json` (format `vaultly-export/v1`), plus a `.env` of the API
     keys and environment files and a README. Encrypted with WinZip AES
     (AE-2, AES-256, PBKDF2-HMAC-SHA1 with a random salt per entry, HMAC-SHA1
     authentication, no CRC), which 7-Zip, WinZip, WinRAR and Keka open.
     The password is random (six groups of five unambiguous characters,
     about 170 bits).
   - *.env file*: API keys (`NAME=value`, the name from the label) and
     environment files, in plain text. Other types are left out and
     counted in its header.
2. **Who:** anyone who can reveal the vault's secrets (`reveal_secrets` and
   access to the vault), after re-verifying, like the CSV exports. One
   export at a time per person and vault. Audited as `vault.exported`.
3. **The worker builds it.** The API records the request and queues a task
   holding only the export's id. The worker decrypts the current versions,
   builds the file, stores it and emails the requester. A task that fails
   three times marks the export failed and says so by email.
4. **The link and the password travel apart.** The "ready" email links to
   the export's page in the app, not to the file: downloading needs the
   requester signed in, and still able to reveal the vault. The ZIP's
   password comes in a second email. Neither email holds the file's URL.
5. **Downloads use links valid for an hour.**
   - `EXPORT_STORAGE=local` (default): files live in `EXPORT_DIR`, a
     volume the worker writes and the API reads (0600). The API serves
     them at `/exports/{id}/file?expires&sig`, signed with HMAC-SHA256
     under a key derived from the active master key (HKDF,
     `vaultly/export-link/v1`): rotating the master key ends outstanding
     links. A link can't claim more than an hour.
   - `EXPORT_STORAGE=s3`: any S3-compatible bucket; downloads are presigned
     GET URLs with `Content-Disposition: attachment` and `no-store`.
6. **Files and rows are deleted 7 days after the request**, by the nightly
   purge (`CRON_PURGE_SCHEDULE`), with either storage. `vault_exports` is
   not history, so the app role may delete its rows.

## Consequences

- An export of the `.env` format, and an unzipped archive, are plain text
  on whatever machine downloads them. The UI and emails say so.
- Files at rest: the ZIP is encrypted; the `.env` isn't, for up to 7 days,
  in the volume or bucket. Keep the bucket private, with server-side
  encryption where the service offers it.
- A presigned or signed link works for whoever holds it, for its hour,
  like any download link. It's only handed to the signed-in requester.
- Code: `internal/export`, `internal/service/vault_export.go`,
  `internal/api/handler/vault_export.go`, migration 000035.
