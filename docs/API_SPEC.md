# Vaultly — API Specification

**Version:** 1.0
**Last Updated:** 2026-05-16
**Base URL:** `http://localhost:8080/api/v1` (development)
**Format:** REST over HTTPS · JSON request/response bodies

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
14. [WebSocket](#14-websocket)

---

## 1. General Conventions

### Headers

| Header           | Required on                    | Value                        |
| ---------------- | ------------------------------ | ---------------------------- |
| `Content-Type`   | All requests with a body       | `application/json`           |
| `Authorization`  | All authenticated endpoints    | `Bearer <access_token>`      |
| `X-Workspace-ID` | All workspace-scoped endpoints | UUID of the target workspace |

### Pagination

**Offset-based** (vaults, secrets, members):

```
GET /vaults?page=1&per_page=20
```

Response `meta`:

```json
{ "page": 1, "per_page": 20, "total": 142 }
```

**Cursor-based** (audit logs — large append-only tables):

```
GET /audit-logs?cursor=<opaque_cursor>&limit=50
```

Response `meta`:

```json
{ "next_cursor": "base64encodedvalue", "has_more": true, "limit": 50 }
```

### Timestamps

All timestamps are ISO 8601 UTC strings: `"2026-05-16T10:00:00Z"`

### UUIDs

All IDs are UUID v4 strings: `"550e8400-e29b-41d4-a716-446655440000"`

---

## 2. Authentication

Access tokens expire in 15 minutes. Use `POST /auth/refresh` (with the refresh token cookie) to obtain a new access token transparently.

The refresh token is stored in an `HttpOnly; Secure; SameSite=Strict` cookie named `vaultly_refresh`. It is attached automatically by the browser and by Next.js middleware — it does not appear in response bodies.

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
  "meta": { "page": 1, "per_page": 20, "total": 142 },
  "error": null
}
```

**Error:**

```json
{
  "data": null,
  "meta": null,
  "error": {
    "code": "not_found",
    "message": "The requested resource does not exist.",
    "field": null
  }
}
```

**Validation error** (field-level):

```json
{
  "data": null,
  "meta": null,
  "error": {
    "code": "validation_error",
    "message": "Request validation failed.",
    "field": "email",
    "details": [
      { "field": "email", "message": "must be a valid email address" },
      { "field": "password", "message": "must be at least 8 characters" }
    ]
  }
}
```

---

## 4. Error Codes

| HTTP Status | Code                   | Meaning                                      |
| ----------- | ---------------------- | -------------------------------------------- |
| 400         | `validation_error`     | Request body failed validation               |
| 400         | `bad_request`          | Malformed request                            |
| 401         | `unauthorized`         | Missing or invalid access token              |
| 401         | `token_expired`        | Access token has expired — refresh it        |
| 401         | `invalid_credentials`  | Wrong email or password                      |
| 401         | `email_not_verified`   | Account exists but email not verified        |
| 401         | `2fa_required`         | Password valid but 2FA code required         |
| 401         | `invalid_2fa_code`     | Submitted 2FA code is wrong or expired       |
| 401         | `account_locked`       | Too many failed attempts; locked for 15 min  |
| 403         | `forbidden`            | Authenticated but insufficient role          |
| 403         | `plan_limit_reached`   | Free plan limit hit; upgrade required        |
| 403         | `vault_access_denied`  | Not a member of this vault                   |
| 404         | `not_found`            | Resource does not exist or is not visible    |
| 409         | `conflict`             | Duplicate resource (e.g. slug already taken) |
| 410         | `share_link_expired`   | Share link has expired or been revoked       |
| 410         | `share_link_exhausted` | Share link view limit reached                |
| 422         | `secret_expired`       | Secret status is expired; action blocked     |
| 429         | `rate_limit_exceeded`  | Too many requests                            |
| 500         | `internal_error`       | Unexpected server error                      |
| 501         | `feature_disabled`     | Feature flag is off for this deployment      |

---

## 5. Auth Endpoints

### POST /auth/register

Register a new user account. Creates a personal workspace automatically.

**Auth required:** No

**Request:**

```json
{
  "email": "jane@example.com",
  "password": "minimum8chars",
  "full_name": "Jane Doe"
}
```

**Response `201`:**

```json
{
  "data": {
    "user": {
      "id": "uuid",
      "email": "jane@example.com",
      "full_name": "Jane Doe",
      "email_verified": false,
      "created_at": "2026-05-16T10:00:00Z"
    },
    "message": "Verification email sent. Please check your inbox."
  }
}
```

**Errors:** `validation_error`, `conflict` (email already registered)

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
    "access_token": "eyJ...",
    "user": { "id": "uuid", "email": "...", "full_name": "..." }
  }
}
```

