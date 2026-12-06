# ADR 038: Bind each ciphertext to its version, not just its secret

**Status:** Accepted (amends ADR-032 §2)
**Date:** 2026-12-06
**Context:** API Service

## Context

ADR-032 sealed each version's blob with the associated data
`vaultly/secret/v1:<secret id>`. A blob copied into another secret's row
fails to open. But every version of one secret shared that binding. Someone
with database write access could copy an old version's blob over the current
one, rolling a rotated credential back to its old value, and it would still
decrypt. The post-merge security review flagged this. Restore already
re-seals (ADR-033), so nothing relies on versions sharing a binding.

## Decision

1. **New blobs are bound to the secret and the version.** The associated
   data is `vaultly/secret/v2:<secret id>:<version id>`, and the stored value
   is prefixed `v2:` (`v2:` + base64(nonce ‖ ciphertext ‖ tag)). The prefix
   says which binding to use. The base64 alphabet has no `:`, so it is
   unambiguous.
   - The service picks each version's id before sealing: on create, on an
     edit that changes values, and on restore.
   - A blob moved to any other version, even of the same secret, fails to
     open, giving a 500 and no values.

2. **Legacy blobs fail closed unless explicitly allowed.** A blob without
   the prefix opens with the old secret-only binding only when
   `ALLOW_LEGACY_SECRET_BINDING=true`; otherwise it is a decrypt error (500,
   no values). Nothing new is ever written that way.
   - Accepting legacy blobs indefinitely would leave a hole: someone with
     database write access and an old backup could paste a pre-reseal blob
     into any version of its secret, and it would open.
   - The switch lives in config, outside the database, so that same
     attacker can't turn it on. A marker stored in the database could be
     changed by them.

3. **`make reseal-secrets` converts legacy blobs** (`cmd/reseal`). Each blob
   is opened and sealed again for its own version, in place.
   - It changes no values, versions or history.
   - Each rewrite is conditional on the blob it read, so the command is
     idempotent and safe to run while the API serves.
   - A blob that won't open stops the run with an error; it is never skipped.
   - The reseal always accepts the legacy binding: converting it is its job.
   - The API logs a warning at startup while any legacy blob remains.

4. **Out of scope:** repointing `secrets.current_version_id` to an older,
   genuine version. That blob is correctly bound to its own version, so it
   opens. It is a metadata rollback, visible in the version list and the
   audit log, and no change to the encryption binding can prevent it.

## Consequences

- Deploy: ship the code, run `make reseal-secrets` once, and confirm it
  reports `legacy_remaining: 0`. Until then, existing secrets don't open,
  unless `ALLOW_LEGACY_SECRET_BINDING=true` is set for that window. Run the
  reseal right after the deploy, or set the flag and remove it afterwards.
- A later release can drop the legacy read path once every environment has
  been resealed.
- During a rolling deploy, an old instance can't open `v2:` blobs written by
  a new one. Deploy as a single cut-over, which matches today's
  single-instance setup.

## References

- ADR-032 §2 (amended), ADR-033; SECURITY.md §2.3 and §2.4;
  DATABASE_SCHEMA §4.10
- Code: `internal/service/secret.go` (`secretAAD`, `sealSecretFields`,
  `openSecretFields`), `internal/service/reseal.go`, `cmd/reseal/`
- Tests: `tests/integration/sealing_test.go`
