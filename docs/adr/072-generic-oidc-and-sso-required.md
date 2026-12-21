# ADR 072 — Sign in with any OpenID Connect provider, and single sign-on required

**Status:** Accepted
**Date:** 2026-12-21
**Context:** API, web (Slice 9.4)
**Amends:** ADR-053 (Google sign-in: `email_verified` is required)
**Builds on:** ADR-051 (re-verification), ADR-054 (GitHub sign-in), ADR-056 (sign-up modes, the first account), ADR-071 (instance admins)

## Context

Teams that run Vaultly usually have an identity provider already: Keycloak,
Authentik, Okta, Entra ID. They want people to sign in with it, and some
want it to be the only way in, so that turning someone off there turns them
off here too. Google sign-in (ADR-053) is already an OpenID Connect client;
nothing in it is specific to Google except the issuer and one prompt
parameter.

Two things differ from Google. Some providers don't send `email_verified`
at all: Entra ID has no such claim, and its addresses are assigned by the
organization. ADR-053 refuses an email that isn't marked verified, which
would refuse every Entra ID user. And "single sign-on required" has to be
enforced without locking an instance out when the provider breaks.

## Decision

1. **One more provider, `oidc`, built on the Google client.**
   - It's on when `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`
     are all set (anything between fails startup). The provider is found by
     discovery. The issuer must be https outside development; the callback
     is `/api/v1/auth/oauth/oidc/callback`.
   - `OIDC_DISPLAY_NAME` names its button ("Continue with Acme SSO"); the
     API sends it with the provider list. It's plain text, 1–40 printable
     characters, and never goes into an email: the notices say "single
     sign-on".
   - Everything in ADR-053 applies unchanged: PKCE, state and nonce kept
     server-side and bound to the browser, the ID token checked (signature,
     issuer, audience, expiry, nonce), the hand-off, no linking by email
     alone, the sign-up mode, two-factor after it, re-verification to link
     or unlink, and a notice for each. Google's `prompt=select_account` is
     now its own setting, sent only to Google.
   - Links are kept as provider `oidc` (migration 000043 adds the value to
     `oauth_provider`). There's one such provider per instance.

2. **`email_verified`, amending ADR-053.**
   - When the ID token has the claim, it decides: `false` is refused, for
     every provider, whatever the settings.
   - When it has no such claim, the email is refused unless the operator
     sets `OIDC_TRUST_EMAIL=true`, saying the provider only issues addresses
     it controls. Google always sends the claim, so nothing changes for it.
   - Trusting is the operator's call because the email is what makes a new
     account and what an invitation matches. A provider that lets users type
     any address, trusted, would let them sign up as someone else's
     invitation.

3. **`SSO_REQUIRED=true`.** It needs the provider set up.
   - **New accounts** come only through the provider: registering with a
     password, Google or GitHub answers `sso_required`. The sign-up mode
     still applies to the provider. The instance's first account is the
     exception, as for every sign-up mode (ADR-056), so an instance can be
     set up, and its first admin has a password.
   - **An account linked to the provider** signs in only through it: its
     password and other providers answer `sso_required` (only after the
     password or provider has checked out, so it reveals nothing to someone
     without them), and it can't unlink the provider. Its sessions and
     two-factor are unchanged, and "Confirm it's you" still takes its
     password: that confirms a session already open, it doesn't start one.
   - **An account not linked yet** still signs in as before. The web app
     then shows only "Link <provider> to continue" (its account settings stay
     open) until it links, after which the rule above applies.
     `GET /auth/oauth/accounts` says so (`ssoLinkRequired`), and the admin
     area lists who hasn't linked (`GET /admin/users?sso=unlinked`).
   - **Instance admins are exempt** from all of it: they keep their password
     and any provider, aren't asked to link, and may unlink. A broken or
     misconfigured provider then can't lock everyone out; an admin signs in
     with a password and fixes it, or turns the setting off. If no admin is
     left, the operator makes one (`migrate make-admin`, ADR-071).

## Consequences

- One provider per instance. A second (two organizations, or a migration
  between providers) would need named providers; nothing here stops that
  later, since the provider's name is already a parameter everywhere.
- Turning `SSO_REQUIRED` off restores passwords at once; nothing is deleted.
- The gate for an account not linked yet is the web app's. The API still
  serves its other routes, so the CLI and the service tokens keep working,
  and an account can be linked from any client. What the setting guarantees
  is that a linked account can't get in any other way.
- Deprovisioning at the provider stops new sign-ins, but sessions already
  open last until they end, unless an admin disables the account here
  (ADR-071). Vaultly doesn't receive the provider's logout or SCIM events.
- A user whose provider address changes keeps their account: the link is by
  subject, not email.
