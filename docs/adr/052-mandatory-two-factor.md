# ADR 052 — Two-factor is mandatory for owners and admins

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-049 (TOTP), ADR-050 (email codes), ADR-042 (permissions), ADR-051 (re-verification)

## Context

Owners and admins hold the keys to a workspace: they manage members, vault access and the
audit log. A stolen password alone shouldn't be enough to act as one. Slice 4.5 makes a
second factor (an authenticator app or email codes) a condition of the role.

## Decision

1. **A gate, not a refusal to promote.**
   - An owner or admin without a second factor gets 403 `two_factor_required` on their
     workspace's routes until they turn one on.
   - The account stays usable meanwhile: `/users/me`, `/auth/2fa/*`, listing workspaces,
     accepting invites and leaving a workspace all stay open.
   - Promoting someone to admin, or creating a workspace (which makes you its owner), is
     still allowed. A role change answers `twoFactorRequired: true`, so the promoter knows
     the new admin can't act yet.
   - Members and viewers aren't affected.

2. **Where it's checked.**
   - `middleware.RequireManagerTwoFactor` runs on the workspace-scoped routes, after
     `RequireWorkspace`. The role comes from the context, and the account's two-factor
     flags from one primary-key read, only for owners and admins.
   - `RequireManagerTwoFactorForPath` covers `/workspaces/{id}/...`. It authorizes the
     path's workspace to learn the caller's role. Anything it can't resolve (a bad id,
     not a member) passes through to the handler's own error.
   - `POST /workspaces/{id}/leave` stays outside the gate.
   - The order on a route is: verified email (4.1), then this gate, then
     re-verification (4.4). An owner without a second factor isn't asked to re-verify
     first.
   - `router.Setup` refuses to build without these gates (fail closed, as in ADR-051).

3. **The last factor stays.** Turning off your only second factor is refused with 409
   while you're an owner or admin of any live workspace. The check runs before the
   password and code, so a refusal spends neither. Hand the role over (or turn on another
   method) first.

4. **Visibility.**
   - `GET /users/me` carries `twoFactorEnabled`. The web app uses it, with the current
     workspace's role, to show a full-page gate: "As an admin of Acme, you must turn on
     two-factor authentication to continue", with "Set up now" (Settings → Security) and
     "Switch workspace".
   - Members carry `twoFactorEnabled`. The members page shows a "2FA" badge to those who
     manage members.

5. **Session swaps on the web.**
   - Turning a factor on or off ends every session and returns this client's new one.
   - A request in flight at that moment (the gate makes such background traffic likely)
     got a 401, refreshed with the revoked cookie, and signed the user out. The redirect
     also aborted the change's own response.
   - Those calls now run as a *session swap*. The new session is adopted as soon as it
     arrives, and a 401 during a swap waits for it and retries with the new token
     instead of refreshing.

## Consequences

- A new workspace's owner sets up two-factor before using it.
- One extra primary-key read per request for owners and admins. Path routes also do one
  extra membership read.
- Test fixtures give people a second factor. The API integration tests turn on email
  codes directly; E2E users get an authenticator app and answer its codes, tracking spent
  TOTP steps, since each works once.
