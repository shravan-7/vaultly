# ADR 024 — Access-token revocation (jti denylist + per-user cutoff)

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service

> **Revision (2026-12-05), ADR-029.** Decision 6's purge-on-revoke has moved
> to the worker's scheduled token purge, as anticipated below. Logout now does
> one write.

> **Revision (2026-12-05), ADR-025.** Two "Out of scope" items below are now
> done. Refresh-token replay sets the access-token cutoff, and "revoke all
> sessions" exists as `SessionRevoker` and `POST /auth/logout-all`. Member
> removal and 2FA disable will call `SessionRevoker` when those flows are
> built.

## Context

Access tokens are stateless RS256 JWTs with a 15-minute TTL (ADR-008). Before
this decision they carried no `jti`, and validation checked only signature,
issuer, and expiry. Nothing could invalidate one before its `exp` (#45):

- **Logout was soft.** It revoked the refresh token and cleared the cookie, but
  the access token kept working for up to 15 minutes. Anyone who had copied it
  (XSS, a shared machine, a log line) kept access after the user "logged out".
- **A password change did not end access.** The ADR-019 cascade revoked every
  refresh token, but a stolen access token outlived the password change. That
  is the exact scenario a password change is meant to defeat.

#45 framed four decisions: the store (Redis or Postgres), eviction,
latency/caching, and scope (per-`jti` or per-user).

## Decision

1. **Every access token carries a `jti`.** `jwt.Manager.GenerateAccessToken`
   sets a fresh random UUID in the standard `jti` claim. `Claims.TokenID()`
   parses it. The auth middleware **rejects any token without a UUID `jti` or
   an `iat`**, because such a token could never be revoked. Tokens minted
   before this change hit that path once after deploy, and the web client's
   401 → refresh → retry interceptor re-issues them transparently.

2. **Both scopes, each where it fits.**
   - **Per-token denylist (logout).** `revoked_access_tokens(jti PK, user_id,
     expires_at)`. Logout revokes only the presented token, so the user's other
     devices stay signed in.
   - **Per-user cutoff (password change).** `users.access_tokens_revoked_at`.
     Every token with `iat <=` the cutoff is rejected. One write revokes all
     outstanding tokens without knowing their `jti`s, which nothing records
     at issuance.

   Rejected: per-`jti` only (password change cannot enumerate the tokens to
   revoke without recording every issuance). Rejected: per-user only (logout on
   a phone would sign out the laptop).

3. **Store: Postgres, not Redis.** The deciding factor is atomicity. The
   cutoff is set **inside the password-reset transaction** (ADR-019) through
   the same context-propagated `Transactor` (ADR-017), so it commits or rolls
   back with the password change. Redis cannot join that transaction, which
   would open failure modes in both directions: a revoked cutoff for a password
   that never changed, or a changed password whose cutoff was lost. Postgres
   also adds no new runtime dependency on the request path, and the integration
   suite already runs it. #22 (REDIS_URL required but unused) stays open. If
   per-request latency ever matters, Redis can be added later as a cache in
   front of the same `AccessTokenRevocationStore` port without changing the
   policy.

4. **One query per authenticated request, no cache.** `IsAccessTokenRevoked`
   (`CheckAccessToken` since 0.10, which also reads the user) is
   a single round trip: a primary-key `EXISTS` on the denylist `OR` a
   primary-key lookup of the user's cutoff. Rejected: a short-TTL
   negative-result cache. Its staleness window is exactly a window in which a
   revoked token is still accepted. That is the defect being fixed, and the
   query is cheap enough not to need it.

5. **Fail closed with 500, not 401.** If the revocation lookup errors, the
   request is refused with `500 internal_error`. Accepting it would fail open.
   A 401 would claim the token is bad and push the web client into a refresh
   (and, if that also fails, a logout) over a transient outage.

6. **Eviction without a job.** A denylist row is only needed until the token's
   own `exp`, after which signature validation rejects it anyway.
   `AccessTokenService.Revoke` purges expired rows on every revoke
   (best-effort, logged on failure), which bounds the table to about one TTL of
   logouts. The worker is not wired yet. When it is, the purge can move there.

7. **Second-precision `iat`, fail closed.** JWT `iat` is whole seconds. A token
   issued in the same wall-clock second as a cutoff cannot be ordered against
   it, so it is treated as revoked (`cutoff >= iat`). In practice this affects
   only a token minted within one second after a password reset. The cutoff is
   also **monotonic** (`GREATEST`), so an out-of-order write can never
   re-validate tokens an earlier revocation killed. Rejected: raising
   golang-jwt's process-global `TimePrecision`, which changes the wire format
   of every NumericDate for one edge case.

8. **Logout reports a failed access-token revoke.** Logout tolerates a failed
   *refresh* revoke (the token may already be dead) but returns 500 if the
   *access*-token revoke fails. Answering "logged out" while the token is still
   live would be a false security guarantee. The refresh cookie is cleared
   either way.

### Shape

- Port `service.AccessTokenRevocationStore` with postgres
  (`repository/postgres/access_token_store.go`, tx-aware) and in-memory
  (`repository/mock/access_token_store.go`) adapters.
- `service.AccessTokenService` (`Revoke`, `RevokeAllForUser`, `IsRevoked`)
  owns the policy.
- Consumer-side ports: `middleware.RevocationChecker` (read) and
  `handler.AccessTokenRevoker` (Logout). The concrete service satisfies both
  structurally (ADR-014 pattern).
- `UserService.ResetPassword` cascade step 4 sets the cutoff, before the
  refresh-token revoke. The rollback integration test forces that last step to
  fail and asserts the cutoff rolled back too.

## Consequences

- **Logout and password change take effect immediately** for access tokens,
  proven end-to-end against Postgres over HTTP
  (`tests/integration/revocation_test.go`).
- **One extra indexed query per authenticated request.** It is acceptable at
  current scale and isolated behind a port if it ever needs a cache.
- **Tokens without `jti` stop working at deploy.** Clients recover via refresh.
  Any non-web client that holds an access token must handle 401 → refresh,
  which it already needs for normal expiry.
- **The protected path now depends on the database.** A Postgres outage turns
  authenticated requests into 500s. Most protected handlers already need the
  database, so this narrows availability only for routes that previously
  needed nothing beyond the JWT.

## Out of scope

- **Refresh-token replay** (`ErrRefreshTokenReused`) still mass-revokes refresh
  tokens only. Extending it to set the access-token cutoff is a natural
  follow-up. It means `RefreshTokenService` depends on `AccessTokenService` and
  the replay branch becomes two writes (ADR-017 Decision 3 kept it at one).
- **Admin "revoke all sessions", member removal, 2FA disable.** Each will call
  `AccessTokenService.RevokeAllForUser` when those flows exist (SECURITY.md
  §3.5).
- **Redis cache in front of the check** (see Decision 3).

## References

- Issue #45
- `docs/SECURITY.md` §3.1 (claims), §3.5 (revocation table)
- [ADR 008 — JWT RS256](008-jwt-rs256.md)
- [ADR 014 — JWT seam](014-jwt-seam.md): consumer-side ports
- [ADR 017 — Atomic refresh rotation](017-atomic-refresh-rotation.md): the `Transactor` seam
- [ADR 019 — Transactional password reset](019-transactional-password-reset.md): the cascade this joins
- Migration `apps/api/migrations/000007_access_token_revocation.up.sql`
