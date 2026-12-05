# ADR 025 — One "end all sessions" primitive (SessionRevoker)

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service

## Context

ADR-024 made access tokens revocable: a `jti` denylist for logout and a
per-user `iat` cutoff for password change. It left a gap that its "Out of
scope" section recorded:

- **Refresh-token replay** (`ErrRefreshTokenReused`, possible theft) revoked
  every refresh token but **not** the access tokens. A thief holding both kept
  the access token for up to its 15-minute TTL after the replay was detected.
- **Member removal and 2FA disable** (SECURITY.md §3.5) need the same
  "end every session" behavior, but those flows don't exist yet.
- Users had no way to **sign out of every device**.

"End all sessions" was really two writes spread across two services
(`RefreshTokenService.RevokeAllForUser` and `AccessTokenService.RevokeAllForUser`).
Every caller had to remember both, in the right transaction. Password reset
did; replay detection didn't.

## Decision

1. **One primitive: `service.SessionRevoker.RevokeAllForUser(ctx, userID)`.**
   It sets the access-token cutoff and revokes all refresh tokens inside one
   `RunInTx`. `RefreshTokenService.RevokeAllForUser` is deleted, so there is no
   half-way alternative left to call.

2. **Every "sign out everywhere" flow goes through it:**
   - password reset (replacing the cascade's two separate steps),
   - refresh-token replay detection,
   - new `POST /api/v1/auth/logout-all` (behind the auth middleware),
   - future member removal, 2FA disable, and admin session revocation.

3. **`RunInTx` joins an existing transaction.** If the context already carries
   a transaction, the postgres transactor runs `fn` inside it and lets the
   outermost call commit or roll back. This lets `SessionRevoker` be atomic on
   its own (logout-all, replay) and still enlist in the password-reset cascade
   (ADR-019) when called from it. Rejected: savepoints. No caller needs partial
   rollback, and they add a failure mode for no benefit.

4. **`RefreshTokenService` depends on a narrow `SessionEnder` port**, not on
   `*SessionRevoker`. The revoker writes refresh tokens through the store
   directly, not through the service, so there is no dependency cycle.

5. **`/auth/logout-all` sits behind `RequireAuth`.** It identifies the user
   from a valid, non-revoked access token. If revocation fails it returns 500
   and keeps the cookie, because nothing was revoked and the session is still
   valid.

## Consequences

- **Replay detection now cuts off stolen access tokens immediately.** The
  legitimate user's access tokens go too and they sign in again. That was
  already true in practice, since their refresh tokens were revoked.
- **Users can sign out of every device.** This is API-only for now; the web UI
  entry point is a follow-up.
- **A wider blast radius for a benign double-refresh.** Two tabs racing a
  rotation with the same cookie already tripped replay detection and revoked
  refresh tokens. Now it also kills access tokens. The web client's
  single-flight refresh prevents this within a tab, but not across tabs.
- **`RunInTx` nesting is implicit.** A nested call never commits on its own.
  Covered by `TestTransactor_RunInTx_NestedCallJoinsOuter`.

## References

- [ADR 017 — Atomic refresh rotation](017-atomic-refresh-rotation.md) (Decision 3 superseded for the replay path)
- [ADR 019 — Transactional password reset](019-transactional-password-reset.md)
- [ADR 024 — Access-token revocation](024-access-token-revocation.md)
- `docs/SECURITY.md` §3.5