Refresh token set as `HttpOnly` cookie.

**Response `200` — 2FA required:**

```json
{
  "data": {
    "requires_2fa": true,
    "method": "totp",
    "session_token": "<short-lived-token>"
  }
}
```

**Errors:** `invalid_credentials`, `email_not_verified`, `account_locked`

---

### POST /auth/logout

**Auth required:** Yes

Revokes the current refresh token.

**Request:** _(empty body)_

**Response `200`:**

```json
{ "data": { "message": "Logged out successfully." } }
```

---

### POST /auth/refresh

**Auth required:** No (refresh token in cookie)

**Request:** _(empty body — refresh token read from cookie)_

**Response `200`:**

```json
{
  "data": { "access_token": "eyJ..." }
}
```

New refresh token set as `HttpOnly` cookie. Old refresh token immediately revoked.

**Errors:** `unauthorized` (missing/invalid/expired/revoked refresh token)

---

### POST /auth/verify-email

**Auth required:** No

**Request:**

```json
{ "token": "<token-from-email-link>" }
```

**Response `200`:**

```json
{ "data": { "message": "Email verified successfully." } }
```

**Errors:** `bad_request` (invalid or expired token)

---

### POST /auth/magic-link

**Auth required:** No

Sends a magic link to the provided email. If no account exists, returns the same response (no account enumeration).

**Request:**

```json
{ "email": "jane@example.com" }
```

**Response `200`:**

```json
{ "data": { "message": "If an account exists, a magic link has been sent." } }
```

---

### POST /auth/magic-link/verify

**Auth required:** No

**Request:**

```json
{ "token": "<token-from-email-link>" }
```

**Response `200`:**

```json
{
  "data": {
    "access_token": "eyJ...",
    "user": { "id": "uuid", "email": "...", "full_name": "..." }
  }
}
```

Refresh token set as `HttpOnly` cookie.

**Errors:** `bad_request` (invalid or expired token)

---

### GET /auth/oauth/:provider

**Auth required:** No  
**Providers:** `google`, `github`

Redirects the browser to the OAuth provider's authorization page.

**Response:** `302 Redirect`

**Errors:** `feature_disabled`

---

### GET /auth/oauth/:provider/callback

**Auth required:** No

OAuth callback — handled server-side. On success, issues tokens and redirects to the frontend.

**Response:** `302 Redirect` to `NEXT_PUBLIC_APP_URL/app` with access token in query param (frontend stores in memory immediately and removes from URL).

**Errors:** `bad_request` (state mismatch, denied by user)

---

### POST /auth/2fa/totp/setup

**Auth required:** Yes

Generates a new TOTP secret and returns a QR code URI. Does NOT enable 2FA yet — requires verification.

**Request:** _(empty body)_

**Response `200`:**

```json
{
  "data": {
    "otpauth_uri": "otpauth://totp/Vaultly:jane@example.com?secret=BASE32SECRET&issuer=Vaultly",
    "backup_codes": ["ABCD1234EF", "..."]
  }
}
```

Backup codes shown **once only** — not retrievable again.

---

### POST /auth/2fa/totp/verify

**Auth required:** Yes (or via `session_token` from login step)

Verifies a TOTP code. On first call after setup, enables TOTP. On login 2FA step, issues full tokens.

**Request:**

```json
{
  "code": "123456",
  "session_token": "<from-login-response-if-2fa-step>"
}
```

**Response `200` (2FA login step):**

```json
{
  "data": {
    "access_token": "eyJ...",
    "user": { "id": "uuid", "email": "...", "full_name": "..." }
  }
}
```

