# ADR 037: A short grace window for concurrent refreshes

**Status:** Accepted
**Date:** 2026-12-06
**Context:** API Service / Web

## Context

Refresh tokens rotate on every use, and presenting a revoked token is treated
as theft: every session the user has is ended (SECURITY.md §3.5, ADR-025).

The web client single-flights refreshes within one tab, but tabs share the
`vaultly_refresh` cookie. When two tabs refresh at once, both send the same
cookie. The first rotates it. The second presents a token that was revoked a
few milliseconds earlier and trips reuse detection, which signs the user out
on every device. Nothing was stolen; the user just had two tabs open.

## Decision

1. **Reuse within 10 seconds of a rotation is a concurrent refresh, not
   theft.** `RefreshReuseGrace = 10s`. A token that was rotated out less than
   that long ago is refused with `409 refresh_superseded`.
   - Nothing is issued. A thief who replays inside the window gets nothing
     usable.
   - Nothing is revoked. The winning tab's session continues.
   - The refresh cookie is not touched. The winning response may already
     have set the new cookie, and a `Set-Cookie` clearing it would log the
     user out.

2. **Only rotations get grace.** Migration 000015 adds
   `refresh_tokens.rotated_at`, set only by rotation (`RotateOutRefreshToken`).
   - A token ended by sign-out, sign-out-everywhere, a password reset or a
     theft response has no `rotated_at`, so presenting it is a 401 at once.
   - `RevokeAllUserRefreshTokens` also clears `rotated_at` on already-rotated
     tokens. After any mass revocation, nothing is in a grace window.

3. **After the window, reuse is theft, as before.** The response is a 401
   with every session ended, and the cookie is cleared.

4. **The web client retries `refresh_superseded`.** It retries every second,
   up to 12 times, so the retries outlast the window.
   - In a real race the first retry carries the winner's new cookie and
     succeeds.
   - A cookie that is genuinely stale (an attacker's copy, or a response the
     browser never received) keeps getting 409 until the window closes. It
     then gets the definitive 401, and the user lands on the sign-in page.

## Consequences

- **Cost:** suppose an attacker who stole a token rotates it first, and the
  legitimate user then refreshes within 10 seconds. The user's request gets
  409, not a theft response. Reuse detection fires on their next attempt
  after the window instead, and their client keeps retrying until then. So
  detection is delayed by at most 10 seconds, not lost.
- A replayed cookie now takes up to ~10 seconds to reach the sign-in page,
  instead of failing at once. That is rare and only affects the stale tab.
- A response the browser aborted, such as navigation mid-refresh, still
  ends the session after the window. The grace helps only when the new
  cookie actually reached the browser.

## References

- ADR-025 (ending sessions), SECURITY.md §3.5, API_SPEC.md `POST /auth/refresh`
- Code: `internal/service/refresh_token.go`, `sqlc/queries/users.sql`,
  `migrations/000015_refresh_rotated_at.*`, `internal/api/handler/user.go`
- Web: `lib/auth/refresh.ts`, `lib/auth/constants.ts`
