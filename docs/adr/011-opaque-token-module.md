# ADR 011 — Consolidate opaque-token packages into one module

**Status:** Accepted
**Date:** 2026-07-14
**Context:** API Service

## Context

Vaultly used three nearly identical Go packages to mint and validate opaque
tokens: `internal/pkg/refreshtoken`, `internal/pkg/passwordresettoken`, and
`internal/pkg/emailverificationtoken`. Each defined the same `Token` struct, the
same `Generate(ttl)` / `Validate(plain, hash)` functions, and its own hand-rolled
`subtleConstantTimeCompare`. Two were byte-for-byte identical apart from the
package name and doc comment; the third (`refreshtoken`) added a `HashToken`
helper the others lacked.

That asymmetry leaked. Because only `refreshtoken` exposed a hash function, the
HTTP handler re-implemented `hex.DecodeString → sha256 → hex.EncodeToString`
inline in `ResetPassword` and `VerifyEmail` — and the service tests copied that
same recipe five more times. The handler therefore knew the token's wire format
(SHA-256 over 32 hex-encoded bytes), which is exactly the crypto the token
packages existed to hide. Separately, each package declared an `ErrInvalidToken`
that was never referenced, and `Validate` returned a `bool` so the error had
nothing to represent.

The three flows also signalled failure inconsistently: a malformed reset/verify
token returned **400** at the handler ("Invalid token format"), a
missing/expired/used one returned **401**, and a malformed refresh cookie
surfaced as a **500**. The distinct 400 was a token-shape oracle.

## Decision

Collapse the three packages into a single deep module,
`internal/pkg/opaquetoken`, exposing a minimal interface:

- `Generate(ttl time.Duration) (*Token, error)` — mint a token (32 random bytes,
  hex-encoded; SHA-256 hash for storage).
- `Hash(plain string) (string, error)` — derive the storage hash for lookup;
  errors on a malformed (non-hex) token.
- `Token{Plain, Hash, ExpiresAt}`.

The token's *kind* (refresh / reset / verify) is just a TTL and a storage table;
it stays at the call site in the service layer, not in the module.

Coupled decisions made together:

1. **The service owns hashing in all three flows.** `ResetPassword` and
   `VerifyEmail` now take the **plain** token and hash it internally (refresh
   already did). The handler passes `req.Token` straight through and no longer
   imports `crypto/sha256` or `encoding/hex`. The repository interface is
   unchanged — it still receives a hash.

2. **Uniform 401 for every token failure.** Malformed, not-found, used, and
   expired tokens all map to the same domain error → **401**. The handler's 400
   "Invalid token format" branches are deleted, and refresh's malformed-cookie
   path returns 401 instead of 500. This removes the token-format oracle.

3. **Drop the redundant `Validate`.** The refresh flow's `Validate` call after a
   `WHERE token_hash = $1` lookup was unreachable (the lookup already proved the
   match), and it was the only caller. `Validate` is removed from the surface;
   the three hand-rolled constant-time compares are **deleted, not replaced** —
   with no `Validate`, nothing in the module needs a comparison.

## Alternatives Considered

### Keep three per-kind packages
- **Pros:** Folder-per-concept reads as intentional separation.
- **Cons:** The separation buys no type safety — all three flow as untyped
  `string` through service and handler, so nothing prevents cross-use. It is
  pure duplication: 252 lines for one concept, three copies of a hand-rolled
  compare, and the asymmetry that forced the handler to inline crypto.

### Bundle a generic `OpaqueTokenStore` (repository consolidation) now
- **Pros:** Removes the per-kind repository methods too.
- **Cons:** Doubles the scope into the repository layer (the 17-method
  `UserRepository`), which is a separate decision with its own trade-offs.
  Bundling muddies what is under test and risks a sprawling change. Deferred.

### Keep `Validate` exported for completeness
- **Pros:** "A token module should be able to validate a token."
- **Cons:** An export with zero call sites is interface width with no leverage —
  shallowness-creep. `crypto/subtle.ConstantTimeCompare` is the real primitive;
  re-wrapping it later if a real caller appears is trivial.

### Keep the distinct 400 for malformed tokens
- **Pros:** REST-pedantic ("client sent garbage → 400").
- **Cons:** A format-specific 400 is a token-shape oracle for tokens delivered
  via email links. Uniform handling is the accepted practice for auth-token
  endpoints.

## Rationale

- **Locality:** token crypto lives in one module; the handler stops knowing
  SHA-256. Bugs in token construction or hashing now concentrate in one place.
- **Leverage:** one small interface (`Generate`, `Hash`) serves three call sites.
- **Security:** no token-format oracle; fewer hand-rolled crypto paths to audit —
  zero compares remain, since the audited `WHERE token_hash = $1` lookup over a
  256-bit hash is the only equality check.
- **YAGNI:** the module exposes only what is called; the typed-token and
  generic-store generalizations were rejected as speculative.

## Consequences

- **Behavior change:** a malformed password-reset or email-verification token now
  returns **401 `invalid_auth`** instead of **400 `bad_request`**; a malformed
  refresh cookie returns **401** instead of **500**. Clients should treat any
  token failure uniformly as "re-request / re-authenticate."
- Three packages and ~252 lines are deleted; one ~60-line module replaces them.
- The service signatures `ResetPassword` and `VerifyEmail` change to take plain
  tokens; the repository interface is unchanged.
- The five copied hash recipes in `user_test.go` are gone; tests pass plain tokens
  directly.
- Storage segregation (collapsing the per-kind repository methods) remains open
  for a future ADR.

## References

- Module: `apps/api/internal/pkg/opaquetoken/`
- Domain term: `apps/api/CONTEXT.md` → "Opaque Tokens"
- Related: [ADR 010 — AES-256-GCM](010-encryption-aes-256-gcm.md) (same stdlib-over-hand-rolled ethos)
- Surfaced by: `/improve-codebase-architecture` review (candidate #1)
