# Vaultly — Product Requirements Document

**Version:** 1.0  
**Status:** Draft  
**Last Updated:** 2026-05-16  
**Author:** Engineering

---

## Table of Contents

1. [Overview](#1-overview)
2. [Goals & Non-Goals](#2-goals--non-goals)
3. [Users & Personas](#3-users--personas)
4. [Architecture Overview](#4-architecture-overview)
5. [Tech Stack](#5-tech-stack)
6. [Authentication & Authorization](#6-authentication--authorization)
7. [Multi-Tenancy & Workspaces](#7-multi-tenancy--workspaces)
8. [Secret Management](#8-secret-management)
9. [Access Request & Approval Workflow](#9-access-request--approval-workflow)
10. [Audit Log System](#10-audit-log-system)
11. [Real-Time Notifications (WebSockets)](#11-real-time-notifications-websockets)
12. [Email Notifications](#12-email-notifications)
13. [File Export & S3 Storage](#13-file-export--s3-storage)
14. [Subscription & Plan Limits](#14-subscription--plan-limits)
15. [Rate Limiting](#15-rate-limiting)
16. [Frontend Pages & Sections](#16-frontend-pages--sections)
17. [API Design Guidelines](#17-api-design-guidelines)
18. [Database Schema (Conceptual)](#18-database-schema-conceptual)
19. [Project Structure](#19-project-structure)
20. [Docker Compose Setup](#20-docker-compose-setup)
21. [Milestones & Build Order](#21-milestones--build-order)
22. [Out of Scope](#22-out-of-scope)

---

## 1. Overview

**Vaultly** is a secure, team-oriented credential and secret sharing SaaS platform. Teams store, share, and audit access to sensitive credentials — API keys, passwords, SSH keys, environment configs, and database credentials — organized by project vaults.

Secrets are encrypted at rest using AES-256-GCM at the application layer. Members request access to vault collections, admins approve with optional time-limited grants. Every interaction with a secret is immutably logged. Secrets carry custom expiry dates with automated rotation reminders.

Vaultly serves both **individual users** (personal vaults) and **organizations** (team workspaces with RBAC), with secrets shareable within an org or cross-org via secure one-time links.

---

## 2. Goals & Non-Goals

### Goals

- Provide a secure, auditable credential store for individuals and teams
- Enforce strict tenant isolation — zero data bleed between organizations
- Make secret lifecycle management (create, version, expire, delete) first-class
- Deliver a real-time experience for approval workflows and team activity
- Teach and demonstrate production-grade Go backend patterns

### Non-Goals (v1)

- Mobile app (web only)
- Secret injection into CI/CD pipelines (e.g. GitHub Actions integration)
- Self-hosted / on-premise deployment
- Hardware security module (HSM) or KMS-backed encryption
- Slack / Teams bot notifications
- Billing processing (Stripe UI placeholder only in v1 — no live payments)

---

## 3. Users & Personas

### 3.1 Roles (per workspace)

| Role       | Permissions                                                                        |
| ---------- | ---------------------------------------------------------------------------------- |
| **Owner**  | Full control — manage billing, delete org, assign admins                           |
| **Admin**  | Manage members, approve access requests, create/delete vaults                      |
| **Member** | Create secrets in assigned vaults, request access to others, view approved secrets |
| **Viewer** | Read-only access to explicitly granted vaults; cannot copy secrets (masked)        |

### 3.2 Personas

**Solo Developer (Personal Workspace)**  
Uses Vaultly to store personal API keys, SSH keys, and `.env` files. No team features needed but benefits from versioning, expiry reminders, and secure export.

**Engineering Team Lead (Org Admin)**  
Manages multiple project vaults, approves access requests from team members, reviews audit logs for compliance, and exports vault snapshots for backup.

**Junior Developer (Org Member)**  
Requests access to the production vault, reads credentials once approved, checks in `.env` files for the staging environment.

---

## 4. Architecture Overview

```
┌─────────────────────────────────────────────────────┐
│                   React Frontend                     │
│         (Vite + React + TailwindCSS + shadcn/ui)    │
└───────────────────────┬─────────────────────────────┘
                        │ HTTPS / WSS
┌───────────────────────▼─────────────────────────────┐
│               Go API Server (Gin)                    │
│  ┌─────────┐ ┌──────────┐ ┌────────┐ ┌──────────┐  │
│  │  Auth   │ │  Vaults  │ │Secrets │ │  Audit   │  │
│  │ Handler │ │ Handler  │ │Handler │ │  Handler │  │
│  └────┬────┘ └────┬─────┘ └───┬────┘ └────┬─────┘  │
│       └───────────┴───────────┴────────────┘        │
│                  Service Layer                       │
│                  Repository Layer                    │
└──────┬──────────────────────────────────┬───────────┘
       │                                  │
┌──────▼──────┐                  ┌────────▼────────┐
│  PostgreSQL │                  │      Redis       │
│  (primary)  │                  │  (cache + queue) │
└─────────────┘                  └────────┬────────┘
                                          │
                          ┌───────────────▼──────────────┐
                          │     Go Worker Service         │
                          │  (asynq consumer — separate   │
                          │   container)                  │
                          │  - Email dispatch             │
                          │  - Expiry reminders           │
                          │  - Auto-revoke access         │
                          │  - Permanent purge jobs       │
                          │  - Weekly digest              │
                          └──────────────────────────────┘
                                          │
                          ┌───────────────▼──────────────┐
                          │         AWS S3               │
                          │  - Vault ZIP exports         │
                          │  - .env file exports         │
                          │  - Per-secret downloads      │
                          └──────────────────────────────┘
```

**Two backend containers:**

- `api` — HTTP + WebSocket server
- `worker` — asynq job consumer (shares the same Go codebase, different entrypoint via `cmd/worker/main.go`)

---

## 5. Tech Stack

### Backend

| Layer                 | Package                            | Version |
| --------------------- | ---------------------------------- | ------- |
| Router & middleware   | `gin-gonic/gin`                    | v1      |
| Database driver       | `jackc/pgx/v5`                     | v5      |
| Type-safe SQL codegen | `sqlc-dev/sqlc`                    | latest  |
| DB migrations         | `golang-migrate/migrate`           | v4      |
| Background jobs       | `hibiken/asynq`                    | latest  |
| Cron scheduling       | `robfig/cron/v3`                   | v3      |
| JWT auth              | `golang-jwt/jwt/v5`                | v5      |
| 2FA TOTP              | `pquerna/otp`                      | latest  |
| Email                 | `resendlabs/resend-go`             | latest  |
| AWS S3                | `aws/aws-sdk-go-v2`                | v2      |
| Structured logging    | `uber-go/zap`                      | latest  |
| Config                | `spf13/viper`                      | latest  |
| Env loading           | `joho/godotenv`                    | latest  |
| Validation            | `go-playground/validator/v10`      | v10     |
| Testing               | `stretchr/testify`                 | latest  |
| Test containers       | `testcontainers/testcontainers-go` | latest  |
| Rate limiting         | `ulule/limiter/v3` (Redis store)   | v3      |
| UUID                  | `google/uuid`                      | latest  |
| Encryption            | `crypto/aes` + `crypto/cipher`     | stdlib  |

### Frontend

| Layer            | Tool                         |
| ---------------- | ---------------------------- |
| Framework        | React 18 + TypeScript        |
| Build tool       | Vite                         |
| Styling          | TailwindCSS + shadcn/ui      |
| State management | Zustand                      |
| Data fetching    | TanStack Query (React Query) |
| Routing          | React Router v6              |
| WebSocket client | Native browser WebSocket API |
| Forms            | React Hook Form + Zod        |
| HTTP client      | Axios                        |

### Infrastructure (local)

| Service    | Image                           |
| ---------- | ------------------------------- |
| API server | Custom Go image                 |
| Worker     | Custom Go image (same codebase) |
| PostgreSQL | `postgres:16-alpine`            |
| Redis      | `redis:7-alpine`                |

---

## 6. Authentication & Authorization

### 6.1 Auth Methods

| Method           | Notes                                                                 |
| ---------------- | --------------------------------------------------------------------- |
| Email + password | Bcrypt hashed (cost factor 12), email verification required           |
| Google OAuth 2.0 | `golang.org/x/oauth2` — redirect flow                                 |
| GitHub OAuth 2.0 | `golang.org/x/oauth2` — redirect flow                                 |
| Magic link       | Passwordless — time-limited signed token (15 min TTL) emailed to user |

### 6.2 Session Strategy

- **Access token:** JWT, 15-minute expiry, signed with RS256
- **Refresh token:** Opaque token stored in `refresh_tokens` table, 7-day expiry, rotated on use
- **Token storage (frontend):** Access token in memory; refresh token in `HttpOnly` cookie

### 6.3 Two-Factor Authentication (2FA)

- **TOTP** — Google Authenticator / Authy compatible via `pquerna/otp`. User scans QR code during setup. Backup codes (8 single-use codes) generated and shown once.
- **Email OTP** — 6-digit code, 10-minute TTL, rate-limited to 5 attempts. Fallback when TOTP device is unavailable.
- 2FA is **optional** on free plan, **enforced** for admins on Pro plan.

### 6.4 RBAC Enforcement

- Role is stored per `workspace_membership` row (not globally)
- Middleware resolves `workspace_id` from the request (path param or header), loads the calling user's role, and injects it into `context.Context`
- Permission checks happen in the service layer against the injected role — not in handlers

### 6.5 Invite Flow

- **Open signup** — anyone can register and create a new org
- **Joining an existing org** — via invite link only (admin generates a signed, time-limited invite token per email address)
- Invite tokens expire in 48 hours; single-use; tied to a specific email address

---

## 7. Multi-Tenancy & Workspaces

### 7.1 Tenant Isolation Strategy

- Every table that holds tenant data includes a `workspace_id` column
- All queries include `WHERE workspace_id = $1` — enforced at the repository layer
- `sqlc` query files are organized per domain; every query explicitly carries the workspace scope
- No shared sequences or auto-increment IDs across tenants — UUIDs throughout

### 7.2 Workspace Types

| Type             | Description                                                          |
| ---------------- | -------------------------------------------------------------------- |
| **Personal**     | Auto-created on signup. Single user. No invites. Always free plan.   |
| **Organization** | Created manually. Supports members, RBAC, invites. Free or Pro plan. |

### 7.3 Workspace Limits (see Section 14 for full plan table)

- A user can belong to multiple organizations
- A user has exactly one personal workspace
- Switching between workspaces is a frontend context switch; the API always requires `workspace_id`

### 7.4 Cross-Org Secret Sharing

- **Within org:** Standard vault membership model
- **Cross-org:** Admin generates a **secure share link** — a signed, time-limited (configurable: 1h / 24h / 7d), single-use or multi-use URL containing an encrypted secret snapshot
- The recipient does not need a Vaultly account to view a cross-org share link
- Share links can be revoked by the issuing admin at any time
- Every share link view is recorded in the audit log

---

## 8. Secret Management

### 8.1 Secret Types & Structured Fields

Each secret type has a defined schema. All value fields are individually AES-256-GCM encrypted before storage.

| Type                    | Fields                                                                           |
| ----------------------- | -------------------------------------------------------------------------------- |
| **Password**            | `label`, `username`, `password`, `url`, `notes`                                  |
| **API Key**             | `label`, `service`, `key`, `environment` (prod/staging/dev), `notes`             |
| **Environment File**    | `label`, `environment`, `content` (full `.env` file body)                        |
| **SSH Key**             | `label`, `private_key`, `public_key`, `passphrase`, `host`, `username`           |
| **Database Credential** | `label`, `host`, `port`, `database`, `username`, `password`, `ssl_mode`, `notes` |

Common metadata on all secrets: `tags[]`, `description`, `expires_at`, `environment_tag` (prod/staging/dev/other), `created_by`, `created_at`, `updated_at`, `deleted_at`.

### 8.2 Encryption Design

- **Algorithm:** AES-256-GCM (authenticated encryption)
- **Key source:** Master encryption key loaded from environment variable (`VAULT_MASTER_KEY`) — 32-byte hex string
- **Per-secret:** A unique random nonce (12 bytes) is generated per encryption operation; stored alongside the ciphertext
- **Storage format:** `base64(nonce + ciphertext)` stored as `TEXT` in PostgreSQL
- **What is encrypted:** All sensitive value fields (password, key, content, private_key, etc.) — metadata fields (label, tags, description) are stored plaintext for searchability
- **Key rotation:** Out of scope for v1 — documented as a future enhancement

### 8.3 Versioning

- Every save (create or update) automatically creates a new version row in `secret_versions`
- Versions are numbered sequentially (`v1`, `v2`, `v3` …)
- Users can tag any version with a named label (e.g. `"pre-rotation"`, `"backup-jan"`)
- Viewing or restoring an old version is logged in the audit log
- Versions are retained for **30 days** on free plan, **unlimited** on Pro

### 8.4 Expiry

- Each secret has an optional `expires_at` timestamp — set by the creator, editable by admins/members with write access
- No system default expiry — it is custom per secret
- **7 days before expiry:** Email notification sent to the secret's creator and vault admins
- **On expiry:** Secret is marked `status = expired`; value is still readable by authorized users but a banner is shown; access requests are blocked
- Expired secrets are not auto-deleted — they require manual action or the purge schedule

### 8.5 Soft Delete & Purge

- Deleting a secret sets `deleted_at` timestamp — secret moves to "Trash"
- Trash secrets are hidden from all normal views but appear in the Trash section
- **Restore:** Any admin can restore a trashed secret within the retention window
- **Permanent purge:** Runs as a scheduled background job — purges secrets where `deleted_at` is older than the plan's retention window:
  - Free plan: 7 days
  - Pro plan: 30 days
- Hard purge removes the row and all associated `secret_versions` rows

### 8.6 Vault Organization

- Secrets live inside **Vaults** (e.g. "Production", "Staging", "Internal Tools")
- Each vault belongs to one workspace
- Vault membership controls which members can see which secrets
- A secret always belongs to exactly one vault

---

## 9. Access Request & Approval Workflow

### 9.1 State Machine

```
[Member requests access]
         │
         ▼
      PENDING
         │
    ┌────┴────┐
    │         │
    ▼         ▼
APPROVED   REJECTED
    │
    ▼
 (optional TTL set)
    │
    ▼
 EXPIRED  ◄── auto-revoked by worker when TTL elapses
```

### 9.2 Rules

- Any member can request access to any vault in their org they don't currently have
- Only **Admins** and **Owners** can approve or reject requests
- On approval, admin optionally sets a **time-limited grant** (e.g. 4 hours, 1 day, 7 days, or permanent)
- Time-limited grants are auto-revoked by the worker service when TTL elapses
- Rejected requests include an optional reason message visible to the requester
- A member can submit a new request after rejection (no cooldown in v1)
- Cross-org share links bypass this workflow entirely — they are admin-issued directly

### 9.3 Notifications Triggered

- **On request submitted:** Real-time WebSocket push to all online admins + email to all admins
- **On approved/rejected:** Real-time WebSocket push to requester + email to requester

---

## 10. Audit Log System

### 10.1 Design

- Append-only table `audit_logs` — rows are **never updated or deleted**
- Every logged event captures: `workspace_id`, `actor_id`, `actor_email`, `action`, `resource_type`, `resource_id`, `resource_label`, `ip_address`, `user_agent`, `metadata` (JSONB), `created_at`
- Written synchronously within the same DB transaction as the action where possible; otherwise dispatched as an asynq job

### 10.2 Captured Events

| Event                       | Trigger                                                     |
| --------------------------- | ----------------------------------------------------------- |
| `secret.viewed`             | User decrypts and views a secret value                      |
| `secret.copied`             | User clicks "Copy to clipboard"                             |
| `secret.created`            | New secret saved to a vault                                 |
| `secret.updated`            | Secret fields edited (new version created)                  |
| `secret.deleted`            | Secret moved to trash                                       |
| `secret.restored`           | Secret restored from trash                                  |
| `secret.purged`             | Secret permanently deleted                                  |
| `secret.exported`           | Secret included in a vault export                           |
| `secret.version_restored`   | User restores an older version                              |
| `secret.share_link_created` | Cross-org share link generated                              |
| `secret.share_link_viewed`  | Share link accessed                                         |
| `secret.share_link_revoked` | Share link manually revoked                                 |
| `access.requested`          | Member submits an access request                            |
| `access.approved`           | Admin approves request                                      |
| `access.rejected`           | Admin rejects request                                       |
| `access.revoked`            | Time-limited grant expires (auto) or admin revokes manually |
| `vault.created`             | New vault created                                           |
| `vault.deleted`             | Vault deleted                                               |
| `vault.exported`            | Full vault ZIP export initiated                             |
| `member.invited`            | Invite link sent                                            |
| `member.joined`             | User accepts invite and joins org                           |
| `member.removed`            | Member removed from workspace                               |
| `member.role_changed`       | Member's role updated                                       |

### 10.3 Querying

- Audit logs are queryable by: `workspace_id`, `actor_id`, `resource_id`, `action`, `date range`
- Paginated (cursor-based) — log tables can be large
- Exported as CSV from the admin dashboard (triggers a background job, emails download link)
- Pro plan: full history; Free plan: last 30 days visible

---

## 11. Real-Time Notifications (WebSockets)

### 11.1 Architecture

- Single `/ws` endpoint on the API server, authenticated via JWT query param on handshake
- In-memory hub per API instance (sufficient for single-instance v1 deployment; Redis pub/sub adapter documented as scale-out path)
- Client reconnects automatically with exponential backoff

### 11.2 Event Types Pushed to Client

| Event                     | Recipients                                   |
| ------------------------- | -------------------------------------------- |
| `access_request.new`      | All online admins in the workspace           |
| `access_request.approved` | The requesting member                        |
| `access_request.rejected` | The requesting member                        |
| `access.revoked`          | The member whose access was revoked          |
| `secret.expiry_warning`   | Creator + vault admins (also sent via email) |
| `member.joined`           | All online members in the workspace          |
| `member.removed`          | The removed member (force-disconnect)        |
| `vault.updated`           | All members with vault access                |

### 11.3 Message Format

```json
{
  "type": "access_request.approved",
  "payload": {
    "vault_id": "uuid",
    "vault_name": "Production",
    "approved_by": "Jane Admin",
    "expires_at": "2026-05-17T10:00:00Z"
  },
  "sent_at": "2026-05-16T10:00:00Z"
}
```

---

## 12. Email Notifications

**Provider:** Resend (`resendlabs/resend-go`)  
**Dispatch:** All emails are enqueued as asynq jobs and sent by the worker service — never blocking the API response.

| Email                       | Trigger                           | Recipients                    |
| --------------------------- | --------------------------------- | ----------------------------- |
| Email verification          | On signup                         | New user                      |
| Magic link                  | Magic link auth request           | Requesting user               |
| Invite link                 | Admin sends invite                | Invited email address         |
| Member joined               | User accepts invite               | Org admins                    |
| Member removed              | Admin removes member              | Removed member                |
| Access request submitted    | Member submits request            | All org admins                |
| Access request approved     | Admin approves                    | Requesting member             |
| Access request rejected     | Admin rejects                     | Requesting member             |
| Secret expiry warning       | 7 days before `expires_at`        | Secret creator + vault admins |
| Weekly team activity digest | Every Monday 08:00 UTC            | All active org members        |
| Export ready                | Vault export complete, file on S3 | Requesting user               |

### Email Templates

All emails use a consistent HTML template system — base layout in Go `html/template`. Each email type has its own template file under `internal/email/templates/`.

---

## 13. File Export & S3 Storage

### 13.1 Export Types

| Format                  | Contents                                                           | Notes                                               |
| ----------------------- | ------------------------------------------------------------------ | --------------------------------------------------- |
| **Full vault ZIP**      | All secrets in the vault, one JSON file per secret type, decrypted | Password-protected ZIP; password emailed separately |
| **`.env` file**         | Only `API Key` and `Environment File` secrets from the vault       | Standard `KEY=VALUE` format                         |
| **Per-secret download** | Single secret's fields as JSON                                     | Decrypted; downloaded directly                      |

### 13.2 S3 Flow

1. User requests export via API
2. API enqueues an asynq export job and returns `202 Accepted` with a `job_id`
3. Worker picks up the job, decrypts secrets, generates the file, uploads to S3 with a private ACL
4. Worker generates a presigned URL (1-hour TTL) and enqueues an email job
5. User receives email with presigned download link
6. Export event logged in audit log

### 13.3 S3 Bucket Structure

```
vaultly-exports/
  {workspace_id}/
    {export_id}/
      vault-{vault_name}-{date}.zip
      vault-{vault_name}-{date}.env
```

Files are automatically deleted from S3 after **7 days** via S3 lifecycle policy.

---

## 14. Subscription & Plan Limits

**Credit card required upfront** for free plan (Stripe Elements on signup; no charge until upgrade).

| Feature                | Free               | Pro                 |
| ---------------------- | ------------------ | ------------------- |
| Vaults per org         | 1                  | Unlimited           |
| Secrets per vault      | 20                 | Unlimited           |
| Secret version history | 30 days            | Unlimited           |
| Audit log history      | 30 days            | Unlimited           |
| Members per org        | 5                  | Unlimited           |
| Cross-org share links  | 3 active at a time | Unlimited           |
| Vault exports          | 2 per month        | Unlimited           |
| 2FA enforcement        | Optional           | Enforced for admins |
| API rate limit         | 60 req/min         | 300 req/min         |
| Email notifications    | All types          | All types           |
| Priority support       | ✗                  | ✓                   |

### Plan Enforcement

- A `PlanGuard` middleware runs before resource-creation routes
- It loads the workspace's current plan + usage counts from a `workspace_usage` materialized view (refreshed every 5 minutes by a cron job)
- Returns `HTTP 403` with `{"error": "plan_limit_reached", "limit": "vaults", "current": 1, "max": 1}` when a limit is hit
- Frontend reads this error and surfaces an upgrade prompt

---

## 15. Rate Limiting

**Package:** `ulule/limiter/v3` with Redis store

| Scope                                        | Free                     | Pro                    |
| -------------------------------------------- | ------------------------ | ---------------------- |
| All API endpoints                            | 60 req/min per user      | 300 req/min per user   |
| Auth endpoints (login, register, magic link) | 10 req/min per IP        | 10 req/min per IP      |
| Export endpoint                              | 2 per month (plan limit) | Unlimited              |
| WebSocket connections                        | 3 concurrent per user    | 10 concurrent per user |

Rate limit headers returned on every response:

```
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 47
X-RateLimit-Reset: 1716000000
```

Exceeded limits return `HTTP 429 Too Many Requests`.

---

## 16. Frontend Pages & Sections

### 16.1 Public Pages

| Route            | Page                                                |
| ---------------- | --------------------------------------------------- |
| `/`              | Marketing homepage — hero, features, pricing, CTA   |
| `/pricing`       | Plan comparison table                               |
| `/login`         | Login form (email/pass, Google, GitHub, magic link) |
| `/register`      | Signup form + credit card capture (Stripe Elements) |
| `/invite/:token` | Accept org invitation                               |
| `/share/:token`  | View cross-org share link (no auth required)        |

### 16.2 App Pages (authenticated)

| Route                          | Page                                                 |
| ------------------------------ | ---------------------------------------------------- |
| `/app`                         | Dashboard — recent activity, quick stats             |
| `/app/vaults`                  | Vault list                                           |
| `/app/vaults/:id`              | Vault detail — secret list + search + filter         |
| `/app/vaults/:id/secrets/new`  | Create secret (type selector → structured form)      |
| `/app/vaults/:id/secrets/:sid` | Secret detail — view, version history, metadata      |
| `/app/access-requests`         | Pending / approved / rejected requests (member view) |
| `/app/audit-log`               | Audit log viewer — filterable, paginated             |
| `/app/settings/profile`        | Profile — name, avatar, password change              |
| `/app/settings/2fa`            | Enable / manage TOTP and Email OTP                   |
| `/app/settings/workspace`      | Workspace name, logo, danger zone                    |
| `/app/settings/members`        | Member list, invite, role change, remove             |
| `/app/settings/billing`        | Current plan, usage stats, upgrade / downgrade       |

### 16.3 Admin Dashboard (org admin only)

| Route                        | Page                                                    |
| ---------------------------- | ------------------------------------------------------- |
| `/app/admin`                 | Org overview — member count, vault count, secret count  |
| `/app/admin/access-requests` | All pending requests — approve / reject with TTL setter |
| `/app/admin/audit-log`       | Full audit log with CSV export trigger                  |
| `/app/admin/members`         | Full member management                                  |

---

## 17. API Design Guidelines

- **Base path:** `/api/v1`
- **Auth header:** `Authorization: Bearer <access_token>`
- **Workspace scoping:** `X-Workspace-ID: <uuid>` header on all workspace-scoped requests
- **Response envelope:**

```json
{
  "data": { ... },
  "meta": { "page": 1, "per_page": 20, "total": 142 },
  "error": null
}
```

- **Error format:**

```json
{
  "data": null,
  "error": {
    "code": "vault_not_found",
    "message": "The requested vault does not exist or you do not have access.",
    "field": null
  }
}
```

- **Pagination:** Cursor-based for audit logs; offset-based for secrets and members
- **Versioning:** URL versioned (`/v1/`) — breaking changes bump to `/v2/`
- **HTTP methods:** Strictly RESTful — `GET`, `POST`, `PUT`, `PATCH`, `DELETE`

### Key Endpoint Groups

```
POST   /api/v1/auth/register
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
POST   /api/v1/auth/refresh
POST   /api/v1/auth/magic-link
GET    /api/v1/auth/oauth/:provider          (redirect)
GET    /api/v1/auth/oauth/:provider/callback

GET    /api/v1/workspaces
POST   /api/v1/workspaces
GET    /api/v1/workspaces/:id
PATCH  /api/v1/workspaces/:id
DELETE /api/v1/workspaces/:id

GET    /api/v1/workspaces/:id/members
POST   /api/v1/workspaces/:id/invites
DELETE /api/v1/workspaces/:id/members/:uid

GET    /api/v1/vaults
POST   /api/v1/vaults
GET    /api/v1/vaults/:id
PATCH  /api/v1/vaults/:id
DELETE /api/v1/vaults/:id
POST   /api/v1/vaults/:id/export

GET    /api/v1/vaults/:id/secrets
POST   /api/v1/vaults/:id/secrets
GET    /api/v1/vaults/:id/secrets/:sid
PATCH  /api/v1/vaults/:id/secrets/:sid
DELETE /api/v1/vaults/:id/secrets/:sid
GET    /api/v1/vaults/:id/secrets/:sid/versions
POST   /api/v1/vaults/:id/secrets/:sid/versions/:vid/restore
POST   /api/v1/vaults/:id/secrets/:sid/share

GET    /api/v1/access-requests
POST   /api/v1/access-requests
PATCH  /api/v1/access-requests/:id/approve
PATCH  /api/v1/access-requests/:id/reject

GET    /api/v1/audit-logs

GET    /api/v1/share/:token              (public, no auth)

GET    /ws                               (WebSocket upgrade)
```

---

## 18. Database Schema (Conceptual)

```
users
  id, email, password_hash, full_name, avatar_url,
  totp_secret, totp_enabled, email_otp_enabled,
  created_at, updated_at

oauth_accounts
  id, user_id, provider (google|github), provider_user_id,
  access_token_enc, created_at

refresh_tokens
  id, user_id, token_hash, expires_at, revoked_at, created_at

workspaces
  id, name, slug, type (personal|org), plan (free|pro),
  owner_id, logo_url, created_at, updated_at, deleted_at

workspace_memberships
  id, workspace_id, user_id, role (owner|admin|member|viewer),
  invited_by, joined_at, removed_at

workspace_invites
  id, workspace_id, email, role, token_hash,
  invited_by, expires_at, accepted_at, created_at

vaults
  id, workspace_id, name, description, color,
  created_by, created_at, updated_at, deleted_at

vault_memberships
  id, vault_id, user_id, granted_by,
  expires_at, created_at, revoked_at

secrets
  id, vault_id, workspace_id, type (password|api_key|env_file|ssh_key|db_credential),
  label, description, tags[], environment_tag,
  current_version_id, expires_at, status (active|expired|trashed),
  created_by, created_at, updated_at, deleted_at

secret_versions
  id, secret_id, version_number, version_label,
  fields_enc (JSONB — all sensitive fields encrypted),
  nonce, created_by, created_at

access_requests
  id, workspace_id, vault_id, requester_id, reviewed_by,
  status (pending|approved|rejected|expired),
  ttl_hours, expires_at, rejection_reason,
  created_at, updated_at

share_links
  id, workspace_id, secret_id, secret_version_id,
  token_hash, max_views, view_count,
  expires_at, revoked_at, created_by, created_at

audit_logs
  id, workspace_id, actor_id, actor_email,
  action, resource_type, resource_id, resource_label,
  ip_address, user_agent, metadata (JSONB),
  created_at

workspace_usage  (materialized view)
  workspace_id, vault_count, secret_count, member_count,
  active_share_links, monthly_exports, refreshed_at
```

---

## 19. Project Structure

```
vaultly/
├── cmd/
│   ├── api/
│   │   └── main.go              # API server entrypoint
│   └── worker/
│       └── main.go              # Worker service entrypoint
├── internal/
│   ├── api/
│   │   ├── handler/             # Gin handlers (auth, vault, secret, etc.)
│   │   ├── middleware/          # Auth, RBAC, plan guard, rate limit, logging
│   │   ├── router/              # Route registration
│   │   └── dto/                 # Request/response structs
│   ├── service/                 # Business logic (one file per domain)
│   ├── repository/
│   │   ├── postgres/            # sqlc-generated + hand-written queries
│   │   └── mock/                # In-memory mocks for unit tests
│   ├── domain/                  # Core structs, enums, domain errors
│   ├── worker/
│   │   ├── tasks/               # asynq task definitions & handlers
│   │   └── scheduler/           # Cron job registrations
│   ├── websocket/               # Hub, client, message types
│   ├── email/
│   │   ├── templates/           # html/template files per email type
│   │   └── sender.go
│   ├── storage/                 # S3 upload/download/presign helpers
│   ├── crypto/                  # AES-256-GCM encrypt/decrypt helpers
│   └── config/                  # Viper config loader, Config struct
├── pkg/
│   ├── apperrors/               # Typed error codes
│   ├── logger/                  # Zap logger setup
│   ├── pagination/              # Cursor & offset pagination helpers
│   ├── response/                # Standard JSON envelope helpers
│   └── validator/               # Custom validation rules
├── migrations/                  # golang-migrate SQL files
├── sqlc/
│   ├── sqlc.yaml
│   └── queries/                 # .sql query files per domain
├── tests/
│   └── integration/             # testcontainers-based integration tests
├── docker/
│   ├── api.Dockerfile
│   └── worker.Dockerfile
├── docker-compose.yml
├── .env.example
├── Makefile
└── go.mod
```

---

## 20. Docker Compose Setup

```yaml
services:
  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: vaultly
      POSTGRES_USER: vaultly
      POSTGRES_PASSWORD: secret
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"

  api:
    build:
      context: .
      dockerfile: docker/api.Dockerfile
    ports:
      - "8080:8080"
    env_file: .env
    depends_on:
      - postgres
      - redis

  worker:
    build:
      context: .
      dockerfile: docker/worker.Dockerfile
    env_file: .env
    depends_on:
      - postgres
      - redis

volumes:
  postgres_data:
```

**Makefile shortcuts:**

```makefile
dev:        docker compose up
migrate:    migrate -path migrations -database $$DATABASE_URL up
rollback:   migrate -path migrations -database $$DATABASE_URL down 1
sqlc:       sqlc generate
test:       go test ./...
lint:       golangci-lint run
build-api:  go build -o bin/api cmd/api/main.go
build-worker: go build -o bin/worker cmd/worker/main.go
```

---

## 21. Milestones & Build Order

Build in this order — each milestone is independently deployable and testable.

### Milestone 1 — Foundation (Week 1)

- [ ] Project scaffolding — directory structure, go.mod, Makefile
- [ ] Docker compose with Postgres + Redis
- [ ] Config loader (Viper + .env)
- [ ] Structured logger (Zap)
- [ ] Database connection + ping health check endpoint
- [ ] First migration — `users` table
- [ ] Standard response envelope + error types

### Milestone 2 — Auth System (Week 1–2)

- [ ] Email + password register / login
- [ ] JWT access + refresh token issuance and rotation
- [ ] Email verification flow
- [ ] Google OAuth flow
- [ ] GitHub OAuth flow
- [ ] Magic link flow
- [ ] TOTP 2FA setup + verify
- [ ] Email OTP 2FA
- [ ] Auth middleware (JWT validation + context injection)

### Milestone 3 — Workspaces & Members (Week 2)

- [ ] Personal workspace auto-creation on signup
- [ ] Org workspace creation
- [ ] Invite link generation + acceptance
- [ ] Workspace membership CRUD
- [ ] RBAC middleware
- [ ] Plan guard middleware (stub — full enforcement in M8)

### Milestone 4 — Vaults & Secrets (Week 3)

- [ ] Vault CRUD with workspace scoping
- [ ] Vault membership model
- [ ] AES-256-GCM crypto helpers
- [ ] Secret CRUD for all 5 types (structured fields per type)
- [ ] Secret versioning (auto + named tags)
- [ ] Soft delete + trash view
- [ ] Secret expiry field + `expired` status transition (cron)

### Milestone 5 — Access Requests (Week 3–4)

- [ ] Access request submission
- [ ] Admin approve / reject with optional TTL
- [ ] Time-limited grant auto-revoke (asynq job)
- [ ] Access request state transitions + validation

### Milestone 6 — Audit Log (Week 4)

- [ ] `audit_logs` table + append-only repository
- [ ] Audit event emission wired into all service methods
- [ ] Queryable audit log API endpoint (paginated, filtered)
- [ ] CSV export (background job + email)

### Milestone 7 — Real-Time WebSockets (Week 4–5)

- [ ] WebSocket hub + client connection manager
- [ ] JWT auth on WS handshake
- [ ] Event broadcast for: access requests, approvals, member join/leave, expiry warnings
- [ ] Frontend WS client with reconnect logic

### Milestone 8 — Worker Service (Week 5)

- [ ] Separate worker entrypoint (`cmd/worker/main.go`)
- [ ] asynq task definitions for all async work
- [ ] Email dispatch tasks (all types from Section 12)
- [ ] Cron jobs: midnight expiry check, Monday digest, purge job, usage view refresh
- [ ] Worker Dockerfile + docker-compose wiring

### Milestone 9 — File Export & S3 (Week 5–6)

- [ ] S3 client helper (upload, presigned URL)
- [ ] Vault ZIP export job (decrypt → zip → upload → email link)
- [ ] `.env` file export
- [ ] Per-secret JSON download
- [ ] S3 lifecycle policy documented

### Milestone 10 — Cross-Org Share Links (Week 6)

- [ ] Share link generation (signed token, configurable TTL + use limits)
- [ ] Public share link view endpoint (no auth)
- [ ] Share link revocation
- [ ] Share link audit events

### Milestone 11 — Plan Limits & Rate Limiting (Week 6)

- [ ] `workspace_usage` materialized view + refresh cron
- [ ] Full plan guard enforcement on all resource-creation routes
- [ ] Redis-backed rate limiter middleware (per-user + per-IP)
- [ ] Rate limit headers on all responses

### Milestone 12 — Frontend (Week 7–9)

- [ ] Vite + React + TailwindCSS + shadcn/ui scaffold
- [ ] Auth pages (login, register, magic link, OAuth callbacks)
- [ ] Vault + secret CRUD pages
- [ ] Audit log viewer
- [ ] Access request flow (member + admin views)
- [ ] Admin dashboard
- [ ] Billing / plan page (Stripe Elements — display only in v1)
- [ ] Marketing homepage + pricing page
- [ ] WebSocket integration (real-time toasts + notifications)

### Milestone 13 — Polish & Testing (Week 9–10)

- [ ] Unit tests for all service-layer methods (mock repositories)
- [ ] Integration tests with testcontainers (real Postgres + Redis)
- [ ] API documentation with swaggo/swag
- [ ] golangci-lint pass
- [ ] README with setup instructions

---

## 22. Out of Scope

The following are explicitly excluded from v1 and documented for future consideration:

- **Live Stripe billing** — UI scaffold only; no real charge processing
- **KMS / HSM key management** — master key via env var only
- **Encryption key rotation** — documented as future enhancement
- **CI/CD pipeline integration** — no GitHub Actions secret injection
- **Mobile app**
- **Self-hosted / on-premise deployment guide**
- **Slack / Teams notifications**
- **Secret import** (from 1Password, LastPass, Bitwarden CSV)
- **SAML / SSO** for enterprise workspaces
- **IP allowlist** per workspace
- **Redis pub/sub for multi-instance WebSocket scale-out** — documented as scale path

---

_End of Document_