**Response `200` (setup verification):**

```json
{ "data": { "message": "TOTP two-factor authentication enabled." } }
```

**Errors:** `invalid_2fa_code`, `bad_request`

---

### POST /auth/2fa/email/send

**Auth required:** Yes (or via `session_token`)

Sends a 6-digit OTP to the user's email.

**Request:**

```json
{ "session_token": "<from-login-response-if-2fa-step>" }
```

**Response `200`:**

```json
{ "data": { "message": "OTP sent. Check your email." } }
```

**Errors:** `account_locked`, `rate_limit_exceeded`

---

### POST /auth/2fa/email/verify

**Auth required:** Yes (or via `session_token`)

**Request:**

```json
{
  "code": "847291",
  "session_token": "<from-login-response-if-2fa-step>"
}
```

**Response `200`:**

```json
{
  "data": {
    "access_token": "eyJ...",
    "user": { "id": "uuid", "email": "...", "full_name": "..." }
  }
}
```

**Errors:** `invalid_2fa_code`, `account_locked`

---

## 6. Workspace Endpoints

All workspace endpoints require `Authorization` header. Workspace-scoped endpoints also require `X-Workspace-ID` header.

### GET /workspaces

Returns all workspaces the authenticated user is a member of.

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
      "plan": "free",
      "role": "admin",
      "logo_url": null,
      "created_at": "2026-05-16T10:00:00Z"
    }
  ]
}
```

---

### POST /workspaces

Creates a new organisation workspace.

**Auth required:** Yes

**Request:**

```json
{
  "name": "Acme Corp",
  "slug": "acme-corp"
}
```

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "name": "Acme Corp",
    "slug": "acme-corp",
    "type": "org",
    "plan": "free",
    "created_at": "2026-05-16T10:00:00Z"
  }
}
```

**Errors:** `validation_error`, `conflict` (slug taken)

---

### GET /workspaces/:id

**Auth required:** Yes · **Role:** any member

**Response `200`:**

```json
{
  "data": {
    "id": "uuid",
    "name": "Acme Corp",
    "slug": "acme-corp",
    "type": "org",
    "plan": "free",
    "owner_id": "uuid",
    "logo_url": null,
    "member_count": 4,
    "vault_count": 2,
    "created_at": "2026-05-16T10:00:00Z",
    "updated_at": "2026-05-16T10:00:00Z"
  }
}
```

---

### PATCH /workspaces/:id

**Auth required:** Yes · **Role:** owner, admin

**Request:**

```json
{
  "name": "Acme Corp Renamed",
  "logo_url": "https://..."
}
```

**Response `200`:** Updated workspace object.

---

### DELETE /workspaces/:id

**Auth required:** Yes · **Role:** owner only

Soft-deletes the workspace. All members lose access. All vaults and secrets are soft-deleted.

**Request:** _(empty)_

**Response `200`:**

```json
{ "data": { "message": "Workspace deleted." } }
```

**Errors:** `forbidden` (not owner)

---

## 7. Member & Invite Endpoints

### GET /workspaces/:id/members

**Auth required:** Yes · **Role:** any member · **Header:** `X-Workspace-ID`

**Query params:** `page`, `per_page`, `role` (filter)

**Response `200`:**

```json
{
  "data": [
    {
      "user_id": "uuid",
      "email": "jane@example.com",
      "full_name": "Jane Doe",
      "avatar_url": null,
      "role": "admin",
      "joined_at": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 4 }
}
```

---

### POST /workspaces/:id/invites

**Auth required:** Yes · **Role:** admin, owner

**Request:**

