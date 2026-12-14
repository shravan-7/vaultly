# ADR 058 — Master key rotation

**Status:** Accepted
**Date:** 2026-12-14
**Context:** Encryption (Slice 6.4)
**Amends:** ADR-039 (immutable versions: the owner may re-encrypt), ADR-010 (one master key)
**Builds on:** ADR-032 and ADR-038 (version-bound ciphertext), ADR-040 (sealed email envelopes), ADR-056 decision 8, ADR-057 (the `migrate` command)

## Context

Every secret version, every TOTP secret and every queued email is sealed with
one master key, `VAULT_MASTER_KEY`. A self-hoster who suspects it leaked, or
who rotates keys as policy, had no way to replace it: values carried no
record of their key, and `secret_versions` is immutable (ADR-039), so even
the operator couldn't rewrite the ciphertext.

## Decision

1. **Each sealed value names its key.** `crypto.KeyRing` seals with the
   active key and prefixes the value with `k<id>:`. A value without a prefix
   is key 1's: everything sealed before this slice. Base64 has no `:`, so a
   legacy value can't parse as a prefixed one. The prefix lives inside the
   value (inside the `v2:` blob for versions), not in a separate column: one
   field carries the ciphertext and its key everywhere it's stored,
   including Redis.
2. **Keys are configured by id.** `VAULT_MASTER_KEY` is key 1;
   `VAULT_MASTER_KEYS` (`id:hex,...`) adds more; `VAULT_MASTER_KEY_ID` picks
   the one that seals and is required once `VAULT_MASTER_KEYS` is set, so
   which key seals is never inferred. Inconsistent settings (an id twice, one
   key under two ids, key 1 contradicting `VAULT_MASTER_KEY`) stop startup.
3. **Decryption fails closed.** A value whose key isn't configured is
   `ErrUnknownKey`; the ring never tries another key.
4. **Rotation is a command the owner runs**, `migrate rotate-keys`: it
   re-encrypts every secret version and TOTP secret not sealed with the
   active key, in batches (one transaction each), with compare-and-swap
   writes, reporting progress. Stopped or crashed, it resumes by running
   again. It stops at the first value it can't open instead of skipping it.
   A version's plaintext bytes are re-sealed as they are, with the same
   associated data (secret and version id), so they stay bound to their
   version (ADR-038).
5. **ADR-039 gets one narrow door.** The `secret_versions` trigger now
   accepts a change to `fields_enc` alone, inside a transaction that set
   `vaultly.reencrypt = 'on'`, when both the login role and the current role
   have the table owner's privileges (the audit purge door's test, 000016).
   The app role can't open it; every other column stays frozen for everyone.
   The trigger can't check that the new blob holds the same plaintext; the
   owner can already disable triggers, so this grants the owner nothing new,
   and the app role nothing at all.
6. **Queued emails aren't re-encrypted.** They're short-lived, and asynq
   tasks can't be rewritten in place without racing the worker. The command
   counts the emails still queued under an old key; the old key stays
   configured until that count is zero.

## Consequences

- Rotation needs no downtime: the API and worker read both keys while the
  command runs.
- Values sealed by this version carry a prefix that earlier versions can't
  read; downgrading isn't supported (it wasn't before either).
- Database backups from before a rotation still need the old key. After a
  leak they must be treated as exposed (SECURITY.md §2.2a).
- Code: `internal/crypto/keyring.go`, `internal/service/key_rotation.go`,
  `cmd/migrate/rotate.go`, migration 000033.
