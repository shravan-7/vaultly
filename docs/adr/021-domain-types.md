# ADR 021 — Domain model: stop leaking sqlc types through service and handler

**Status:** Accepted
**Date:** 2026-07-24
**Context:** API Service

## Context

The generated `sqlc` types are the persistence (adapter) representation of a
row, but until this ADR they were also the domain representation: they leaked
through every layer above the postgres adapter.

- `service.UserStore` returned `sqlc.User` — a 14-field struct of `pgtype.*`
  values; `service.UserService` returned it to the handler; `handler.UserService`
  (ADR-014's consumer port) returned it too. The handler reached into the pgtype
  plumbing directly: `uuid.UUID(user.ID.Bytes)`, `user.EmailVerifiedAt.Valid`,
  `user.CreatedAt.Time`.
- `service.RefreshTokenStore` returned `sqlc.RefreshToken` and took
  `*sqlc.CreateRefreshTokenParams`; its methods took `pgtype.UUID`. The service
  reached into `stored.RevokedAt.Valid`, `stored.ExpiresAt.Time`.
- Four store-method parameters took `pgtype.UUID` instead of `uuid.UUID`.

This is the "ORM type IS the domain" anti-pattern: a storage detail (sqlc's
codegen choices, pgtype's nullable wrappers) shapes every upstream module's API.
The cost is concrete — the handler imports the database-codegen package; every
consumer depends on sqlc/pgtype field shapes it has no reason to know about; and
the two single-use-token stores were already inconsistent with it
(`SingleUseTokenStore` returns the clean, hand-written `service.OpaqueToken`).

`service.OpaqueToken` is the existing proof that the fix works: a minimal,
stdlib-typed struct the postgres adapter maps `sqlc` rows into. This ADR applies
that pattern to `User` and `RefreshToken`.

## Decision

Introduce hand-written domain types in `package service`, and make the postgres
adapter own the `sqlc ↔ domain` mapping. The store interfaces (the seam between
service and repository) speak only domain types and stdlib types.

### 1. The domain types

Two minimal structs, carrying only the fields the layers above the store
actually use (not every column sqlc generates):

    // User — replaces sqlc.User at and above the store seam.
    type User struct {
        ID            uuid.UUID
        Email         string
        PasswordHash  string
        FullName      string
        EmailVerified bool      // was sqlc.EmailVerifiedAt.Valid
        CreatedAt     time.Time
    }

    // StoredRefreshToken — the row as the rotation/replay policy sees it.
    type StoredRefreshToken struct {
        ID        uuid.UUID
        UserID    uuid.UUID
        ExpiresAt time.Time
        RevokedAt *time.Time   // nil = active
    }

`sqlc.User` has 14 fields; `User` has 6 — the other eight (avatar URL, TOTP,
email-OTP, updated/deleted-at) are unused above the store and stay in sqlc.
`sqlc.RefreshToken` has 8 fields; `StoredRefreshToken` has 4 — `TokenHash`,
`IpAddress`, `UserAgent`, and `CreatedAt` are not consumed above the store.

`RevokedAt *time.Time` (nil = active) preserves the row's nullability semantics
without exposing pgtype, and lets `Rotate` ask "is this revoked?" with a nil
check instead of a `.Valid` field on a wrapper type.

### 2. The adapter owns the mapping

The postgres `userStore` / `refreshTokenStore` map `sqlc.User → service.User`
and `sqlc.RefreshToken → service.StoredRefreshToken` on read, and build the
`sqlc.*Params` (with the pgtype conversions) on write. The mapping is an adapter
concern: it is the only place that knows sqlc/pgtype exist. Everything above the
store seam is sqlc-free.

### 3. Stdlib-only store interfaces

`UserStore` and `RefreshTokenStore` now use only `uuid.UUID`, `time.Time`,
`string`, `bool`, and `*netip.Addr` (a stdlib parsed-IP type, already produced by
`service.parseIP`). No `sqlc.*`, no `pgtype.*` above the adapter. The four
`pgtype.UUID` parameters become `uuid.UUID`; `CreateRefreshToken` takes flat
domain args (matching `CreateUser` and `SingleUseTokenStore.Create`) instead of
`*sqlc.CreateRefreshTokenParams`.

### 4. `RefreshTokenData` stays

`service.RefreshTokenData` (ID, plaintext Token, ExpiresAt) is the
handler-facing view of a *newly issued* token — already clean. It is distinct
from `StoredRefreshToken` (the stored row) and is unchanged.

## Consequences

- **The handler drops its `internal/database/sqlc` import** (introduced
  provisionally in the #41 consumer-port PR). DTO mapping reads
  `user.EmailVerified`, `user.CreatedAt`, `user.ID` — no `.Bytes` / `.Valid` /
  `.Time`.
- **Mock stores are simpler** — they hold domain structs directly, with no
  pgtype dance to seed or compare fields.
- **Adding a column the domain needs** is now a deliberate act: add the field to
  the domain type and the adapter mapping. Columns the domain doesn't need (the
  eight unused `sqlc.User` fields) no longer pollute every consumer.
- **Two adapters per store seam** (postgres + in-memory mock) each own their
  mapping — consistent with the DEEPENING Category-2 seam rationale documented
  in `store.go`.
- **Trade-off:** hand-written mapping is boilerplate the adapter must keep in
  sync with sqlc's generated types. The surface is small (6 + 4 fields), and the
  alternative — exposing sqlc everywhere — is worse.

## Alternatives considered

- **A separate `internal/domain` package for entity types.** Rejected: the
  domain types are the store seam's return types, and `service` is already where
  `OpaqueToken` / `RefreshTokenData` live. A new package adds an import edge for
  no gain; the service package *is* the domain layer here.
- **Configure sqlc to emit domain-shaped types.** Rejected: sqlc's codegen
  targets the persistence shape (pgtype for nullability, all columns). Forcing it
  toward the domain shape fights the tool and still can't drop unused columns
  cleanly. A hand-written minimal type is clearer.
- **Accessor methods on the sqlc types (`user.EmailVerified()`).** Rejected:
  leaves the sqlc type as the domain — every consumer still imports it — and
  spreads adapter knowledge upward. Does not fix the leak.
- **Keep `sqlc.User` but trim the handler's field reaches.** Rejected: the leak
  is the type crossing the seam, not the field count. The handler importing the
  database-codegen package is the smell this ADR removes.

## Out of scope

- The `(ipAddress, userAgent)` pair on `Issue` / `Rotate` is a pre-existing data
  clump (a `RequestMeta` type would help) — a separate concern, left for a later
  pass.
- `service.RefreshTokenData` and the single-use token data types are unchanged.
- No schema or query changes; sqlc regeneration is not required.
