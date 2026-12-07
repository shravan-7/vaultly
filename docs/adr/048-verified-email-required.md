# ADR 048 — A verified email is required to use workspaces

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-040 (email delivery), ADR-043 (workspace invitations)

## Context

Signing up sends a verification email (Slice 2.1), but until now an
unverified account could create workspaces, store secrets and share them.
Only invitations checked. An address nobody has proven to own shouldn't
hold a team's secrets, or be the account that password resets and
notices go to.

## Decision

1. **The gate is on workspaces, not on signing in.**
   - An unverified account can still:
     - sign in and out;
     - verify, and ask for the email again;
     - reset its password;
     - see itself (`GET /users/me`);
     - list its workspaces (`GET /workspaces`, which returns an empty list).
   - Everything that creates, reads or acts in a workspace answers 403
     `email_not_verified`. That is every `/workspaces/*` route except the
     list, and every workspace-scoped route.
   - Blocking sign-in itself would strand people who mistyped their address,
     because they couldn't get far enough to fix it.

2. **The check reads the account,** one primary-key lookup per gated
   request (`RequireVerifiedEmail`, after `RequireAuth`), rather than a
   claim in the access token. Verifying takes effect on the next request:
   no new token, no refresh race, and the same tab carries on.

3. **No grandfathering.** Accounts that never verified meet the wall like
   new ones. They can verify in a minute from the wall, which offers resend,
   and their data is untouched.

4. **Web:** an unverified account sees a verification wall instead of the
   page. The wall offers resend (paced as before), account settings and sign
   out. Settings pages stay open under the reminder banner. The wall checks
   the account every 10 seconds while it's up, so following the link in
   another tab or the mail app lifts it by itself. A 403 `email_not_verified`
   from anywhere re-reads the account, so the wall appears.

## Consequences

- One extra indexed read per workspace request. It can be cached if it ever
  shows up in profiles.
- Integration and E2E fixtures verify their users, the way the emailed link
  would. Specific tests keep unverified users where that is the point.