```json
{
  "email": "newmember@example.com",
  "role": "member"
}
```

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "email": "newmember@example.com",
    "role": "member",
    "expires_at": "2026-05-18T10:00:00Z",
    "created_at": "2026-05-16T10:00:00Z"
  }
}
```

Invite email dispatched asynchronously.

---

### POST /workspaces/:id/invites/accept

**Auth required:** Yes (must be logged in as the invited email address)

**Request:**

```json
{ "token": "<invite-token-from-email>" }
```

**Response `200`:**

```json
{ "data": { "workspace_id": "uuid", "role": "member" } }
```

**Errors:** `bad_request` (expired, used, or wrong email)

---

### PATCH /workspaces/:id/members/:user_id/role

**Auth required:** Yes · **Role:** admin, owner

**Request:**

```json
{ "role": "viewer" }
```

**Response `200`:**

```json
{ "data": { "user_id": "uuid", "role": "viewer" } }
```

**Errors:** `forbidden` (cannot downgrade owner), `not_found`

---

### DELETE /workspaces/:id/members/:user_id

**Auth required:** Yes · **Role:** admin, owner

Removes a member. Their refresh tokens are revoked. Active WS connection force-closed.

**Response `200`:**

```json
{ "data": { "message": "Member removed." } }
```

---

## 8. Vault Endpoints

All vault endpoints require `Authorization` + `X-Workspace-ID`.

### GET /vaults

**Role:** any member (returns only vaults the user has membership in)

**Query params:** `page`, `per_page`, `search`

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "name": "Production",
      "description": "Production credentials",
      "color": "#ef4444",
      "secret_count": 12,
      "created_by": "uuid",
      "created_at": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 3 }
}
```

---

### POST /vaults

**Role:** admin, owner · **Plan guard:** vault count limit

**Request:**

```json
{
  "name": "Production",
  "description": "Production credentials",
  "color": "#ef4444"
}
```

**Response `201`:** Full vault object.

**Errors:** `plan_limit_reached`, `conflict` (duplicate name in workspace)

---

### GET /vaults/:id

**Role:** vault member

**Response `200`:** Full vault object with `member_count`, `secret_count`.

---

### PATCH /vaults/:id

**Role:** admin, owner

**Request:**

```json
{ "name": "Production v2", "description": "...", "color": "#..." }
```

**Response `200`:** Updated vault object.

---

### DELETE /vaults/:id

**Role:** admin, owner

Soft-deletes the vault and all secrets within it.

**Response `200`:**

```json
{ "data": { "message": "Vault deleted." } }
```

---

### POST /vaults/:id/export

**Role:** admin, owner · **Plan guard:** monthly export count

**Request:**

```json
{ "format": "zip" }
```

`format` options: `"zip"`, `"env"`

**Response `202`:**

```json
{
  "data": {
    "job_id": "uuid",
    "message": "Export queued. You will receive an email when the download is ready."
  }
}
```

**Errors:** `plan_limit_reached`, `forbidden`

---

## 9. Secret Endpoints

All secret endpoints require `Authorization` + `X-Workspace-ID`.

### GET /vaults/:vault_id/secrets

**Role:** vault member

