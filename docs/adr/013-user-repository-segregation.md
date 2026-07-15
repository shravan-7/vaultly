# ADR 013 — Segregate the UserRepository into deep, narrow stores

**Status:** Accepted
**Date:** 2026-07-14
**Context:** API Service

## Context

The `UserRepository` interface (`internal/service/user.go`) was a single
17-method port spanning four entities — users (5), refresh tokens (5),
password-reset tokens (4), and email-verification tokens (3). Every consumer
depended on the whole surface, and the in-memory fake (`repository/mock`) was a
426-line monolith mirroring it 1:1. The interface was wide and the postgres
adapter shallow: ~90% of each method was a pass-through to sqlc, adding only a
repeated `pgx.ErrNoRows → ErrUserNotFound` mapping.

Re-deriving against current code surfaced two things the original review missed:

1. **A dead method.** `GetRefreshTokenByID` was declared on the interface,
   implemented in both adapters, and called by nobody.
2. **A latent security defect.** `SECURITY.md` mandates refresh-token reuse
   detection: *"If the same (already-revoked) refresh token is submitted again
   → immediate session termination (all refresh tokens for that user revoked)."*
   The defence existed end-to-end — a sentinel (`ErrRefreshTokenReused`), a
   service branch, and a handler case — but was **dead code**. The SQL lookup
   `GetRefreshTokenByHash` filtered `revoked_at IS NULL AND expires_at > now()`,
   so a revoked token never reached the service. Reuse was only "prevented"
   weakly: a replayed token looked like any invalid token (`ErrInvalidRefreshToken`).

This is the same class of bug the web session module fixed in ADR-012: a policy
split across store + service + handler, where each layer assumed the layer below
did its job, and nobody noticed the chain was broken at the first link.

## Decision

Split the wide port into three narrow stores and extract the refresh-token
lifecycle into a deep service module. Seven decisions were locked (grilled to
shared understanding before code):

1. **Motion — segregate *and* deepen, not narrow-only.** Narrowing alone would
   produce three shallow CRUD stores (still ~90% pass-through). The real depth
   win is moving the token lifecycle policy behind one module. (Rejected:
   narrow-only — reshuffles shallowness without removing it.)

2. **Refresh invariant — revive it *and* encapsulate it (B1).** Drop the
   `revoked_at`/`expires_at` filters from `GetRefreshTokenByHash` so the rotation
   logic can SEE revoked rows; sink rotation into `RefreshTokenService.Rotate`,
   which on a revoked token calls `RevokeAllForUser` and returns
   `ErrRefreshTokenReused`. This closes the SECURITY.md defect and makes the
   safe path the default. (Rejected: relocate-but-preserve-broken-behaviour,
   which would codify the spec violation behind a new interface.)

3. **reset + verify — collapse into one kind-parametrised `SingleUseTokenStore`**
   backed by a domain `OpaqueToken` type + a `SingleUseKind` enum, with an
   internal kind-switch in the adapters. The two rows are structurally identical
   (single-use, `UsedAt`, same lifecycle); magic-link and org-invite tokens will
   join this store as additional kinds. (Rejected: union table — schema
   migration, out of scope; Go generics — sqlc's query functions aren't generic.)

4. **Seam location — narrow ports live with their consumer service-modules**
   (internal seams, DEEPENING Category 2). Postgres and the in-memory mock remain
   the two adapters.

5. **Service carve — extract `RefreshTokenService` (Z2).** It owns
   `Issue`/`Rotate`/`Revoke`/`RevokeAllForUser` and the replay invariant over a
   narrow `RefreshTokenStore`. `UserService` keeps user-CRUD, `Register`/`Login`,
   and the cross-facet orchestrations (`ResetPassword`, `VerifyEmail`), calling
   `RefreshTokenService.RevokeAllForUser` for the password-reset cascade.

6. **Deepen via a deep service-module over a narrow port (Z), not by fattening
   the store adapter (Y).** Pushing the replay policy into the store would
   re-implement it in both postgres and the mock — re-creating exactly the
   divergence that killed the invariant. The policy lives in one tested place
   (`RefreshTokenService`); the store reports raw facts.

7. **Mocks/tests — three narrow policy-free CRUD fakes; delete the dead
   `GetRefreshTokenByID`; replace-don't-layer.** Refresh tests move to
   `refresh_token_service_test.go` with a sharp replay assertion
   (`ErrRefreshTokenReused` specifically + mass-revocation of an unrelated
   sibling token); `user_test.go` mocks the narrow stores + a real
   `RefreshTokenService`.

## Consequences

- **Security behaviour fixed.** Reuse detection is live: a replayed refresh
  token now mass-revokes all the user's sessions and returns
  `ErrRefreshTokenReused` (handler 401: "Refresh token was revoked. Please login
  again."). Both the HTTP status (401) and the pre-existing handler case are
  unchanged; only the message and the side-effect differ. The known trade-off
  of the spec's design applies: a replayed token (including a buggy-client
  retry after rotation) kills all sessions — but that is the spec's deliberate
  choice, not ours to relitigate.
- **Smaller, truthful surfaces.** `UserService` depends on three narrow ports
  instead of one 17-method god-port. The 426-line fake is three small fakes, and
  the trickiest logic (revoked/expired filtering, dual by-id/by-hash maps) left
  the fakes entirely — they are now pure CRUD because the policy moved up.
- **Deep module.** `RefreshTokenService.Rotate` hides the full rotation +
  replay-detection policy behind one method; deleting it would force every
  caller to re-implement a security invariant.
- **Trade-off: rotation was non-atomic.** `Rotate` issued multiple store calls
  (lookup → revoke → issue) without a transaction — parity with the prior
  implementation, deferred here as "hardening." That deferral was later
  recognised as a live SECURITY.md §3.2 step 3 violation (the spec mandates a
  transaction, the same class of gap as the reuse-detection defect above) and
  closed in [ADR 017](017-atomic-refresh-rotation.md): rotation now runs
  revoke-old + issue-new inside one transaction.
- **Out of scope.** Error-sentinel naming/placement (`ErrUserNotFound` is used
  generically for any missing row) is left for the apperrors-seam candidate (#3).
  The web refresh-cookie reaction to mass-revocation is verified to flow through
  the existing handler case but is not itself deepened (that is #6).

## Alternatives considered

- **Narrow-only (segregate, no deepen).** Rejected: produces three shallow CRUD
  stores and leaves the replay invariant dead. (Decision 1.)
- **Push the policy into the store adapter (Y).** Rejected: re-implements the
  security policy in both adapters, re-creating the divergence that caused the
  defect. (Decision 6.)
- **Union `single_use_tokens` table.** Rejected: schema migration + sqlc regen
  out of scope for an API-internal refactor; the upcoming signed token kinds
  wouldn't unify under it anyway. (Decision 3.)
- **Go generics `SingleUseTokenStore[T]`.** Rejected: sqlc's per-table query
  functions aren't generic; would need a function-table abstraction for no gain
  over the kind-switch. (Decision 3.)
- **Extract a separate `AuthService` for the cross-facet flows (Z3).** Rejected:
  `ResetPassword`/`VerifyEmail` legitimately need user + token stores together,
  so the split adds a layer without removing coupling. (Decision 5.)
