# ADR 002 — Secret Encryption: Single JSONB Blob per Version

**Status:** Accepted
**Date:** 2026-05-16
**Context:** API Service

## Context

Each secret type has multiple sensitive fields (e.g. a database credential has host, port, username, password, ssl_mode). These need to be stored encrypted. There are two main approaches: encrypt all fields together as one blob, or encrypt each field individually.

## Decision

Encrypt all sensitive fields for a secret version together as a **single JSON blob**, using AES-256-GCM. Store as `base64(nonce || ciphertext)` in `secret_versions.fields_enc TEXT`.

## Alternatives Considered

### Per-field encryption

- **Pros:** Enables field-level operations (e.g. "show only the username, not the password"); more granular access control is theoretically possible.
- **Cons:** Significantly more complex implementation — each field needs its own nonce and ciphertext column or a JSONB structure with per-field encrypted values; increases the number of decrypt operations per secret view; harder to reason about; no requirement in Vaultly's feature set that needs field-level access.

### Encrypting the entire `secret_versions` row

- **Pros:** Simplest possible approach.
- **Cons:** Cannot query on version metadata (version_number, created_at, created_by) without decrypting; these metadata fields are not sensitive and should remain queryable.

## Rationale

The single-blob approach is the right balance:

- All sensitive fields are protected together in one decrypt operation.
- Metadata fields (label, tags, description, environment_tag) remain plaintext and queryable.
- Implementation is a single `Encrypt(json)` / `Decrypt(ciphertext)` call — easy to reason about, easy to test.
- No feature in Vaultly's spec requires field-level search or access on encrypted values.

## Consequences

- It is not possible to search for secrets by their encrypted field values (e.g. "find all secrets with username = admin"). This is accepted — the label, tags, and description fields are the intended search surface.
- Field-level encryption is documented as a future enhancement in `SECURITY.md` if granular access control becomes a requirement.

## References

- Crypto implementation: `apps/api/internal/crypto/`
- Secret versions schema: `apps/api/migrations/000012_secret_versions.up.sql`
