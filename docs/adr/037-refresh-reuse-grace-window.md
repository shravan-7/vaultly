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

5. **Within the window, the same successor is handed back** (*revised
   2026-12-06*). §1 at first refused without issuing, which left one case
   unsolved. When navigation aborts a refresh after the server rotated, the
   browser never receives the new cookie, so retries can't help, and the
   session ended after the window.
   - Now each rotation keeps its successor in Redis for the window
     (`refresh_successor:{old hash}`), sealed with AES-GCM under a key
     derived from the old token itself. Redis alone can't be mined for live
     tokens; only someone presenting the old token can open its entry.
   - A reuse within the window gets that same successor back, with the
     cookie set again, as long as it is still live (not signed out, rotated
     or expired since). It is handed back **once**: the entry is taken
     atomically (`GETDEL`). A second reuse in the window gets the retry,
     and after the window, the theft response.
   - If it isn't, or the entry is gone (Redis lost it), the answer is the
     §1 retry, `409 refresh_superseded`, and the client's §4 retry loop.
   - This is the "reuse interval" that Auth0 and Okta use.

6. **The web client loses as few responses as it can** (*added 2026-12-26*).
   §5 makes up for one lost response, so two in a row still ended the session.
   - The refresh on page load is sent with `keepalive`: it finishes, and its
     cookie is kept, when the page is left meanwhile.
   - When a refresh gets no answer, the requests waiting for it fail. Sent
     without a token, their 401 would start a second refresh from a page that
     is going away.

## Consequences

- **Cost:** a thief who replays a stolen token within 10 seconds of the
  legitimate rotation, and before anyone else reuses it, gets the same
  successor as the user, a working session. Only the first reuse can win
  that; any later one gets the retry and then, outside the window, the
  theft response. Detection isn't lost, only delayed: both now hold the
  same token, and whichever rotates it first makes the other's next use a
  reuse, which ends every session once outside the window. Stealing a token and
  replaying it within seconds of the user's own refresh is a narrow window
  for an attacker; a lost response on every navigation-mid-refresh was a
  common failure.
- A replayed cookie outside the window still fails at once, as theft.
- Aborted refresh responses no longer end the session, as long as the
  browser retries within the window, which the client's next request does.

## References

- ADR-025 (ending sessions), SECURITY.md §3.5, API_SPEC.md `POST /auth/refresh`
- Code: `internal/service/refresh_token.go`, `internal/service/refresh_successor.go`,
  `internal/refreshsuccessor/` (Redis), `sqlc/queries/users.sql`,
  `migrations/000015_refresh_rotated_at.*`, `internal/api/handler/user.go`
- Web: `app/session.ts`, `lib/auth/refresh.ts`, `lib/auth/interceptors.ts`,
  `lib/auth/constants.ts`
