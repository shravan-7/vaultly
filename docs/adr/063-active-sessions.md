# ADR 063 — Active sessions and new-browser notices

**Status:** Accepted
**Date:** 2026-12-18
**Context:** API, Web (Slice 7.3)
**Builds on:** ADR-024 (access-token revocation), ADR-025 (ending every session), ADR-037 (reuse grace), ADR-051 (session families)

## Context

A person couldn't see where they were signed in, nor end one session
without ending all of them. A refresh-token family (ADR-051) is already a
session: one sign-in, with a new row on every refresh. Its live row says
when it was last used and from where, but nothing says when it began
(rotation forgets), and revoking a family's refresh token leaves its
access tokens working for up to their lifetime.

## Decision

1. **A session is a family, listed from its live row.** Migration 000037
   adds `refresh_tokens.session_started_at`, set at sign-in and carried
   through rotation by the insert itself. "Last used" is the live row's
   `created_at`: its latest refresh, which happens every few minutes while
   the session is in use. Tracking every request instead would mean a
   write per request.
2. **Signing a session out marks it, and its access tokens stop at once.**
   `signed_out_at` is set on every row of the family, and the per-request
   revocation check (ADR-024) also refuses a token whose `rti` names a row
   so marked. No jti list is needed: the access token already names the
   refresh token it came from. A refresh and a sign-out can't interleave:
   rotation re-checks, under the row lock, that the token is still live and
   not signed out (a refresh that loses is told to retry, ADR-037); and
   signing out first locks the session's live tokens, so a refresh in
   flight finishes and the marking statement, with a fresh snapshot, marks
   the token it issued too.
3. **A signed-out session's refresh token is invalid, not a replay.** Its
   browser will present it once more on its next page load. Treating that
   as theft (ADR-025) would end the sessions the owner chose to keep.
   Signed-out tokens are refused with a plain 401 before the replay check.
4. **"Sign out everywhere else" keeps the caller's family** and marks the
   rest. A caller without a session of its own (no `rti`) is refused.
5. **Browsers are marked by a cookie, stored hashed.** Every new session
   sets `vaultly_device` (256 random bits, HttpOnly, SameSite=Strict,
   Secure outside development, 400 days). `user_devices` keeps its SHA-256
   per account. The first sign-in from an unlisted browser emails the
   owner (browser, IP, time) unless it's the account's first browser, or
   they turned the email off (`users.notify_new_sign_in`). Sessions
   started by a password change or a two-factor change come from a known
   browser and send nothing.
6. **No re-verification** for listing or ending sessions: they only
   protect the account.

## Consequences

- Clearing cookies, or a private window, makes the next sign-in look new:
  the email errs toward telling.
- The cookie is not a security boundary; it's never checked to allow
  anything.
- A deleted account's devices are forgotten with it (ADR-062).
- Accounts that existed before this change have no browsers on record:
  their first sign-in afterwards is quiet, and notices start from the next
  new browser.
- Two refreshes of the same token at the same moment no longer both
  succeed: the second gets `409 refresh_superseded` and retries, getting
  the first one's successor (ADR-037), or another 409 if it retries before
  that successor is stored.
- "Last used" lags real use by up to the access-token lifetime, since it
  moves only when the session refreshes.
