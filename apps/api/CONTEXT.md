# API Service — Domain Context

## Overview

The API service (`apps/api/`) is a Go backend (version in `go.mod`) that provides the REST API for Vaultly. It handles authentication, authorization, secret encryption/decryption and background job processing. Live updates are server-sent events through Redis pub/sub (Slice 10.5, ADR-077); there is no WebSocket server.

**Binary entrypoints:**
- `cmd/api/main.go` — HTTP server on port 8080
- `cmd/worker/main.go` — Background job consumer
- `cmd/migrate/main.go` — One-shot database setup as the owner: migrations, then the `vaultly_app` role (ADR-057)

**Key tech:** Gin, sqlc, pgx, asynq, Redis, AES-256-GCM

---

## Core Domain Concepts

### Tenant Model

**Workspace** — The top-level tenant entity. All data (vaults, secrets) belongs to a workspace.

- `workspace_id` is a required parameter on all tenant-scoped queries
- Tenant isolation is enforced at three layers: repository queries, middleware context, and no cross-tenant joins
- Workspace roles: `owner`, `admin`, `member`, `viewer`

**Workspace Membership** — Maps users to workspaces with a role. One row per user per workspace.

### Secret Management

**Vault** — A container for secrets within a workspace. Access-controlled via vault memberships.

**Secret** — Metadata + version history. Sensitive field values are stored encrypted in `secret_versions`.

- Five secret types (`SecretType`): `password`, `api_key`, `env_file`, `ssh_key`, `db_credential`
- Secret status (`SecretStatus`): `active`, `expired`, `trashed`
- Environment tags (`EnvironmentTag`): `production`, `staging`, `development`, `other`
- Each is a named string type in `internal/service/secret_kinds.go`, with the full list and a `Valid()` check, so the sets are validated in one place and can't be mixed up. Strings are converted at the HTTP and database boundaries only. Share link states are `ShareState`.

**SecretRef** — Where a secret lives: `{WorkspaceID, VaultID, SecretID}`. Every secret operation is scoped by all three (tenant isolation), so service, store and handler methods take one `SecretRef` rather than three loose ids. The acting user stays a separate argument.

**Secret Version** — Immutable snapshot of secret field values. Encrypted as a single JSON blob using AES-256-GCM.

### Access Control

**Vault Membership** — Controls which users can access which vaults. Supports TTL for time-limited grants.

**Access Request** — A request by a member to access a vault they're not a member of. Admins can approve (optionally with TTL) or reject.

### Cross-Org Sharing

**Share Link** — Time-limited, optionally password-protected links for sharing secrets with external recipients. No Vaultly account required to view.

---

## Architecture Layers

```
Handler → Service → Repository → Database
     ↓
   Crypto
     ↓
   Email · Jobs Queue
```

### Handler Layer (`internal/api/handler/`)

