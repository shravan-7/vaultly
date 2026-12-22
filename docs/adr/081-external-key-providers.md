# ADR 081 — External key providers

**Status:** Accepted
**Date:** 2026-12-22
**Context:** Encryption (Slice 12.1)
**Builds on:** ADR-010 (AES-256-GCM), ADR-058 (master keys by id, and rotation), ADR-079 (backups), ADR-080 (Kubernetes)

## Context

The master key sits in the server's settings. Whoever copies `.env`, a
Kubernetes Secret or a machine's disk image has it, for good, and with a copy
of the database they have every secret. Teams that already run AWS KMS, Google
Cloud KMS or HashiCorp Vault want the key to be theirs to guard, log and
revoke.

## Decision

1. **A provider seals a data key; the data key is a master key.** `migrate
   seal-key` makes 32 random bytes, has the provider encrypt them, and prints
   the result, never the key. The API, the worker and `migrate` have it opened
   when they start and hold it in memory. Everything after that is as before:
   the same ring, the same `k<id>:` prefix, the same derived keys.
2. **One data key for the instance, not one per secret.** With one per secret,
   every reveal, search result and export would wait for the provider, cost a
   request and fail when it is down. The gain would be small: a server that may
   open any secret may ask for any key.
3. **It is an entry of `VAULT_MASTER_KEYS`**, `id:provider:name:sealed`, beside
   `id:hex`. So moving to a provider, between providers and back is the
   rotation there already is (ADR-058): add a key, name it active, run
   `migrate rotate-keys`, remove the old one. The key in the environment stays
   the default, and nothing changes for an instance that keeps it.
4. **The entry isn't in the database.** A database copy then doesn't say where
   the key is, and starting doesn't depend on reading one from the other.
5. **The key's id is authenticated**, as AWS's encryption context, Google's
   additional data and Transit's associated data: `vaultly/master-key:<id>`. An
   entry renamed to another id doesn't open. The provider's key is named in
   every request, so an entry sealed with someone else's key doesn't either.
6. **It fails closed.** If the provider can't be reached or refuses, after a few
   tries the process exits, naming the key's id and the provider's reason. It
   never starts without a key it was told to hold.
7. **AWS through its SDK, the other two through plain HTTPS.** AWS signs
   requests and has many ways to sign in, all of which should work. Google's
   and Vault's two calls are one JSON request each. Redirects aren't followed,
   since they would carry the token and the key elsewhere, and Vault without
   TLS is refused unless `VAULT_ALLOW_INSECURE=true`.

## Consequences

- A copy of the settings and the database no longer opens anything without the
  right to use the provider's key, and each start is in the provider's log.
- A credential stored in the settings is that right, so whoever steals both has it
  until it's revoked. A machine or pod identity isn't in the settings.
- **What it doesn't do:** the key is in the memory of the running API and
  worker, so someone who controls the running server can read secrets, as
  before. Taking the right away takes effect when the processes next start.
- **The provider's key becomes as vital as the master key was.** Delete it, or
  lose the account, and the secrets and every backup under it are gone. A
  second key can't be derived: keep the provider's deletion protection on.
- `rotate-keys`, `restore` and every backup are such processes: an outage or an
  expired token fails the nightly backup while the app runs on.
- The provider must answer when a process starts, not after. A running instance
  outlives an outage; one restarted during it waits for it to end.
- Backups name their master keys by id, as before. Restoring needs the entry
  *and* the provider.
- Rotating the key inside the provider needs nothing from Vaultly, as long as
  the version that sealed the entry stays enabled.
- Code: `internal/keyprovider`, `cmd/migrate/seal_key.go`.
