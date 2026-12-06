# ADR 032 — Secret storage, versioning and reveal

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service / Web

## Context

Slice 1.4 stores the product's actual payload: secret values. ADR-002 chose
one AES-256-GCM blob per version, and ADR-010 chose the Go stdlib. This ADR
records the details those left open: how ciphertexts are bound to their rows,
when a version is created, how concurrent edits stay consistent, and how
values reach the browser.

## Decision

1. **`internal/crypto.Cipher`** seals with a fresh 12-byte nonce from
   `crypto/rand` per call and stores `base64(nonce ‖ ciphertext ‖ tag)`.
   `Open` returns one error (`ErrDecrypt`) for every failure, so a caller
   can't tell tampering from a wrong key.

2. **Ciphertexts are bound to their secret.** Each blob is sealed with
   associated data `vaultly/secret/v1:<secret id>`. GCM authenticates it, so a
   blob copied into another secret's row (by anyone with database write
   access) fails to decrypt instead of revealing the wrong secret. The service
   picks the secret id before the insert so the first version can be bound to
   it. *Amended by ADR-038:* blobs are now bound to their version too
   (`vaultly/secret/v2:<secret id>:<version id>`, stored with a `v2:`
   prefix), so a blob can't move between versions of one secret either.

3. **`VAULT_MASTER_KEY` must be 64 hex characters (32 bytes),** checked at
   config load; anything else stops startup, and the error never echoes the
   value (SECURITY.md §2.2). CI generated a base64 key before; it now uses
   `openssl rand -hex 32`.

4. **Schemas per type.** Each of the five types has a fixed field set with
   required fields (password: `password`; api_key: `key`; env_file:
   `content`; ssh_key: `privateKey`; db_credential: `host`, `password`).
   Unknown fields are rejected, absent optional fields are stored as `""` so
   every version of a type has the same shape, and each field is capped at
   64 KiB. JSON request bodies are capped at 1 MiB.

5. **A version is a change of values.** Create writes version 1. PATCH with
   `fields` decrypts the current version and appends a new one only if the
   values differ; metadata-only edits (label, tags, environment, expiry)
   don't version. History is never rewritten.

6. **Edits serialize on the secret row.** The edit locks the bare
   `secrets` row (`SELECT … FOR UPDATE`) and reads the current version in a
   *separate* statement. The first version joined the version row into the
   locking query. Under READ COMMITTED, a transaction that waited on the lock
   re-checks only the locked row, while the joined row stayed stale, so the
   re-check dropped the secret and concurrent edits got 404s. A regression
   test sends ten edits in parallel and requires versions 1–11 with no
   failures.

7. **Values leave the server only on explicit reveal.** List, create,
   update and plain GET responses carry `"fields": null`. `GET …?reveal=true`
   decrypts and sets `Cache-Control: no-store`. A decrypt failure is a 500
   with a generic message, logged with the secret id only. Slice 1.7 adds a
   `secret.viewed` audit entry to reveal.

8. **Trash is a status.** Deleting sets `status = 'trashed'` and
   `deleted_at` together (a CHECK keeps them consistent). Trashed secrets are
   hidden from lists unless `status=trashed` is asked for, can be viewed, and
   can't be edited until restored (`POST …/restore`, which returns them to
   `active`, or `expired` if their date passed). Secrets in a deleted vault
   are unreachable because every secret route requires a live vault.

9. **Web: values never enter the query cache.** Reveal is a mutation whose
   result lives in component state. The opened values render on the cream
   "opened" sheet with per-field copy, and re-seal on demand, after a minute,
   or when the user leaves the page. The edit page reveals once to prefill the
   form.

## Consequences

- Key rotation (re-encrypting every version) is still post-v1
  (SECURITY.md §11); the `v1` in the binding leaves room for a new format.
- Searching inside values stays impossible by design (ADR-002).
- Version-label editing and browsing old versions arrive with Slice 1.5;
  expiry jobs and filters with 1.6.

## References

- ADR-002, ADR-010; SECURITY.md §2; API_SPEC.md §9; DATABASE_SCHEMA §4.9–4.10
- Code: `internal/crypto/`, `internal/service/secret.go`,
  `internal/repository/postgres/secret_store.go`, `sqlc/queries/secrets.sql`,
  `migrations/000010_secrets.*`, `migrations/000011_secret_versions.*`
- Tests: `internal/crypto/crypto_test.go`, `internal/service/secret_test.go`,
  `tests/integration/secrets_test.go`, `apps/web/e2e/secrets.spec.ts`