**Query params:** `page`, `per_page`, `type`, `environment_tag`, `status` (active/expired/trashed), `tags`, `search`

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "vault_id": "uuid",
      "type": "api_key",
      "label": "Stripe Production",
      "description": "Main Stripe API key",
      "tags": ["billing", "production"],
      "environment_tag": "production",
      "status": "active",
      "expires_at": "2026-12-01T00:00:00Z",
      "current_version_number": 3,
      "created_by": "uuid",
      "created_at": "2026-05-16T10:00:00Z",
      "updated_at": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 8 }
}
```

**Note:** Secret value fields are **never returned in list responses** — only in the single-secret GET with explicit `reveal=true`.

---

### POST /vaults/:vault_id/secrets

**Role:** member, admin, owner · **Plan guard:** secret count per vault

The request body shape varies by `type`. All value fields are encrypted server-side before storage.

**Request (type = api_key):**

```json
{
  "type": "api_key",
  "label": "Stripe Production",
  "description": "Main Stripe key",
  "tags": ["billing"],
  "environment_tag": "production",
  "expires_at": "2026-12-01T00:00:00Z",
  "fields": {
    "service": "Stripe",
    "key": "sk_live_...",
    "environment": "production",
    "notes": ""
  }
}
```

**Request (type = db_credential):**

```json
{
  "type": "db_credential",
  "label": "Prod Postgres",
  "tags": ["database"],
  "environment_tag": "production",
  "fields": {
    "host": "db.example.com",
    "port": "5432",
    "database": "myapp",
    "username": "app_user",
    "password": "s3cr3t",
    "ssl_mode": "require",
    "notes": ""
  }
}
```

**Response `201`:** Secret metadata object (no value fields in response).

---

### GET /vaults/:vault_id/secrets/:id

**Role:** vault member

**Query params:** `reveal=true` (required to receive decrypted value fields)

**Response `200` (reveal=false — default):**

```json
{
  "data": {
    "id": "uuid",
    "type": "api_key",
    "label": "Stripe Production",
    "description": "",
    "tags": ["billing"],
    "environment_tag": "production",
    "status": "active",
    "expires_at": "2026-12-01T00:00:00Z",
    "current_version_number": 3,
    "fields": null,
    "created_at": "...",
    "updated_at": "..."
  }
}
```

**Response `200` (reveal=true):**

```json
{
  "data": {
    "id": "uuid",
    "type": "api_key",
    "label": "Stripe Production",
    "fields": {
      "service": "Stripe",
      "key": "sk_live_...",
      "environment": "production",
      "notes": ""
    },
    ...
  }
}
```

`reveal=true` triggers a `secret.viewed` audit log entry.

**Errors:** `vault_access_denied`, `not_found`, `secret_expired` (blocked if status = expired and user is viewer)

---

### PATCH /vaults/:vault_id/secrets/:id

**Role:** member (own secrets), admin, owner

Creates a new version automatically. Returns updated metadata (no value fields).

**Request:**

```json
{
  "label": "Stripe Production v2",
  "description": "Rotated key",
  "tags": ["billing", "rotated"],
  "expires_at": "2027-01-01T00:00:00Z",
  "fields": {
    "service": "Stripe",
    "key": "sk_live_newkey...",
    "environment": "production",
    "notes": "Rotated 2026-05-16"
  }
}
```

**Response `200`:** Updated secret metadata with new `current_version_number`.

---

### DELETE /vaults/:vault_id/secrets/:id

**Role:** member (own secrets), admin, owner

Soft-deletes (moves to trash).

**Response `200`:**

```json
{ "data": { "message": "Secret moved to trash." } }
```

---

### POST /vaults/:vault_id/secrets/:id/restore

**Role:** admin, owner

Restores a trashed secret.

**Response `200`:**

```json
{ "data": { "message": "Secret restored." } }
```

---

### POST /vaults/:vault_id/secrets/:id/share

**Role:** admin, owner

Creates a cross-org share link for the secret's current version.

**Request:**

```json
{
  "ttl": "24h",
  "max_views": 1,
  "password": "optional-password-or-omit"
}
```

`ttl` options: `"1h"`, `"24h"`, `"7d"`

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "url": "http://localhost:3000/share/<token>",
    "expires_at": "2026-05-17T10:00:00Z",
    "max_views": 1,
    "password_protected": true,
    "created_at": "2026-05-16T10:00:00Z"
  }
}
```

---

## 10. Secret Version Endpoints

### GET /vaults/:vault_id/secrets/:id/versions

**Role:** vault member

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "version_number": 3,
      "version_label": "post-rotation",
      "created_by": "uuid",
      "created_at": "2026-05-16T10:00:00Z",
      "is_current": true
    },
    {
      "id": "uuid",
      "version_number": 2,
      "version_label": "pre-rotation",
      "created_by": "uuid",
      "created_at": "2026-04-01T00:00:00Z",
      "is_current": false
    }
  ]
}
```

---

### GET /vaults/:vault_id/secrets/:id/versions/:version_id

**Role:** vault member

**Query params:** `reveal=true`

**Response `200`:** Same shape as single secret GET. Triggers `secret.version_restored` audit event if `reveal=true`.

---

### POST /vaults/:vault_id/secrets/:id/versions/:version_id/restore

**Role:** member, admin, owner

Creates a new version as a copy of the specified version (copy-on-restore — history never mutated).

**Response `201`:**

```json
{
  "data": {
    "message": "Version restored as new current version.",
    "new_version_number": 4
  }
}
```

---

### PATCH /vaults/:vault_id/secrets/:id/versions/:version_id/label

**Role:** member (own), admin, owner

Updates the human-readable label of a version.

**Request:**

```json
{ "version_label": "pre-incident-2026-05" }
```

**Response `200`:**

```json
{ "data": { "version_id": "uuid", "version_label": "pre-incident-2026-05" } }
```

---

## 11. Access Request Endpoints

### GET /access-requests

**Auth required:** Yes · **Header:** `X-Workspace-ID`

Returns requests relevant to the calling user:

- Members see their own submitted requests.
- Admins/Owners see all pending requests for the workspace.

**Query params:** `status` (pending/approved/rejected/expired), `page`, `per_page`

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "vault_id": "uuid",
      "vault_name": "Production",
      "requester_id": "uuid",
      "requester_email": "dev@example.com",
      "status": "pending",
      "created_at": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": { "page": 1, "per_page": 20, "total": 2 }
}
```

