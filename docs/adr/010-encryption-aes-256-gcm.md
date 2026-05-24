# ADR 010 — Encryption: AES-256-GCM from Go stdlib

**Status:** Accepted
**Date:** 2026-05-16
**Context:** API Service

## Context

Secret values need to be encrypted at rest. Multiple encryption approaches and libraries are available.

## Decision

Use **AES-256-GCM** implemented via Go's standard library (`crypto/aes` + `crypto/cipher`). No third-party crypto library.

## Alternatives Considered

### Third-party library (e.g. libsodium via Go bindings, age)

- **Pros:** Higher-level API; some libraries handle nonce management automatically.
- **Cons:** External dependency; libsodium requires CGO which complicates cross-compilation and Docker builds; `age` is designed for file encryption, not database field encryption.

### AES-256-CBC

- **Pros:** Widely understood.
- **Cons:** CBC does not provide authentication — it only ensures confidentiality. An attacker with write access to the database could tamper with ciphertext without detection. GCM provides both confidentiality and integrity (authenticated encryption).

### ChaCha20-Poly1305

- **Pros:** Faster than AES on systems without hardware AES acceleration; also authenticated encryption.
- **Cons:** Less familiar; AES-256-GCM is the industry standard for this use case and has hardware acceleration on virtually all modern CPUs (AES-NI). The performance difference is negligible for this workload.

## Rationale

AES-256-GCM from stdlib was chosen because:

- It is the industry standard for authenticated encryption at rest.
- Go's `crypto/cipher` package is well-tested, part of the standard library, and requires no CGO.
- Authenticated encryption (GCM) detects tampering — critical for a security-sensitive application.
- Using stdlib means one fewer dependency to audit, update, and trust.

## Consequences

- The application is responsible for correct nonce generation (`crypto/rand`, 12 bytes per operation) — documented and tested.
- Key rotation is out of scope for v1 — documented in `SECURITY.md` as a post-v1 enhancement.

## References

- Crypto implementation: `apps/api/internal/crypto/`
- Unit tests: `apps/api/internal/crypto/crypto_test.go`
