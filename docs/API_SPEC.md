# Vaultly — API Specification

**Version:** 1.0
**Last Updated:** 2026-05-16
**Base URL:** `http://localhost:8080/api/v1` (development)
**Format:** REST over HTTPS · JSON request/response bodies
**Stability:** what may change, and how things are deprecated:
[API_STABILITY](API_STABILITY.md)

---

## Table of Contents

1. [General Conventions](#1-general-conventions)
2. [Authentication](#2-authentication)
3. [Standard Response Envelope](#3-standard-response-envelope)
4. [Error Codes](#4-error-codes)
5. [Auth Endpoints](#5-auth-endpoints)
6. [Workspace Endpoints](#6-workspace-endpoints)
7. [Member & Invite Endpoints](#7-member--invite-endpoints)
8. [Vault Endpoints](#8-vault-endpoints)
9. [Secret Endpoints](#9-secret-endpoints)
10. [Secret Version Endpoints](#10-secret-version-endpoints)
11. [Access Request Endpoints](#11-access-request-endpoints)
12. [Share Link Endpoints](#12-share-link-endpoints)
13. [Audit Log Endpoints](#13-audit-log-endpoints)
14. [Live Updates](#14-live-updates)

---

## 1. General Conventions

### Headers

| Header           | Required on                    | Value                        |
| ---------------- | ------------------------------ | ---------------------------- |
| `Content-Type`   | All requests with a body       | `application/json`           |
| `Authorization`  | All authenticated endpoints    | `Bearer <accessToken>`      |
| `X-Workspace-ID` | All workspace-scoped endpoints | UUID of the target workspace |

### Pagination

**Offset-based** (vaults, secrets, members):

```
GET /vaults?page=1&perPage=20
```

Response `meta`:

```json
{ "page": 1, "perPage": 20, "total": 142 }
```

**Cursor-based** (audit logs — large append-only tables):

```
GET /audit-logs?cursor=<opaqueCursor>&limit=50
```

Response `meta`:

```json
{ "nextCursor": "base64encodedvalue", "hasMore": true, "limit": 50 }
```

### Timestamps

All timestamps are ISO 8601 UTC strings: `"2026-05-16T10:00:00Z"`

### UUIDs

All IDs are UUID v4 strings: `"550e8400-e29b-41d4-a716-446655440000"`

---

## 2. Authentication

Access tokens expire in 15 minutes. Use `POST /auth/refresh` (with the refresh token cookie) to obtain a new access token transparently.

The refresh token is stored in an `HttpOnly; Secure; SameSite=Strict` cookie named `vaultly_refresh`. It is attached automatically by the browser and by Next.js middleware — it does not appear in response bodies.

**The CLI (Slice 8.2, ADR-066).** `vaultly login` signs in through the browser ([Device sign-in](#device-sign-in-for-the-cli-slice-82-adr-066)) and receives the same session a browser does, with both tokens in the response body. Having no cookies, it refreshes with `{ "refreshToken": "…" }` in the body of `POST /auth/refresh`, and gets the rotated one back in the body.

**Service account tokens (Slice 8.1, ADR-065).** Scripts and CI authenticate with a service account's token instead: `Authorization: Bearer vlt_…`, no refresh, no cookie. A token works only on the workspace routes marked **Tokens:** yes below (listing vaults and secrets, reading and writing secrets, their versions, tags and search); `X-Workspace-ID` is optional with one and may only name the token's own workspace. Everywhere else it is refused: 401 on the account, session and workspace management routes, 403 `forbidden` on the other workspace routes. Token requests have their own rate limit (`RATE_LIMIT_TOKEN_RPM`). See [Service accounts](#service-accounts-slice-81-adr-065).

**Verified email required (Slice 4.1, ADR-048).** An unverified account can sign in, but every route that creates, reads or acts in a workspace answers 403 `email_not_verified`. This covers `/workspaces/*` except the list, and every workspace-scoped route. Still open: `/auth/*` (including verification and resend), `GET /users/me`, `GET /workspaces` (an empty list until they join one), and inspecting an invitation. The check reads the account on each request, so verifying takes effect without a new token.

---

## 3. Standard Response Envelope

**Success:**

```json
{
  "data": {},
  "meta": null,
  "error": null
}
```

**Success with pagination:**

```json
{
  "data": [],
  "meta": { "page": 1, "perPage": 20, "total": 142 },
  "error": null
}
```

**Error:** `data` and `meta` are left out, and so is `field` unless one field is to blame.

```json
{
  "error": {
    "code": "not_found",
    "message": "The requested resource does not exist."
  }
}
```

**Validation error** (field-level):

```json
{
  "error": {
    "code": "validation_error",
    "message": "Request validation failed.",
    "details": [
      { "field": "email", "message": "must be a valid email address" },
      { "field": "password", "message": "must be at least 8 characters" }
    ]
  }
}
```

Every response has an `X-Request-Id` header. The API's log names the request by
it, and so do the errors logged for the request; include it when you report a
problem. A proxy may send its own `X-Request-Id` (up to 128 letters, digits and
`-_.:/=+`), which is then used.

---

## 4. Error Codes

| HTTP Status | Code                   | Meaning                                      |
| ----------- | ---------------------- | -------------------------------------------- |
| 400         | `validation_error`     | Request body failed validation               |
| 400         | `bad_request`          | Malformed request                            |
| 413         | `request_too_large`    | Body over the limit: 1 MiB, or more for an import |
| 405         | `method_not_allowed`   | The path is there for the methods in `Allow` |
| 401         | `unauthorized`         | Missing or invalid access token              |
| 401         | `token_expired`        | Access token has expired — refresh it        |
| 401         | `invalid_credentials`  | Wrong email or password                      |
| 403         | `email_not_verified`   | Workspaces need a verified email (Slice 4.1, ADR-048) |
| 401         | `2fa_required`         | Password valid but 2FA code required         |
| 401         | `invalid_2fa_code`     | Submitted 2FA code is wrong or expired       |
| 401         | `account_locked`       | Too many failed attempts; locked for 15 min  |
| 403         | `forbidden`            | A member whose role lacks the permission (ADR-042) |
| 403         | `workspace_access_denied` | Not (or no longer) a member of the workspace |
| 403         | `vault_access_denied`  | The vault is in your workspace, but you hold no live grant for it (ADR-044) |
| 404         | `not_found`            | Resource does not exist or is not visible    |
| 400         | `authorization_pending` | Device sign-in: not approved yet; poll again (RFC 8628) |
| 429         | `too_many_streams`     | More live streams open than the user may have (§14) |
| 503         | `live_updates_unavailable` | The live stream can't be served now (§14); poll instead |
| 400         | `slow_down`            | Device sign-in: polled sooner than `interval`; wait 5 s longer |
| 400         | `access_denied`        | Device sign-in: denied in the browser        |
| 400         | `expired_token`        | Device sign-in: the codes expired            |
| 409         | `conflict`             | Duplicate resource (e.g. slug already taken) |
| 409         | `name_conflict`        | Ownership transfer would give the new owner two workspaces with one name |
| 409         | `email_taken`          | Another account uses the address (an email change, Slice 7.2) |
| 409         | `owns_shared_workspace` | The account owns workspaces others belong to; transfer them before deleting it (Slice 7.2) |
| 410         | `share_link_expired`   | Share link has expired or been revoked       |
| 410         | `share_link_exhausted` | Share link view limit reached                |
| 422         | `secret_expired`       | Secret status is expired; action blocked     |
| 429         | `rate_limit_exceeded`  | Too many requests                            |
| 500         | `internal_error`       | Unexpected server error                      |
| 403         | `feature_disabled`     | The operator turned the feature off (share links, `SHARE_LINKS_ENABLED`) |
| 503         | `feature_disabled`     | Social sign-in: the provider isn't configured, or can't be reached |

---

## 5. Auth Endpoints

### POST /auth/register

Register a new user account. The instance's signup policy must admit the email (ADR-056): `SIGNUP_MODE` open, invite (a pending invitation for that address) or closed, and `SIGNUP_ALLOWED_DOMAINS`. The first account on an empty instance is always admitted, whatever the mode; the domain list still applies.

**Auth required:** No

**Request:**

```json
{
  "email": "jane@example.com",
  "password": "minimum8chars",
  "fullName": "Jane Doe"
}
```

**Response `201`:**

```json
{
  "data": {
    "user": {
      "id": "uuid",
      "email": "jane@example.com",
      "fullName": "Jane Doe",
      "emailVerified": false,
      "createdAt": "2026-05-16T10:00:00Z"
    },
    "message": "Verification email sent. Please check your inbox."
  }
}
```

**Errors:** `validation_error`, `conflict` (email already registered), `403 signup_closed`, `403 signup_invite_required`, `403 signup_domain_not_allowed`

---

### GET /instance

What the sign-up page needs before anyone types (ADR-056). Public, `Cache-Control: no-store`.

**Auth required:** No

**Response `200`:**

```json
{
  "data": {
    "signupMode": "invite",
    "setupRequired": false,
    "signupDomainsRestricted": true,
    "shareLinksEnabled": true,
    "trashRetentionDays": 30,
    "idleSignOutMinutes": 0
  }
}
```

- `signupMode`: `open`, `invite` or `closed`.
- `setupRequired`: the instance has no account yet, so the next registration is admitted whatever the mode.
- `signupDomainsRestricted`: only some email domains may sign up. The list itself isn't returned.
- `shareLinksEnabled`: whether secrets can be shared by link (`SHARE_LINKS_ENABLED`).
- `trashRetentionDays`: how long deleted things can be restored (`TRASH_RETENTION_DAYS`).
- `idleSignOutMinutes`: the web app signs out after this long without activity (`IDLE_SIGN_OUT_MINUTES`); `0` is never.

---

### POST /auth/login

**Auth required:** No

**Request:**

```json
{
  "email": "jane@example.com",
  "password": "minimum8chars"
}
```

**Response `200` — login complete (no 2FA):**

```json
{
  "data": {
    "accessToken": "eyJ...",
    "user": { "id": "uuid", "email": "...", "fullName": "..." }
  }
}
```

Refresh token set as `HttpOnly` cookie.

**Response `200` — two-factor on (Slice 4.2, ADR-049):** no session and no cookie yet. Complete it with `POST /auth/2fa/verify`.

```json
{
  "data": {
    "mfaRequired": true,
    "mfaToken": "<challenge, valid 5 minutes, 5 codes>",
    "methods": ["totp"]
  }
}
```

**Errors:** `invalid_credentials`, `email_not_verified`, `account_locked`

---

### POST /auth/logout

**Auth required:** Yes

Revokes the current refresh token and the presented access token (ADR-024).
Other sessions of the same user are unaffected.

**Request:** _(empty body)_

**Response `200`:**

```json
{ "data": { "message": "Logged out successfully." } }
```

---

### POST /auth/logout-all

**Auth required:** Yes

Signs the user out everywhere (ADR-025). This revokes every refresh token the
user has and every access token issued so far, including the one making the
call, and clears this browser's refresh cookie. All devices must sign in again.

**Request:** _(empty body)_

**Response `200`:**

```json
{ "data": { "message": "Signed out of all sessions." } }
```

**Errors:** `unauthorized` (missing, invalid, or revoked bearer), `internal_error`
(nothing was revoked; the session is still valid)

---

### POST /auth/refresh

**Auth required:** No (refresh token in cookie, or in the body)

**Request:** _(empty body — refresh token read from cookie)_. A client without
cookies (the CLI, ADR-066) sends `{ "refreshToken": "…" }` instead; the
cookie wins when both are sent.

**Response `200`:**

```json
{
  "data": { "accessToken": "eyJ..." }
}
```

New refresh token set as `HttpOnly` cookie. Old refresh token immediately revoked.
When the token came in the body, the new one comes back in the body
(`"refreshToken"`) and no cookie is set.

**Errors:** `invalid_auth` (missing/invalid/expired/revoked refresh token; a
replayed token also ends every session). A token rotated by another request
less than 10 seconds ago (a second tab, or a response the browser never got)
returns `200` with that rotation's **same** successor and cookie, once, while
the successor is still live. Otherwise it returns `409 refresh_superseded`:
retry; nothing was revoked and the cookie is left alone (ADR-037).

---

### POST /auth/verify-email

**Auth required:** No

The emailed link is `APP_WEB_URL/verify-email#token=<token>`; the web page
reads the token from the fragment and posts it here (ADR-040).

**Request:**

```json
{ "token": "<token-from-email-link>" }
```

**Response `200`:**

```json
{ "data": { "message": "Email verified successfully.", "user": { "id": "uuid", "email": "…", "fullName": "…", "emailVerified": true, "createdAt": "…" } } }
```

**Errors:** `invalid_auth` (`401`: invalid, expired or already-used token)

---

### POST /auth/email-verification/request

**Auth required:** No · **Rate limit:** auth budget (per IP)

Emails a verification link (valid 24 hours) if the address belongs to an
unverified account. Registration sends one automatically.

**Request:** `{ "email": "user@example.com" }`

**Response `200`:** the same body for every address, so it can't be used to
find accounts:

```json
{ "data": { "message": "If an account exists with this email, a verification link has been sent." } }
```

At most one verification email per account per minute; requests inside that
window are answered the same way and send nothing.

---

### POST /auth/email-verification/resend

**Auth required:** Yes

Emails the signed-in user a fresh verification link (Slice 2.1).

**Request:** _(empty body)_

**Response `202`:**

```json
{ "data": { "message": "Verification email sent." } }
```

**Errors:** `conflict` (`409`: already verified), `rate_limit_exceeded`
(`429`, with `Retry-After` in seconds: one email per account per minute,
counting the one sent at registration)

---

### POST /auth/password-reset/request

**Auth required:** No · **Rate limit:** auth budget (per IP)

Emails a link to `APP_WEB_URL/reset-password#token=<token>` (valid 1 hour)
if the address has an account. A new link retires the account's older ones
(ADR-040).

**Request:** `{ "email": "user@example.com" }`

**Response `200`:** the same body for every address:

```json
{ "data": { "message": "If an account exists with this email, a password reset link has been sent." } }
```

At most one reset email per account per minute; requests inside that window
are answered the same way and send nothing.

---

### POST /auth/password-reset/confirm

**Auth required:** No · **Rate limit:** auth budget (per IP)

Sets a new password with an emailed token (single-use). In one transaction
it revokes the account's other reset tokens and signs out every session
(ADR-019, ADR-025). Afterwards the owner is emailed a "your password was
changed" notice, which carries no token.

**Request:**

```json
{ "token": "<token-from-email-link>", "password": "NewPassword123!" }
```

`password`: 12–128 characters.

**Response `200`:**

```json
{ "data": { "message": "Password reset successfully. Please login with your new password." } }
```

**Errors:** `invalid_auth` (`401`: invalid, expired, used or replaced
token), `validation_error` (`400`: password out of bounds)

---

### Sign in with Google, GitHub and single sign-on (Slices 4.6, 4.7, 9.4; ADR-053, ADR-054, ADR-072)

`{provider}` is `google`, `github` or `oidc` (the operator's OpenID Connect provider); each is on when the API has its client id and secret (`GOOGLE_*`, `GITHUB_*`, `OIDC_*`). An unknown provider is **404**. The authorization-code flow runs with PKCE (S256), a `state` and a nonce, kept server-side, single-use, for 10 minutes. The flow is bound to the browser that started it by an HttpOnly cookie (`vaultly_oauth`, SameSite=Lax, path `/api/v1/auth/oauth`), so a callback link from someone else's flow does nothing in another browser. A flow belongs to its provider: another provider's callback can't finish it. Provider tokens aren't kept.

- **Google** (OpenID Connect): the ID token's signature, issuer, audience, expiry, nonce and `email_verified` are checked; the subject is the identity.
- **`oidc`** (any OpenID Connect provider, Slice 9.4): as Google, found by discovery from `OIDC_ISSUER_URL`. A token with no `email_verified` claim at all is accepted only with `OIDC_TRUST_EMAIL=true`; a `false` claim never is.
- **GitHub** (OAuth app, scopes `read:user user:email`, PKCE too): there's no ID token. The identity is the numeric `id` from `GET /user`, and the email is the **primary** address from `GET /user/emails`, only if GitHub verified it.

Account matching:

- An identity already linked signs in to its account.
- A verified email with no account creates one: email verified, no password.
- An email that matches an existing account is **not** linked: its owner signs in with their password and links Google from Settings, so control of a mailbox elsewhere can't take an account over.

Two-factor still applies: a provider sign-in for an account with two-factor on gets the same challenge as a password (`POST /auth/2fa/verify`).

The start and the callback are browser navigations, so they answer with redirects; errors arrive as `?oauth_error=…&provider=…` on a web page: `unavailable`, `expired` (unknown, spent or expired state, another browser, or another provider's flow), `canceled`, `failed` (the exchange or the identity didn't check out), `email_unverified`, `account_exists`, `identity_taken`, `already_linked`, and, when a new account would be created, the signup refusals `signup_closed`, `signup_invite_required`, `signup_domain_not_allowed` (ADR-056); and `sso_required` (below).

**Single sign-on required** (`SSO_REQUIRED=true`, ADR-072):

- A new account must come through `oidc` (the instance's first excepted): `POST /auth/register`, and Google or GitHub sign-up, answer `403 sso_required`.
- An account linked to `oidc` signs in only through it: `POST /auth/login` (after the password is right) and the other providers answer `403 sso_required`, and `DELETE /auth/oauth/oidc` is `403 sso_required`.
- An account not linked yet signs in as before; `GET /auth/oauth/accounts` gives `ssoLinkRequired: true` and the web app asks it to link before anything else. The admin area lists them (`GET /admin/users?sso=unlinked`).
- Instance admins are exempt from all of it.

#### GET /auth/oauth/providers

**Auth required:** No. The providers that are on, the name of the OpenID Connect provider (`OIDC_DISPLAY_NAME`) when it's on, and whether single sign-on is required: `{ "providers": ["github", "google", "oidc"], "oidcName": "Acme SSO", "ssoRequired": false }` (`providers` is empty when none is configured). The web app shows a button for each.

#### GET /auth/oauth/{provider}

**Auth required:** No · per-IP rate limited. Starts a sign-in (or sign-up): sets the binding cookie and redirects (**302**) to the provider. `?next=` is a same-site path to land on afterwards (anything else is dropped).

#### GET /auth/oauth/{provider}/callback

**Auth required:** No · per-IP rate limited. Where the provider sends the browser back. A sign-in redirects to `{APP_WEB_URL}/oauth/{provider}#code=…&next=…`: a single-use hand-off code (2 minutes) in the fragment, which never reaches a server log or a `Referer`. A link redirects to `{APP_WEB_URL}/settings/security?linked={provider}`. Errors go to `/signin` (sign-in) or `/settings/security` (link), with `?oauth_error=…&provider=…`.

#### POST /auth/oauth/complete

**Auth required:** No · per-IP rate limited · the binding cookie.

```json
{ "code": "the hand-off code" }
```

**Response 200:** as `POST /auth/login`: a session (with the refresh cookie), or `{ "mfaRequired": true, "mfaToken": "…", "methods": [...] }`.

**Errors:** `400 oauth_flow_invalid` (spent, expired, or another browser).

#### GET /auth/oauth/accounts

**Auth required:** Yes. How the account signs in.

```json
{ "hasPassword": false, "accounts": [{ "provider": "google", "email": "jane@gmail.com", "linkedAt": "2026-12-08T10:00:00Z" }], "ssoLinkRequired": false }
```

#### POST /auth/oauth/{provider}/link

**Auth required:** Yes · recent re-verification (403 `reverification_required`). Starts linking the provider to this account: sets the binding cookie and answers `{ "url": "…" }`, the authorization URL, for the browser to go to. The callback makes the link and emails a notice.

**Errors:** `409` already linked · `503 feature_disabled` (not configured, or unreachable).

#### DELETE /auth/oauth/{provider}

**Auth required:** Yes · recent re-verification. Unlinks the provider and emails a notice.

**Errors:** `404` not linked · `409 last_sign_in_method`: the account has no password and this is its only connected account. Set a password or link another first.

#### Accounts without a password

`GET /users/me` (and the sign-in responses) carry `hasPassword`. An account made with a provider re-verifies with a code emailed to it (`POST /auth/2fa/email/code`, then `POST /auth/reverify` with `code`; ADR-054), and sets its first password with `POST /users/me/password` (Slice 7.2) or through the reset link (`POST /auth/password-reset/request`); either signs out every session. Until then, whatever asks for the password answers **409** `password_not_set`: setting up an authenticator, and turning two-factor off or making new backup codes.

---

### Device sign-in for the CLI (Slice 8.2, ADR-066)

`vaultly login` signs a terminal in through the browser, as in RFC 8628.
The CLI asks for codes, the person approves in the web app at `/device`
(signed in), and the CLI's polling collects a session.

**`POST /auth/device`** — no session; under the auth rate limit. No body.
The User-Agent names the client shown to the approver.

```json
{ "data": { "deviceCode": "…", "userCode": "BCDF-GHJK", "verificationUri": "https://vault.example.com/device", "expiresIn": 600, "interval": 5 } }
```

`deviceCode` is the CLI's secret. `userCode` is what the person types at
`verificationUri`. There is deliberately no link with the code in it.

**`POST /auth/device/token`** — no session; under the per-user rate limit.
`{ "deviceCode": "…" }`. Until a decision: **400** `authorization_pending`,
or `slow_down` when polled sooner than `interval` (add 5 seconds to the
interval). Then **200** once, with the session:

```json
{ "data": { "accessToken": "eyJ…", "refreshToken": "…", "expiresAt": "2026-12-18T10:15:00Z", "user": { "id": "…", "email": "…", "fullName": "…" } } }
```

or **400** `access_denied` (denied) or `expired_token` (expired, already
collected, or unknown). If the session can't be issued (**500**), the
approval stands and the next poll tries again.

The rest need a session (the web app):

| Route | What it does |
| --- | --- |
| `GET /auth/device/:code` | The pending request: `{ userCode, client, ipAddress, sameIp, createdAt, expiresAt }`. `client` is what the terminal says it is ("Vaultly CLI on Linux"); `sameIp` is whether it came from the caller's IP address. The code may be typed in any case, with or without the dash. **404** if no request is pending under it. |
| `POST /auth/device/:code/approve` | Lets the CLI sign in as the caller. Needs a recent re-verification (403 `reverification_required`, ADR-051). **404** if not pending. |
| `POST /auth/device/:code/deny` | Turns the CLI away; its next poll gets `access_denied`. **404** if not pending. |

The session is an ordinary one: listed in active sessions as "Vaultly CLI
on <OS>", revocable there, and announced by the new-sign-in email.

### Two-factor authentication (Slice 4.2, ADR-049)

An authenticator app (TOTP: SHA-1, 6 digits, 30 seconds, ±1 step) as a second sign-in step, with 10 single-use backup codes.

#### POST /auth/2fa/verify

**Auth required:** No (rate limited like `/auth/login`)

The second sign-in step.

```json
{ "mfaToken": "<from /auth/login>", "code": "123456" }
```

`code` is the app's 6-digit code, or a backup code (`xxxx-xxxx-xxxx-xxxx`; case and dashes don't matter).

**Response `200`:** exactly as `POST /auth/login` without two-factor (access token in the body, refresh token in its cookie).

**Errors:**
- `validation_error` (400): wrong code, a code already accepted (no replay), or a spent backup code.
- `invalid_auth` (401): the challenge is unknown, expired, already used, or out of its 5 attempts. Sign in again.
- `account_locked`: wrong codes count toward the sign-in lockout (ADR-027).

#### GET /auth/2fa

**Auth required:** Yes. `{ "totpEnabled": true, "emailEnabled": false, "passkeysEnabled": true, "backupCodesLeft": 9 }`

#### POST /auth/2fa/totp/setup

**Auth required:** Yes. `{ "password": "…" }`

Starts setup: a new secret, kept pending until confirmed (replacing any earlier pending one). A working authenticator is never disturbed.

**Response `200`:** `{ "secret": "BASE32", "uri": "otpauth://totp/Vaultly:jane@example.com?…" }`

**Errors:** `validation_error` (wrong password), `conflict` (already on)

#### POST /auth/2fa/totp/enable

**Auth required:** Yes. `{ "code": "123456" }`, a code from the app for the pending secret.

Turns two-factor on and ends every session. The account is emailed.

**Response `200`:** `{ "backupCodes": ["…" ×10], "session": { <LoginResponse> } }`. The backup codes are shown once. `session` is this client's new session, and its refresh cookie is set.

**Errors:** `validation_error` (wrong code), `conflict` (no setup in progress, or already on)

#### POST /auth/2fa/totp/disable

**Auth required:** Yes. `{ "password": "…", "code": "<app or backup code>" }`

Turns two-factor off, deletes the backup codes, ends every session (`session` as above), and emails the account.

#### POST /auth/2fa/backup-codes

**Auth required:** Yes. `{ "password": "…", "code": "<app, email, passkey or backup code>" }`. An account with no password leaves `password` out.

Replaces the backup codes. Answers `{ "backupCodes": [...] }`; the old codes stop working.

---

### Email codes (Slice 4.3, ADR-050)

A 6-digit code sent by email, as a second factor instead of (or alongside) the authenticator app.

Rules:
- A code is valid for 10 minutes, works once, and is replaced by the next one sent.
- Sends are limited to one a minute per purpose (sign-in, setup, confirming a change) and 5 an hour in all.
- 5 wrong email codes in a row lock email codes for 15 minutes (429: "Too many wrong codes. Try again in 15 minutes.").
- The challenge from `POST /auth/login` lists the methods the account has (`"totp"`, `"email"`, `"passkey"`). An email code is checked by the same `POST /auth/2fa/verify`, in its `code` field, after the authenticator.

#### POST /auth/2fa/email/send

**Auth required:** No (rate limited like `/auth/login`). `{ "mfaToken": "…" }`. Emails a sign-in code. **202**. Doesn't count as an attempt on the challenge.

#### POST /auth/2fa/email/setup

**Auth required:** Yes. `{ "password": "…" }`. Emails a code to confirm turning email codes on. **202**.

#### POST /auth/2fa/email/enable

**Auth required:** Yes. `{ "code": "123456" }`. Turns email codes on and ends every session. When it's the first second factor, the response includes the 10 backup codes. Response as `/auth/2fa/totp/enable`.

#### POST /auth/2fa/email/disable

**Auth required:** Yes. `{ "password": "…", "code": "<app, email or backup code>" }`. Turns email codes off. The backup codes go only with the last factor. Response as `/auth/2fa/totp/disable`.

#### POST /auth/2fa/email/code

**Auth required:** Yes. Emails a code to confirm a change (turning a method off, new backup codes). **202**.

### Passkeys (Slice 12.2, ADR-082)

Every use of a passkey is two calls. The first returns `{ "token": "…", "options": { … } }`: WebAuthn's JSON options for the browser's `navigator.credentials`. The second sends `token` back with `credential`, the browser's answer as its `toJSON()` gives it. A prompt lasts 5 minutes and is answered once. On an instance whose `APP_WEB_URL` is an IP address, the first call is **409**; `GET /auth/oauth/providers` says `"passkeys": false`.

| Endpoint | Auth | Does |
| --- | --- | --- |
| `POST /auth/passkeys/signin/begin` | No | Ask for any passkey. Takes no body, and no email |
| `POST /auth/passkeys/signin/finish` | No | `{ token, credential }`. A whole sign-in, answered as `POST /auth/login` without two-factor. **403** `sso_required`, `account_disabled`, or `passkey_needs_password`: the password has changed, so the passkey must follow it once as the second step |
| `POST /auth/2fa/passkey/begin` | No | `{ mfaToken }`. Ask for one of the account's passkeys as the second step |
| `POST /auth/2fa/passkey/verify` | No | `{ mfaToken, token, credential }`. Answers as `POST /auth/2fa/verify`, and counts as one of its attempts |
| `GET /auth/passkeys` | Yes | `{ available, passkeys: [{ id, name, synced, needsPassword, createdAt, lastUsedAt }] }`. `needsPassword`: the password has changed, so it doesn't sign in alone yet |
| `POST /auth/passkeys/register/begin` | Yes ✱ | Ask the browser to make one |
| `POST /auth/passkeys/register/finish` | Yes ✱ | `{ token, credential, name }`. Ends every session and emails the account. Response as `/auth/2fa/totp/enable`, with backup codes only for the first second factor |
| `PATCH /auth/passkeys/{id}` | Yes | `{ name }`, up to 64 characters. **204** |
| `DELETE /auth/passkeys/{id}` | Yes ✱ | Ends every session and emails the account. **409** when it's an owner's or admin's last second factor. Response as `/auth/2fa/totp/disable` |
| `POST /auth/passkeys/confirm/begin` | Yes | Ask for a passkey to confirm it's you |
| `POST /auth/passkeys/confirm/finish` | Yes | `{ token, credential }` → `{ code }`: works once, for 2 minutes, as the `code` of `POST /auth/reverify`, of turning a factor off and of new backup codes. **403** `passkey_needs_password`: the password has changed, as for signing in |

✱ needs a recent re-verification. The calls without auth are rate limited like `/auth/login`. A passkey that isn't accepted is **400**, whatever the reason.

### Two-factor for owners and admins (Slice 4.5, ADR-052)

Owners and admins must have a second factor (an authenticator app, email codes or a passkey). Without one, their workspace's routes (`X-Workspace-ID` routes and `/workspaces/{id}/…`) answer **403** `two_factor_required`: "As an owner or admin of this workspace, you must turn on two-factor authentication to continue." Account routes, `/auth/2fa/*`, `GET /workspaces`, accepting invites and `POST /workspaces/{id}/leave` stay open. Members and viewers aren't affected.

- `GET /users/me` includes `twoFactorEnabled`.
- Members (`GET /workspaces/{id}/members`) include `twoFactorEnabled`.
- `PATCH /workspaces/{id}/members/{uid}/role` returns the member plus `twoFactorRequired`: true when they were made an admin without a second factor.
- Turning off your last second factor (`/auth/2fa/totp/disable`, `/auth/2fa/email/disable`, `DELETE /auth/passkeys/{id}`) is **409** while you're an owner or admin of any workspace.

### Re-verification (Slice 4.4, ADR-051)

Before a sensitive action, the session must have confirmed it's the account's owner in the last 10 minutes. Otherwise the action answers **403** `reverification_required` ("Confirm it's you to continue."); re-verify and retry.

Gated actions:
- `DELETE /workspaces/{id}`
- `POST /workspaces/{id}/transfer`
- `PUT /workspaces/{id}/ip-allowlist` (Slice 12.3)
- `GET /audit-logs/export`
- `GET /vault-access/export`
- `POST /users/me/password`, `POST /users/me/email` and `DELETE /users/me` (Slice 7.2)
- Adding and removing a passkey (Slice 12.2)

Turning a second factor off and new backup codes already take the password and a code, so they aren't gated again.

#### POST /auth/reverify

**Auth required:** Yes. `{ "password": "…" }` for an account without two-factor, or `{ "code": "<app, email or backup code>" }` with it. A passkey gives a code too (`POST /auth/passkeys/confirm/begin`). Codes by email come from `POST /auth/2fa/email/code`.

**200:** `{ "verifiedUntil": "2026-12-08T10:10:00Z" }`. This session only (it lasts across token refreshes; other devices re-verify on their own).

Errors:
- **400** for a wrong password or code. The `field` is `password` or `code`; asking for the wrong one (a password when two-factor is on) also names the field that's needed.
- **429** when email codes are locked (ADR-050).
- **401** `account_locked` after too many wrong answers (ADR-027).

### Instance admin (Slice 9.3, ADR-071)

The admin area. People only, for a live, enabled instance admin
(`GET /users/me` → `isInstanceAdmin`) with two-factor on; otherwise `403
forbidden`, or `403 two_factor_required`. Being an admin opens no
workspace: nothing here returns a vault or a secret.

| Route | What |
| --- | --- |
| `GET /admin/users?q=&page=&sso=` | 50 accounts a page, newest first; `q` matches part of the email or name; `sso=unlinked` keeps who must still link single sign-on (Slice 9.4) |
| `POST /admin/users/:id/disable` | Disable: every session ends, every token is refused, no new session can be made ✱ |
| `POST /admin/users/:id/enable` | Enable again ✱ |
| `POST /admin/users/:id/two-factor-reset` | Turn off the authenticator and email codes, delete the passkeys and backup codes, end every session, email them ✱ |
| `POST /admin/users/:id/verification` | Email a new verification link (paced, `429` within a minute) |
| `PUT /admin/users/:id/admin` | Make an instance admin ✱ |
| `DELETE /admin/users/:id/admin` | Remove the admin role ✱ |
| `GET /admin/settings` | The settings in effect, nothing secret, and the worker's health |
| `GET /admin/audit?cursor=` | The instance audit log, 50 a page, newest first; `nextCursor` is null at the end |

✱ Needs a recent re-verification (`403 reverification_required`, ADR-051).
Actions on the caller's own account are `403`; disabling or resetting
another admin is `409` (demote them first); an account already in that
state, or with no two-factor to reset, is `409`; an address already
verified is `409`. Each is recorded in the instance audit log.

**`GET /admin/users` response:**

```json
{
  "data": {
    "users": [{
      "id": "…", "email": "ada@example.com", "fullName": "Ada",
      "createdAt": "…", "emailVerified": true,
      "signInMethods": ["password", "google"],
      "totpEnabled": true, "emailOtpEnabled": false, "passkeysEnabled": false,
      "isInstanceAdmin": false, "disabledAt": null,
      "lastSeenAt": "…", "workspaces": ["Acme"]
    }],
    "total": 1, "page": 1, "pageSize": 50
  }
}
```

**`GET /admin/settings` response:** `version`, `webUrl`, `signupMode`,
`signupDomains`, `signInProviders`, `shareLinksEnabled`, `mail` (`driver`, `fromAddress`,
`fromName`, `smtpServer` as host:port), `exportStorage`, `exportBucket`,
`trashRetentionDays`, `auditRetentionDays` (0: kept forever), `auditStream`
(`off`, `http` or `syslog`; never where to), `masterKeyId`, `oidc` when single sign-on is set up
(`issuer`, `clientId`, `displayName`, `trustEmail`, `ssoRequired`; never
the secret), and `jobs`: `workers` (started,
status, concurrency, busy), `queues` (pending, active, scheduled, retry,
archived — failed every retry —, processed and failed today, latency,
paused), `schedules` (task, spec, last and next run), or `error` when Redis
can't be read.

A disabled account signing in gets `403 account_disabled`, only after its
password or provider has checked out. Disabling revoked its refresh
tokens, so a refresh fails as for any revoked token and clears the cookie;
no route can make it a new session.

### Account (Slice 7.2, ADR-062)

The signed-in person's own account. Every change is recorded in each workspace they belong to (`user.name_changed`, `user.password_changed`, `user.email_changed`, `user.deleted`).

#### PATCH /users/me

`{ "fullName": "Ada Lovelace" }`, trimmed, 1–100 characters. **200** with the user. The same name changes and records nothing.

#### POST /users/me/password

Re-verified. `{ "newPassword": "…" }` (12–128 characters). Every session ends, this one included; **200** is a fresh sign-in for this browser, like `POST /auth/login` (a new refresh cookie and `{ accessToken, expiresAt, user }`). The account is emailed. An account without a password sets its first one here.

#### POST /users/me/email

Re-verified. `{ "email": "new@example.com" }`. **202**: a link went to the new address, and the current address is told that a change was asked for; nothing changes until the link is followed. Anything that ends every session (a password change or reset, signing out everywhere) retires the link. Errors: **400** for the current address, **409** `email_taken`, **403** `signup_domain_not_allowed` when `SIGNUP_ALLOWED_DOMAINS` doesn't admit it, **429** within a minute of the last link (with `Retry-After`).

#### POST /auth/email-change/confirm

No session needed (the link may open on another device); under the auth rate limit. `{ "token": "…" }` from the link's `#token=`. **200** `{ "message", "email" }`: the account now uses that address, verified, and the old address is told. **400** for a used, expired or unknown link; **409** `email_taken` if another account took the address in the meantime. Sessions and linked Google or GitHub sign-ins carry on.

#### Active sessions (Slice 7.3, ADR-063)

- `GET /users/me/sessions`: the caller's live sessions, newest use first: `[{ id, browser, userAgent, ipAddress, startedAt, lastUsedAt, current }]`. `browser` is "Firefox on Linux"; `current` marks the session asking.
- `DELETE /users/me/sessions/{id}`: **204**. That session's refresh token and its access tokens stop working at once. **404** for an id that isn't one of the caller's live sessions.
- `POST /users/me/sessions/sign-out-others`: **200** `{ "signedOut": 2 }`. Every session but the caller's ends.
- `PUT /users/me/preferences`: `{ "notifyNewSignIn": false }` turns off the email sent when a browser the account hasn't used signs in. **200** with the user (`notifyNewSignIn` is on `GET /users/me` too).

None needs re-verification: signing sessions out only protects the account. Every sign-in sets the `vaultly_device` cookie.

#### Notifications (Slice 10.1, ADR-073)

- `GET /users/me/notifications`: the caller's, from every workspace they're in, newest first. `unread=true` for the unread only; `page` and `perPage` as elsewhere. `meta` is `{ page, perPage, total, unread }`, where `unread` counts them all. Each is `{ id, kind, workspace, data, createdAt, readAt }`; `workspace` is `{ id, name }`, or null for one about the account.
- `POST /users/me/notifications/{id}/read`: **204**, again too. **404** for one that isn't the caller's.
- `POST /users/me/notifications/read-all`: **200** `{ "read": 3 }`.
- `GET /users/me/notification-preferences`: `[{ kind, email, required }]`, one per kind. `email` is whether it also comes by email (on until turned off); `required` marks the one that can't be turned off.
- `PUT /users/me/notification-preferences`: `{ "kind": "role_changed", "email": false }`. **200** with every preference; **400** for an unknown kind, or for turning a required email off.

| `kind` | Who gets it | `data` |
|--------|-------------|--------|
| `access_requested` | The owner and admins | `vaultId`, `vaultName`, `requestId`, `personName`, `personEmail` |
| `access_decided` | The requester | `vaultId`, `vaultName`, `requestId`, `decision` (`approved`, `rejected`), `reason`, `expiresAt` |
| `access_expiring` | Whoever holds the grant | `vaultId`, `vaultName`, `expiresAt`, `ended` |
| `secret_expiring` | Whoever is emailed about it | `vaultId`, `vaultName`, `secretId`, `expiresAt` |
| `secret_received` | Whoever asked for it (ADR-092) | `vaultId`, `vaultName`, `secretId` |
| `secret_rotation_due` | Whoever is emailed about it | `vaultId`, `vaultName`, `secretId`, `expiresAt` (when it was due) |
| `workspace_invited` | The invitee, if an account has that address verified | `inviteId`, `role`, `personName`, `personEmail`, `expiresAt` |
| `role_changed` | The person | `role`, `previousRole`, `personName`, `personEmail` |
| `webhook_disabled` | The owner and admins | `webhookId`, `webhookName` |
| `two_factor_reset` | The person | none |

Fields that don't apply are left out, and clients should expect new kinds. No notification holds a secret's value or label. Ones about something since dealt with (a request decided, an invite accepted) are marked read; leaving a workspace deletes its own; all go after 90 days.

#### DELETE /users/me

Re-verified. **204**, and this browser's refresh cookie is cleared. A tombstone (ADR-062): workspaces the person owns alone are deleted; every other membership ends, with its grants, share links and open invites; pending access requests are withdrawn; every session ends; the address, name, password, two-factor and linked sign-ins are erased, and the address can register again. What they made stays, shown as "Deleted user". **409** `owns_shared_workspace` (naming the workspaces) while they own one that others belong to. **403** `ip_not_allowed` while a workspace that would be deleted too can't be used from their address (ADR-083).

---

## 6. Workspace Endpoints

All workspace endpoints require `Authorization` header. Workspace-scoped endpoints also require `X-Workspace-ID` header.

### GET /workspaces

Returns every live workspace the authenticated user is a live member of,
oldest first. `role` is the caller's role in each, from their membership
(ADR-041).

**Auth required:** Yes

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "name": "Acme Corp",
      "slug": "acme-corp",
      "type": "org",
      "role": "owner",
      "ownerId": "uuid",
      "logoUrl": null,
      "vaultCount": 2,
      "secretCount": 14,
      "createdAt": "2026-05-16T10:00:00Z",
      "updatedAt": "2026-05-16T10:00:00Z"
    }
  ]
}
```

`vaultCount` and `secretCount` count live (non-deleted) vaults and secrets. This list also has `memberCount`,
the people in each.

---

### POST /workspaces

Creates a workspace owned by the caller (`type: org`).

**Auth required:** Yes

**Request:**

```json
{
  "name": "Acme Corp",
  "slug": "acme-corp"
}
```

- `name`: 1–64 characters after trimming; unique per owner (case-insensitive).
- `slug` (optional): 2–48 characters, lowercase letters and digits in
  hyphen-separated runs, globally unique. When omitted it is derived from the
  name, with a 4-character random suffix if that address is taken.

**Response `201`:** the workspace object (as in the list).

**Errors:** `validation_error`, `conflict` (name already used by this owner,
or explicit slug taken; `field` says which)

---

### GET /workspaces/:id

**Auth required:** Yes · **Role:** any member (`role` in the response is yours)

**Response `200`:** the workspace object.

**Errors:** `workspace_access_denied` (not a member), `not_found` (no such
workspace, or deleted)

---

### PATCH /workspaces/:id

**Auth required:** Yes · **Role:** owner (`manage_workspace`, ADR-042)

Renames the workspace. The slug never changes.

**Request:**

```json
{ "name": "Acme Corp Renamed" }
```

**Response `200`:** the updated workspace object.

**Errors:** `validation_error`, `conflict`, `forbidden`, `not_found`

---

### DELETE /workspaces/:id

**Auth required:** Yes · **Role:** owner (`manage_workspace`, ADR-042)

Soft-deletes the workspace. Its vaults and secrets become unreachable at once
(every workspace-scoped request is authorized against a live workspace), and
its name and slug are freed. Its share links are revoked. Its owner can restore it for `TRASH_RETENTION_DAYS`;
then its vaults and secrets are deleted for good (ADR-085).

**Request:** _(empty)_

**Response `200`:**

```json
{ "data": { "message": "Workspace deleted." } }
```

**Errors:** `forbidden` (not the owner), `not_found`

---

### GET /workspaces/deleted

**Auth required:** Yes

The workspaces you own that were deleted and can still be restored, last deleted
first: the workspace object with `deletedAt`. Its counts are 0.

---

### POST /workspaces/:id/restore

**Auth required:** Yes · **Role:** its owner

Brings a deleted workspace back with its vaults, members and settings. Share
links stay revoked, and people whose account was deleted meanwhile stay out.
Like deleting, it needs two-factor authentication and recent re-verification.

**Response `200`:** the workspace object.

**Errors:** `conflict` (its name or slug is taken now), `ip_not_allowed`,
`not_found` (not yours, not deleted, or deleted too long ago),
`reverification_required`, `two_factor_required`

---

### GET, PUT /workspaces/:id/ip-allowlist

**Role:** owner and admins to read, the owner to change (Slice 12.3, ADR-083)

Where the workspace may be used from: a list for people and one for service
accounts, up to 100 addresses or CIDR ranges each. An empty list means
anywhere. `PUT` replaces both, and both are required. It needs a recent
re-verification and applies at once.

```json
{ "people": ["203.0.113.0/24"], "serviceAccounts": ["198.51.100.4", "2001:db8::/32"] }
```

**Response `200`:** the lists as stored (an address becomes `/32` or `/128`),
and `yourIp`, the caller's address as the server sees it.

From any other address, everything in the workspace answers **403**
`ip_not_allowed`. `GET /workspaces` still lists it, with `"ipAllowed": false`
and counts of 0.

**Errors:** `validation_error` (an invalid range, more than 100, or `people`
leaves out the address you're connecting from), `forbidden`,
`reverification_required`, `not_found`

---

### Workspace-scoped requests

Endpoints that act inside a workspace (vaults, secrets, share links, audit
logs) require `X-Workspace-ID`:

| Condition                         | Response                |
| --------------------------------- | ----------------------- |
| Header missing or not a UUID      | `400 bad_request`       |
| No such workspace, or deleted     | `404 not_found`         |
| You are not (or no longer) a member | `403 workspace_access_denied` |
| Not from an address the workspace allows | `403 ip_not_allowed` |

---

### GET /dashboard

**Role:** any member · **Header:** `X-Workspace-ID`

The dashboard's counts in one call (Slice 7.5). Each is the number the page
it links to shows the caller:

| Field | Counts |
| --- | --- |
| `vaults` | Live vaults. Every vault is listed, locked or not (ADR-044). |
| `secrets` | Secrets that aren't trashed, in the vaults the caller can open. |
| `expiringSoon` | Active secrets expiring within 7 days, in the vaults the caller can open (`GET /secrets/expiring`). |
| `pendingRequests` | Pending access requests: everyone's for owners and admins (`requestsScope: "queue"`), the caller's own for members and viewers (`"mine"`). |
| `activeShareLinks` | Active share links (`GET /share-links?status=active`): everyone's for owners and admins, the caller's own for members. `null` for viewers, who can't share. |

**Response `200`:**

```json
{
  "data": {
    "vaults": 4,
    "secrets": 37,
    "expiringSoon": 2,
    "pendingRequests": 1,
    "requestsScope": "queue",
    "activeShareLinks": 3
  }
}
```

### GET /dashboard/attention

**Role:** any member · **Header:** `X-Workspace-ID`

What needs doing, and how the secrets are kept, in the vaults the caller can open (ADR-093):

| Field | What it is |
| --- | --- |
| `due` | Up to 6 secrets that expire within 7 days, have expired, or are overdue to change, the nearest to today first. For members and viewers, the ones they made come first (`mine`). |
| `dueTotal` | How many there are. |
| `departures` | Up to 3 people who left in the last 90 days and knew values still in use: `toChange` counts them (`GET /audit-logs/known-secrets` lists them). `null` for roles without the audit log. |
| `upkeep.reminded`, `upkeep.overdue` | Secrets with a reminder to change them, and those past it. |
| `upkeep.credentials`, `upkeep.planned` | Secrets that aren't notes, and those of them with a reminder or an expiry. |
| `healthCheckedAt` | When the caller last checked for weak and reused values; `null` for never. |

**Response `200`:**

```json
{
  "data": {
    "due": [
      {
        "id": "b1c2…",
        "vaultId": "a0f1…",
        "vaultName": "Payments",
        "type": "api_key",
        "label": "Stripe live key",
        "expiresAt": "2026-12-26T09:00:00Z",
        "rotationDueAt": null,
        "mine": true
      }
    ],
    "dueTotal": 1,
    "departures": [
      {
        "userId": "c3d4…",
        "email": "sam@example.com",
        "fullName": "Sam Lee",
        "leftAt": "2026-12-20T10:00:00Z",
        "toChange": 4
      }
    ],
    "upkeep": { "reminded": 40, "overdue": 3, "credentials": 120, "planned": 71 },
    "healthCheckedAt": "2026-12-01T08:00:00Z"
  }
}
```

### GET /dashboard/activity

**Role:** owner, admin · **Header:** `X-Workspace-ID`

How often secrets were opened, changed and shared, by day (ADR-094).

| Query | Meaning |
| --- | --- |
| `days` | `7`, `30` (default) or `90`, today included. |
| `timeZone` | Whose midnight a day starts at: `Europe/Berlin`. UTC without one. |

`opened` counts `secret.viewed` and `secret.version_viewed`; `changed` counts `secret.created`,
`secret.updated` and `secret.version_restored`; `shared` counts `share_link.created`. `previous` is the
total for as many days before.

**Response `200`:**

```json
{
  "data": {
    "days": [
      { "date": "2026-12-23", "opened": 21, "changed": 3, "shared": 0 },
      { "date": "2026-12-24", "opened": 12, "changed": 1, "shared": 2 }
    ],
    "previous": { "opened": 590, "changed": 59, "shared": 33 }
  }
}
```

**Errors:** `400` for other `days` or an unknown `timeZone`.

### GET /dashboard/upcoming

**Role:** any member · **Header:** `X-Workspace-ID`

What the next 30 days bring in the vaults the caller can open (ADR-094), soonest first and up to 12 of
each `kind`: a secret `expires`, one is due to `change`, or someone's `access_ends`. Owners and admins see
everyone's access; others see their own. `totals` counts all there are.

**Response `200`:**

```json
{
  "data": {
    "events": [
      {
        "kind": "expires",
        "at": "2026-12-26T09:00:00Z",
        "vaultId": "a0f1…",
        "vaultName": "Payments",
        "subjectId": "b1c2…",
        "label": "Stripe live key"
      }
    ],
    "totals": { "expires": 1, "change": 0, "accessEnds": 0 }
  }
}
```

`subjectId` and `label` are the secret, or the person whose access ends.

### GET /dashboard/insights

**Role:** owner, admin · **Header:** `X-Workspace-ID`

What stands out in the audit log, and who can open what (ADR-095 has the rules). `timeZone` is as in
`GET /dashboard/activity`.

| Field | What it is |
| --- | --- |
| `busyDays` | Up to 3 days in the last week on which someone opened far more secrets than they do. `usual` is their average, `0` if they rarely open any. |
| `exports` | Up to 3 vaults exported in the last 30 days. `first`: there was no other in the 90 days before. |
| `firstOpens` | Up to 3 service accounts that opened secrets they never had before. `label` is the latest one's. |
| `unused`, `unusedTotal` | The oldest 50 secrets nobody opened or changed in 90 days, and how many there are. None if the log doesn't go back that far. |
| `mostOpened` | The 5 secrets opened most in the last 30 days. |
| `vaults`, `vaultsTotal` | The 5 vaults the most `people` and `services` (service accounts) can open, and how many vaults there are. |

**Response `200`:**

```json
{
  "data": {
    "busyDays": [
      { "actorId": "c3d4…", "name": "Priya Nair", "date": "2026-12-19", "opened": 41, "usual": 4 }
    ],
    "exports": [],
    "firstOpens": [],
    "unused": [],
    "unusedTotal": 0,
    "mostOpened": [
      { "id": "b1c2…", "vaultId": "a0f1…", "vaultName": "Payments", "label": "Stripe live key", "opened": 96 }
    ],
    "vaults": [{ "id": "a0f1…", "name": "Payments", "people": 4, "services": 1, "secrets": 23 }],
    "vaultsTotal": 11
  }
}
```

**Errors:** `400` for an unknown `timeZone`.

---

## 7. Member & Invite Endpoints

### GET /workspaces/:id/members

**Auth required:** Yes · **Role:** any member (the workspace comes from the
path; no `X-Workspace-ID`)

Live members only, the owner first, then in the order they joined (Slice 2.3,
ADR-041).

**Query params:** `page`, `perPage`, `role` (filter: `owner`, `admin`,
`member` or `viewer`)

**Response `200`:**

```json
{
  "data": [
    {
      "userId": "uuid",
      "email": "jane@example.com",
      "fullName": "Jane Doe",
      "avatarUrl": null,
      "role": "admin",
      "joinedAt": "2026-05-16T10:00:00Z",
      "twoFactorEnabled": true,
      "lastActiveAt": "2026-12-20T09:12:00Z",
      "groups": ["Backend"]
    }
  ],
  "meta": { "page": 1, "perPage": 20, "total": 4 }
}
```

`lastActiveAt` (when they last did something in this workspace, by its audit log) and `groups` are only
there for owners and admins. `lastActiveAt` is absent for someone who did nothing yet.

**Errors:** `workspace_access_denied` (`403`: not a member), `not_found` (`404`: no such
workspace), `validation_error` (`400`: unknown `role`)

---

### POST /workspaces/:id/invites

**Auth required:** Yes · **Role:** owner, admin (`manage_members`; the role
granted must be one the caller may assign: the owner grants admin, member or
viewer, an admin grants member or viewer) · the caller's email must be
verified

Invites an address and emails it a link (`APP_WEB_URL/invite#token=…`, valid
`EMAIL_INVITE_TTL_HOURS`, default 48). The token is never returned. At most 20
invite emails per workspace per hour, resends included (ADR-043).

**Request:**

```json
{ "email": "newmember@example.com", "role": "member", "vaultIds": ["uuid"], "accessDays": 7 }
```

`vaultIds` (optional, up to 50) are vaults the person can open as soon as they
join, for `accessDays` days (1–365; without it, until revoked). An admin's
invite names none: admins open every vault. A vault deleted before they join is
left out (ADR-087).

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "email": "newmember@example.com",
    "role": "member",
    "invitedBy": "uuid",
    "inviterName": "Jane Doe",
    "expiresAt": "2026-05-18T10:00:00Z",
    "expired": false,
    "createdAt": "2026-05-16T10:00:00Z",
    "vaults": [{ "id": "uuid", "name": "Staging" }],
    "accessDays": 7
  }
}
```

**Errors:** `validation_error` (bad address; role not admin, member or
viewer; vaults on an admin's invite), `not_found` (no such vault), `forbidden` (role can't invite, or can't grant that role),
`email_not_verified`, `conflict` (already a member, or an open invite
exists: resend it), `rate_limit_exceeded` (`429`)

---

### GET /workspaces/:id/invites

**Auth required:** Yes · **Role:** owner, admin

The open invites (neither accepted nor canceled), newest first, including
expired ones (`expired: true`) so they can be resent.

---

### POST /workspaces/:id/invites/:invite_id/resend

**Auth required:** Yes · **Role:** as for inviting with that invite's role

Emails a new link with a new expiry; the old link stops working. Counts
against the hourly invite budget. **Response `200`:** the invite.

---

### DELETE /workspaces/:id/invites/:invite_id

**Auth required:** Yes · **Role:** as for inviting with that invite's role

Cancels an open invite; its link stops working. **Response `200`.**

---

### POST /invites/inspect

**Auth required:** Yes (any account)

What an invite offers the signed-in user. The token goes in the body,
never the path.

**Request:** `{ "token": "<invite-token-from-email>" }`, or
`{ "inviteId": "uuid" }` from a notification. An id works only for an account
whose verified address is the invited one (ADR-073); for anyone else it's
`not_found`.

**Response `200`:**

```json
{
  "data": {
    "workspaceId": "uuid",
    "workspaceName": "Acme",
    "inviterName": "Jane Doe",
    "role": "member",
    "expiresAt": "2026-05-18T10:00:00Z",
    "maskedEmail": "n***@example.com",
    "forYou": true
  }
}
```

**Errors:** `not_found` (the link was used, canceled, replaced, expired or
made up, or the workspace is gone; one answer for all)

---

### POST /invites/accept

**Auth required:** Yes: as the invited address, verified

**Request:** `{ "token": "<invite-token-from-email>" }` or
`{ "inviteId": "uuid" }`, as for inspect

**Response `200`:**

```json
{ "data": { "workspaceId": "uuid", "role": "member" } }
```

**Errors:** `not_found` (as for inspect; also the loser of two racing
accepts), `forbidden` (signed in as a different address),
`email_not_verified`, `conflict` (already a member)

---

### PATCH /workspaces/:id/members/:user_id/role

**Auth required:** Yes · **Role:** owner, admin (`manage_members`, ADR-042)

Changes a member's role (Slice 2.6). The owner may set any non-owner to
`admin`, `member` or `viewer`; an admin may move members and viewers
between `member` and `viewer`. Nobody changes their own role, and `owner`
is never a target: ownership moves only by transfer. Setting the role a
member already has changes nothing and isn't audited. A demotion cancels the
member's open invites for roles they can no longer grant; a change is audited as
`member.role_changed` with `from` and `to`.

**Request:**

```json
{ "role": "viewer" }
```

**Response `200`:** the member, as `GET /workspaces/:id/members` lists them.

```json
{
  "data": {
    "userId": "uuid",
    "email": "sam@example.com",
    "fullName": "Sam Lee",
    "avatarUrl": null,
    "role": "viewer",
    "joinedAt": "2026-12-01T10:00:00Z"
  }
}
```

**Errors:** `validation_error` (400: `owner`, or not a role),
`forbidden` (your own role; a member you don't manage; a role you can't
grant), `workspace_access_denied` (not a member), `not_found` (no such
workspace, or the user isn't a live member of it)

---

### DELETE /workspaces/:id/members/:user_id

**Auth required:** Yes · **Role:** owner, admin (`manage_members`)

Removes a member (Slice 2.6): the owner may remove anyone but themselves, an
admin only members and viewers. The membership row is kept with
`removed_at` set; a removed person can be invited again, which makes a new
membership. In the same transaction, every still-usable share link they made
in the workspace is revoked (`share_link.revoked` with `reason:
member_removed`), and `member.removed` is audited with their role and the
number of links revoked. Their open invites are canceled too. Their secrets and
history stay with the workspace.

Their access ends on their next request: every workspace request re-checks
the membership, so no token needs revoking (ADR-041). That request gets
`403 workspace_access_denied`.

**Response `200`:**

```json
{ "data": { "message": "Member removed." } }
```

**Errors:** `forbidden` (yourself, or a member you don't manage),
`workspace_access_denied`, `not_found`

---

### POST /workspaces/:id/leave

**Auth required:** Yes · **Role:** admin, member, viewer

Leaves the workspace (Slice 2.6), with the same effects as being removed:
your share links there are revoked (`reason: member_left`) and
`member.left` is audited. The owner can't leave; they transfer ownership
first.

**Response `200`:**

```json
{ "data": { "message": "You left the workspace." } }
```

**Errors:** `conflict` (the owner), `workspace_access_denied` (not a
member), `not_found`

---

### POST /workspaces/:id/transfer

**Auth required:** Yes · **Role:** owner

Hands the workspace to one of its admins (Slice 2.7). In one transaction the
admin's membership becomes `owner`, the caller's becomes `admin`, and
`workspaces.owner_id` moves; the database's one-owner index and deferred
owner trigger hold at commit. The caller's password is re-checked first, and
wrong passwords count toward the login lockout (ADR-027). The former owner's
open invites as `admin` are canceled, since an admin can't grant admin.
Audited as `workspace.ownership_transferred` with `from` and `to` user ids.

**Request:**

```json
{ "userId": "uuid", "password": "current password" }
```

**Response `200`:** the workspace, with the caller's new `role` (`admin`)
and the new `ownerId`.

**Errors:**

- `validation_error` (400): no `userId`, or a missing or wrong `password`
  (field `password`). Not 401, since the caller is signed in.
- `rate_limit_exceeded` (429): too many wrong passwords; the account is
  locked, for sign-in too.
- `forbidden` (403): the caller isn't the owner, for example the loser of
  two transfers started at once.
- `workspace_access_denied` (403): not a member.
- `validation_error` (422, field `userId`): the target isn't a live admin of
  the workspace.
- `name_conflict` (409): the new owner already owns a workspace with this
  name. Rename it first.
- `not_found`: no such workspace.

---

### Service accounts (Slice 8.1, ADR-065)

Non-person members for scripts, CI jobs and servers. Owners and admins (`manage_members`) manage them; tokens can't. All are workspace-scoped (`X-Workspace-ID`).

A service account is a `member` (reveal and write) or a `reader` (reveal only), and opens only the vaults it is granted, with `POST /vaults/:id/access` like anyone (`userId` is the account's `id`). It never appears in `GET /workspaces/:id/members`, and the member routes answer 404 for it.

| Method and path | Body | Result |
|---|---|---|
| `GET /service-accounts` | | `{ serviceAccounts: ServiceAccount[] }`, by name |
| `POST /service-accounts` | `{ name, role }` | 201 `ServiceAccount`; `name` unique in the workspace, ignoring case (409 `conflict`) |
| `GET /service-accounts/:id` | | `ServiceAccount` with `tokens: ServiceToken[]` (never their values) |
| `PATCH /service-accounts/:id` | `{ name?, role? }` | `ServiceAccount`; a new role applies to its next request |
| `DELETE /service-accounts/:id` | | Its tokens stop at once, its grants are revoked, it leaves the workspace |
| `POST /service-accounts/:id/tokens` | `{ name, expiresAt? }` | 201 `ServiceToken` with `token`, **the only time the value is returned**. Needs recent re-verification. `expiresAt` at most a year away; omitted, it never expires. At most 25 live tokens (409) |
| `DELETE /service-accounts/:id/tokens/:token_id` | | It stops at once |

```json
// ServiceAccount
{ "id": "uuid", "name": "CI deploy", "role": "reader", "liveTokens": 1, "vaultGrants": 2,
  "lastUsedAt": "2026-12-18T10:04:00Z", "createdByName": "Ada", "createdAt": "2026-12-18T09:00:00Z" }
// ServiceToken
{ "id": "uuid", "name": "GitHub Actions", "prefix": "vlt_Q2xHb3M1", "expiresAt": null,
  "lastUsedAt": null, "revokedAt": null, "createdByName": "Ada", "createdAt": "2026-12-18T09:01:00Z" }
```

Everything a token does is audited with the service account as the actor ("CI deploy (service account)") and `tokenId` in the metadata. Audit actions: `service_account.created`, `.renamed`, `.role_changed`, `.deleted`, `.token_created`, `.token_revoked`.

---

### Webhooks (Slice 10.2, ADR-074)

A workspace's audit events, sent to a URL as they happen. Owners and admins (`manage_members`) manage them; tokens can't. All are workspace-scoped (`X-Workspace-ID`).

| Method and path | Body | Result |
|---|---|---|
| `GET /webhooks` | | `{ webhooks: Webhook[], events: string[] }`: the webhooks by name, and every event there is to choose |
| `POST /webhooks` | `{ name, url, events, format? }` | 201 `Webhook` with `secret`, **the only time it's returned** (empty for a chat format). At most 20 (409). Re-verified |
| `GET /webhooks/:id` | | `Webhook` with `deliveries: Delivery[]`, the latest 50 |
| `PATCH /webhooks/:id` | `{ name?, url?, events?, enabled? }` | `Webhook`. Turning it off drops what's queued. Re-verified |
| `DELETE /webhooks/:id` | | 204; what's queued is dropped |
| `POST /webhooks/:id/rotate-secret` | | `{ secret }`, returned once; the old one stops at once. 409 for a chat format. Re-verified |
| `POST /webhooks/:id/test` | | 202 `Delivery`: one `webhook.test`, sent even if it's off, not retried |
| `POST /webhooks/:id/deliveries/:delivery_id/redeliver` | | 202 `Delivery`; 409 while it's still pending, or the webhook is off |

```json
// Webhook. disabledReason: null, or why Vaultly turned it off ("failing", "gone")
{ "id": "uuid", "name": "Deploy bot", "format": "json", "host": "example.com", "events": ["secret.updated"], "enabled": true,
  "disabledReason": null, "failingSince": null, "lastStatus": "delivered", "lastDeliveryAt": "2026-12-22T10:00:00Z",
  "createdByName": "Ada", "createdAt": "2026-12-22T09:00:00Z" }
// Delivery. status: pending, delivered or failed. error: why there was no response
{ "id": "uuid", "event": "secret.updated", "status": "delivered", "attempts": 1, "nextAttemptAt": null,
  "lastAttemptAt": "2026-12-22T10:00:01Z", "responseStatus": 200, "responseBody": "ok", "error": "", "durationMs": 84,
  "createdAt": "2026-12-22T10:00:00Z" }
```

`url` is a full `https://` URL and is never returned, only its `host`. Private addresses, and `http://`, work only where the operator set `WEBHOOK_ALLOWED_NETWORKS`; an address that isn't allowed is a 400 when it's written in the URL, and a failed delivery when a name resolves to it.

**Formats** (Slice 10.3, ADR-075). `format` is `json` (the default), `slack`, `discord` or `teams`, and can't be changed later. A chat format posts a message to that service's incoming webhook, with a link into the app: for `access.requested`, to the review page. It isn't signed. `slack` suits Mattermost and Rocket.Chat too. The rest of this section is about `json`.

**What a receiver gets:** a `POST` with a JSON body. `data` is the audit entry; fields that don't apply are left out, `actor` is null for the system (someone without an account, such as a share link's recipient, has no `id`, and `email` says what they are), and a test has only the `workspace`. Expect new fields.

```json
{ "type": "secret.updated", "timestamp": "2026-12-22T10:00:00.123Z",
  "data": { "id": "uuid", "workspace": { "id": "uuid", "name": "Acme" },
    "actor": { "id": "uuid", "email": "ada@example.com" },
    "resource": { "type": "secret", "id": "uuid", "label": "Prod DB" },
    "ipAddress": "203.0.113.7", "metadata": { "vaultId": "uuid" } } }
```

**Checking it's from Vaultly.** Requests follow [Standard Webhooks](https://www.standardwebhooks.com), which has libraries. By hand: `webhook-signature` is `v1,` and the base64 HMAC-SHA256 of `{webhook-id}.{webhook-timestamp}.{body}`, keyed with the base64-decoded secret after `whsec_`. Refuse a `webhook-timestamp` more than a few minutes old.

**Answering.** Any 2xx within 10 seconds. Anything else, a redirect included, is tried again after about 30 s, 2 min, 10 min, 30 min, 1 h, 3 h and 6 h. Deliveries can arrive twice or out of order: `webhook-id` is the same each time an event is sent. `410` turns the webhook off at once. It's also turned off when an event runs out of tries and nothing has succeeded for three days.

Audit actions: `webhook.created`, `.updated`, `.deleted`, `.secret_rotated`, `.disabled` (system).

---

## 8. Vault Endpoints

All vault endpoints require `Authorization` + `X-Workspace-ID` (see
"Workspace-scoped requests" in §6). A vault id outside the header's workspace
is `404 not_found`, never `403` (ADR-031).

**Vault access (Slice 3.1, ADR-044).** Owners and admins open every vault.
Members and viewers open only the vaults they hold a live grant for (an
unrevoked grant whose `expiresAt` hasn't passed). Every route inside a vault
the caller can't open (secrets, versions, sharing) is
`403 vault_access_denied`. The role check comes first: a viewer asking to
reveal hears `forbidden` either way. Workspace-wide reads (`GET /tags`,
`GET /share-links`, the workspace's `secretCount`) count only vaults the
caller can open.

### GET /vaults

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`, ADR-042)

**Query params:** `page` (default 1), `perPage` (default 20, max 100;
`per_page` also accepted), `search` (case-insensitive substring of name or
description), `sort` (`name`; `created`: the newest first; `changed`: the one whose
secrets changed last; `expiring`: the most secrets that have expired or do within 7
days). With a `sort`, the caller's pinned vaults come first. Without one, by name alone.

Every live vault, each with the caller's `access`:

- `full`: an owner or admin;
- `granted`: a member or viewer with a live grant, with `accessExpiresAt`
  when the grant is time-limited;
- `none`: listed by name, description and colour only. `secretCount` and the
  fields below are left out, and the vault sorts as an empty one.

In this list only (ADR-096): `pinned`, `peopleCount` (how many can open it; owners and
admins only), `expiringCount`, and `changedAt` when it holds a secret.

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "workspaceId": "uuid",
      "name": "Production",
      "description": "Production credentials",
      "color": "#ef4444",
      "secretCount": 12,
      "access": "granted",
      "accessExpiresAt": "2026-05-20T10:00:00Z",
      "pinned": true,
      "expiringCount": 1,
      "changedAt": "2026-05-18T10:00:00Z",
      "createdBy": "uuid",
      "createdAt": "2026-05-16T10:00:00Z",
      "updatedAt": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": { "page": 1, "perPage": 20, "total": 3 }
}
```

`meta` always carries all three fields, including `total: 0`.

---

### PUT and DELETE /vaults/:id/pin

**Role:** any member (`view`)

Pins a vault for the caller alone, or unpins it. `404` for a vault they can't open, `422` past 50.
Both are `200` when there was nothing to change.

---

### POST /vaults

**Role:** owner, admin (`manage_vaults`, ADR-042)

**Request:**

```json
{
  "name": "Production",
  "description": "Production credentials",
  "color": "#ef4444"
}
```

- `name`: 1–64 characters on one line, trimmed; unique in the workspace
  (case-insensitive).
- `description` (optional): up to 500 characters.
- `color` (optional): `#rrggbb`, stored lowercase; default `#6366f1`.

**Response `201`:** the vault object.

**Errors:** `validation_error`, `conflict` (duplicate name in workspace)

---

### GET /vaults/:id

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`, ADR-042)

**Response `200`:** the vault object, with the caller's `access`. A vault the
caller can't open is returned too (`access: "none"`, no `secretCount`), so the
app can show it as locked.

**Errors:** `not_found`

---

### PATCH /vaults/:id

**Role:** owner, admin (`manage_vaults`, ADR-042)

Any subset of the fields; omitted fields are unchanged. An empty body is a
`validation_error`.

**Request:**

```json
{ "name": "Production v2", "description": "...", "color": "#..." }
```

**Response `200`:** the updated vault object.

**Errors:** `validation_error`, `conflict`, `not_found`

---

### DELETE /vaults/:id

**Role:** owner, admin (`manage_vaults`, ADR-042)

Moves the vault to the trash; its secrets become unreachable with it, and its
name is freed. Its share links are revoked. After `TRASH_RETENTION_DAYS` it's
deleted for good (ADR-085).

**Response `200`:**

```json
{ "data": { "message": "Vault deleted." } }
```

**Errors:** `not_found`

---

### GET /vaults/deleted

**Role:** owner, admin (`manage_vaults`, ADR-042)

The vaults in the trash, last deleted first: the vault object with `deletedAt`,
paged like `GET /vaults`.

---

### POST /trash/delete

**Role:** owner, admin (`trash_secrets` and `manage_vaults`, ADR-042) · needs re-verification (ADR-052)

Deletes the named secrets and vaults from the trash for good, all or none, before the nightly purge would
(ADR-098). A vault goes with its secrets.

**Request body:** `{ "secretIds": ["uuid"], "vaultIds": ["uuid"] }`, at least one id, at most 100 of each.

**Response `200`:** `{ "data": { "deleted": 2 } }`

**Errors:** `conflict` (one isn't in the trash, has been there for less than 24 hours, or is a vault with an
export that hasn't ended)

---

### POST /vaults/:id/restore

**Role:** owner, admin (`manage_vaults`, ADR-042)

Brings a deleted vault back with its secrets, and the access people had to it
that hasn't ended since. Share links stay revoked.

**Response `200`:** the vault object.

**Errors:** `conflict` (another vault has its name now), `not_found` (not
deleted, or already gone for good)

---

### GET /vaults/:id/access

**Role:** owner, admin (`manage_vault_access`, ADR-044)

Who can open the vault: the owner and admins (`fullAccess`, owner first), and
the live grants.

**Response `200`:**

```json
{
  "data": {
    "fullAccess": [
      { "userId": "uuid", "email": "owner@example.com", "fullName": "Ada", "avatarUrl": null, "role": "owner", "joinedAt": "..." }
    ],
    "grants": [
      {
        "userId": "uuid",
        "email": "sam@example.com",
        "fullName": "Sam",
        "avatarUrl": null,
        "role": "member",
        "expiresAt": "2026-05-20T10:00:00Z",
        "grantedBy": "uuid",
        "grantedByEmail": "ada@example.com",
        "grantedAt": "2026-05-19T10:00:00Z"
      }
    ]
  }
}
```

**Errors:** `forbidden`, `not_found`

---

### POST /vaults/:id/access

**Role:** owner, admin (`manage_vault_access`, ADR-044)

Grants a member or viewer access to the vault.

**Request:**

```json
{ "userId": "uuid", "expiresAt": "2026-05-20T10:00:00Z" }
```

- `expiresAt` (optional): in the future and within a year. Omitted or
  `null` grants permanent access.
- A grant that has passed its expiry but hasn't been cleaned up yet is
  replaced.

**Response `201`:** the grant, shaped like an entry of `grants` above.

**Errors:**
- `validation_error` (400): `userId` missing, or a bad `expiresAt`.
- `not_found`: the vault, or `userId` isn't a live member.
- `conflict`: they already hold a live grant.
- `validation_error` (422): they're an owner or admin, who open every vault
  already.

Audited as `vault.access_granted` with `userId`, `email` and `expiresAt`.

---

### PATCH /vaults/:id/access/:user_id

**Role:** owner, admin (`manage_vault_access`, ADR-046)

Extends or shortens a live grant, or makes it permanent. The "ends soon"
warning is re-armed for the new end.

**Request:**

```json
{ "expiresAt": "2026-06-20T10:00:00Z" }
```

- `expiresAt` (required): in the future and within a year, or `null` for
  permanent access.
- When an access request made the grant, the request's `grantExpiresAt`
  follows.

**Response `200`:** the grant, shaped like an entry of `grants` above.

**Errors:**
- `validation_error` (400): `expiresAt` missing or not in the future.
- `not_found`: the vault, or no live grant. A grant that has already run
  out can't be changed: grant access again instead.

Audited as `vault.access_changed` with `userId`, `email`, `expiresAt` and
`previousExpiresAt`.

**Expiry (Slice 3.3, ADR-046):** access ends when `expiresAt` passes. Within
a minute the worker's `vault_access:expire` job revokes the grant and the
holder's share links into the vault (`reason: vault_access_expired`), marks
the request that made it `expired`, and records `vault.access_expired` with
the system as actor. The holder is emailed about an hour before (once) and
when access has ended.

---

### DELETE /vaults/:id/access/:user_id

**Role:** owner, admin (`manage_vault_access`, ADR-044)

Ends the person's grant. Their still-usable share links into this vault are
revoked in the same transaction, each audited as `share_link.revoked` with
`reason: vault_access_revoked`.

**Response `200`:**

```json
{ "data": { "message": "Access revoked." } }
```

**Errors:** `forbidden`, `not_found` (the vault, or no grant)

Audited as `vault.access_revoked` with `userId`, `email` and
`revokedShareLinks`.

**Related changes:**
- Removing a member, or a member leaving (§7), revokes all their grants.
- Demoting an owner or admin to member or viewer revokes their share links
  into the vaults they can no longer open (`reason: role_changed`).

---

### Vault imports (Slice 9.1, ADR-070)

Secrets come in from a file the browser reads and sends as text. The API
reads it in memory and keeps nothing of it: the preview and the import each
get the whole body.

**Body (both routes):**

```json
{
  "format": "env",
  "content": "DATABASE_URL=postgres://…\nSTRIPE_KEY=sk_live_…\n",
  "envMode": "variables",
  "label": "Checkout .env",
  "mapping": null
}
```

| Format      | Reads                                   | Becomes                                                                                                                                                                |
| ----------- | --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `env`       | `NAME=value` lines, as `vaultly env` writes them | `envMode: file` (default): one `env_file` secret labelled `label`, refused whole if a line can't be read; `variables`: an `api_key` per variable, labelled with its name |
| `bitwarden` | an unencrypted JSON export              | logins → `password` (first URL; more URLs and TOTP as custom fields), notes → `secure_note`, SSH keys → `ssh_key`; item fields → custom fields; the folder → a tag. Cards and identities are listed as problems |
| `1password` | a CSV export (Title, Url, Username, Password, OTPAuth, Tags, Notes, …) | `password`, or `secure_note` when a row has only notes; OTPAuth and other columns → custom fields                                                                         |
| `csv`       | any CSV with a header row               | through `mapping`: `{type, label, fields: {field: column}, description, tags, rest}`; `rest` keeps the other columns as custom fields                                    |

Limits: the file is UTF-8, at most 4 MiB, 1000 secrets and (a CSV) 200
columns, and reading stops as soon as one is passed; the body at most
8 MiB. The vault permission is checked before the file is read. A custom field name that clashes is renamed (`URL 2`).

**Response (both):**

```json
{
  "data": {
    "headers": null,
    "planned": [{ "row": 2, "label": "DATABASE_URL", "type": "api_key", "fields": ["key"], "customFields": [], "tags": [] }],
    "problems": [{ "row": 4, "label": "", "reason": "isn't NAME=value" }],
    "created": null
  }
}
```

`row` is the file's line, or the item's position in a Bitwarden export.
Names only, never values. A file that can't be read at all is a
`validation_error` on `content`, with the reason.

### POST /vaults/:id/imports/preview

**Role:** owner, admin, member (`edit_secrets`), with access to the vault. Not tokens.

What the file would create and what it can't, checked exactly as if each
row were created by hand; writes nothing. For `csv` without a `mapping`,
only `headers`.

### POST /vaults/:id/imports

**Role:** as the preview.

Creates every row that passes, in one transaction, and records one
`vault.imported` audit event (`format`, `created`, `skipped`), not one per
secret. Rows that fail are skipped, as the preview listed them.
**Response `201`:** the plan, with `created`.

**Errors:** `validation_error` (`content`: unreadable, or nothing can be
imported; `mapping`: missing for `csv`, or a column that isn't there),
`forbidden`, `not_found` (vault)

---

### Vault exports (Slice 6.6, ADR-060)

An export is built by the worker: an AES-256 encrypted ZIP of every secret
not in the trash (`secrets.json`, a `.env` and a README; its password is
emailed separately from the link), or a `.env` file of the API keys and
environment files. The requester gets an email when it's ready, linking to
the app; a download link is valid for an hour; the file is deleted 7 days
after the request.

**Export object:**

```json
{
  "id": "uuid",
  "vaultId": "uuid",
  "format": "zip",
  "status": "ready",
  "fileName": "vaultly-production-2026-12-14.zip",
  "sizeBytes": 4821,
  "secretCount": 12,
  "createdAt": "2026-12-14T10:00:00Z",
  "readyAt": "2026-12-14T10:00:03Z",
  "expiresAt": "2026-12-21T10:00:00Z"
}
```

`status` is `pending`, `ready` or `failed`; `fileName`, `sizeBytes` and
`secretCount` are `null` until it's ready.

### POST /vaults/:id/exports

**Role:** anyone who can reveal the vault's secrets (`reveal_secrets`, and
access to the vault). Needs recent re-verification (`403
reverification_required`, Slice 4.4).

**Request:** `{ "format": "zip" }` (`"zip"` or `"env"`).

**Response `202`:** the export object, `status: "pending"`. Audited as
`vault.exported` (metadata: `format`, `exportId`), and as
`vault.export_built` once the file is made.

**Errors:** `400 validation_error` (format), `403 forbidden` /
`vault_access_denied` / `reverification_required`, `404 not_found`, `409
export_in_progress` (you already have one of this vault being prepared).

### GET /vaults/:id/exports

Your exports of the vault from the last 7 days, newest first (at most 20).
Same role as above; no re-verification.

### POST /vaults/:id/exports/:export_id/link

A download link for your ready export, valid for an hour. Only the person who
asked for the export gets one, and only while they can still reveal the
vault's secrets.

**Response `200`** (`Cache-Control: no-store`):

```json
{ "data": { "url": null, "path": "/exports/uuid/file?expires=1765710000&sig=…", "fileName": "vaultly-production-2026-12-14.zip", "expiresAt": "2026-12-14T11:00:00Z" } }
```

With `EXPORT_STORAGE=s3`, `url` is a presigned URL and `path` is `null`;
with local storage, `path` is appended to the API's base URL.

**Errors:** `404 not_found` (not yours, or expired), `409 export_not_ready`.

### GET /exports/:export_id/file?expires=&sig=

The file itself (local storage), for a signed link from the endpoint above.
No session: the signature (HMAC-SHA256 under a key derived from the master
key) is the credential, until `expires`. `Content-Disposition: attachment`,
`Cache-Control: no-store`, `Referrer-Policy: no-referrer`. A forged, altered
or expired link is `410 export_link_invalid`. Under the per-IP budget.

---

## 9. Secret Endpoints

All secret endpoints require `Authorization` + `X-Workspace-ID`. The vault
must be live and in that workspace (else `404`), and the secret must be in
that vault (else `404`). Implemented in Slice 1.4 (ADR-032).

**Secret object:**

```json
{
  "id": "uuid",
  "vaultId": "uuid",
  "workspaceId": "uuid",
  "type": "api_key",
  "label": "Stripe Production",
  "description": "Main Stripe API key",
  "tags": ["billing", "production"],
  "environmentTag": "production",
  "status": "active",
  "expiresAt": "2026-12-01T00:00:00Z",
  "currentVersionNumber": 3,
  "fields": null,
  "customFields": null,
  "createdBy": "uuid",
  "createdAt": "2026-05-16T10:00:00Z",
  "updatedAt": "2026-05-16T10:00:00Z"
}
```

`fields` and `customFields` are `null` in every response except a reveal. `status` is the
effective status: `expired` as soon as `expiresAt` passes (ADR-034).

**Fields per type** (unknown fields are rejected; absent optional fields are
stored as `""`; each value ≤ 64 KiB):

| Type            | Fields                                                                 | Required             |
| --------------- | ---------------------------------------------------------------------- | -------------------- |
| `password`      | `username`, `password`, `oneTimeKey`, `url`, `notes`                   | `password`           |
| `api_key`       | `service`, `key`, `environment`, `notes`                               | `key`                |
| `env_file`      | `environment`, `content`                                               | `content`            |
| `ssh_key`       | `privateKey`, `publicKey`, `passphrase`, `host`, `username`            | `privateKey`         |
| `db_credential` | `host`, `port`, `database`, `username`, `password`, `sslMode`, `notes` | `host`, `password`   |
| `secure_note`   | `content`                                                              | `content`            |

`oneTimeKey` is what one-time codes are made from (ADR-091): a base32 key, or an
`otpauth://totp/` address. Anything else is `400`. The API never makes a code;
clients do.

`secure_note` was added in 0.4.0 (Slice 9.2). More types may come; a client
should show a type it doesn't know rather than fail (API_STABILITY.md).

**Custom fields** (Slice 9.2, ADR-069): any secret can also carry up to 20
fields its people name, `customFields: [{"name", "value", "hidden"}]`, in
the order given. They're encrypted in the same blob as `fields`, so they
version, compare, share and export with it. A name is trimmed, 1–64
characters on one line, unique on the secret ignoring case, and not one of
the type's own field names (ignoring case); a value is ≤ 64 KiB of UTF-8.
`hidden` asks clients to mask the value until someone chooses to see it;
the API returns it either way. On reveal, a secret without custom fields
gives `[]`; a one-field reveal (`field=`) gives `null`, with the field in
`fields`. A request body is at most 1 MiB in all, so not every value can be at
its maximum at once. Errors name the offender, e.g. `customFields[1].name`.
**Metadata rules:** `label` 1–128 characters on one line; `description` ≤
1000; `tags` ≤ 20, each lowercased, trimmed, deduplicated and matching
`^[a-z0-9][a-z0-9._-]{0,31}$`; `environmentTag` one of `production`,
`staging`, `development`, `other` (default `other`); `expiresAt` optional, in
the future.

### GET /vaults/:vault_id/secrets

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`, ADR-042)

Every secret object carries `expiringSoon`: active and expiring within 7 days.
The expiry job emails the workspace's owners and admins, and the secret's creator
while they can still open the vault, once per expiry date when it comes within 7
days (Slice 5.3). The email names the vault and workspace, never the label.
Setting an expiry less than 7 days away marks it warned at once; changing or
clearing the date re-arms the warning. System event: `secret.expiry_warned`.

**Query params (Slice 5.4):**
- `type`, `environment` (or `environmentTag`, `environment_tag`) and `status`
  each take several values, repeated or comma-separated: OR within a filter, AND
  across filters. `status` is `active`, `expired`, `trashed` or `expiring`
  (active secrets expiring within 7 days); it matches the *effective* status, so
  an active secret past its `expiresAt` counts as `expired` before the daily job
  runs (ADR-034). Without a status, trashed secrets are left out.
- `tags` (comma-separated or repeated) with `tagMatch=all` (default: every tag)
  or `any` (at least one).
- `q` (or the older `search`): a case-insensitive substring of the label,
  description or any tag, served by trigram indexes for 3 or more characters.
  Results are ranked: label matches, then description, then tag. Values are
  encrypted and never searched.
- `sort`: `updated` (the last updated first), `name`, or `expiry` (the next to
  expire first, those that never do last). Without it: the best match first when
  searching, then the last updated.
- Paging: `cursor` and `limit` (default 50, max 100) page by key;
  `page` and `perPage` page by offset and stay for one more release.

**Response `200`:** `data` is an array of secret objects (`fields: null`). With `cursor` or
`limit`, `meta` is `{ nextCursor, hasMore, limit }`; the cursor is opaque and belongs to
the `sort` it was made with: with another it's a `400`.
A secret edited between pages moves to the top: it is never returned twice by
plain paging, but may be passed by; while searching an edit can change its rank,
so it can repeat, and clients drop repeats by id. Otherwise `meta` is
`{ page, perPage, total }`. A bad cursor, `tagMatch` or filter value is a `400`.

---

### Saved filters (Slice 5.5)

**Role:** any member · requires `X-Workspace-ID`. A saved filter is a named
combination of the secret list's filters, **private to its owner** and kept per
workspace: nobody else can list, rename or delete it (another person's is `404`).
A person keeps at most 25 per workspace.

- `GET /saved-filters?vaultId=` — the caller's filters for a vault; without
  `vaultId`, those of workspace search. A vault's need the vault to be open to
  the caller (the usual `403` otherwise).
- `POST /saved-filters` — `{ "vaultId": "uuid" | null, "name": "Prod billing",
  "filters": { "q": "", "types": [], "environments": ["production"], "statuses": [],
  "tags": ["billing"], "tagMatch": "all" } }` → `201`. Names are unique per person
  per vault (workspace search counts as one place): `409 conflict`. Past the limit:
  `422`.
- `PATCH /saved-filters/:id` — `{ "name"?, "filters"? }`.
- `DELETE /saved-filters/:id`.

`filters` is checked against the list's filter schema: only the keys above
(unknown keys are `400`), known type, environment and status values (`expiring`
included), valid tags, `tagMatch` `all` or `any`, `q` up to 100 characters.
Removing someone from the workspace, or their leaving, deletes their saved filters
there.

---

### GET /secrets/search

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`) · requires `X-Workspace-ID`

Searches every vault the caller can open, with the same filters, ranking and
cursor paging as the vault list. Each item is a secret object plus `vaultName`.
Scoping follows `GET /tags`: vaults the caller can open (`can_open_vault`), not
deleted vaults, and not the trash (unless `status=trashed`).

Two more filters: `vaultId` (repeatable or comma-separated) keeps those vaults; one the caller can't open
matches nothing. `favorites=true` keeps the caller's own favorites (ADR-091). `expiringDays` (1–366) keeps
active secrets that expire within that many days; `status=expiring` is the same with 7.

---

### GET /tags

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`, ADR-042) · requires `X-Workspace-ID`

Tags in use across the workspace (untrashed secrets in live vaults), most
used first, at most 200: the tag autocomplete.

**Response `200`:**

```json
{ "data": [{ "tag": "billing", "secretCount": 4 }, { "tag": "prod", "secretCount": 2 }] }
```

---

### POST /vaults/:vault_id/secrets

**Tokens:** yes (Slice 8.1)

**Role:** owner, admin, member (`edit_secrets`, ADR-042)

All value fields are encrypted server-side before storage.

**Request (type = api_key):**

```json
{
  "type": "api_key",
  "label": "Stripe Production",
  "description": "Main Stripe key",
  "tags": ["billing"],
  "environmentTag": "production",
  "expiresAt": "2026-12-01T00:00:00Z",
  "rotateEveryDays": 90,
  "fields": {
    "service": "Stripe",
    "key": "sk_live_...",
    "environment": "production",
    "notes": ""
  },
  "customFields": [{ "name": "Account ID", "value": "acct_123", "hidden": false }]
}
```

`rotateEveryDays` (1 to 3650, or `null`) is how often the values should change
(ADR-089). The secret then has a `rotationDueAt`, counted from `rotatedAt`: when
one of its values was last one it never had before. When that passes, whoever is
warned of an expiry is reminded, once, and `secret.rotation_due` is audited.

**Response `201`:** the secret object, version 1, `fields: null`.

**Errors:** `validation_error` (`field` names the offender, e.g.
`fields.password`), `not_found` (vault)

---

### GET /vaults/:vault_id/secrets/:id

**Role:** any member; `?reveal=true` needs `reveal_secrets` (owner, admin, member, reader; ADR-042, ADR-065)
**Tokens:** yes

**Query params:** `reveal=true` to receive the decrypted `fields` and `customFields`; `field=<name>` to receive one field only (implies reveal, Slice 8.1): the type's own field of that name, else the custom field of exactly that name, returned in `fields`.

Without `reveal`, the secret object with `fields: null`. With `reveal=true`,
the same object with `fields` filled in, sent with `Cache-Control: no-store`.
With `field=password`, `fields` holds only `password`: the version's blob is
opened on the server and the rest never leaves it. Trashed secrets can be
read (and revealed) so they can be inspected before restoring.

A reveal records a `secret.viewed` audit entry (Slice 1.7), with `field` in
its metadata when one field was read.

**Errors:** `not_found` (no such secret, or no such field), `internal_error` (the stored value failed to decrypt)

---

### GET /vaults/:vault_id/secrets/:id/outline

**Role:** owner, admin, member (`reveal_secrets`)
**Tokens:** no

Which fields of the current version are filled in, and the values of those
that aren't secret (ADR-103), so that a page can say whose login it is before
anything is revealed. The type's own fields come in their order, then the
custom ones. `value` is `null` for what stays hidden: passwords, keys, notes,
custom fields, and a value that doesn't look like what its field is for, such as
a connection address as the `host`, or a `url` with a user, a query, a fragment
or any path but a sign-in page's.

| Type | Shown |
|------|-------|
| `password` | `username`, `url` |
| `api_key` | `service`, `environment` |
| `env_file` | `environment` |
| `ssh_key` | `publicKey`, `host`, `username` |
| `db_credential` | `host`, `port`, `database`, `username`, `sslMode` |
| `secure_note` | nothing |

Sent with `Cache-Control: no-store`. It isn't a reveal, so it isn't in the
audit log.

**Response `200`:**

```json
{
  "data": [
    { "name": "username", "custom": false, "value": "ops@example.com" },
    { "name": "password", "custom": false, "value": null },
    { "name": "Recovery code", "custom": true, "value": null }
  ]
}
```

**Errors:** `not_found`, `forbidden`

---

### PATCH /vaults/:vault_id/secrets/:id

**Tokens:** yes (Slice 8.1)

**Role:** owner, admin, member (`edit_secrets`, ADR-042)

Any subset of `label`, `description`, `tags`, `environmentTag`, `expiresAt`
and `rotateEveryDays` (`null` clears either), `fields` and `customFields`. `fields` replaces the
values and `customFields` the custom fields (`[]` removes them; absent or
`null` keeps them): if the result differs from the current version, a new
version is created (the type can't change). `setFields` changes only the
fields it names, the type's own or custom ones, and keeps the others:
`{"setFields": {"password": "…"}}` needs none of the other values. It can't go
with `fields` or `customFields`.
Metadata-only edits don't create versions. An empty body is a
`validation_error`.

**Request:**

```json
{
  "label": "Stripe Production v2",
  "tags": ["billing", "rotated"],
  "expiresAt": null,
  "fields": {
    "service": "Stripe",
    "key": "sk_live_newkey...",
    "environment": "production",
    "notes": "Rotated 2026-05-16"
  }
}
```

**Response `200`:** the updated secret object (`fields: null`), with the new
`currentVersionNumber` if the values changed.

**Errors:** `validation_error`, `not_found` (also for a trashed secret, or a
field in `setFields` it doesn't have)

---

### DELETE /vaults/:vault_id/secrets/:id

**Role:** owner, admin (`trash_secrets`, ADR-042)

Moves the secret to the trash (`status: trashed`).

**Response `200`:**

```json
{ "data": { "message": "Secret moved to trash." } }
```

---

### POST /vaults/:vault_id/secrets/:id/restore

**Role:** owner, admin (`trash_secrets`, ADR-042)

Takes a trashed secret out of the trash: `active`, or `expired` if its
`expiresAt` has passed.

**Response `200`:** the restored secret object.

**Errors:** `not_found` (no such secret, or not in the trash)

---

### POST /vaults/:vault_id/secrets/bulk

One change to several secrets of a vault: all of them or, when one can't be
changed, none (ADR-088).

**Request:** `{ "action": "move", "secretIds": ["uuid"], "toVaultId": "uuid" }`,
with 1 to 100 secrets.

| `action`           | Also takes                          | Permission here  | What it does                                                                 |
| ------------------ | ----------------------------------- | ---------------- | ---------------------------------------------------------------------------- |
| `move`             | `toVaultId`                         | `trash_secrets`  | Into the other vault with its history. Ends its share links                  |
| `copy`             | `toVaultId` (may be the same vault) | `reveal_secrets` | A new secret with the current values, tags and expiry. The history stays     |
| `trash`, `restore` |                                     | `trash_secrets`  | As for one secret                                                            |
| `tag`              | `addTags`, `removeTags`             | `edit_secrets`   | Adds and removes tags                                                        |
| `extend`           | `days` (30, 90 or 365)              | `edit_secrets`   | As for one secret                                                            |

`move` and `copy` also need `edit_secrets` in the other vault. Each secret gets
its own audit event: `secret.moved` (metadata `fromVaultId`), `secret.copied`
(`toVaultId`, `copyId`) with `secret.created` for the copy, or the action's usual
one.

**Response `200`:** `{ "data": { "secretIds": ["uuid"] } }`: the secrets changed;
for a copy, the new ones.

**Errors:** `validation_error` (the message names the secret), `not_found` (one
isn't in the vault any more), `vault_access_denied`

---

### Asking for a secret

A link for someone without an account to send one secret into a vault (ADR-092).
With share links turned off, asking is `403 feature_disabled` and links answer `410`.

**Role:** those who can add secrets to the vault · requires `X-Workspace-ID`

- `POST /vaults/:id/secret-requests` — `{ "type", "label", "message"?, "ttl": "1h" | "24h" | "7d" }` →
  `201` with `{ "id", "token", "path", "expiresAt" }`. The token is returned only here.
- `GET /secret-requests?page=&perPage=` — those still waiting: your own, and for owners and
  admins everyone's.
- `DELETE /secret-requests/:id` — withdraws one; its link stops working at once.

**No account**, with the link's token in `X-Share-Token`

- `GET /secret-request` — `{ "type", "label", "message", "askedBy", "workspaceName", "expiresAt" }`.
- `POST /secret-request` — `{ "fields": { ... } }`, the fields of the request's type. Works once.
  Afterwards, or once whoever asked can't add secrets to the vault: `410 share_link_expired`.

### Secrets at hand

**Role:** any member · requires `X-Workspace-ID`. Your own shortcuts (ADR-091);
nobody else can list them.

- `GET /secrets/at-hand` — `{ "favorites": [...], "recent": [...] }`, each
  `{ "id", "vaultId", "vaultName", "type", "label" }`. Only secrets in vaults you
  can open now. `recent` is up to 8 whose values you opened, the latest first.
- `PUT /secrets/:sid/favorite` — `404` for a secret you can't open, `422` past 50.
- `DELETE /secrets/:sid/favorite` — also `200` if it wasn't one.

### GET /secrets/health

**Role:** owner, admin, member (`reveal_secrets`) · **Header:** `X-Workspace-ID`

The secrets in the vaults the caller can open with something wrong with their
values, the longest unchanged first (ADR-089). Each is a secret with its
`vaultName` and:

| Field      | True, or not empty, when                                                      |
| ---------- | ----------------------------------------------------------------------------- |
| `overdue`  | Its `rotationDueAt` has passed                                                |
| `old`      | It has no `rotateEveryDays` and its values are over a year old (not for notes) |
| `weak`     | Its password (of a login or a database) is short or easy to guess             |
| `reusedIn` | Other secrets have one of its values: the ids of 20 at most (not for env files and notes). `reusedCount` is how many |

`meta.checked` is how many were checked, 5,000 at most, of `meta.total`. Values
are compared in memory: none is answered, stored or logged. Each check is audited
as `secret.health_checked`. Ten a minute per person (`429` past that).

---

### GET /secrets/:id

**Role:** any member · **Header:** `X-Workspace-ID`

A secret's metadata in whichever vault it's in now, for a link from before it was
moved. **Errors:** `not_found` (also when it's in a vault you can't open)

---

### POST /vaults/:vault_id/secrets/:id/extend

**Role:** owner, admin, member (`edit_secrets`, ADR-042)

Moves the expiry forward (Slice 5.3). **Request:** `{ "days": 30 }`; `days` is
`30`, `90` or `365`, counted from now or from the current expiry, whichever is
later. A specific date still goes through the update. An expired secret becomes
active again, the expiry warning is re-armed for the new date, and the action is
audited as `secret.expiry_extended`.

**Response `200`:** the secret object.

**Errors:** `validation_error` (any other `days`), `not_found`

---

### GET /secrets/expiring

**Role:** any member · **Header:** `X-Workspace-ID`

The next secrets to expire in the workspace (active, within 7 days, soonest
first), across the vaults the caller can open. `limit` (default 5, max 50).
Each item: `id`, `vaultId`, `vaultName`, `type`, `label`, `expiresAt`.

---

### POST /vaults/:vault_id/secrets/:id/share

**Role:** owner, admin, member (`share_secrets`, ADR-042)

Creates a share link for the secret's **current version** (a snapshot: later
edits don't change what the link shows). Trashed secrets are `not_found`;
expired ones `422 secret_expired`. With share links turned off for the
instance (`SHARE_LINKS_ENABLED=false`) it's `403 feature_disabled`, and every
existing link answers `410 share_link_expired`.

**Request:**

```json
{
  "ttl": "24h",
  "maxViews": 1,
  "password": "optional-password-or-omit",
  "notifyOnView": false,
  "recipient": "Dana, the new contractor"
}
```

`ttl`: `"1h"`, `"24h"`, `"7d"`, **or** `expiresAt` (RFC 3339) between 5 minutes
and 30 days from now; give one, never both (`400` otherwise). `versionId`
(optional) shares that version of the secret instead of the current one; a
version of another secret is `404` (Slice 5.2, ADR-055). `maxViews`: 1–1000, omitted = unlimited.
`password`: 8–72 bytes, omitted = none. `notifyOnView` (default `false`):
email the creator when the link is opened (Slice 5.1). `recipient` (optional):
who the link is for, one line of at most 100 characters. It's for your
workspace: the list, the link's details and the audit log show it, and whoever
opens the link never sees it.

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "secretId": "uuid",
    "vaultId": "uuid",
    "secretLabel": "Stripe Production",
    "versionNumber": 3,
    "passwordProtected": true,
    "maxViews": 1,
    "viewCount": 0,
    "state": "active",
    "expiresAt": "2026-05-17T10:00:00Z",
    "revokedAt": null,
    "createdBy": "uuid",
    "createdAt": "2026-05-16T10:00:00Z",
    "lastViewedAt": null,
    "notifyOnView": false,
    "recipient": "Dana, the new contractor",
    "token": "<64 hex characters>",
    "path": "/share#<token>"
  }
}
```

The token is returned **only here**: the API stores its SHA-256 hash, so it
can't be shown again. The web app builds the URL as its origin + `path`.

---

## 10. Secret Version Endpoints

Workspace-scoped like §9; a version is only reachable through its own secret
(else `404`). Implemented in Slice 1.5 (ADR-033).

**Version object:**

```json
{
  "id": "uuid",
  "secretId": "uuid",
  "versionNumber": 3,
  "versionLabel": "post-rotation",
  "isCurrent": true,
  "fields": null,
  "createdBy": "uuid",
  "createdByEmail": "owner@example.com",
  "createdAt": "2026-05-16T10:00:00Z"
}
```

### GET /vaults/:vault_id/secrets/:id/versions

**Tokens:** yes (Slice 8.1)

**Role:** any member (`view`, ADR-042)

The full history, newest first, `fields: null`. Each version carries
`restoredFromVersionId` and `restoredFromVersionNumber`: the version a restore
copied, `null` for one made by an edit (Slice 5.6).

**Query params (Slice 5.6):** `q` (a label contains it, case-insensitive, up to
64 characters), `from` and `to` (a date, or an RFC 3339 time; a date `to` covers
that whole day). A bad date is `400`.

**Response `200`:** `{ "data": [ <version>, ... ] }`

---

### GET /vaults/:vault_id/secrets/:id/versions/compare

**Role:** owner, admin, member (`reveal_secrets`, ADR-042); not viewers

**Query params:** `from` and `to` (version ids of this secret; another secret's is
`404`), `reveal=true` to include values.

Two versions field by field. Which fields changed is learned by decrypting both on
the server, so this needs `reveal_secrets` even though, by default, no value is in
the response. An empty value counts as an absent field.

```json
{
  "data": {
    "from": { "id": "uuid", "versionNumber": 1 },
    "to": { "id": "uuid", "versionNumber": 3 },
    "revealed": false,
    "fields": [
      { "name": "password", "status": "changed", "from": null, "to": null, "custom": false, "hidden": false },
      { "name": "notes", "status": "added", "from": null, "to": null, "custom": false, "hidden": false },
      { "name": "PIN", "status": "changed", "from": null, "to": null, "custom": true, "hidden": true }
    ]
  }
}
```

`status` is `added`, `removed`, `changed` or `unchanged`. The type's own fields
come first, then custom fields (`custom: true`), compared by name; a version from
before custom fields has none. `hidden` is the custom field's, from the later
version that has it, and hiding or showing a field alone is `changed`. With `reveal=true`,
`from` and `to` hold the values (null on a side that lacks the field) and the
response is `no-store`. Each comparison is audited once as
`secret.versions_compared` (both version numbers, whether values were revealed),
not as two `secret.version_viewed` events.

---

### GET /vaults/:vault_id/secrets/:id/versions/:version_id/restore-preview

**Role:** owner, admin, member (`edit_secrets`, like restore itself)

The fields restoring this version would change against the current one: names and
`added`/`removed`/`changed` only, never values.

```json
{ "data": { "source": { }, "current": { }, "changes": [{ "name": "password", "status": "changed", "custom": false }] } }
```

**Errors:** `404` (not a version of this secret, or the secret is trashed), `409`
(it is the current version).

---
### GET /vaults/:vault_id/secrets/:id/versions/:version_id

**Tokens:** yes (Slice 8.1)

**Role:** any member; `?reveal=true` needs `reveal_secrets` (owner, admin, member; ADR-042)

**Query params:** `reveal=true` to decrypt that version's `fields` (sent with
`Cache-Control: no-store`). Viewing never changes the secret.

**Response `200`:** the version object.

**Errors:** `not_found`

---

### POST /vaults/:vault_id/secrets/:id/versions/:version_id/restore

**Role:** owner, admin, member (`edit_secrets`, ADR-042)

Appends a new version with the specified version's values and makes it
current (copy-on-restore: history is never rewritten).

**Response `201`:**

```json
{
  "data": {
    "message": "Version restored as new current version.",
    "newVersionNumber": 4,
    "secret": { "...": "secret object (fields: null)" }
  }
}
```

**Errors:** `conflict` (already the current version), `not_found` (also for a
trashed secret)

---

### PATCH /vaults/:vault_id/secrets/:id/versions/:version_id/label

**Role:** owner, admin, member (`edit_secrets`, ADR-042)

Sets the version's label (trimmed, ≤ 64 characters); an empty string clears
it. The label is a version's only mutable attribute.

**Request:**

```json
{ "versionLabel": "pre-incident-2026-05" }
```

**Response `200`:** the updated version object.

---

## 11. Access Request Endpoints

Members and viewers ask for vaults they can't open; owners and admins decide
(Slice 3.2, ADR-045). All routes need `Authorization` + `X-Workspace-ID`.
Every transition is a guarded update on a pending request, so two reviewers
acting at once can't both win: the second gets `409 conflict`.

**The request object:**

```json
{
  "id": "uuid",
  "vaultId": "uuid",
  "vaultName": "Production",
  "requesterId": "uuid",
  "requesterEmail": "sam@example.com",
  "requesterName": "Sam",
  "message": "Need it for the migration",
  "status": "pending",
  "reviewedBy": null,
  "reviewerEmail": "",
  "reviewedAt": null,
  "grantExpiresAt": null,
  "rejectionReason": "",
  "createdAt": "2026-05-19T10:00:00Z",
  "updatedAt": "2026-05-19T10:00:00Z"
}
```

`status`: `pending`, `approved`, `rejected`, `withdrawn`, or `expired` (a
time-limited approval whose grant ran out, Slice 3.3).

### GET /access-requests

**Role:** any member (`view`)

**Query params:** `status`, `decided=true` (only those approved or rejected,
the last decision first), `mine=true`, `page`, `perPage`

Owners and admins see the workspace's requests; everyone else (or anyone
with `mine=true`) sees only their own. Pending first, then newest first. A
pending request from someone who has since left is omitted.

**Response `200`:** a page of request objects with `meta`.

**Errors:** `validation_error` (unknown `status`)

---

### POST /access-requests

**Role:** any member (`view`), for a vault they can't open

**Request:**

```json
{ "vaultId": "uuid", "message": "optional, up to 500 characters" }
```

**Response `201`:** the request.

**Errors:**
- `not_found`: no such vault in the workspace.
- `conflict` (409): a request for this vault is already pending.
- `validation_error` (422): you can already open the vault (owners and
  admins always can).
- `validation_error` (400): the message is too long.
- `rate_limit_exceeded` (429): more than 20 requests in an hour.

Emails every owner and admin (no requester-written text goes in the email).
Audited as `access.requested`.

---

### POST /access-requests/:id/approve

**Role:** owner, admin (`manage_vault_access`)

**Request:**

```json
{ "expiresAt": "2026-05-20T10:00:00Z" }
```

`expiresAt` null or omitted approves permanently; otherwise it must be in the
future and within a year. The grant (ADR-044) is created in the same
transaction and linked to the request. If the requester gained access
meanwhile, the request is approved without a second grant.

**Response `200`:** the approved request.

**Errors:**
- `not_found`
- `conflict`: no longer pending.
- `validation_error` (422): the requester is no longer a member.

Emails the requester. Audited as `access.approved` (with `expiresAt` and
`grantCreated`).

---

### POST /access-requests/:id/reject

**Role:** owner, admin (`manage_vault_access`)

**Request:** `{ "reason": "optional, up to 500 characters" }`

**Response `200`:** the rejected request.

**Errors:** `not_found`, `conflict`

Emails the requester, with the reason. Audited as `access.rejected`.

---

### POST /access-requests/:id/withdraw

**Role:** the requester

Withdraws your own pending request. Someone else's request is `not_found`.

**Response `200`:** the withdrawn request.

**Errors:** `not_found`, `conflict`

Audited as `access.withdrawn`.

---

## 11a. Access Review Endpoints (Slice 3.4, ADR-047)

### GET /vault-access

**Role:** owner, admin (`manage_vault_access`)

Every live grant in the workspace (unrevoked, unexpired, of live members to
live vaults), ordered by vault then person, and who opens every vault by
role.

**Query params:** `vaultId`, `userId`, `expiring` (`Nd`, 1 to 366: only
time-limited grants ending within N days), `sort` (`vault`, the default, or
`person`), `page`, `perPage`.

**Response `200`:**

```json
{
  "data": {
    "fullAccess": [{ "userId": "uuid", "email": "…", "role": "owner" }],
    "grants": [{
      "vaultId": "uuid", "vaultName": "Production",
      "userId": "uuid", "email": "sam@example.com", "fullName": "Sam", "role": "member",
      "grantedBy": "uuid", "grantedByEmail": "ada@example.com", "grantedAt": "…",
      "expiresAt": "2026-12-14T10:00:00Z", "accessRequestId": "uuid",
      "group": null
    }]
  },
  "meta": { "page": 1, "perPage": 50, "total": 3 }
}
```

`accessRequestId` is null for a grant made directly. `group` is
`{ "id", "name" }` for a grant that came through a group, so one person can be
listed more than once for a vault.

**Errors:** `forbidden`, `validation_error` (a bad id or `expiring`)

### POST /vault-access

**Role:** owner, admin. Gives several people several vaults at once (ADR-097).

```json
{ "userIds": ["uuid"], "vaultIds": ["uuid"], "expiresAt": null }
```

Up to 50 people and 20 vaults; every person gets every vault, all or none. **`201`**
with `{ "granted": 5, "already": 1 }`, counted in pairs. Whoever has a grant keeps
it, whenever it ends; owners and admins need none. Each grant is audited as
`vault.access_granted`.

**Errors:** `validation_error`, `forbidden`, `not_found` (a person or vault that
isn't in the workspace)

### GET /vault-access/mine

**Role:** anyone in the workspace. `{ "fullAccess": true, "grants": [] }` for
owners and admins; otherwise the caller's own live grants, shaped as above.
Nobody sees anyone else's.

### GET /vault-access/export

**Role:** owner, admin. The same filters; the grants as CSV (up to 10,000
rows), streamed, with cells defused against spreadsheet formulas. Audited as
`vault.access_exported` with the filters and the row count.

### Groups

**Role:** owner, admin. People who get the same vaults (ADR-090). What a group
gives is each person's own grant, with its `group` set. It ends when the person
or the vault leaves the group, not with `DELETE /vaults/:id/access/:user_id`.
A workspace can have 100 groups; names are unique, ignoring case.

- `GET /groups` — `[{ "id", "name", "memberCount", "vaultCount", "createdAt" }]`.
- `POST /groups` — `{ "name": "Backend" }`. **201** with the group, empty.
- `GET /groups/:id` — the group with `members` (`userId`, `email`, `fullName`,
  `avatarUrl`, `role`, `addedAt`) and `vaults` (`id`, `name`, `color`, `addedAt`).
- `PATCH /groups/:id` — `{ "name": "Platform" }`.
- `DELETE /groups/:id` — also ends the access it gave.
- `PUT /groups/:id/members/:user_id` and `DELETE` — a member, a viewer or a
  service account. An owner or admin is a 422: they open every vault already.
- `PUT /groups/:id/vaults/:vault_id` and `DELETE`.

Adding what's already there, or removing what isn't, changes nothing and answers
200. Someone who can no longer open a vault some other way also loses the share
links they made into it. Audited as `group.created`, `.renamed`, `.deleted`,
`.member_added`, `.member_removed`, `.vault_added` and `.vault_removed`.

**Errors:** `forbidden`, `not_found`, `conflict` (the name), `validation_error`

---

## 12. Share Link Endpoints

Implemented in Slice 1.8 (ADR-006, ADR-036). A link's `state` is `active`,
`expired` (past its expiry, or its secret/vault/workspace is gone),
`exhausted` (no views left), `locked` (700 wrong passwords over its life,
ADR-055) or `revoked`.

### GET /share-links

**Auth required:** Yes · **Role:** owner, admin (every link); member (only their own); ADR-042 · **Header:** `X-Workspace-ID`

**Query params:** `secretId` (one secret's links), `status` (`active` —
default — `expired`, `revoked`, `exhausted`, `locked` or `all`; anything else is a 400),
`search` (part of the secret's name, of the name or email of who made the link, or of who it's for),
`page`, `perPage`

Newest first. Items are the share link object from §9, with `creatorName` and `creatorEmail`, without `token`/`path`
(the URL can't be reproduced). The status filter uses the same definition of
`state` as the public page (Slice 5.1).

---

### GET /share-links/:id

**Auth required:** Yes · **Role:** owner, admin (any link); member (only their own); ADR-042 · **Header:** `X-Workspace-ID`

The link, as in the list, with its newest 50 views (newest first) and a cursor
for older ones. The list's visibility rules apply (ADR-042, ADR-044): a
member asking for someone else's link, or anyone asking for a link into a vault
they can't open, gets `404`.

```json
{
  "data": {
    "id": "uuid",
    "state": "active",
    "viewCount": 3,
    "lastViewedAt": "2026-05-16T11:00:00Z",
    "notifyOnView": true,
    "recipient": "",
    "views": [
      {
        "id": "uuid",
        "viewedAt": "2026-05-16T11:00:00Z",
        "ip": "203.0.113.7",
        "browser": "Firefox on Linux",
        "userAgent": "Mozilla/5.0 …"
      }
    ],
    "nextCursor": ""
  }
}
```

The address and browser are for the creator only; the public page never shows
anything about viewers. A link without a view limit keeps its newest 1,000
views; `viewCount` and the audit log still count every view.

---

### GET /share-links/:id/views

**Query params:** `cursor` (the previous page's `nextCursor`)

Older views, `{ "views": […], "nextCursor": "" }`, up to 50 per page. An empty
`nextCursor` is the last page. A bad cursor is a 400. Same visibility as the
detail.

---
### DELETE /share-links/:id

**Auth required:** Yes · **Role:** owner, admin (any link); member (only their own; anyone else's is 404); ADR-042 · **Header:** `X-Workspace-ID`

Revokes the link immediately; recorded as `share_link.revoked`.

**Response `200`:**

```json
{ "data": { "message": "Share link revoked." } }
```

**Errors:** `not_found` (no such link in this workspace, or already revoked)

---

### GET /share

The link's token goes in the header `X-Share-Token`. It's what follows `#` in the link's URL
(`/share#<token>`), which a browser never sends, so no server or proxy log holds it (ADR-086).
`GET /share/:token` and `POST /share/:token/unlock` still work, with the token in the path; don't
use them in new clients.

**Auth required:** No (public). Responses are `Cache-Control: no-store`,
`Referrer-Policy: no-referrer`. Under the per-IP auth rate limit.

Without `reveal`: metadata only. **Never spends a view or decrypts.**

```json
{
  "data": {
    "secretType": "api_key",
    "secretLabel": "Stripe Production",
    "sharedBy": "Ada Lovelace",
    "workspaceName": "Acme",
    "passwordProtected": false,
    "expiresAt": "2026-05-17T10:00:00Z",
    "viewsRemaining": 1,
    "fields": null
  }
}
```

`viewsRemaining` is `null` for unlimited links. For a password-protected
link, `secretType`, `secretLabel`, `sharedBy` and `workspaceName` are `null`
here; they arrive with the values on the unlocked reveal. `sharedBy` is the
sharer's display name, never their email, and `workspaceName` the only
workspace field returned.

With `reveal=true`: spends one view (atomically; concurrent recipients can't
exceed `maxViews`) and returns the snapshot version's `fields`. A
password-protected link also needs the header `X-Share-Unlock: <unlockToken>`
from `/unlock`. Recorded as `share_link.viewed` (actor "share link
recipient", with IP and user agent).

**Errors:** `not_found`, `410 share_link_expired` (expired, revoked, or the
secret is gone), `410 share_link_exhausted`, `410 share_link_locked`
(too many wrong passwords over the link's life), `401 invalid_auth` (protected
link without a valid unlock token)

---

### POST /share/unlock

**Auth required:** No (public). Needs `X-Share-Token`, as above.

Checks the link password. On success returns an unlock token, valid for 5
minutes, bound to whoever unlocked: the link alone isn't enough to reveal
(ADR-036).

**Request:**

```json
{ "password": "the-link-password" }
```

**Response `200`:**

```json
{ "data": { "unlockToken": "<64 hex characters>", "expiresInSeconds": 300 } }
```

A correct password is recorded as `share_link.unlocked`.

**Errors:** `401 invalid_auth` (wrong password; recorded as
`share_link.unlock_failed`), `401 account_locked` (10 wrong passwords lock out
that visitor, counted per link and client address with IPv6 by /64, for 15
minutes; 30 per 15 minutes or 100 per day across all visitors lock the link), `validation_error` (link has no password),
`share_link_expired`, `share_link_exhausted`

---

## 13. Audit Log Endpoints

Implemented in Slice 1.7 (ADR-035). The log is append-only: there is no
endpoint that changes or removes an entry. The operator can set a retention
(`AUDIT_RETENTION_DAYS`, at least 30; ADR-076); older entries are then gone.

**Recorded actions:** `secret.created`, `secret.updated`, `secret.viewed`,
`secret.deleted`, `secret.restored`, `secret.expired` (system, from the
daily expiry job), `secret.purged` (system: deleted for good after
`TRASH_RETENTION_DAYS` in the trash), `secret.version_viewed`,
`secret.version_restored`, `secret.version_labeled`, `vault.created`,
`vault.updated`, `vault.deleted`, `vault.restored`, `vault.purged`,
`workspace.created`, `workspace.renamed`, `workspace.deleted`, `workspace.restored`, `workspace.ip_allowlist_changed`,
`workspace.deleted`, `share_link.created`, `share_link.viewed`,
`share_link.revoked`, `share_link.unlocked`, `share_link.unlock_failed`.
`secret.deleted` carries `revokedShareLinks` when trashing revoked links.
Metadata never holds secret
values.

### GET /audit-logs

**Auth required:** Yes · **Header:** `X-Workspace-ID`
**Role:** owner, admin (`view_audit`, ADR-042). Members and viewers get 403.

**Query params:**
| Param | Type | Description |
|---|---|---|
| `cursor` | string | Opaque cursor from the previous page's `meta.nextCursor` |
| `limit` | int | Results per page (max 100, default 50) |
| `actor_id` | UUID | Filter by actor |
| `resource_id` | UUID | Filter by resource |
| `resource_type` | string | `secret`, `vault`, `workspace`, `share_link`, `invite`, `member`, `access_request`, or `vault_access` (the `vault.access_*` grant events, recorded on their vault) |
| `action` | string | e.g. `secret.viewed` |
| `vault_id` | UUID | Events about a vault: the vault itself, or naming it as `vaultId` in their metadata (Slice 3.4) |
| `subject_id` | UUID | Events about a person: their membership, or a grant or request naming them as `userId` (Slice 3.4) |
| `from` | ISO 8601 | Start of the range (inclusive) |
| `to` | ISO 8601 | End of the range (exclusive) |

Newest first; keyset pagination on `(createdAt, id)`.

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "actorId": "uuid",
      "actorEmail": "jane@example.com",
      "action": "secret.viewed",
      "resourceType": "secret",
      "resourceId": "uuid",
      "resourceLabel": "Stripe Production",
      "ipAddress": "203.0.113.1",
      "userAgent": "Mozilla/5.0 …",
      "metadata": { "version": 3, "vaultId": "uuid" },
      "createdAt": "2026-05-16T10:00:00.123456Z"
    }
  ],
  "meta": {
    "nextCursor": "base64urlcursor",
    "hasMore": true,
    "limit": 50
  }
}
```

**Errors:** `validation_error` (malformed cursor, id or timestamp)

---

### GET /audit-logs/actors

Everyone who appears in the workspace's log (for the actor filter).

**Response `200`:** `{ "data": [{ "id": "uuid", "email": "jane@example.com" }] }`

---

### GET /audit-logs/actors/:id/secrets

**Auth required:** Yes · **Header:** `X-Workspace-ID` · **Role:** owner, admin

Every secret whose value that person has had: they opened it or an old version,
wrote it, made a share link to it, or exported its vault. For changing them when someone leaves; they
needn't be a member any more (ADR-087). Never the values. Paged with `page` and
`perPage`; those still to change come first.

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "vaultId": "uuid",
      "vaultName": "Production",
      "label": "Prod DB",
      "type": "db_credential",
      "trashed": false,
      "vaultTrashed": false,
      "knownAt": "2026-05-16T10:00:00Z",
      "changed": false,
      "markedDone": false
    }
  ],
  "meta": { "page": 1, "perPage": 20, "total": 1, "totalPages": 1, "toChange": 1 }
}
```

`changed`: every secret value in it (the password, key or content, and hidden
custom fields) was first used after `knownAt`. In an env file each variable
counts, and in a note each line. Bringing back an old value doesn't count. The list goes back as far as the
audit log does (`AUDIT_RETENTION_DAYS`).

---

### POST /audit-logs/actors/:id/secrets/:secret_id/done

**Auth required:** Yes · **Header:** `X-Workspace-ID` · **Role:** owner, admin

Takes a secret off that person's list without a new value (`markedDone`), for
when nothing is left to change. Audited as `secret.marked_changed`. It's back on
the list if they have the value again. **Response `200`.**

**Errors:** `not_found` (they never had it), `forbidden` (your own list: someone
else has to)

---

### GET /audit-logs/export

**Auth required:** Yes · **Header:** `X-Workspace-ID`

The filtered log (same filter params as `GET /audit-logs`) as a CSV download,
newest first, up to 10,000 rows. Columns: `time, actor, action,
resource_type, resource_id, resource, ip_address, user_agent, metadata`.
Cells starting with `= + - @` are prefixed with `'` (formula-injection
guard).

> The originally planned `POST /audit-logs/export` (background job → S3 →
> emailed link) is deferred until S3 and email delivery exist (Milestone 6);
> see ADR-035.

---

## 14. Live Updates

### `GET /events`

A stream of server-sent events for the workspace in `X-Workspace-ID`, saying
which kinds of things changed so an open page can load them again. For people
only: service tokens are refused. Needs the same headers as any workspace
request, so `EventSource`, which can't send them, won't do; read the response
with `fetch`. The request has no body.

```
event: ready
data: {}

event: change
data: {"topics":["vaults","audit"]}

: still here
```

| Topic | What changed |
|-------|--------------|
| `secrets`, `vaults`, `share-links`, `access-requests` | One or more of them |
| `access` | Who may open a vault |
| `members` | Members, roles or invitations |
| `workspace` | The workspace itself |
| `service-accounts`, `webhooks`, `audit` | The same; owners and admins only |
| `notifications` | The caller's notifications, in any workspace |

- Ignore topics you don't know. Changes close together come as one event.
- A comment comes every 25 seconds. Longer silence means the connection is dead.
- The stream ends when the caller is signed out, removed, or given another
  role; when the access token expires; and after about five minutes in any
  case. Open another, and load everything again: events aren't kept.
- `429 too_many_streams`: over `RATE_LIMIT_WS_CONNECTIONS` (10) for the user.
  `503 live_updates_unavailable`: the instance can't hear events now. Try
  again later, waiting longer each time, and poll meanwhile.

---