- Parses and validates request bodies (DTOs)
- Extracts `user_id`, `workspace_id`, `role` from context
- Calls one service method
- Writes JSON response envelope
- Error responses flow through a primary path: `httperr.FromService(err, msg)`
  maps a service sentinel to an `*apperrors.AppError` carrier (status + code +
  canonical message); `response.Error` unwraps it into the envelope.
  Handler-detected and infrastructure errors use the `apperrors` constructors
  directly. `response.ValidationError` is the one exception (binding `Details`
  don't fit `AppError`). See ADR-016.

### Service Layer (`internal/service/`)

- Enforces permissions via `RequireRole()`
- Orchestrates repository calls
- Encrypts / decrypts via crypto layer
- Enqueues async jobs
- Emits audit log events
- `RefreshTokenService` owns the refresh-token lifecycle (issue / rotate /
  revoke) and the SECURITY.md reuse invariant — a replayed token mass-revokes
  all sessions, and rotation revokes the old token + issues its replacement in
  one transaction (§3.2 step 3). `UserService` keeps user-CRUD and the
  cross-facet auth orchestrations; its password-reset cascade (update the
  password, invalidate the reset token, revoke all sessions) runs in one
  transaction so a failure rolls back the whole change. See ADR-013, ADR-017,
  and ADR-019.

### Repository Layer (`internal/repository/`)

- Narrow store ports defined in the service package (`UserStore`,
  `RefreshTokenStore`, `SingleUseTokenStore`) — see ADR-013 for the split
- Postgres implementation uses sqlc-generated code (`repository/postgres/`)
- In-memory mock implementation for unit tests (`repository/mock/`)
- Multi-write service operations run inside a transaction through a
  `service.Transactor` port (`RunInTx`); the tx rides on the context so
  tx-aware stores enlist without their interface changing. All three stores
  (`UserStore`, `SingleUseTokenStore`, `RefreshTokenStore`) resolve
  `queries(ctx)` per call. Postgres impl + context helpers in
  `repository/postgres/tx.go`; no-op in `repository/mock`. See ADR-017 and
  ADR-019.

### Supporting Layers

- **Crypto** (`internal/crypto/`) — AES-256-GCM encryption/decryption
- **Mail** (`internal/mail/`) — the sealing `Outbox` (API side, queues
  `email:send`), the `Dispatcher` (worker side), templates, and the Resend and
  SMTP (local Mailpit) senders. ADR-040.
- **Storage** (`internal/storage/`) — AWS S3 client for exports
- **Worker** (`internal/worker/`) — Background job tasks and scheduler

---

## Request Lifecycle (Middleware Chain)

Every authenticated, workspace-scoped request passes through:

1. **Recovery** — panic → 500
2. **Request Logger** — attaches X-Request-ID
3. **CORS** — validates Origin
4. **Rate Limit** — 429 if exceeded (Redis-backed)
5. **Auth** — validates JWT, injects user_id into context
6. **Workspace** — verifies workspace membership, injects workspace_id and role

---

## Authentication

### JWT Tokens

- Algorithm: RS256 (RSA-2048 + SHA-256)
- Minimum key size 2048 bits, **enforced at startup** — `jwt.NewManager` rejects
  weaker keys with `ErrWeakRSAKey` (NIST SP 800-57; ADR-008)
- Identity rides on the standard `sub` claim (the user's UUID as a string);
  consumers read the typed UUID via `Claims.UserID()` and build stub claims via
  `NewClaims` — no custom `UserID` field (it collided with `sub`) and no
  `golang-jwt` import at the seam
- Access token lifetime: 15 minutes
- Revocable before `exp` (ADR-024): every token carries a UUID `jti`, and the
  auth middleware checks it on every request via `middleware.RevocationChecker`
  (`service.AccessTokenService`). Logout denylists the presented `jti`; a
  password change sets the per-user `iat` cutoff inside the reset transaction.
  Tokens with no `jti`/`iat` are refused, and a failed lookup fails closed
  with 500
- "End all sessions" is one primitive, `service.SessionRevoker` (ADR-025): it
  revokes every refresh token and sets the access-token cutoff in one
  transaction, joining the caller's if there is one. Password reset, refresh
  replay detection, and `POST /auth/logout-all` all use it; future member
  removal and 2FA disable must too
- Validation binds the issuer (`iss`) to the configured `JWT_ISSUER` — a token
  with a foreign/missing `iss` is rejected (matches SECURITY.md §3.1)
- Issued through a consumer-side seam: `middleware.TokenValidator` (read) +
  `handler.TokenIssuer` / `TokenManager` (write); the concrete `*jwt.Manager`
  satisfies both, tests stub them — see ADR-014
- Refresh token: opaque token (SHA-256 hashed), rotated on every use, with
  replay detection — reusing a revoked token mass-revokes all the user's
  sessions (`ErrRefreshTokenReused`) per SECURITY.md §rotation. Rotation is
  atomic: the old token is revoked and its replacement issued in one
  transaction (§3.2 step 3) via the `Transactor` seam — see ADR-017. The
  requesting client IP is recorded on each row (`ip_address`) for audit, taken
  from Gin's `ClientIP` which honors `X-Forwarded-For` only from
  `TRUSTED_PROXIES` (loopback-only by default) — see ADR-020
- Refresh-cookie policy — the cookie name (`vaultly_refresh`) and the §3.2
  attributes (HttpOnly; Secure; SameSite=Strict; the set/clear ceremony) are
  owned by `internal/api/cookie`. The handler reads, sets, and clears the cookie
  only through `RefreshCookie`; the web reads the same name via `REFRESH_COOKIE`.
  See ADR-015

### Opaque Tokens

An **opaque token** is a meaningless, high-entropy random secret used purely as a
database lookup key — unlike a JWT, which is self-describing. Vaultly uses opaque
tokens for three flows: refresh, password-reset, and email-verification.

- 32 cryptographically random bytes (256 bits of entropy)
- Hex-encoded for transport (HttpOnly cookie or email link); the plain value is never stored
- SHA-256 hashed for storage — NOT a slow password-hash (Argon2id/bcrypt); these are high-entropy random secrets, not human passwords
- Compared in constant time
- The token's *kind* (refresh / reset / verify) is just a TTL and a storage table;
  the crypto is identical across all three — see `internal/pkg/opaquetoken`
- reset + verify share one kind-parametrised `SingleUseTokenStore` (identical
  row shape); refresh has its own store + `RefreshTokenService` because its
  lifecycle differs (revocation + rotation, not single-use) — see ADR-013
- reset + verify tokens are delivered by email and **never returned in an API
  response or written to a log** — either would let a reader take over the
  account (#23). `AccountEmails` issues the token and hands it to the
  `AccountMailer` (the sealing outbox, ADR-040), paced to one email per kind
  per account per minute. The request handlers return the same
  enumeration-safe message whether or not the email exists.

### 2FA Options

- **TOTP** — Authenticator app (secret encrypted at rest)
- **Email OTP** — 6-digit code, 15-minute expiry, 5 attempts before lockout

### OAuth Providers

- Google, GitHub (via `oauth_accounts` table)

---

## Background Jobs (asynq)

Queues:
- `critical` — Magic links, OTPs, verification emails (priority 5)
- `default` — Notifications, expiry warnings (priority 1)
- `low` — Weekly digests, exports, cleanup (priority 1)

Task types: `email:*`, `vault_export`, `audit_csv_export`, `revoke_ttl_grant`, `purge_deleted_secrets`

Cron jobs (registered in `internal/worker/scheduler/`):
- `0 0 * * *` — Expiry check
- `0 2 * * *` — Purge deleted secrets
- `0 8 * * 1` — Weekly digest
- `CRON_PURGE_SCHEDULE` — Purge expired tokens, ended share links and notifications over 90 days old
- `*/5 * * * *` — Usage view refresh
- `*/1 * * * *` — TTL grant check

---

## Live Updates

`GET /events` tells an open page which kinds of things changed, as
server-sent events (Slice 10.5, ADR-077). The audit recorder publishes
(`service.NewLiveAudit`), so a new audit action needs a topic in
`internal/service/live.go`; a test fails without one. `internal/live` carries
events through Redis pub/sub to every API instance's streams. Whatever takes
someone's access away publishes a `Close`.

---

## Limits

There are no plans or usage limits (ADR-056): every instance has every feature. The only per-user limit is the request rate, `RATE_LIMIT_USER_RPM` (ADR-028).

---

## Security Patterns

### Tenant Isolation

1. **Repository Query Scoping** — Every sqlc query requires `workspace_id` parameter
2. **Middleware Context Injection** — `workspace_id` comes from verified membership check
3. **No Cross-Tenant Joins** — No queries without `WHERE workspace_id = $1`

### Encryption at Rest

- Algorithm: AES-256-GCM (stdlib `crypto/aes` + `crypto/cipher`)
- Format: `base64(nonce || ciphertext)`
- Nonce: 12 bytes, generated per encryption via `crypto/rand`
- Single-blob: All sensitive fields encrypted together per version

### Audit Logging

Append-only `audit_logs` table. Every secret interaction, access change, and config update is logged with:
- `actor_id` / `actor_email`
- `action` (e.g., `secret.viewed`, `access.approved`)
- `resource_type` / `resource_id` / `resource_label`
- `ip_address` / `user_agent`
- `metadata` JSONB

---

## Key File Locations

| Purpose | Location |
|---------|----------|
| Migrations | `migrations/*.sql` |
| SQL queries | `sqlc/queries/*.sql` |
| Generated code | `internal/database/sqlc/` |
| Handlers | `internal/api/handler/` |
| Refresh-cookie policy | `internal/api/cookie/` |
| HTTP error resolver | `internal/api/httperr/` |
| Transaction seam | `internal/service/transactor.go` (+ `repository/postgres/tx.go`) |
| Services | `internal/service/` |
| Worker tasks | `internal/worker/tasks/` |
| Crypto | `internal/crypto/` |

---

## Development

```bash
# Run API server
make dev-api

# Run worker
make dev-worker

# Run migrations
make migrate-up

# Generate sqlc code
make sqlc

# Run tests
make test
```

---

## Related ADRs

- [ADR 001 — sqlc over GORM](../../docs/adr/001-sqlc-over-gorm.md)
- [ADR 002 — Secret Encryption](../../docs/adr/002-secret-encryption-single-blob.md)
- [ADR 003 — Worker Architecture](../../docs/adr/003-worker-shared-codebase.md)
- [ADR 056 — Open source, self-hosted, no plans](../../docs/adr/056-open-source-self-hosted.md)
- [ADR 008 — JWT RS256](../../docs/adr/008-jwt-rs256.md)
- [ADR 009 — Gin Router](../../docs/adr/009-router-gin-over-chi.md)
- [ADR 010 — AES-256-GCM](../../docs/adr/010-encryption-aes-256-gcm.md)
- [ADR 011 — Opaque-token module](../../docs/adr/011-opaque-token-module.md)
- [ADR 013 — UserRepository segregation](../../docs/adr/013-user-repository-segregation.md)
- [ADR 015 — Refresh-cookie policy module](../../docs/adr/015-refresh-cookie-module.md)
- [ADR 016 — Handler-layer error resolver](../../docs/adr/016-handler-error-resolver.md)
- [ADR 017 — Atomic refresh rotation](../../docs/adr/017-atomic-refresh-rotation.md)
- [ADR 019 — Transactional password reset](../../docs/adr/019-transactional-password-reset.md)
- [ADR 020 — Session IP persistence + trusted proxies](../../docs/adr/020-session-ip-trusted-proxies.md)
- [ADR 021 — Domain model over leaked sqlc types](../../docs/adr/021-domain-types.md)
