# ADR 054 — Sign in with GitHub, and re-verifying without a password

**Status:** Accepted
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-053 (Google sign-in), ADR-051 (re-verification)

## Context

Slice 4.7 adds GitHub to the provider framework from 4.6. Unlike Google, GitHub has no
OpenID Connect ID token: an OAuth app gets an access token and asks the REST API who
signed in. GitHub also lets an account hold several emails, not all of them verified.

Slice 4.7's E2E criterion, "sign up with GitHub, then link Google", raised a gap left
open in 4.6. Linking needs recent re-verification, but an account made with a provider
has no password to re-verify with, and no second factor either, since setting one up
needs a password.

## Decision

1. **One flow, several providers.**
   - Routes take the provider from the path: `/auth/oauth/{provider}`,
     `/{provider}/callback`, `/{provider}/link`, `DELETE /{provider}`.
   - A flow records its provider, and a callback for another provider's flow is refused.
   - An unknown provider is 404 (`unavailable` on the browser routes), and its name is
     never echoed back.
   - `GET /auth/oauth/providers` lists whichever are configured. The web app shows a
     button, and a row in Settings, for each.

2. **GitHub's identity.**
   - The authorization-code flow with `state` and PKCE (S256, which GitHub supports).
     There's no nonce, because there's no ID token.
   - The subject is the numeric `id` from `GET /user`, which stays stable when a user
     renames their account or changes their email.
   - The email is the **primary** address from `GET /user/emails`, and only if GitHub
     verified it. A verified secondary address doesn't count. Otherwise the sign-up is
     refused (`email_unverified`).
   - The scopes are `read:user` and `user:email`. The access token is used for those two
     calls and then dropped.
   - The same rules as Google apply: no linking by email alone, two-factor still applies,
     and each link and unlink emails a notice.

3. **The last way in.** Unlinking is refused (`last_sign_in_method`) only when the
   account has no password and this is its only link. An account can hold Google and
   GitHub, and drop either one while the other remains. The check runs under a lock on
   the user's row.

4. **Re-verifying without a password: an emailed code.**
   - An account with neither a password nor a second factor re-verifies (ADR-051) with a
     one-time code emailed to its address. It asks for one with
     `POST /auth/2fa/email/code`, which now serves such accounts too, and enters it in
     `POST /auth/reverify`.
   - Wrong codes count toward the email-code lockout and the sign-in lockout, as they do
     for two-factor accounts.
   - **Rejected: re-verifying by signing in at the provider again.** The browser is
     usually still signed in at Google or GitHub, and the app is already authorized, so
     the provider redirects straight back without asking anything. Whoever sits at an
     unlocked machine would get past ADR-051 with one click. Google can be told to force a
     fresh login (`prompt=login`, `max_age`, then checking `auth_time`); GitHub can't. A
     code typed from the inbox at least needs an explicit action each time, the same as
     for accounts that use email codes as their second factor.
   - On the web, the "Confirm it's you" dialog offers "Email me a code" to such accounts.

## Consequences

- An account made with a provider can now do everything that needs re-verification:
  delete or transfer a workspace, export, and link or unlink. It still needs a password
  before it can turn on two-factor.
- The residual risk is someone at an unlocked machine whose mailbox is also open. That is
  the same exposure email codes already accept, and setting a password and an
  authenticator removes it.
- Tests run against `internal/testutil/fakegithub`, strict like GitHub (redirect URI,
  client credentials, single-use codes, PKCE). E2E runs it as `cmd/fakegithub`.
- Config: `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` and `GITHUB_REDIRECT_URL`. For the
  fakes there are development-only `GITHUB_URL` and `GITHUB_API_URL` overrides.
