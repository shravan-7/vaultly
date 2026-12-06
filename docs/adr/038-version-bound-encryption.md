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

2. **Only this format opens.** A blob without the `v2:` prefix, such as one
   in the earlier secret-only binding pasted in from an old backup, is a
   decrypt error (500, no values). Nothing is written any other way.
   - *Revised 2026-12-06:* a first version kept a read path for the old
     binding (behind `ALLOW_LEGACY_SECRET_BINDING`) and shipped `make
     reseal-secrets` to convert existing blobs. Vaultly isn't live and has
     no environments to migrate, so both were removed: there is no old data
     to stay compatible with.

3. **Out of scope:** repointing `secrets.current_version_id` to an older,
   genuine version. That blob is correctly bound to its own version, so it
   opens. Encryption can't prevent this; the database does instead (ADR-039).

## Consequences

- A future change to the binding would get a new prefix (`v3:`), and would
  need its own migration plan once there is live data.

## References

- ADR-032 §2 (amended), ADR-033; SECURITY.md §2.3 and §2.4;
  DATABASE_SCHEMA §4.10
- Code: `internal/service/secret.go` (`secretAAD`, `sealSecretFields`,
  `openSecretFields`)
- Tests: `tests/integration/sealing_test.go`
