# ADR 018 — Password Hashing: Argon2id over bcrypt

**Status:** Accepted
**Date:** 2026-07-22
**Context:** API Service

## Context

User passwords were hashed with bcrypt (cost 12). bcrypt is sound, but it has
two drawbacks that matter for a credential-vault product:

1. **Silent 72-byte truncation.** bcrypt hashes only the first 72 bytes of the
   input. With no input-length cap, two distinct passwords sharing a 72-byte
   prefix hashed identically — a correctness/security defect.
2. **Not memory-hard.** bcrypt is CPU-hard but not tuned to modern GPU/ASIC
   attack economics the way the Argon2 family is.

OWASP's Password Storage Cheat Sheet recommends **Argon2id** as the primary
password hash.

## Decision

Hash user passwords with **Argon2id** (`golang.org/x/crypto/argon2`) at the
OWASP default parameters:

| Parameter | Value | Meaning |
| --------- | ----- | ------- |
| Memory (`m`) | 19456 KiB (19 MiB) | memory-hardness |
| Iterations (`t`) | 2 | passes over memory |
| Parallelism (`p`) | 1 | threads |
| Salt length | 16 bytes | random per-hash salt |
| Key length | 32 bytes | derived hash output |

Hashes are stored PHC-encoded (`$argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>`),
so the parameters travel with each hash and verification re-derives with the
hash's own parameters.

The cost parameters (`m`, `t`, `p`) are **config-driven** via `ARGON2_MEMORY_KIB`,
`ARGON2_ITERATIONS`, `ARGON2_PARALLELISM` (OWASP defaults). Salt and key lengths
are fixed and not exposed. The DTO password policy is `min=12, max=128`
characters.

The config fields are typed **unsigned** (`uint32`, `uint32`, `uint8`) to match
argon2's parameter types — so there is no narrowing `int → uint` conversion at
the wiring boundary and no `gosec` G115 suppression there. Ranges are enforced at
startup (`memory 1–1048576 KiB`, `iterations 1–10`, `parallelism 1–16`); negative
values are rejected at unmarshal time since the fields are unsigned.

## No backward-compatibility / migration path

There is no migration shim. bcrypt is removed entirely — `Check` verifies
Argon2id only; unknown encodings fail closed. Existing dev data was cleared
before this change, and there is no production/QA data to preserve. (A lazy
bcrypt→Argon2id rehash-on-login path was considered and rejected as dead weight
in this context; this decision should be revisited before any environment with
pre-existing bcrypt hashes is deployed.)

## Design

Hashing lives on a `password.Hasher` struct (constructed once from config, held
by `UserService`) rather than package-level functions or a package global. This
keeps the cost parameters injectable, deterministic, and testable, and avoids
the package-global mutable state anti-pattern. `Hash` produces a new hash;
`Check` verifies in constant time; verification re-derives with the hash's own
parameters so a future parameter bump keeps older hashes verifiable.

## Consequences

- No 72-byte truncation; long passwords hash in full.
- Argon2id at the OWASP defaults is markedly more CPU/memory expensive per hash
  than bcrypt cost 12 — acceptable for an auth login rate, but factor it into
  capacity planning and rate-limit the auth endpoints.
- `golang.org/x/crypto/argon2` is part of the already-vendored `x/crypto`
  module — no new module dependency.
- bcrypt remains in the tree only where unrelated future features may use it
  (e.g. share-link passwords); user passwords no longer touch it.

## References

- Implementation: `apps/api/internal/pkg/password/password.go`
- Wiring: `cmd/api/main.go` (`newPasswordHasher`), `internal/service/user.go`
- Security policy: `docs/SECURITY.md` §6
- Config: `docs/ENV_VARS.md` §3.5 (Password Hashing)
