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
   - 3.11a [Signup](#311a-signup-adr-056)
   - 3.12 [TOTP / 2FA](#312-totp--2fa)
   - 3.13 [Feature Flags](#313-feature-flags)
4. [Web (Next.js) Variables](#4-web-nextjs-variables)
   - 4.1 [API Connection](#41-api-connection)
   - 4.2 [OAuth (Client-side)](#42-oauth-client-side)
   - 4.3 [App Config](#43-app-config)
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
| `REDIS_URL`         | `string` | Yes      | —       | Redis connection URL. Example: `redis://localhost:6379/0`. The API connects and pings it at startup and `/readyz` checks it. It backs the rate limiters and sign-in lockouts (ADR-026, ADR-027), the asynq job queue (emails, exports), share-link unlocks, two-factor challenges and live updates' pub/sub (ADR-077). DB 15 is reserved for the E2E suite. |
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
| `VAULT_MASTER_KEY` | `string` | Yes*     | —       | 32-byte (256-bit) AES master key, hex-encoded (64 hex characters): **key 1**. The application exits on startup if it's malformed. Used for AES-256-GCM encryption of all secret values. **Never commit this value. Never log it.** Generate with: `openssl rand -hex 32`. |
| `VAULT_MASTER_KEYS` | `string` | No     | —       | More master keys, as `id:hex` pairs separated by commas (ids 1–9999), for rotation (Slice 6.4, ADR-058). Key 1 may repeat `VAULT_MASTER_KEY` but not differ from it; a key may not appear under two ids. |
| `VAULT_MASTER_KEY_ID` | `int` | With `VAULT_MASTER_KEYS` | `1` | The id of the key that seals new values. Every configured key still opens what it sealed. |

\* At least one key is required: `VAULT_MASTER_KEY`, or `VAULT_MASTER_KEYS` once key 1 is retired.

> **Critical:** This is the most sensitive variable in the entire system. Losing it means losing access to all encrypted secrets. To rotate it, add a key and run `migrate rotate-keys` (`SECURITY.md` §2.2a). Store it in a secrets manager (e.g. AWS Secrets Manager, HashiCorp Vault) in any non-local environment.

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

Sign in with Google (Slice 4.6, ADR-053). On when `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` are both set; the web app asks the API (`GET /auth/oauth/providers`) whether to show the button, so there's nothing to set on the web side.

| Variable               | Type     | Required | Default                                                   | Description                                                                                                                                  |
| ---------------------- | -------- | -------- | --------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GOOGLE_CLIENT_ID`     | `string` | No\*     | —                                                         | Google OAuth 2.0 client ID from Google Cloud Console.                                                                                        |
| `GOOGLE_CLIENT_SECRET` | `string` | No\*     | —                                                         | Google OAuth 2.0 client secret.                                                                                                              |
| `GOOGLE_REDIRECT_URL`  | `string` | No       | `http://localhost:8080/api/v1/auth/oauth/google/callback` | The API's callback, registered in Google Cloud Console exactly. Must end in `/api/v1/auth/oauth/google/callback`; https outside development. |
| `GOOGLE_ISSUER_URL`    | `string` | No       | `https://accounts.google.com`                             | Development only: points sign-in at another OpenID provider (the E2E suite's `cmd/fakeoidc`). Refused outside `APP_ENV=development`.        |

> \*Set both, or neither: one without the other fails startup.

---

### 3.7 GitHub OAuth

Sign in with GitHub (Slice 4.7, ADR-054), an OAuth App. On when `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` are both set; as for Google, the web app asks the API whether to show the button.

| Variable               | Type     | Required | Default                                                   | Description                                                                                                                                  |
| ---------------------- | -------- | -------- | --------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GITHUB_CLIENT_ID`     | `string` | No\*     | —                                                         | GitHub OAuth App client ID from GitHub Developer Settings.                                                                                   |
| `GITHUB_CLIENT_SECRET` | `string` | No\*     | —                                                         | GitHub OAuth App client secret.                                                                                                              |
| `GITHUB_REDIRECT_URL`  | `string` | No       | `http://localhost:8080/api/v1/auth/oauth/github/callback` | The API's callback, registered on the OAuth App exactly. Must end in `/api/v1/auth/oauth/github/callback`; https outside development.        |
| `GITHUB_URL`           | `string` | No       | `https://github.com`                                      | Development only: GitHub's web origin (authorization and token exchange), pointed at the E2E suite's `cmd/fakegithub`.                       |
| `GITHUB_API_URL`       | `string` | No       | `https://api.github.com`                                  | Development only: GitHub's REST API, likewise.                                                                                               |

> \*Set both, or neither: one without the other fails startup.

#### Single sign-on (Slice 9.4, ADR-072)

Sign in with any OpenID Connect provider: Keycloak, Authentik, Okta, Entra ID and others. On when `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET` are all set; the provider is found through its discovery document (`<issuer>/.well-known/openid-configuration`). The same rules as Google apply: PKCE, state, nonce, the ID token checked, no linking by email alone, and the sign-up mode.

| Variable             | Type     | Required | Default                                                 | Description |
| -------------------- | -------- | -------- | ------------------------------------------------------- | ----------- |
| `OIDC_ISSUER_URL`    | `string` | No\*\*   | —                                                       | The provider's issuer, exactly as its discovery document gives it, e.g. `https://sso.example.com/realms/acme`. https (http only in development); no query or fragment. |
| `OIDC_CLIENT_ID`     | `string` | No\*\*   | —                                                       | The client registered for Vaultly at the provider. |
| `OIDC_CLIENT_SECRET` | `string` | No\*\*   | —                                                       | Its secret (a confidential client). |
| `OIDC_DISPLAY_NAME`  | `string` | No       | `single sign-on`                                        | The name on its button, "Continue with …": 1–40 printable characters. |
| `OIDC_REDIRECT_URL`  | `string` | No       | `http://localhost:8080/api/v1/auth/oauth/oidc/callback` | The API's callback, registered at the provider exactly. Must end in `/api/v1/auth/oauth/oidc/callback`; https outside development. |
| `OIDC_TRUST_EMAIL`   | `bool`   | No       | `false`                                                 | Accept an email when the ID token has no `email_verified` claim at all (Entra ID sends none). Only for a provider that vouches for every address it issues. A `false` claim is refused regardless. |
| `SSO_REQUIRED`       | `bool`   | No       | `false`                                                 | New accounts come through the provider (the instance's first excepted), an account linked to it signs in only through it, and one not linked yet is asked to link first. Instance admins keep their password. Needs the provider set up. |

> \*\*Set all three, or none: anything between fails startup.

---

### 3.8 Email (ADR-040, ADR-056)

The API queues emails; the worker sends them with `MAIL_DRIVER`: any SMTP server, or Resend. Email is required: registration, invitations and email sign-in codes send mail.

| Variable                       | Type     | Required | Default   | Description                                                                                                                   |
| ------------------------------ | -------- | -------- | --------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `APP_WEB_URL`                  | `string` | No       | `http://localhost:3000` | Origin of the web app, no path. Links in emails open pages here. Must be `https` outside development. Example: `https://app.vaultly.com`. |
| `MAIL_DRIVER`                  | `string` | No       | `smtp`    | `smtp` (any SMTP server; Mailpit in local development) or `resend`. |
| `SMTP_ADDR`                    | `string` | No       | `localhost:1025` | `host:port` of the SMTP server when `MAIL_DRIVER=smtp`. Local Mailpit (`docker compose up -d mailpit`) listens on `:1025`, inbox UI on `:8025`. Typical: `smtp.example.com:587` (STARTTLS) or `:465` (TLS). |
| `SMTP_TLS`                     | `string` | No       | `none` in development, else `starttls` | `starttls` (upgrade the connection; a server that doesn't offer STARTTLS is an error, never a plaintext fallback), `tls` (TLS from the first byte, usually port 465) or `none`. The server's certificate is verified. |
| `SMTP_USERNAME`                | `string` | No       | —         | SMTP username for AUTH PLAIN, set together with `SMTP_PASSWORD`. Credentials are only sent over TLS (or to localhost). |
| `SMTP_PASSWORD`                | `string` | No       | —         | SMTP password. Secret. |
| `SMTP_ALLOW_INSECURE`          | `bool`   | No       | `false`   | Allows `SMTP_TLS=none` outside development, for a relay on a private network. Emails carry sign-in codes and reset links: leave it off unless the network is trusted. |
| `RESEND_API_KEY`               | `string` | Yes\*    | —         | Resend API key. Obtain from resend.com/api-keys. \*Required by the worker when `MAIL_DRIVER=resend`; the API never needs it.  |
| `EMAIL_FROM_ADDRESS`           | `string` | No       | `no-reply@vaultly.localhost` | The `From` address for all outgoing emails: a bare address, no display name. Outside development it must be a real address (with Resend, a sender verified in your account); the default is refused. Example: `noreply@vaultly.com`. |
| `EMAIL_FROM_NAME`              | `string` | No       | `Vaultly` | Display name shown alongside the from address. Example: `Vaultly Security`.                                                   |
| `EMAIL_MAGIC_LINK_TTL_MINUTES` | `int`    | No       | `15`      | Expiry window for magic link tokens in minutes.                                                                               |
| `EMAIL_OTP_TTL_MINUTES`        | `int`    | No       | `10`      | Expiry window for email OTP codes in minutes.                                                                                 |
| `EMAIL_OTP_MAX_ATTEMPTS`       | `int`    | No       | `5`       | Maximum failed OTP verification attempts before a 15-minute lockout.                                                          |
| `EMAIL_INVITE_TTL_HOURS`       | `int`    | No       | `48`      | Expiry window for workspace invite links in hours.                                                                            |

---

### 3.9 Vault Exports (Slice 6.6, ADR-060)

Exports are built by the worker and downloaded through the API (local storage) or straight from the bucket (S3). Files are deleted 7 days after the request; download links last an hour. Both are fixed.

| Variable                  | Type     | Required        | Default          | Description |
| ------------------------- | -------- | --------------- | ---------------- | ----------- |
| `EXPORT_STORAGE`          | `string` | No              | `local`          | `local`: files in `EXPORT_DIR`, served by the API through signed links. `s3`: any S3-compatible bucket, downloaded through presigned URLs. |
| `EXPORT_DIR`              | `string` | With `local`    | `./data/exports` | A directory the API and the worker share (the Compose stack's `exports` volume, `/var/lib/vaultly/exports`). Files are written `0600`. |
| `AWS_S3_BUCKET`           | `string` | With `s3`       | —                | The bucket. Give its credentials only `s3:PutObject`, `s3:GetObject` and `s3:DeleteObject` on it, and keep it private. |
| `AWS_REGION`              | `string` | With `s3`       | —                | The bucket's region (any value the service accepts, e.g. `us-east-1`, for most S3-compatible services). |
| `AWS_ACCESS_KEY_ID`       | `string` | With `s3`       | —                | Access key for the bucket. |
| `AWS_SECRET_ACCESS_KEY`   | `string` | With `s3`       | —                | Its secret. |
| `AWS_S3_ENDPOINT`         | `string` | No              | —                | A non-AWS service's URL (MinIO, Cloudflare R2, Backblaze B2, SeaweedFS…). https outside development: browsers download from it. |
| `AWS_S3_FORCE_PATH_STYLE` | `bool`   | No              | `false`          | Path-style URLs (`endpoint/bucket/key`), which most self-hosted S3 servers need. |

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
| `CRON_PURGE_SCHEDULE`            | `string` | No       | `0 2 * * *`   | Cron expression (UTC) for the nightly purge: expired auth tokens (refresh, access-token denylist, password-reset, email-verification; ADR-029) share links that ended over 30 days ago (ADR-036), notifications over 90 days old (Slice 10.1, ADR-073), webhook deliveries over 30 days old (Slice 10.2, ADR-074), audit entries older than `AUDIT_RETENTION_DAYS` if it's set (Slice 10.4, ADR-076), and secrets in the trash longer than `TRASH_RETENTION_DAYS` (Slice 6.5, ADR-059). |
| `CRON_DIGEST_SCHEDULE`           | `string` | No       | `0 8 * * 1`   | Cron expression for the weekly team digest email (Monday 08:00 UTC by default).                            |
| `TRASH_RETENTION_DAYS`           | `int`    | No       | `30`          | Days a secret stays in the trash, restorable, before the nightly purge deletes it for good with its versions and share links (Slice 6.5). 1–3650; the database function refuses under a day. |
| `AUDIT_RETENTION_DAYS`           | `int`    | No       | `0`           | Days audit entries are kept before the nightly purge deletes them for good; `0` keeps them forever (Slice 10.4, ADR-076). Otherwise 30–36500; the database function refuses under 30. Doesn't touch the instance audit log. |
| `AUDIT_STREAM_URL`               | `string` | No       | —             | Where the worker sends every audit entry (Slice 10.4, ADR-076): `https://…` or `http://…` gets JSON lines by `POST`, `syslog+tls://host[:6514]` gets RFC 5424 messages over TLS. Empty: nowhere. Use `http://` only inside a network you trust. |
| `AUDIT_STREAM_HEADER`            | `string` | No       | —             | One header sent with each HTTP request, e.g. `Authorization: Splunk <token>`. |
| `AUDIT_STREAM_CA_FILE`           | `string` | No       | —             | PEM file with the CA that signed the collector's certificate, instead of the system's CAs. Read when the worker starts, which fails if it can't be. |
| `WEBHOOK_ALLOWED_NETWORKS`       | `string` | No       | —             | Networks or addresses webhooks may reach besides the public internet, comma-separated, e.g. `10.0.0.0/8,192.168.1.20`; `http://` URLs work only to these (Slice 10.2, ADR-074). Read by the API and the worker. Every workspace's owner and admins can then send requests there and see the start of the responses, so list only what they may reach. Startup fails if it doesn't parse. |
| `WORKER_HEALTH_ADDR`             | `string` | No       | `127.0.0.1:8081` | Where the worker answers `GET /healthz`: 200 when it reaches Postgres and Redis, 503 otherwise (Slice 6.3). `worker healthcheck` probes it; the container image's health check runs that. Port `0` picks a free port (the E2E suite). |

> **Read today (ADR-029, ADR-034):** `WORKER_CONCURRENCY`, the three `WORKER_QUEUE_*_PRIORITY` weights, `WORKER_TASK_RETENTION_HOURS`, `CRON_PURGE_SCHEDULE`, `CRON_EXPIRY_CHECK_SCHEDULE` (the daily secret expiry job), `CRON_VAULT_ACCESS_SCHEDULE` (the grant expiry job, ADR-046), `TRASH_RETENTION_DAYS`, `AUDIT_RETENTION_DAYS`, `AUDIT_STREAM_*`, `WEBHOOK_ALLOWED_NETWORKS` and `WORKER_HEALTH_ADDR`. The other `CRON_*` schedules are read when their jobs exist.

> **Queue names used in code:** `critical`, `default`, `low`. All three must exist in the asynq server config or tasks will not be processed.

---

### 3.9b Backups (Slice 11.2, ADR-079)

Read by `migrate backup` and `migrate restore` only, never by the API or the worker. They also read `DATABASE_URL` (the owner's), `EXPORT_STORAGE` and `EXPORT_DIR`; `restore` needs `APP_DB_PASSWORD` and the master key settings too.

| Variable | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `BACKUP_PASSPHRASE` | `string` | One of these | — | Encrypts and opens backups. At least 16 characters, and not a master key or a database password. |
| `BACKUP_RECIPIENT` | `string` | One of these | — | Encrypts backups for one or more age public keys (`age1pq1...`, separated by commas) instead. `migrate backup-key` makes a pair. Setting both stops `backup`. |
| `BACKUP_IDENTITY` | `string` | To restore those | — | The private key (`AGE-SECRET-KEY-PQ-1...`). Keep it off the host; pass it to the one `restore` command. |

---

### 3.10a Metrics & Tracing (Slice 11.1, ADR-078)

| Variable | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `API_METRICS_ADDR` | `string` | No | — | Where the API answers `GET /metrics` for Prometheus, e.g. `127.0.0.1:9464` or `:9464`. Empty: nowhere. Nobody signs in to read them, so never an address the internet reaches. |
| `WORKER_METRICS_ADDR` | `string` | No | — | The same for the worker. On one machine, give the two different ports. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `string` | No | — | An OpenTelemetry collector's OTLP/HTTP address, e.g. `http://otel-collector:4318`. Setting it (or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, or `OTEL_TRACES_EXPORTER=otlp`) turns traces on, in the API and the worker. |
| `OTEL_*` | `string` | No | — | The standard variables for the OTLP exporter, the sampler, batching and the resource are read too: `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_TRACES_SAMPLER`, `OTEL_TRACES_SAMPLER_ARG`, `OTEL_SERVICE_NAME` (default `vaultly-api`, `vaultly-worker`), `OTEL_RESOURCE_ATTRIBUTES` and so on. `OTEL_SDK_DISABLED=true` or `OTEL_TRACES_EXPORTER=none` turns traces off. Only OTLP over `http/protobuf` is supported; startup fails on another exporter or protocol, or an endpoint that isn't an `http(s)://` URL. The Compose stack passes on `OTEL_EXPORTER_OTLP_ENDPOINT`, `_TRACES_ENDPOINT`, `_PROTOCOL` and `_HEADERS`, `OTEL_TRACES_EXPORTER`, `OTEL_TRACES_SAMPLER` and `_ARG`, `OTEL_RESOURCE_ATTRIBUTES` and `OTEL_SDK_DISABLED`; add others in a `docker-compose.override.yml`. |

---

### 3.11 Rate Limiting

| Variable              | Type  | Required | Default | Description                                                                                                     |
| --------------------- | ----- | -------- | ------- | --------------------------------------------------------------------------------------------------------------- |
| `RATE_LIMIT_USER_RPM` | `int` | No       | `300`   | Requests per minute allowed per user on authenticated endpoints, counted in Redis (ADR-028). The same for everyone: there are no plans (ADR-056). Must be at least 1. |
| `RATE_LIMIT_FREE_RPM` | `int` | No       | —       | **Deprecated**, read for one release: the old name of `RATE_LIMIT_USER_RPM`. Used, with a warning at startup, only when `RATE_LIMIT_USER_RPM` isn't set; ignored (with a warning) when it is. |
| `RATE_LIMIT_TOKEN_RPM` | `int` | No       | `600`   | Requests per minute allowed per service account token on the routes tokens may use, counted in Redis apart from people's budget (Slice 8.1, ADR-065). Refused tokens count against `RATE_LIMIT_TOKEN_FAIL_RPM` instead. Must be at least 1. |
| `RATE_LIMIT_TOKEN_FAIL_RPM` | `int` | No       | `120`   | Refused service tokens (bad, revoked or expired) allowed per client IP per minute (Slice 8.1, ADR-065). Over it, every token from that IP gets 429 before any lookup until the minute ends, including working ones, so a job retrying a rotated token can hold up others behind the same IP. Must be at least 1. |
| `RATE_LIMIT_AUTH_RPM` | `int` | No       | `10`    | Requests per minute allowed per client IP, shared across the unauthenticated auth endpoints (login, register, password-reset request/confirm, email-verification request, verify-email). Counted in Redis (ADR-026). Must be at least 1. |
| `LOGIN_MAX_FAILED_ATTEMPTS` | `int` | No | `5` | Failed sign-ins for one email before it is locked (ADR-027). Counted in Redis, keyed by a hash of the normalized email; unknown emails lock the same way. Must be at least 1. |
| `LOGIN_LOCKOUT_MINUTES` | `int` | No | `15` | How long a locked email stays locked, from its last failed attempt. A successful sign-in clears the count. Must be at least 1. |
| `RATE_LIMIT_WS_CONNECTIONS` | `int` | No | `10` | Live-update streams (`GET /events`, server-sent events) each user may have open at once, across API instances (Slice 10.5, ADR-077). A visible browser tab holds one; over the limit a tab polls instead. The name is from the WebSockets first planned. Must be at least 1. |

---

### 3.11a Signup (ADR-056)

Who may create an account, by password or Google/GitHub. On an instance with no accounts yet, the first registration is always admitted, whatever the mode, so a closed instance can be set up: create the first account before exposing the instance publicly.

| Variable                 | Type     | Required | Default | Description |
| ------------------------ | -------- | -------- | ------- | ----------- |
| `SIGNUP_MODE`            | `string` | No       | `open`  | `open` (anyone), `invite` (only an email with a pending workspace invitation) or `closed` (nobody). Existing accounts sign in whatever the mode. |
| `SIGNUP_ALLOWED_DOMAINS` | `string` | No       | —       | Comma-separated email domains that may sign up, e.g. `example.com,example.org`; exact matches, so list subdomains too. Applies in every mode, including to the first account. Empty: any domain. |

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
| `FEATURE_MAGIC_LINK`      | `bool` | No       | `true`  | Enable magic link (passwordless email) auth.                                                                                                                     |
| `FEATURE_2FA_TOTP`        | `bool` | No       | `true`  | Enable TOTP 2FA setup and verification.                                                                                                                          |
| `FEATURE_2FA_EMAIL_OTP`   | `bool` | No       | `true`  | Enable email OTP as a 2FA method and TOTP fallback.                                                                                                              |
| `FEATURE_CROSS_ORG_SHARE` | `bool` | No       | `true`  | Enable cross-org share link generation. When `false`, the share link creation endpoint returns `501`.                                                            |

---

## 4. Web (Next.js) Variables

### 4.1 API Connection

| Variable              | Type     | Required | Default               | Visible in browser | Description                                                                                                                                                                                                                         |
| --------------------- | -------- | -------- | --------------------- | ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `NEXT_PUBLIC_API_URL` | `string` | No       | `http://localhost:8080/api/v1` | **Yes** (build time) | Base URL of the Go API, used by client components for Axios requests. The container image builds with `/api/v1`: the browser calls the API on its own origin through the reverse proxy, so one image serves any domain (Slice 6.3). Set it only for development or a build whose API lives on another origin. |
| `API_URL_INTERNAL`    | `string` | No       | `NEXT_PUBLIC_API_URL` | No                 | Internal URL of the Go API used by server components and middleware (useful when running in Docker where `localhost` doesn't resolve correctly). Example: `http://api:8080/api/v1`. Falls back to `NEXT_PUBLIC_API_URL` if not set. |

---

### 4.2 OAuth (Client-side)

None. "Continue with Google" is a link to the API (`NEXT_PUBLIC_API_URL`), which runs the whole flow and redirects back to the web app (`APP_WEB_URL`); the button shows when the API says Google is on (ADR-053).

---

### 4.3 App Config

| Variable                          | Type     | Required | Default   | Visible in browser | Description                                                                                                                             |
| --------------------------------- | -------- | -------- | --------- | ------------------ | --------------------------------------------------------------------------------------------------------------------------------------- |
| `NEXT_PUBLIC_APP_NAME`            | `string` | No       | `Vaultly` | **Yes**            | Application name used in page titles, email previews, and UI copy.                                                                      |
| `NEXT_PUBLIC_APP_URL`             | `string` | Yes      | —         | **Yes**            | Publicly reachable URL of the Next.js app. Used for constructing share link preview URLs and OG tags. Example: `http://localhost:3000`. |
| `NEXT_PUBLIC_ENABLE_MAGIC_LINK`   | `bool`   | No       | `true`    | **Yes**            | Controls whether the magic link tab is shown on the login page.                                                                         |
| `APP_WEB_URL`                     | `string` | No       | `http://localhost:3000` | No (server) | The instance's public URL (the variable the API uses for links in emails). Read when the server runs; robots.txt and the sitemap use it. |
| `SOURCE_URL`                      | `string` | No       | this repository | No (server)  | Where the app's "Source code" links point (AGPL §13, ADR-056). Read when the server runs, not at build time. An operator running a changed Vaultly sets it to their source. Must be an http(s) URL; anything else falls back to the default. |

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
| `VAULT_MASTER_KEY`                   | api, worker | ✅*      |
| `VAULT_MASTER_KEYS`                  | api, worker | ❌       |
| `VAULT_MASTER_KEY_ID`                | api, worker | ❌       |
| `ARGON2_MEMORY_KIB`                  | api         | ❌       |
| `ARGON2_ITERATIONS`                  | api         | ❌       |
| `ARGON2_PARALLELISM`                 | api         | ❌       |
| `GOOGLE_CLIENT_ID`                   | api         | ❌       |
| `GOOGLE_CLIENT_SECRET`               | api         | ❌       |
| `GOOGLE_REDIRECT_URL`                | api         | ❌       |
| `GOOGLE_ISSUER_URL`                  | api         | ❌       |
| `GITHUB_CLIENT_ID`                   | api         | ❌       |
| `GITHUB_CLIENT_SECRET`               | api         | ❌       |
| `GITHUB_REDIRECT_URL`                | api         | ❌       |
| `GITHUB_URL`                         | api         | ❌       |
| `GITHUB_API_URL`                     | api         | ❌       |
| `OIDC_ISSUER_URL`                    | api         | ❌       |
| `OIDC_CLIENT_ID`                     | api         | ❌       |
| `OIDC_CLIENT_SECRET`                 | api         | ❌       |
| `OIDC_DISPLAY_NAME`                  | api         | ❌       |
| `OIDC_REDIRECT_URL`                  | api         | ❌       |
| `OIDC_TRUST_EMAIL`                   | api         | ❌       |
| `SSO_REQUIRED`                       | api         | ❌       |
| `APP_WEB_URL`                        | api         | ❌       |
| `MAIL_DRIVER`                        | worker      | ❌       |
| `SMTP_ADDR`                          | worker      | ❌       |
| `SMTP_TLS`                           | worker      | ❌       |
| `SMTP_USERNAME`                      | worker      | ❌       |
| `SMTP_PASSWORD`                      | worker      | ❌       |
| `SMTP_ALLOW_INSECURE`                | api, worker | ❌       |
| `SIGNUP_MODE`                        | api         | ❌       |
| `SIGNUP_ALLOWED_DOMAINS`             | api         | ❌       |
| `RESEND_API_KEY`                     | worker      | ✅\*     |
| `EMAIL_FROM_ADDRESS`                 | worker      | ❌       |
| `EMAIL_FROM_NAME`                    | worker      | ❌       |
| `EMAIL_MAGIC_LINK_TTL_MINUTES`       | api         | ❌       |
| `EMAIL_OTP_TTL_MINUTES`              | api         | ❌       |
| `EMAIL_OTP_MAX_ATTEMPTS`             | api         | ❌       |
| `EMAIL_INVITE_TTL_HOURS`             | api         | ❌       |
| `EXPORT_STORAGE`                     | api, worker | ❌       |
| `EXPORT_DIR`                         | api, worker | ❌*      |
| `BACKUP_PASSPHRASE`                  | migrate     | ❌*      |
| `BACKUP_RECIPIENT`                   | migrate     | ❌*      |
| `BACKUP_IDENTITY`                    | migrate     | ❌*      |
| `AWS_ACCESS_KEY_ID`                  | api, worker | ❌*      |
| `AWS_SECRET_ACCESS_KEY`              | api, worker | ❌*      |
| `AWS_REGION`                         | api, worker | ❌*      |
| `AWS_S3_BUCKET`                      | api, worker | ❌*      |
| `AWS_S3_ENDPOINT`                    | api, worker | ❌       |
| `AWS_S3_FORCE_PATH_STYLE`            | api, worker | ❌       |
| `WORKER_CONCURRENCY`                 | worker      | ❌       |
| `WORKER_QUEUE_DEFAULT_PRIORITY`      | worker      | ❌       |
| `WORKER_QUEUE_CRITICAL_PRIORITY`     | worker      | ❌       |
| `WORKER_QUEUE_LOW_PRIORITY`          | worker      | ❌       |
| `WORKER_TASK_RETENTION_HOURS`        | worker      | ❌       |
| `CRON_EXPIRY_CHECK_SCHEDULE`         | worker      | ❌       |
| `CRON_VAULT_ACCESS_SCHEDULE`         | worker      | ❌       |
| `CRON_PURGE_SCHEDULE`                | worker      | ❌       |
| `TRASH_RETENTION_DAYS`               | worker      | ❌       |
| `AUDIT_RETENTION_DAYS`               | api, worker | ❌       |
| `AUDIT_STREAM_URL`                   | api, worker | ❌       |
| `AUDIT_STREAM_HEADER`                | worker      | ❌       |
| `AUDIT_STREAM_CA_FILE`               | worker      | ❌       |
| `WEBHOOK_ALLOWED_NETWORKS`           | api, worker | ❌       |
| `CRON_DIGEST_SCHEDULE`               | worker      | ❌       |
| `RATE_LIMIT_USER_RPM`                | api         | ❌       |
| `RATE_LIMIT_FREE_RPM` (deprecated)   | api, worker | ❌       |
| `RATE_LIMIT_AUTH_RPM`                | api         | ❌       |
| `RATE_LIMIT_TOKEN_RPM`               | api         | ❌       |
| `RATE_LIMIT_TOKEN_FAIL_RPM`          | api         | ❌       |
| `LOGIN_MAX_FAILED_ATTEMPTS`          | api         | ❌       |
| `LOGIN_LOCKOUT_MINUTES`              | api         | ❌       |
| `RATE_LIMIT_WS_CONNECTIONS`          | api         | ❌       |
| `TOTP_ISSUER`                        | api         | ❌       |
| `TOTP_BACKUP_CODE_COUNT`             | api         | ❌       |
| `FEATURE_MAGIC_LINK`                 | api         | ❌       |
| `FEATURE_2FA_TOTP`                   | api         | ❌       |
| `FEATURE_2FA_EMAIL_OTP`              | api         | ❌       |
| `FEATURE_CROSS_ORG_SHARE`            | api         | ❌       |
| `WORKER_HEALTH_ADDR`                 | worker      | ❌       |
| `API_METRICS_ADDR`                   | api         | ❌       |
| `WORKER_METRICS_ADDR`                | worker      | ❌       |
| `OTEL_*`                             | api, worker | ❌       |
| `NEXT_PUBLIC_API_URL`                | web         | ❌       |
| `APP_WEB_URL`                        | web         | ❌       |
| `API_URL_INTERNAL`                   | web         | ❌       |
| `NEXT_PUBLIC_APP_NAME`               | web         | ❌       |
| `NEXT_PUBLIC_APP_URL`                | web         | ✅       |
| `SOURCE_URL`                         | web         | ❌       |
| `NEXT_PUBLIC_ENABLE_MAGIC_LINK`      | web         | ❌       |

\*Required only when the corresponding feature flag is enabled.

---

## 5a. The self-hosted stack (`deploy/.env`)

The Compose stack in `deploy/` (Slice 6.3) is configured by one file, `deploy/.env`; `deploy/.env.example` documents it and `deploy/init-env.sh DOMAIN` writes it with new secrets. The compose file builds each service's variables from it, so the API and worker never see the owner's database password. See [SELF_HOSTING.md](SELF_HOSTING.md).

| Variable | Description |
| --- | --- |
| `VAULTLY_DOMAIN` | The public domain. Caddy gets its certificate; the API's `APP_WEB_URL`, `APP_CORS_ORIGINS` and OAuth callback URLs derive from it. |
| `VAULTLY_URL` | Only when the site isn't `https://VAULTLY_DOMAIN` (another port): the full public URL. |
| `HTTP_PORT`, `HTTPS_PORT` | Host ports Caddy publishes (80, 443). |
| `POSTGRES_PASSWORD` | The database owner's password. Only Postgres and the `migrate` service get it. |
| `APP_DB_PASSWORD` | `vaultly_app`'s password, set by `migrate` (as a SCRAM verifier) on every start. At least 16 URL-safe characters, distinct from the owner's. |
| `REDIS_PASSWORD` | Redis's password. |
| `VAULT_MASTER_KEY`, `VAULT_MASTER_KEYS`, `VAULT_MASTER_KEY_ID` | Passed to the API, the worker and `migrate` (which uses them for `rotate-keys`). |
| `VAULTLY_VERSION`, `VAULTLY_IMAGE_PREFIX` | Which images to run (`vaultly-api:local` etc., built from the checkout, by default). |

The others (`JWT_*`, email, signup, OAuth client ids, `SOURCE_URL`, rate limits) are the variables above, passed through.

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
`GOOGLE_CLIENT_SECRET` and `GITHUB_CLIENT_SECRET` belong only in `apps/api/.env`. The Next.js app needs neither the secret nor the client ID: the API runs the OAuth flow (ADR-053).

**JWT private key is API-only.**
`JWT_PRIVATE_KEY` is only needed by the API server to sign tokens. The worker only verifies tokens and only needs `JWT_PUBLIC_KEY`. Do not put the private key in `apps/web`.

**Rotate on suspected exposure.**
If `VAULT_MASTER_KEY`, `JWT_PRIVATE_KEY`, or any OAuth client secret is suspected to be exposed: rotate immediately, invalidate all active sessions (purge `refresh_tokens` table), and audit the audit log for anomalous activity.

---

_End of Document — Vaultly ENV_VARS.md v1.0_