---

### POST /access-requests

**Role:** member, viewer

**Request:**

```json
{
  "vault_id": "uuid",
  "message": "I need access for the onboarding task."
}
```

**Response `201`:**

```json
{
  "data": {
    "id": "uuid",
    "vault_id": "uuid",
    "status": "pending",
    "created_at": "2026-05-16T10:00:00Z"
  }
}
```

**Errors:** `conflict` (pending request already exists), `secret_expired` (vault has no active secrets), `forbidden` (already a vault member)

---

### PATCH /access-requests/:id/approve

**Role:** admin, owner

**Request:**

```json
{
  "ttl_hours": 24
}
```

`ttl_hours`: integer, or `null` for permanent access.

**Response `200`:**

```json
{
  "data": {
    "id": "uuid",
    "status": "approved",
    "grant_expires_at": "2026-05-17T10:00:00Z",
    "reviewed_at": "2026-05-16T10:00:00Z"
  }
}
```

---

### PATCH /access-requests/:id/reject

**Role:** admin, owner

**Request:**

```json
{ "reason": "Please request staging access instead." }
```

**Response `200`:**

```json
{
  "data": {
    "id": "uuid",
    "status": "rejected",
    "rejection_reason": "Please request staging access instead.",
    "reviewed_at": "2026-05-16T10:00:00Z"
  }
}
```

---

### DELETE /access-requests/:id

**Role:** admin, owner

Revokes an active (approved) grant — sets `vault_memberships.revoked_at`.

**Response `200`:**

```json
{ "data": { "message": "Access grant revoked." } }
```

---

## 12. Share Link Endpoints

### GET /share-links

**Auth required:** Yes · **Role:** admin, owner · **Header:** `X-Workspace-ID`

Lists all active share links in the workspace.

