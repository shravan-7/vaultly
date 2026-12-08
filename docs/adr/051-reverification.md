# ADR 051 — Re-verification for sensitive actions

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-049 (TOTP), ADR-050 (email codes), ADR-027 (lockout), ADR-037 (refresh rotation)

## Context

A session can stay open on an unattended laptop for days. Whoever sits down at it can
act as the account's owner. For most actions that's the cost of staying signed in, but
a few can't be undone, or hand over a workspace's records wholesale. Slice 4.4 asks for
proof again before those.

## Decision

1. **The proof is what the account signs in with.**
   - With no second factor, it's the password.
   - With two-factor on, it's a code: from the authenticator app, by email, or a backup
     code. The password alone isn't enough, because it's the weaker factor and may be
     the stolen one.
   - `POST /auth/reverify` takes `{ password }` or `{ code }`. Asking for the wrong
     one is a 400 that names the field (`password` or `code`), so the client knows
     what to ask for.
   - Wrong answers count toward the account's lockout, like a sign-in (ADR-027).
     Wrong email codes also count toward their own lock (ADR-050).

2. **The mark belongs to the session, for 10 minutes.**
   - A session is a refresh-token family. Migration 000024 adds
     `refresh_tokens.family_id`: a new id at sign-in, carried over on every rotation.
   - Access tokens already name their refresh token (`rti`). The auth middleware puts
     it in the request context, and the gate resolves it to the family with one
     primary-key read.
   - The mark is a Redis key `reverify:<family_id>` with a 10-minute TTL. It isn't in
     the JWT: a token can't carry it to another session, and it survives refreshes.
   - Another device, or a new sign-in on this one, has its own family and must
     re-verify on its own. Signing out ends the family's tokens, so a leftover mark
     has nothing left to use it.

3. **What's gated.** `middleware.RequireRecentVerification` answers 403
   `reverification_required` on:
   - `DELETE /workspaces/{id}`;
   - `POST /workspaces/{id}/transfer`;
   - `GET /audit-logs/export`;
   - `GET /vault-access/export`.

   The gate runs before the route's own permission check. Someone without the right
   role may be asked to confirm, then gets 403 `forbidden`. The web app doesn't
   offer them these actions.

4. **Already covered.**
   - Turning a second factor off and making new backup codes already require the
     password *and* a code in the request. That is re-verification at the moment of
     the action, so these routes aren't gated again: gating them would spend a
     one-time code twice.
   - There are no change-password or change-email endpoints yet. When they're added,
     they go behind the gate.

5. **Fail closed.** `router.Setup` refuses to build without the gate and its handler.
   A missing gate would otherwise let every sensitive action through unasked.

6. **Web.**
   - An axios response interceptor catches `reverification_required` and asks
     through one shared dialog. The dialog asks for the password or a code, based on
     `GET /auth/2fa`, and offers "Email me a code" when email codes are on. The
     interceptor then retries the request once.
   - Requests that need it at the same time share one prompt.
   - Cancelling fails the action with its own message.
   - The CSV downloads carry their JSON error as a Blob; the interceptor parses it.
   - **Forms that already ask for the password reuse it** (`reverifyWith(password)`),
     so transferring ownership doesn't ask twice. If the account has two-factor on,
     the dialog then asks for a code. A wrong password is left for the form to show.

## Consequences

- Sensitive actions cost one extra prompt at most every 10 minutes per session.
- One extra primary-key read per gated request, and one Redis read.
- Tokens minted before this migration keep working: their families are filled in by
  the column's default.
