# Vaultly — Environment Variables Reference

**Version:** 1.0
**Last Updated:** 2026-05-16
**Applies to:** `apps/api` (API server + Worker — shared `.env`) and `apps/web` (Next.js frontend — `.env.local`)

---

## Table of Contents

1. [Overview](#1-overview)
2. [How Variables Are Loaded](#2-how-variables-are-loaded)
3. [API & Worker Variables](#3-api--worker-variables)
   - 3.1 [Server](#31-server)
   - 3.2 [Database (PostgreSQL)](#32-database-postgresql)
   - 3.3 [Redis](#33-redis)
   - 3.4 [JWT & Token Signing](#34-jwt--token-signing)
   - 3.5 [Encryption](#35-encryption)
   - 3.6 [Google OAuth](#36-google-oauth)
   - 3.7 [GitHub OAuth](#37-github-oauth)
   - 3.8 [Email (Resend)](#38-email-resend)
   - 3.9 [AWS S3](#39-aws-s3)
   - 3.10 [Worker & Queues (asynq)](#310-worker--queues-asynq)
   - 3.11 [Rate Limiting](#311-rate-limiting)
   - 3.12 [TOTP / 2FA](#312-totp--2fa)
   - 3.13 [Feature Flags](#313-feature-flags)
4. [Web (Next.js) Variables](#4-web-nextjs-variables)
   - 4.1 [API Connection](#41-api-connection)
   - 4.2 [OAuth (Client-side)](#42-oauth-client-side)
   - 4.3 [WebSocket](#43-websocket)
   - 4.4 [App Config](#44-app-config)
5. [Variable Summary Table](#5-variable-summary-table)
6. [.env.example (API)](#6-envexample-api)
7. [.env.local.example (Web)](#7-envlocalexample-web)
8. [Security Rules](#8-security-rules)

---

## 1. Overview

Vaultly uses environment variables for all runtime configuration — no values are hardcoded. The monorepo has two separate env files:

| File         | Location              | Used by                                             |
| ------------ | --------------------- | --------------------------------------------------- |
| `.env`       | `apps/api/.env`       | Go API server + Go Worker (both read the same file) |
| `.env.local` | `apps/web/.env.local` | Next.js frontend                                    |

Variables prefixed with `NEXT_PUBLIC_` are embedded into the browser bundle at build time and are **visible to end users** — never put secrets there. All other `apps/web` variables are server-side only (Next.js middleware, API routes, server components).

---

## 2. How Variables Are Loaded

### API & Worker (`apps/api`)

Variables are loaded via `joho/godotenv` at the very start of `main.go` (before anything else initialises), then parsed into a typed `Config` struct via `caarlos0/env` (struct tags map each field to its env var; see ADR-022).

```go
// cmd/api/main.go and cmd/worker/main.go — first lines
_ = godotenv.Load() // loads apps/api/.env; silently ignored if absent (prod uses real env)

cfg, err := config.Load() // caarlos0/env parses os.Getenv into the Config struct
if err != nil {
    log.Fatal("failed to load config", zap.Error(err))
}
```

The `Config` struct in `internal/config/config.go` is the single source of truth — every variable maps to a field. If a required variable is missing, `config.Load()` returns an error and the process exits immediately. No required variable has a default value — defaults are only provided for optional tuning variables.

### Web (`apps/web`)

Next.js loads `.env.local` automatically. `NEXT_PUBLIC_` variables are inlined at build time. Server-only variables (no prefix) are available in server components, middleware, and API routes — never in client components.

---

## 3. API & Worker Variables

### 3.1 Server

| Variable                       | Type     | Required | Default | Description                                                                                                                                                                           |
| ------------------------------ | -------- | -------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `APP_ENV`                      | `string` | Yes      | —       | Runtime environment. One of: `development`, `staging`, `production`. Controls log format (pretty vs JSON) and certain security defaults.                                              |
| `APP_PORT`                     | `int`    | No       | `8080`  | Port the HTTP server listens on.                                                                                                                                                      |
| `APP_BASE_URL`                 | `string` | Yes      | —       | Publicly reachable base URL of the API, no trailing slash. Used to construct callback URLs and email links. Example: `http://localhost:8080` (dev), `https://api.vaultly.com` (prod). |
| `APP_CORS_ORIGINS`             | `string` | Yes      | —       | Comma-separated list of allowed CORS origins. Required — credentials mode is on, so the allowlist is security-critical and has no implicit default. Example: `http://localhost:3000,https://vaultly.com`.                   |
| `APP_LOG_LEVEL`                | `string` | No       | `info`  | Zap log level. One of: `debug`, `info`, `warn`, `error`.                                                                                                                              |
| `APP_READ_TIMEOUT_SECONDS`     | `int`    | No       | `30`    | HTTP server read timeout in seconds.                                                                                                                                                  |
| `APP_WRITE_TIMEOUT_SECONDS`    | `int`    | No       | `30`    | HTTP server write timeout in seconds.                                                                                                                                                 |
| `APP_SHUTDOWN_TIMEOUT_SECONDS` | `int`    | No       | `15`    | Graceful shutdown timeout in seconds.                                                                                                                                                 |
| `TRUSTED_PROXIES`              | `string` | No       | loopback (`127.0.0.0/8, ::1/128`) | Comma-separated list of IPs/CIDRs trusted to set `X-Forwarded-For` (used by `ClientIP` for audit IP recording). Set to your reverse proxy's address behind a load balancer. A bad entry fails fast at startup. See ADR-020. |

---

### 3.2 Database (PostgreSQL)

| Variable                             | Type     | Required | Default | Description                                                                                                                                               |
| ------------------------------------ | -------- | -------- | ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`                       | `string` | Yes      | —       | Full PostgreSQL DSN. Example: `postgres://vaultly:secret@localhost:5432/vaultly?sslmode=disable`. Used by both the Go app (pgx) and `golang-migrate` CLI. |
| `DATABASE_MAX_OPEN_CONNS`            | `int`    | No       | `25`    | Maximum number of open connections in the pgx pool.                                                                                                       |
| `DATABASE_MAX_IDLE_CONNS`            | `int`    | No       | `5`     | Maximum number of idle connections kept in the pool.                                                                                                      |
| `DATABASE_CONN_MAX_LIFETIME_MINUTES` | `int`    | No       | `30`    | Maximum lifetime of a connection before it is recycled.                                                                                                   |

> **Production:** use two roles. Run migrations with the table owner's DSN.
> The API and worker must use the least-privilege `vaultly_app` role created
> by `apps/api/scripts/db/app-role.sql`, which doesn't own the tables, so the
> audit log stays append-only even if the app is compromised (SECURITY.md §9).
> In development, one DSN for everything is fine.

> **Note:** `DATABASE_URL` is the only required database variable. The pool tuning variables should be left at defaults until profiling shows a bottleneck.

---

### 3.3 Redis

| Variable            | Type     | Required | Default | Description                                                                                                                                                          |
| ------------------- | -------- | -------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `REDIS_URL`         | `string` | Yes      | —       | Redis connection URL. Example: `redis://localhost:6379/0`. The API connects and pings it at startup and `/readyz` checks it. Today it backs the auth-endpoint rate limiter (ADR-026); the asynq job queue and the WebSocket hub's pub/sub adapter will use it later. DB 15 is reserved for the E2E suite. |
| `REDIS_MAX_RETRIES` | `int`    | No       | `3`     | Maximum number of retries on a failed Redis command before returning an error.                                                                                       |
| `REDIS_POOL_SIZE`   | `int`    | No       | `10`    | Size of the Redis connection pool.                                                                                                                                   |

---

### 3.4 JWT & Token Signing

Vaultly uses **RS256** (asymmetric) for JWT signing. The API server holds the private key for signing; any service that only needs to verify tokens can use the public key alone.

| Variable                       | Type     | Required | Default   | Description                                                                                                                                                               |
| ------------------------------ | -------- | -------- | --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `JWT_PRIVATE_KEY`              | `string` | Yes      | —         | PEM-encoded RSA private key (2048-bit minimum, **enforced at startup**), base64-encoded for safe env var storage. Used to sign access tokens. Generate with: `openssl genrsa 2048 \| base64 -w 0`. |
| `JWT_PUBLIC_KEY`               | `string` | Yes      | —         | PEM-encoded RSA public key, base64-encoded. Derived from the private key. Used to verify access tokens. Generate with: `openssl rsa -pubout \| base64 -w 0`.              |
| `JWT_ACCESS_TOKEN_TTL_MINUTES` | `int`    | No       | `15`      | Access token expiry in minutes. Do not increase beyond 60 without understanding the security tradeoff.                                                                    |
| `JWT_ACCESS_TOKEN_TTL_SECONDS` | `int`    | No       | —         | **Development only.** When set, overrides `JWT_ACCESS_TOKEN_TTL_MINUTES` with a lifetime in seconds, so the web E2E suite can drive real access-token expiry quickly (#56). Rejected at startup unless `APP_ENV=development`. |
| `JWT_REFRESH_TOKEN_TTL_DAYS`   | `int`    | No       | `7`       | Refresh token expiry in days. Refresh tokens are rotated on every use.                                                                                                    |
| `JWT_ISSUER`                   | `string` | No       | `vaultly` | The `iss` claim value in issued JWTs.                                                                                                                                     |

> **Key generation (one-time setup):**
>
> ```bash
> # Generate private key
> openssl genrsa -out private.pem 2048
> # Derive public key
> openssl rsa -in private.pem -pubout -out public.pem
> # Base64-encode for env vars (Linux)
> base64 -w 0 private.pem   # → JWT_PRIVATE_KEY
> base64 -w 0 public.pem    # → JWT_PUBLIC_KEY
> ```

---

### 3.5 Encryption

| Variable           | Type     | Required | Default | Description                                                                                                                                                                                                                                                                          |
| ------------------ | -------- | -------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `VAULT_MASTER_KEY` | `string` | Yes      | —       | 32-byte (256-bit) AES master key, hex-encoded (64 hex characters). The application exits on startup if this variable is absent or malformed. Used for AES-256-GCM encryption of all secret values. **Never commit this value. Never log it.** Generate with: `openssl rand -hex 32`. |

> **Critical:** This is the most sensitive variable in the entire system. Losing it means losing access to all encrypted secrets. Rotating it requires a re-encryption migration (out of scope for v1 — documented in `SECURITY.md`). Store it in a secrets manager (e.g. AWS Secrets Manager, HashiCorp Vault) in any non-local environment.

---

#### Password Hashing (Argon2id)

| Variable             | Type | Required | Default | Description                                                                                         |
| -------------------- | ---- | -------- | ------- | --------------------------------------------------------------------------------------------------- |
| `ARGON2_MEMORY_KIB`  | int  | No       | `19456` | Argon2id memory cost in KiB (19 MiB). Range `1–1048576` (1 GiB), enforced at startup. OWASP default. |
| `ARGON2_ITERATIONS`  | int  | No       | `2`     | Argon2id iteration count (passes over memory). Range `1–10`, enforced at startup. OWASP default.    |
| `ARGON2_PARALLELISM` | int  | No       | `1`     | Argon2id parallelism (threads). Range `1–16`, enforced at startup. OWASP default.                   |

> Ranges are enforced at startup — out-of-range values fail fast with `errInvalidArgon2Params`. Leave at OWASP defaults unless you have measured CPU/memory headroom at your login volume. See ADR-018 and `SECURITY.md` §6.

---

### 3.6 Google OAuth

| Variable               | Type     | Required | Default | Description                                                                                                                                         |
| ---------------------- | -------- | -------- | ------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GOOGLE_CLIENT_ID`     | `string` | Yes\*    | —       | Google OAuth 2.0 client ID from Google Cloud Console.                                                                                               |
| `GOOGLE_CLIENT_SECRET` | `string` | Yes\*    | —       | Google OAuth 2.0 client secret.                                                                                                                     |
| `GOOGLE_REDIRECT_URL`  | `string` | Yes\*    | —       | Authorised redirect URI registered in Google Cloud Console. Must exactly match. Example: `http://localhost:8080/api/v1/auth/oauth/google/callback`. |

> \*Required only if Google OAuth is enabled. The config loader skips validation of these if `FEATURE_GOOGLE_OAUTH=false` (see Section 3.13).

---

### 3.7 GitHub OAuth

| Variable               | Type     | Required | Default | Description                                                                                                                     |
| ---------------------- | -------- | -------- | ------- | ------------------------------------------------------------------------------------------------------------------------------- |
| `GITHUB_CLIENT_ID`     | `string` | Yes\*    | —       | GitHub OAuth App client ID from GitHub Developer Settings.                                                                      |
| `GITHUB_CLIENT_SECRET` | `string` | Yes\*    | —       | GitHub OAuth App client secret.                                                                                                 |
| `GITHUB_REDIRECT_URL`  | `string` | Yes\*    | —       | Authorised callback URL registered on the GitHub OAuth App. Example: `http://localhost:8080/api/v1/auth/oauth/github/callback`. |

> \*Required only if GitHub OAuth is enabled via `FEATURE_GITHUB_OAUTH=true`.

---

### 3.8 Email (ADR-040)

The API queues emails; the worker sends them with `MAIL_DRIVER`.

| Variable                       | Type     | Required | Default   | Description                                                                                                                   |
| ------------------------------ | -------- | -------- | --------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `APP_WEB_URL`                  | `string` | No       | `http://localhost:3000` | Origin of the web app, no path. Links in emails open pages here. Must be `https` outside development. Example: `https://app.vaultly.com`. |
| `MAIL_DRIVER`                  | `string` | No       | `smtp`    | `resend` (any deployed environment) or `smtp` (local development, to Mailpit). `smtp` is refused when `APP_ENV=production`. |
| `SMTP_ADDR`                    | `string` | No       | `localhost:1025` | `host:port` of the SMTP server when `MAIL_DRIVER=smtp`. Local Mailpit (`docker compose up -d mailpit`) listens on `:1025`, inbox UI on `:8025`. |
| `RESEND_API_KEY`               | `string` | Yes\*    | —         | Resend API key. Obtain from resend.com/api-keys. \*Required by the worker when `MAIL_DRIVER=resend`; the API never needs it.  |
| `EMAIL_FROM_ADDRESS`           | `string` | No       | `no-reply@vaultly.localhost` | The `From` address for all outgoing emails: a bare address, no display name. In production it must be a verified sender in your Resend account. Example: `noreply@vaultly.com`. |
| `EMAIL_FROM_NAME`              | `string` | No       | `Vaultly` | Display name shown alongside the from address. Example: `Vaultly Security`.                                                   |
| `EMAIL_MAGIC_LINK_TTL_MINUTES` | `int`    | No       | `15`      | Expiry window for magic link tokens in minutes.                                                                               |
| `EMAIL_OTP_TTL_MINUTES`        | `int`    | No       | `10`      | Expiry window for email OTP codes in minutes.                                                                                 |
| `EMAIL_OTP_MAX_ATTEMPTS`       | `int`    | No       | `5`       | Maximum failed OTP verification attempts before a 15-minute lockout.                                                          |
| `EMAIL_INVITE_TTL_HOURS`       | `int`    | No       | `48`      | Expiry window for workspace invite links in hours.                                                                            |

---

### 3.9 AWS S3

| Variable                       | Type     | Required | Default | Description                                                                                                                                     |
| ------------------------------ | -------- | -------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `AWS_ACCESS_KEY_ID`            | `string` | Yes      | —       | AWS IAM access key ID. The associated IAM user/role must have `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject` on the exports bucket.          |
| `AWS_SECRET_ACCESS_KEY`        | `string` | Yes      | —       | AWS IAM secret access key.                                                                                                                      |
| `AWS_REGION`                   | `string` | Yes      | —       | AWS region where the S3 bucket is located. Example: `ap-south-1`.                                                                               |
| `AWS_S3_BUCKET`                | `string` | Yes      | —       | Name of the S3 bucket used for vault exports and audit CSV files. Example: `vaultly-exports-dev`.                                               |
| `AWS_S3_PRESIGN_TTL_HOURS`     | `int`    | No       | `1`     | TTL for S3 presigned download URLs in hours.                                                                                                    |
| `AWS_S3_EXPORT_RETENTION_DAYS` | `int`    | No       | `7`     | Number of days before exported files are deleted from S3 (enforced via S3 lifecycle policy — this variable is informational for the app layer). |

---

### 3.10 Worker & Queues (asynq)

| Variable                         | Type     | Required | Default       | Description                                                                                                |
| -------------------------------- | -------- | -------- | ------------- | ---------------------------------------------------------------------------------------------------------- |
| `WORKER_CONCURRENCY`             | `int`    | No       | `10`          | Number of concurrent asynq worker goroutines. Increase if the worker is CPU/IO bound on large export jobs. |
| `WORKER_QUEUE_DEFAULT_PRIORITY`  | `int`    | No       | `1`           | Priority weight for the `default` asynq queue.                                                             |
| `WORKER_QUEUE_CRITICAL_PRIORITY` | `int`    | No       | `5`           | Priority weight for the `critical` asynq queue (used for auth emails — magic link, OTP, verification).     |
| `WORKER_QUEUE_LOW_PRIORITY`      | `int`    | No       | `1`           | Priority weight for the `low` asynq queue (used for weekly digests, CSV exports).                          |
| `WORKER_TASK_RETENTION_HOURS`    | `int`    | No       | `24`          | How long asynq retains completed/failed task records in Redis for inspection.                              |
| `CRON_EXPIRY_CHECK_SCHEDULE`     | `string` | No       | `0 0 * * *`   | Cron expression for the daily secret expiry check (00:00 UTC by default).                                  |
| `CRON_VAULT_ACCESS_SCHEDULE`     | `string` | No       | `* * * * *`   | Cron expression for the grant expiry job (every minute by default): warns of grants ending within the hour, expires the ones that ran out (ADR-046). |
| `CRON_PURGE_SCHEDULE`            | `string` | No       | `0 2 * * *`   | Cron expression (UTC) for the nightly purge: expired auth tokens (refresh, access-token denylist, password-reset, email-verification; ADR-029) and share links that ended over 30 days ago (ADR-036). The soft-delete purge will join it. |
| `CRON_DIGEST_SCHEDULE`           | `string` | No       | `0 8 * * 1`   | Cron expression for the weekly team digest email (Monday 08:00 UTC by default).                            |
| `CRON_USAGE_REFRESH_SCHEDULE`    | `string` | No       | `*/5 * * * *` | Cron expression for refreshing the `workspace_usage` materialized view (every 5 minutes).                  |

> **Read today (ADR-029, ADR-034):** `WORKER_CONCURRENCY`, the three `WORKER_QUEUE_*_PRIORITY` weights, `WORKER_TASK_RETENTION_HOURS`, `CRON_PURGE_SCHEDULE`, `CRON_EXPIRY_CHECK_SCHEDULE` (the daily secret expiry job) and `CRON_VAULT_ACCESS_SCHEDULE` (the grant expiry job, ADR-046). The other `CRON_*` schedules are read when their jobs exist.

> **Queue names used in code:** `critical`, `default`, `low`. All three must exist in the asynq server config or tasks will not be processed.

---

### 3.11 Rate Limiting

| Variable              | Type  | Required | Default | Description                                                                                                     |
| --------------------- | ----- | -------- | ------- | --------------------------------------------------------------------------------------------------------------- |
| `RATE_LIMIT_FREE_RPM` | `int` | No       | `60`    | Requests per minute allowed per user on authenticated endpoints for the free plan, counted in Redis (ADR-028). Every user is on the free plan until plans exist. Must be at least 1. |
| `RATE_LIMIT_PRO_RPM`  | `int` | No       | `300`   | Requests per minute allowed for pro-plan users on authenticated endpoints. **Not read yet:** plans don't exist, so it lands with the workspace/plan slices (ADR-028). |
| `RATE_LIMIT_AUTH_RPM` | `int` | No       | `10`    | Requests per minute allowed per client IP, shared across the unauthenticated auth endpoints (login, register, password-reset request/confirm, email-verification request, verify-email). Counted in Redis (ADR-026). Must be at least 1. Applied regardless of plan. |
| `LOGIN_MAX_FAILED_ATTEMPTS` | `int` | No | `5` | Failed sign-ins for one email before it is locked (ADR-027). Counted in Redis, keyed by a hash of the normalized email; unknown emails lock the same way. Must be at least 1. |
| `LOGIN_LOCKOUT_MINUTES` | `int` | No | `15` | How long a locked email stays locked, from its last failed attempt. A successful sign-in clears the count. Must be at least 1. |
| `RATE_LIMIT_WS_FREE`  | `int` | No       | `3`     | Maximum concurrent WebSocket connections per free-plan user.                                                    |
| `RATE_LIMIT_WS_PRO`   | `int` | No       | `10`    | Maximum concurrent WebSocket connections per pro-plan user.                                                     |

---

### 3.12 TOTP / 2FA

| Variable                 | Type     | Required | Default   | Description                                                                                                    |
| ------------------------ | -------- | -------- | --------- | -------------------------------------------------------------------------------------------------------------- |
| `TOTP_ISSUER`            | `string` | No       | `Vaultly` | Issuer name shown in authenticator apps (e.g. Google Authenticator, Authy) alongside the user's account entry. |
| `TOTP_BACKUP_CODE_COUNT` | `int`    | No       | `8`       | Number of single-use backup codes generated when a user enables TOTP.                                          |

---

### 3.13 Feature Flags

Feature flags allow individual auth methods and non-critical features to be toggled without a code change. All default to `true` in development.

| Variable                  | Type   | Required | Default | Description                                                                                                                                                      |
| ------------------------- | ------ | -------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `FEATURE_GOOGLE_OAUTH`    | `bool` | No       | `true`  | Enable Google OAuth login. When `false`, the Google OAuth endpoints return `501 Not Implemented` and the config loader skips validation of `GOOGLE_*` variables. |
| `FEATURE_GITHUB_OAUTH`    | `bool` | No       | `true`  | Enable GitHub OAuth login. When `false`, the GitHub OAuth endpoints return `501 Not Implemented` and the config loader skips validation of `GITHUB_*` variables. |
| `FEATURE_MAGIC_LINK`      | `bool` | No       | `true`  | Enable magic link (passwordless email) auth.                                                                                                                     |
| `FEATURE_2FA_TOTP`        | `bool` | No       | `true`  | Enable TOTP 2FA setup and verification.                                                                                                                          |
| `FEATURE_2FA_EMAIL_OTP`   | `bool` | No       | `true`  | Enable email OTP as a 2FA method and TOTP fallback.                                                                                                              |
| `FEATURE_CROSS_ORG_SHARE` | `bool` | No       | `true`  | Enable cross-org share link generation. When `false`, the share link creation endpoint returns `501`.                                                            |

---

## 4. Web (Next.js) Variables

### 4.1 API Connection

| Variable              | Type     | Required | Default               | Visible in browser | Description                                                                                                                                                                                                                         |
| --------------------- | -------- | -------- | --------------------- | ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `NEXT_PUBLIC_API_URL` | `string` | Yes      | —                     | **Yes**            | Base URL of the Go API, used by client components for Axios requests. Example: `http://localhost:8080/api/v1`.                                                                                                                      |
| `API_URL_INTERNAL`    | `string` | No       | `NEXT_PUBLIC_API_URL` | No                 | Internal URL of the Go API used by server components and middleware (useful when running in Docker where `localhost` doesn't resolve correctly). Example: `http://api:8080/api/v1`. Falls back to `NEXT_PUBLIC_API_URL` if not set. |

---

### 4.2 OAuth (Client-side)

These are only needed by the Next.js API route that acts as the OAuth redirect proxy.

| Variable              | Type     | Required | Default | Visible in browser | Description                                                                                                                                                                                                   |
| --------------------- | -------- | -------- | ------- | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GOOGLE_CLIENT_ID`    | `string` | Yes\*    | —       | No                 | Google OAuth client ID — same value as in `apps/api/.env`. Needed by the Next.js OAuth proxy route to initiate the redirect.                                                                                  |
| `GOOGLE_REDIRECT_URL` | `string` | Yes\*    | —       | No                 | Google OAuth redirect URL — must point to the **Next.js** proxy route, not directly to Go. Example: `http://localhost:3000/api/auth/google/callback`. The Next.js route then forwards the code to the Go API. |
| `GITHUB_CLIENT_ID`    | `string` | Yes\*    | —       | No                 | GitHub OAuth App client ID.                                                                                                                                                                                   |
| `GITHUB_REDIRECT_URL` | `string` | Yes\*    | —       | No                 | GitHub OAuth redirect URL pointing to the Next.js proxy route. Example: `http://localhost:3000/api/auth/github/callback`.                                                                                     |

> \*Required only when the corresponding feature flag is enabled.

---

### 4.3 WebSocket

| Variable             | Type     | Required | Default | Visible in browser | Description                                                                                                                                                          |
| -------------------- | -------- | -------- | ------- | ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `NEXT_PUBLIC_WS_URL` | `string` | Yes      | —       | **Yes**            | WebSocket URL of the Go API. Example: `ws://localhost:8080/ws` (dev), `wss://api.vaultly.com/ws` (prod). Used by the browser WebSocket client in `lib/websocket.ts`. |

---

### 4.4 App Config

| Variable                          | Type     | Required | Default   | Visible in browser | Description                                                                                                                             |
| --------------------------------- | -------- | -------- | --------- | ------------------ | --------------------------------------------------------------------------------------------------------------------------------------- |
| `NEXT_PUBLIC_APP_NAME`            | `string` | No       | `Vaultly` | **Yes**            | Application name used in page titles, email previews, and UI copy.                                                                      |
| `NEXT_PUBLIC_APP_URL`             | `string` | Yes      | —         | **Yes**            | Publicly reachable URL of the Next.js app. Used for constructing share link preview URLs and OG tags. Example: `http://localhost:3000`. |
| `NEXT_PUBLIC_ENABLE_GOOGLE_OAUTH` | `bool`   | No       | `true`    | **Yes**            | Controls whether the Google OAuth button is rendered on the login/register pages. Must match `FEATURE_GOOGLE_OAUTH` in the API.         |
| `NEXT_PUBLIC_ENABLE_GITHUB_OAUTH` | `bool`   | No       | `true`    | **Yes**            | Controls whether the GitHub OAuth button is rendered. Must match `FEATURE_GITHUB_OAUTH` in the API.                                     |
| `NEXT_PUBLIC_ENABLE_MAGIC_LINK`   | `bool`   | No       | `true`    | **Yes**            | Controls whether the magic link tab is shown on the login page.                                                                         |

---

## 5. Variable Summary Table

Quick reference — all variables, their service, and whether they are required.

| Variable                             | Service     | Required |
| ------------------------------------ | ----------- | -------- |
| `APP_ENV`                            | api, worker | ✅       |
| `APP_PORT`                           | api         | ❌       |
| `APP_BASE_URL`                       | api, worker | ✅       |
| `APP_CORS_ORIGINS`                   | api         | ✅       |
| `APP_LOG_LEVEL`                      | api, worker | ❌       |
| `APP_READ_TIMEOUT_SECONDS`           | api         | ❌       |
| `APP_WRITE_TIMEOUT_SECONDS`          | api         | ❌       |
| `APP_SHUTDOWN_TIMEOUT_SECONDS`       | api         | ❌       |
| `TRUSTED_PROXIES`                    | api         | ❌       |
| `DATABASE_URL`                       | api, worker | ✅       |
| `DATABASE_MAX_OPEN_CONNS`            | api, worker | ❌       |
| `DATABASE_MAX_IDLE_CONNS`            | api, worker | ❌       |
| `DATABASE_CONN_MAX_LIFETIME_MINUTES` | api, worker | ❌       |
| `REDIS_URL`                          | api, worker | ✅       |
| `REDIS_MAX_RETRIES`                  | api, worker | ❌       |
| `REDIS_POOL_SIZE`                    | api, worker | ❌       |
| `JWT_PRIVATE_KEY`                    | api         | ✅       |
| `JWT_PUBLIC_KEY`                     | api, worker | ✅       |
| `JWT_ACCESS_TOKEN_TTL_MINUTES`       | api         | ❌       |
| `JWT_ACCESS_TOKEN_TTL_SECONDS`       | api (dev)   | ❌       |
| `JWT_REFRESH_TOKEN_TTL_DAYS`         | api         | ❌       |
| `JWT_ISSUER`                         | api         | ❌       |
| `VAULT_MASTER_KEY`                   | api, worker | ✅       |
| `ARGON2_MEMORY_KIB`                  | api         | ❌       |
| `ARGON2_ITERATIONS`                  | api         | ❌       |
| `ARGON2_PARALLELISM`                 | api         | ❌       |
| `GOOGLE_CLIENT_ID`                   | api         | ✅\*     |
| `GOOGLE_CLIENT_SECRET`               | api         | ✅\*     |
| `GOOGLE_REDIRECT_URL`                | api         | ✅\*     |
| `GITHUB_CLIENT_ID`                   | api         | ✅\*     |
| `GITHUB_CLIENT_SECRET`               | api         | ✅\*     |
| `GITHUB_REDIRECT_URL`                | api         | ✅\*     |
| `APP_WEB_URL`                        | api         | ❌       |
| `MAIL_DRIVER`                        | worker      | ❌       |
| `SMTP_ADDR`                          | worker      | ❌       |
| `RESEND_API_KEY`                     | worker      | ✅\*     |
| `EMAIL_FROM_ADDRESS`                 | worker      | ❌       |
| `EMAIL_FROM_NAME`                    | worker      | ❌       |
| `EMAIL_MAGIC_LINK_TTL_MINUTES`       | api         | ❌       |
| `EMAIL_OTP_TTL_MINUTES`              | api         | ❌       |
| `EMAIL_OTP_MAX_ATTEMPTS`             | api         | ❌       |
| `EMAIL_INVITE_TTL_HOURS`             | api         | ❌       |
| `AWS_ACCESS_KEY_ID`                  | worker      | ✅       |
| `AWS_SECRET_ACCESS_KEY`              | worker      | ✅       |
| `AWS_REGION`                         | worker      | ✅       |
| `AWS_S3_BUCKET`                      | worker      | ✅       |
| `AWS_S3_PRESIGN_TTL_HOURS`           | worker      | ❌       |
| `AWS_S3_EXPORT_RETENTION_DAYS`       | worker      | ❌       |
| `WORKER_CONCURRENCY`                 | worker      | ❌       |
| `WORKER_QUEUE_DEFAULT_PRIORITY`      | worker      | ❌       |
| `WORKER_QUEUE_CRITICAL_PRIORITY`     | worker      | ❌       |
| `WORKER_QUEUE_LOW_PRIORITY`          | worker      | ❌       |
| `WORKER_TASK_RETENTION_HOURS`        | worker      | ❌       |
| `CRON_EXPIRY_CHECK_SCHEDULE`         | worker      | ❌       |
| `CRON_VAULT_ACCESS_SCHEDULE`         | worker      | ❌       |
| `CRON_PURGE_SCHEDULE`                | worker      | ❌       |
| `CRON_DIGEST_SCHEDULE`               | worker      | ❌       |
| `CRON_USAGE_REFRESH_SCHEDULE`        | worker      | ❌       |
| `RATE_LIMIT_FREE_RPM`                | api         | ❌       |
| `RATE_LIMIT_PRO_RPM`                 | api         | ❌       |
| `RATE_LIMIT_AUTH_RPM`                | api         | ❌       |
| `LOGIN_MAX_FAILED_ATTEMPTS`          | api         | ❌       |
| `LOGIN_LOCKOUT_MINUTES`              | api         | ❌       |
| `RATE_LIMIT_WS_FREE`                 | api         | ❌       |
| `RATE_LIMIT_WS_PRO`                  | api         | ❌       |
| `TOTP_ISSUER`                        | api         | ❌       |
| `TOTP_BACKUP_CODE_COUNT`             | api         | ❌       |
| `FEATURE_GOOGLE_OAUTH`               | api         | ❌       |
| `FEATURE_GITHUB_OAUTH`               | api         | ❌       |
| `FEATURE_MAGIC_LINK`                 | api         | ❌       |
| `FEATURE_2FA_TOTP`                   | api         | ❌       |
| `FEATURE_2FA_EMAIL_OTP`              | api         | ❌       |
| `FEATURE_CROSS_ORG_SHARE`            | api         | ❌       |
| `NEXT_PUBLIC_API_URL`                | web         | ✅       |
| `API_URL_INTERNAL`                   | web         | ❌       |
| `GOOGLE_CLIENT_ID`                   | web         | ✅\*     |
| `GOOGLE_REDIRECT_URL`                | web         | ✅\*     |
| `GITHUB_CLIENT_ID`                   | web         | ✅\*     |
| `GITHUB_REDIRECT_URL`                | web         | ✅\*     |
| `NEXT_PUBLIC_WS_URL`                 | web         | ✅       |
| `NEXT_PUBLIC_APP_NAME`               | web         | ❌       |
| `NEXT_PUBLIC_APP_URL`                | web         | ✅       |
| `NEXT_PUBLIC_ENABLE_GOOGLE_OAUTH`    | web         | ❌       |
| `NEXT_PUBLIC_ENABLE_GITHUB_OAUTH`    | web         | ❌       |
| `NEXT_PUBLIC_ENABLE_MAGIC_LINK`      | web         | ❌       |

\*Required only when the corresponding feature flag is enabled.

---

## 6. .env.example (API)

Refer to [apps/api/.env.example](../apps/api/.env.example) for the required environment variables. Developers copy it to `apps/api/.env` and fill in real values.

---

## 7. .env.local.example (Web)

Refer to [apps/web/.env.local.example](../apps/web/.env.local.example) for the required environment variables. Developers copy it to `apps/web/.env.local`.

---

## 8. Security Rules

Follow these rules without exception:

**Never commit secrets.**
Both `.env` and `.env.local` are gitignored. Only `.env.example` and `.env.local.example` (containing no real values) are committed.

**Never log environment variables.**
The config loader must not log any variable values on startup — not even partially. Log only that config was loaded successfully.

**`VAULT_MASTER_KEY` is critical infrastructure.**
Treat it like a database root password. In any non-local environment, load it from a secrets manager (AWS Secrets Manager, HashiCorp Vault) rather than a flat `.env` file. Losing this key means losing all encrypted secrets — there is no recovery path in v1.

**`NEXT_PUBLIC_` variables are public.**
Anything prefixed with `NEXT_PUBLIC_` is embedded in the JavaScript bundle served to browsers. Never put API keys, secrets, or private URLs in `NEXT_PUBLIC_` variables.

**OAuth client secrets never go in the web app.**
`GOOGLE_CLIENT_SECRET` and `GITHUB_CLIENT_SECRET` belong only in `apps/api/.env`. The Next.js app only needs the client ID (to initiate the redirect) — never the secret.

**JWT private key is API-only.**
`JWT_PRIVATE_KEY` is only needed by the API server to sign tokens. The worker only verifies tokens and only needs `JWT_PUBLIC_KEY`. Do not put the private key in `apps/web`.

**Rotate on suspected exposure.**
If `VAULT_MASTER_KEY`, `JWT_PRIVATE_KEY`, or any OAuth client secret is suspected to be exposed: rotate immediately, invalidate all active sessions (purge `refresh_tokens` table), and audit the audit log for anomalous activity.

---

_End of Document — Vaultly ENV_VARS.md v1.0_