**Query params:** `page`, `per_page`

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "secret_id": "uuid",
      "secret_label": "Stripe Production",
      "url": "http://localhost:3000/share/<token>",
      "password_protected": true,
      "max_views": 1,
      "view_count": 0,
      "expires_at": "2026-05-17T10:00:00Z",
      "created_by": "uuid",
      "created_at": "2026-05-16T10:00:00Z"
    }
  ]
}
```

---

### DELETE /share-links/:id

**Auth required:** Yes · **Role:** admin, owner

Revokes the share link immediately.

**Response `200`:**

```json
{ "data": { "message": "Share link revoked." } }
```

---

### GET /share/:token

**Auth required:** No (public endpoint)

Returns share link metadata. Does NOT return the decrypted secret value — use the `/unlock` endpoint first if password-protected, then call this with `reveal=true`.

**Response `200` (no password, reveal=false):**

```json
{
  "data": {
    "id": "uuid",
    "secret_type": "api_key",
    "secret_label": "Stripe Production",
    "password_protected": false,
    "expires_at": "2026-05-17T10:00:00Z",
    "fields": null
  }
}
```

**Query params:** `reveal=true` — returns decrypted `fields` if link is valid and not password-protected (or already unlocked).

**Errors:** `share_link_expired`, `share_link_exhausted`, `not_found`

---

### POST /share/:token/unlock

**Auth required:** No (public endpoint)

Verifies the link password. On success, stores an unlock session in Redis (5-minute TTL). Subsequent `GET /share/:token?reveal=true` will return decrypted fields within that window.

**Request:**

```json
{ "password": "the-link-password" }
```

**Response `200`:**

```json
{ "data": { "message": "Unlocked. You may now reveal the secret." } }
```

**Errors:** `invalid_credentials` (wrong password), `share_link_expired`, `account_locked` (too many attempts)

---

## 13. Audit Log Endpoints

### GET /audit-logs

**Auth required:** Yes · **Header:** `X-Workspace-ID`
**Role:** admin, owner see full log. Members see only events where `actor_id = self`.

**Query params:**
| Param | Type | Description |
|---|---|---|
| `cursor` | string | Opaque cursor for pagination |
| `limit` | int | Results per page (max 100, default 50) |
| `actor_id` | UUID | Filter by actor |
| `resource_id` | UUID | Filter by resource |
| `resource_type` | string | Filter by resource type (secret, vault, member) |
| `action` | string | Filter by event action (e.g. `secret.viewed`) |
| `from` | ISO 8601 | Start of date range |
| `to` | ISO 8601 | End of date range |

**Response `200`:**

```json
{
  "data": [
    {
      "id": "uuid",
      "actor_id": "uuid",
      "actor_email": "jane@example.com",
      "action": "secret.viewed",
      "resource_type": "secret",
      "resource_id": "uuid",
      "resource_label": "Stripe Production",
      "ip_address": "203.0.113.1",
      "metadata": {},
      "created_at": "2026-05-16T10:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": "base64cursor",
    "has_more": true,
    "limit": 50
  }
}
```

---

### POST /audit-logs/export

**Auth required:** Yes · **Role:** admin, owner

Triggers a background job to export the filtered audit log as a CSV file. The file is uploaded to S3 and a presigned download link is emailed to the requesting admin.

**Request:**

```json
{
  "from": "2026-01-01T00:00:00Z",
  "to": "2026-05-16T23:59:59Z",
  "action": null,
  "resource_type": null
}
```

**Response `202`:**

```json
{
  "data": {
    "job_id": "uuid",
    "message": "Export queued. You will receive an email with the download link."
  }
}
```

---

## 14. WebSocket

### GET /ws

**Auth required:** Yes (JWT in query param)

**URL:** `ws://localhost:8080/ws?token=<access_token>`

The `token` query parameter must be a valid, non-expired JWT access token. The server rejects the upgrade with `401` if the token is invalid or expired.

**Connection lifecycle:**

1. Client connects with valid JWT.
2. Server adds the connection to the workspace hub (derived from JWT claims).
3. Server sends a `ping` frame every 30 seconds; client must respond with `pong`.
4. Client disconnects if `pong` not received within 10 seconds.
5. On `member.removed` event: server force-closes the connection after broadcasting the event to the client.

**Client reconnect strategy:** Exponential backoff starting at 1s, doubling each attempt, capped at 30s. Reconnect indefinitely while the tab is open.

**Inbound messages (client → server):**

Currently the WebSocket is server-push only. Clients do not send application messages (only WebSocket-level `pong` frames).

**Outbound message envelope:**

```json
{
  "type": "access_request.approved",
  "payload": {},
  "sent_at": "2026-05-16T10:00:00Z"
}
```

**Message types:**

| Type                      | Payload fields                                                      |
| ------------------------- | ------------------------------------------------------------------- |
| `access_request.new`      | `request_id`, `vault_id`, `vault_name`, `requester_email`           |
| `access_request.approved` | `request_id`, `vault_id`, `vault_name`, `approved_by`, `expires_at` |
| `access_request.rejected` | `request_id`, `vault_id`, `vault_name`, `rejected_by`, `reason`     |
| `access.revoked`          | `vault_id`, `vault_name`, `revoked_by`                              |
| `secret.expiry_warning`   | `secret_id`, `secret_label`, `vault_id`, `expires_at`               |
| `member.joined`           | `user_id`, `full_name`, `role`                                      |
| `member.removed`          | `user_id`, `full_name`                                              |
| `vault.updated`           | `vault_id`, `vault_name`, `updated_by`                              |

---

_End of Document — Vaultly API_SPEC.md v1.0_
