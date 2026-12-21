# ADR 053 — Sign in with Google

**Status:** Accepted (amended by ADR-072: a token with no `email_verified` claim may be trusted for a generic provider)
**Date:** 2026-12-08
**Context:** API Service / Web
**Builds on:** ADR-049 (TOTP), ADR-051 (re-verification), ADR-052 (mandatory two-factor), ADR-040 (account emails)

## Context

Slice 4.6 adds "Continue with Google" to sign-in and sign-up, plus linking and unlinking
Google from Settings. Each of these is a way into an account, so the flow has to resist
the usual OAuth attacks: a stolen or replayed callback, login CSRF, a swapped ID token, and
taking over an account through an email address someone controls elsewhere.

## Decision

1. **Authorization code with PKCE, a state and a nonce, all server-side.**
   - `GET /auth/oauth/google` makes a 256-bit state, nonce and PKCE verifier (S256) and
     keeps them in Redis for 10 minutes under a hash of the state. Each is single-use
     (GETDEL).
   - The callback exchanges the code with the verifier. It then checks the ID token with
     `go-oidc` (signature against Google's keys, issuer, audience, expiry), plus the
     nonce, and requires `email_verified`.
   - Only the identity is used: the subject, the email and the name. No provider token is
     stored, so there's nothing to encrypt or leak.
   - The OIDC client is `coreos/go-oidc` with `x/oauth2`. Both are well-trodden, and they
     handle discovery and key rotation.

2. **Bound to the browser.**
   - Starting a flow sets `vaultly_oauth`, a random HttpOnly cookie scoped to
     `/api/v1/auth/oauth`, and the flow keeps its hash. The callback, and the hand-off
     after it, only work with that cookie. A callback URL from someone else's flow (login
     CSRF) or one copied out of a browser history does nothing elsewhere.
   - The cookie is SameSite=Lax, since the callback is a top-level navigation from Google
     and a Strict cookie isn't sent on it. The refresh cookie stays Strict.
   - An existing binding is kept when another flow starts, so two tabs can both finish.

3. **A hand-off, not a session, in the redirect.**
   - The callback doesn't sign in. It redirects to `{web}/oauth/google#code=…` with a
     single-use code that lasts 2 minutes. That page posts the code to
     `POST /auth/oauth/complete`, which answers exactly like `POST /auth/login`.
   - The fragment never reaches a server log or a `Referer` header, and the page drops it
     from history.
   - Answering like `/auth/login` means two-factor applies unchanged: an account with a
     second factor gets the same challenge as after its password (Slice 4.2). The web app
     reuses its sign-in handling.

4. **Account matching never links by email.**
   - A linked identity (matched by the provider's subject) signs in.
   - A verified email with no account creates one, with its email verified and no
     password.
   - An email that matches an existing account is refused (`account_exists`). Its owner
     signs in with their password and links Google from Settings. Otherwise anyone who
     controlled that address at Google, such as a reassigned Workspace mailbox, would get
     the account.

5. **Linking and unlinking.**
   - `POST /auth/oauth/google/link` and `DELETE /auth/oauth/google` need recent
     re-verification (ADR-051), and each emails a notice.
   - Linking answers Google's URL. The callback makes the link and refuses an identity
     that's already linked to another account.
   - Unlinking is refused (`last_sign_in_method`) while the account has no password. The
     check runs under a lock on the user's row.

6. **Accounts without a password.**
   - An account made with Google sets its first password through the reset link, which is
     proof of the mailbox and signs out every session. Re-verification would otherwise
     need a password the account doesn't have.
   - Until then, anything that checks a password answers 409 `password_not_set`, and
     setting up two-factor tells the user to set a password first. Re-verification uses
     an emailed code instead (ADR-054).
     `GET /users/me` carries `hasPassword`.

7. **Configuration.**
   - Google sign-in is on when `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` are both set.
     `GET /auth/oauth/providers` tells the web app whether to show the button.
   - `GOOGLE_REDIRECT_URL` must be the API's callback, over https outside development.
   - Discovery is lazy, so the API starts even if Google is unreachable.
   - `GOOGLE_ISSUER_URL`, the fake provider used by tests, is a development-only override.

## Consequences

- Integration tests and the E2E suite run against `internal/testutil/fakeoidc`, an OpenID
  provider that is strict like Google (PKCE, redirect URI, client authentication,
  single-use codes). It can tamper with the ID tokens it issues. E2E runs it as
  `cmd/fakeoidc` and signs in on its form.
- A Google-only account has to set a password before it can turn on two-factor
  authentication. So an owner signing up with Google sets a password, then a second
  factor, before the ADR-052 gate lets them in.
- Slice 4.7 (GitHub) reuses the flow, the store and the hand-off. The `oauth_provider`
  enum already lists `github`.
