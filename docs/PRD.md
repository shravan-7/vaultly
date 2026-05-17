# Vaultly — Product Requirements Document

**Version:** 1.1
**Status:** Approved for Development
**Last Updated:** 2026-05-16
**Author:** Engineering

### Changelog

| Version | Date       | Changes                                                                                                                                     |
| ------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| 1.0     | 2026-05-16 | Initial draft                                                                                                                               |
| 1.1     | 2026-05-16 | Monorepo structure; Next.js 15 frontend; 5 design clarifications resolved; additional docs plan added; free plan updated (no card required) |

---

## Table of Contents

1. [Overview](#1-overview)
2. [Goals & Non-Goals](#2-goals--non-goals)
3. [Users & Personas](#3-users--personas)
4. [Architecture Overview](#4-architecture-overview)
5. [Tech Stack](#5-tech-stack)
6. [Repository Structure (Monorepo)](#6-repository-structure-monorepo)
7. [Documentation Plan](#7-documentation-plan)
8. [Authentication & Authorization](#8-authentication--authorization)
9. [Multi-Tenancy & Workspaces](#9-multi-tenancy--workspaces)
10. [Secret Management](#10-secret-management)
11. [Access Request & Approval Workflow](#11-access-request--approval-workflow)
12. [Audit Log System](#12-audit-log-system)
13. [Real-Time Notifications (WebSockets)](#13-real-time-notifications-websockets)
14. [Email Notifications](#14-email-notifications)
15. [File Export & S3 Storage](#15-file-export--s3-storage)
16. [Subscription & Plan Limits](#16-subscription--plan-limits)
17. [Rate Limiting](#17-rate-limiting)
18. [Frontend Pages & Sections](#18-frontend-pages--sections)
19. [API Design Guidelines](#19-api-design-guidelines)
20. [Database Schema (Conceptual)](#20-database-schema-conceptual)
21. [Docker Compose Setup](#21-docker-compose-setup)
22. [Milestones & Build Order](#22-milestones--build-order)
23. [Design Decisions Log](#23-design-decisions-log)
24. [Out of Scope](#24-out-of-scope)

---

## 1. Overview

**Vaultly** is a secure, team-oriented credential and secret sharing SaaS platform. Teams store, share, and audit access to sensitive credentials — API keys, passwords, SSH keys, environment configs, and database credentials — organised by project vaults.

Secrets are encrypted at rest using AES-256-GCM at the application layer, with sensitive fields stored as a single encrypted JSONB blob per version. Members request access to vault collections; admins approve with optional time-limited grants. Every interaction with a secret is immutably logged. Secrets carry custom expiry dates with automated rotation reminders.

Vaultly serves both **individual users** (personal vaults) and **organisations** (team workspaces with RBAC), with secrets shareable within an org or cross-org via secure, optionally password-protected links — no Vaultly account required for recipients.

The project is structured as a **monorepo** containing a Go API backend, a Next.js 15 frontend, and all supporting documentation.

---

## 2. Goals & Non-Goals

### Goals

- Provide a secure, auditable credential store for individuals and teams
- Enforce strict tenant isolation — zero data bleed between organisations
- Make secret lifecycle management (create, version, expire, delete) first-class
- Deliver a real-time experience for approval workflows and team activity
- Demonstrate production-grade Go backend patterns end-to-end

### Non-Goals (v1)

- Mobile app (web only)
- Secret injection into CI/CD pipelines (e.g. GitHub Actions integration)
- Self-hosted / on-premise deployment
- Hardware security module (HSM) or KMS-backed encryption
- Slack / Teams bot notifications
- Live Stripe billing — plan UI is present but no real charge processing
- Field-level secret encryption (single encrypted blob per version, by design)

---

## 3. Users & Personas

### 3.1 Roles (per workspace)

| Role       | Permissions                                                                        |
| ---------- | ---------------------------------------------------------------------------------- |
| **Owner**  | Full control — manage billing, delete org, assign admins                           |
| **Admin**  | Manage members, approve access requests, create/delete vaults                      |
| **Member** | Create secrets in assigned vaults, request access to others, view approved secrets |
| **Viewer** | Read-only access to explicitly granted vaults; cannot copy secrets (value masked)  |

### 3.2 Personas

**Solo Developer — Personal Workspace**
Uses Vaultly to store personal API keys, SSH keys, and `.env` files. Benefits from versioning, expiry reminders, and secure export. No team features needed.

**Engineering Team Lead — Org Admin**
Manages multiple project vaults, approves access requests, reviews audit logs for compliance, exports vault snapshots for backup.

**Junior Developer — Org Member**
Requests access to the production vault, reads credentials once approved, checks in `.env` files for staging.

**External Collaborator — Share Link Recipient**
Receives a cross-org share link from a Vaultly user. Does not have a Vaultly account. Views the shared secret after optionally entering a link password set by the sender.

---

## 4. Architecture Overview

```
┌──────────────────────────────────────────────────────────┐
│                  Next.js 15 Frontend                     │
│         (App Router · TypeScript · TailwindCSS)          │
│                                                          │
│  Server Components (marketing, share link view)          │
│  Client Components (vault UI, real-time, forms)          │
└────────────────────────┬─────────────────────────────────┘
                         │ HTTPS / WSS
┌────────────────────────▼─────────────────────────────────┐
│                 Go API Server  (Gin)                     │
│                                                          │
│  ┌──────────┐ ┌─────────┐ ┌─────────┐ ┌─────────────┐  │
│  │   Auth   │ │  Vault  │ │ Secret  │ │  Audit Log  │  │
│  │ Handler  │ │ Handler │ │ Handler │ │   Handler   │  │
│  └────┬─────┘ └────┬────┘ └────┬────┘ └──────┬──────┘  │
│       └────────────┴───────────┴──────────────┘         │
│                    Service Layer                         │
│                    Repository Layer  (sqlc + pgx)        │
│                    Crypto Layer  (AES-256-GCM)           │
└───────┬──────────────────────────────────┬──────────────┘
        │                                  │
┌───────▼──────┐                  ┌────────▼────────┐
│  PostgreSQL  │                  │      Redis       │
│  (primary)   │                  │  (cache + queue) │
└──────────────┘                  └────────┬────────┘
                                           │
                           ┌───────────────▼──────────────┐
                           │      Go Worker  (asynq)       │
                           │   — separate container,       │
                           │     same Go module            │
                           │                               │
                           │  · Email dispatch             │
                           │  · Secret expiry checks       │
                           │  · Auto-revoke TTL grants     │
                           │  · Soft-delete purge          │
                           │  · Weekly digest              │
                           │  · Usage view refresh         │
                           │  · Vault export generation    │
                           └──────────────────────────────┘
                                           │
                           ┌───────────────▼──────────────┐
                           │           AWS S3              │
                           │  · Vault ZIP exports          │
                           │  · .env file exports          │
                           │  · Per-secret JSON downloads  │
                           └──────────────────────────────┘
```

**Two backend containers** share the same Go module but have different entrypoints:

- `cmd/api/main.go` — HTTP + WebSocket server
- `cmd/worker/main.go` — asynq job consumer + cron scheduler

This keeps the codebase unified (shared service, repository, and crypto layers) while allowing independent restarts of the worker without touching the API.

---

## 5. Tech Stack

### Backend (Go)

| Concern                     | Package                                 |
| --------------------------- | --------------------------------------- |
| Router & middleware         | `gin-gonic/gin`                         |
| PostgreSQL driver           | `jackc/pgx/v5`                          |
| Type-safe SQL codegen       | `sqlc-dev/sqlc`                         |
| DB migrations               | `golang-migrate/migrate/v4`             |
| Background jobs             | `hibiken/asynq`                         |
| Cron scheduling             | `robfig/cron/v3`                        |
| JWT                         | `golang-jwt/jwt/v5`                     |
| TOTP 2FA                    | `pquerna/otp`                           |
| Email                       | `resendlabs/resend-go`                  |
| AWS S3                      | `aws/aws-sdk-go-v2`                     |
| Structured logging          | `uber-go/zap`                           |
| Config                      | `spf13/viper`                           |
| Env loading                 | `joho/godotenv`                         |
| Validation                  | `go-playground/validator/v10`           |
| Rate limiting               | `ulule/limiter/v3` (Redis store)        |
| UUID                        | `google/uuid`                           |
| Encryption                  | `crypto/aes` + `crypto/cipher` (stdlib) |
| Testing assertions          | `stretchr/testify`                      |
| Integration test containers | `testcontainers/testcontainers-go`      |

### Frontend (Next.js)

| Concern                       | Tool                             |
| ----------------------------- | -------------------------------- |
| Framework                     | Next.js 15 (App Router)          |
| Language                      | TypeScript                       |
| Styling                       | TailwindCSS + shadcn/ui          |
| Client state                  | Zustand                          |
| Server + client data fetching | TanStack Query + Next.js `fetch` |
| Forms                         | React Hook Form + Zod            |
| HTTP client                   | Axios (client components)        |
| WebSocket                     | Native browser WebSocket API     |

**Why Next.js 15 over Vite + React:**

- Server Components handle the marketing page, pricing page, and public `/share/[token]` view with zero client JS
- App Router layouts give a clean split between public marketing shell and authenticated app shell
- Next.js middleware handles `HttpOnly` refresh token attachment server-side, cleaner than managing in client JS
- Next.js API routes proxy OAuth callbacks, avoiding CORS issues in local development

### Infrastructure (local dev)

| Service    | Image                                     |
| ---------- | ----------------------------------------- |
| API        | Custom Go multi-stage image               |
| Worker     | Custom Go multi-stage image (same source) |
| PostgreSQL | `postgres:16-alpine`                      |
| Redis      | `redis:7-alpine`                          |

---

## 6. Repository Structure (Monorepo)

```
vaultly/                              ← repo root
├── apps/
│   ├── api/                          ← Go backend
│   │   ├── cmd/
│   │   │   ├── api/
│   │   │   │   └── main.go           ← HTTP + WS server entrypoint
│   │   │   └── worker/
│   │   │       └── main.go           ← asynq worker entrypoint
│   │   ├── internal/
│   │   │   ├── api/
│   │   │   │   ├── handler/          ← Gin handlers
│   │   │   │   ├── middleware/       ← auth, RBAC, plan guard, rate limit
│   │   │   │   ├── router/           ← route registration
│   │   │   │   └── dto/              ← request / response structs
│   │   │   ├── service/              ← business logic (one file per domain)
│   │   │   ├── repository/
│   │   │   │   ├── postgres/         ← sqlc-generated + hand-written queries
│   │   │   │   └── mock/             ← in-memory fakes for unit tests
│   │   │   ├── domain/               ← core structs, enums, domain errors
│   │   │   ├── worker/
│   │   │   │   ├── tasks/            ← asynq task definitions & handlers
│   │   │   │   └── scheduler/        ← cron job registrations
│   │   │   ├── websocket/            ← hub, client, message types
│   │   │   ├── email/
│   │   │   │   ├── templates/        ← html/template files per email type
│   │   │   │   └── sender.go
│   │   │   ├── storage/              ← S3 upload / download / presign
│   │   │   ├── crypto/               ← AES-256-GCM encrypt / decrypt helpers
│   │   │   └── config/               ← Viper loader, Config struct
│   │   ├── pkg/
│   │   │   ├── apperrors/            ← typed error codes
│   │   │   ├── logger/               ← Zap setup
│   │   │   ├── pagination/           ← cursor & offset helpers
│   │   │   ├── response/             ← standard JSON envelope
│   │   │   └── validator/            ← custom validation rules
│   │   ├── migrations/               ← golang-migrate SQL files
│   │   ├── sqlc/
│   │   │   ├── sqlc.yaml
│   │   │   └── queries/              ← .sql query files per domain
│   │   ├── tests/
│   │   │   └── integration/          ← testcontainers-based tests
│   │   ├── go.mod
│   │   └── go.sum
│   │
│   └── web/                          ← Next.js 15 frontend
│       ├── app/
│       │   ├── (marketing)/          ← public layout (Server Components)
│       │   │   ├── page.tsx          ← homepage
│       │   │   └── pricing/page.tsx
│       │   ├── (auth)/               ← login, register, magic link
│       │   ├── (app)/                ← authenticated layout
│       │   │   ├── layout.tsx        ← sidebar, nav, WS provider
│       │   │   ├── dashboard/
│       │   │   ├── vaults/
│       │   │   ├── audit-log/
│       │   │   ├── access-requests/
│       │   │   ├── admin/
│       │   │   └── settings/
│       │   ├── share/[token]/        ← public share link (Server Component)
│       │   │   └── page.tsx
│       │   └── api/                  ← Next.js API routes (OAuth proxy)
│       │       └── auth/[...]/
│       ├── components/
│       │   ├── ui/                   ← shadcn/ui primitives
│       │   └── features/             ← domain-specific components
│       ├── lib/
│       │   ├── api.ts                ← Axios instance + interceptors
│       │   ├── websocket.ts          ← WS client + reconnect logic
│       │   └── store/                ← Zustand stores
│       ├── hooks/                    ← custom React hooks
│       ├── types/                    ← shared TypeScript types
│       ├── middleware.ts              ← auth guard + token refresh
│       ├── next.config.ts
│       ├── tailwind.config.ts
│       ├── tsconfig.json
│       └── package.json
│
├── docs/                             ← all project documentation
│   ├── PRD.md                        ← this document
│   ├── ARCHITECTURE.md
│   ├── DATABASE_SCHEMA.md
│   ├── API_SPEC.md
│   ├── ENV_VARS.md
│   ├── SECURITY.md
│   └── DECISIONS.md
│
├── docker/
│   ├── api.Dockerfile
│   ├── worker.Dockerfile
│   └── web.Dockerfile
│
├── docker-compose.yml
├── Makefile
└── README.md
```

---

## 7. Documentation Plan

The following documents must be completed **before Milestone 1 coding begins**. Each is a hard pre-condition for specific milestone work.

| Document                 | Blocks  | Purpose                                                                                                                                                                            |
| ------------------------ | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **`ENV_VARS.md`**        | M1      | Every env var for `api` and `worker` — name, type, default, required/optional, which service reads it. Drives `Config` struct and `.env.example`. Write this first.                |
| **`DATABASE_SCHEMA.md`** | M1, M4  | Full SQL DDL — every table, column type, constraint, index, and FK. Drives all migrations and `sqlc` query files. Must be finalised before the first migration is written.         |
| **`SECURITY.md`**        | M2, M4  | AES-256-GCM design (key source, nonce strategy, storage format), token lifecycle (JWT + refresh rotation), 2FA flows, share link threat model, and key rotation plan for post-v1.  |
| **`API_SPEC.md`**        | M2–M10  | Every endpoint — method, path, auth requirement, request body, response shape, error codes. Frontend and backend must agree on this contract before either side builds against it. |
| **`ARCHITECTURE.md`**    | M1      | Expanded system diagram, data flow narrative, WebSocket hub design, worker task flow, tenant isolation strategy, scale-out notes.                                                  |
| **`DECISIONS.md`**       | ongoing | Architecture Decision Records (ADRs). Seed entries cover the 7 decisions in Section 23; new entries added as major choices are made during development.                            |

**Recommended writing order:**
`ENV_VARS.md` → `DATABASE_SCHEMA.md` → `SECURITY.md` → `API_SPEC.md` → `ARCHITECTURE.md` → `DECISIONS.md`

---

## 8. Authentication & Authorization

### 8.1 Auth Methods

| Method           | Notes                                                                   |
| ---------------- | ----------------------------------------------------------------------- |
| Email + password | bcrypt hashed (cost 12), email verification required before first login |
| Google OAuth 2.0 | `golang.org/x/oauth2` redirect flow; proxied through Next.js API route  |
| GitHub OAuth 2.0 | `golang.org/x/oauth2` redirect flow; proxied through Next.js API route  |
| Magic link       | Passwordless — signed, 15-minute TTL token emailed to user; single-use  |

### 8.2 Session Strategy

- **Access token:** JWT, 15-minute expiry, RS256 signed
- **Refresh token:** Opaque token stored in `refresh_tokens` table, 7-day expiry, rotated on every use (old token immediately invalidated)
- **Frontend storage:** Access token in memory (Zustand); refresh token in `HttpOnly Secure` cookie managed by Next.js middleware
- **Transparent refresh:** Next.js middleware intercepts requests with an expired access token, calls Go API `/auth/refresh` server-side, re-issues a new access token — invisible to the user

### 8.3 Two-Factor Authentication

- **TOTP** — `pquerna/otp`; user scans QR code on setup; 8 single-use backup codes generated once and stored as bcrypt hashes
- **Email OTP** — 6-digit code, 10-minute TTL, max 5 attempts before a 15-minute lockout; used as TOTP fallback
- 2FA optional for all users on free plan; mandatory for Owners and Admins on Pro plan

### 8.4 RBAC Enforcement

- Role stored per `workspace_memberships` row — not globally on the user
- `AuthMiddleware` validates JWT, injects `user_id` into `context.Context`
- `WorkspaceMiddleware` resolves `workspace_id` from path param or `X-Workspace-ID` header, loads the calling user's membership row, injects their role into context
- Permission checks in the **service layer** against the injected role — never in handlers
- `RequireRole(roles ...Role)` — service-layer guard, returns `ErrForbidden` on insufficient role

### 8.5 Onboarding Flows

- **Open signup** — anyone can register; personal workspace auto-created on registration
- **Org creation** — any authenticated user can create an org workspace
- **Joining an org** — invite link only; admin generates a signed token tied to a specific email address, 48-hour expiry, single-use

---

## 9. Multi-Tenancy & Workspaces

### 9.1 Tenant Isolation

- Every tenant-scoped table carries a `workspace_id UUID NOT NULL` column
- All `sqlc` queries for tenant-scoped resources include `WHERE workspace_id = $1` — enforced at the repository layer
- UUIDs throughout — no shared sequences or auto-increment IDs across tenants

### 9.2 Workspace Types

| Type             | Notes                                                                                                     |
| ---------------- | --------------------------------------------------------------------------------------------------------- |
| **Personal**     | Auto-created on signup. Single user. No invites. Always free. Cannot be deleted while the account exists. |
| **Organisation** | Created manually. Supports members, RBAC, invites. Free or Pro plan.                                      |

### 9.3 Plan Limit Enforcement

- A `workspace_usage` **materialized view** tracks: `vault_count`, `secret_count`, `member_count`, `active_share_link_count`, `monthly_export_count`
- A cron job refreshes this view every **5 minutes** — limits enforced with eventual consistency (up to 5-minute lag accepted)
- `PlanGuardMiddleware` loads usage from the view before resource-creation routes; returns `HTTP 403` with a structured error on limit breach
- Tradeoff accepted: a user who just hit their limit may briefly create one extra resource before the view refreshes; tolerable at this scale

### 9.4 Cross-Org Secret Sharing

- **Within org:** Standard vault membership model
- **Cross-org:** Admin generates a **secure share link** — a signed, time-limited URL containing an encrypted snapshot of the secret's current version
- Recipients **do not need a Vaultly account** to view the link
- Share links support **optional password protection** — if set, recipient must enter the password before the decrypted secret value is shown; a bcrypt hash of the password is stored server-side and compared on submission; the plaintext password is never stored
- Configuration per link: TTL (1h / 24h / 7d), max view count (single-use or multi-use), optional password
- Any vault admin can revoke a share link at any time
- Every share link view recorded in the audit log (recipient IP + user agent captured)

---

## 10. Secret Management

### 10.1 Secret Types & Structured Fields

Each type has a defined field schema. All value fields are encrypted together as a single JSONB blob per version.

| Type                    | Fields                                                                           |
| ----------------------- | -------------------------------------------------------------------------------- |
| **Password**            | `label`, `username`, `password`, `url`, `notes`                                  |
| **API Key**             | `label`, `service`, `key`, `environment`, `notes`                                |
| **Environment File**    | `label`, `environment`, `content` (full `.env` file body)                        |
| **SSH Key**             | `label`, `private_key`, `public_key`, `passphrase`, `host`, `username`           |
| **Database Credential** | `label`, `host`, `port`, `database`, `username`, `password`, `ssl_mode`, `notes` |

Common metadata on all secrets (plaintext — not sensitive, used for display and search): `tags[]`, `description`, `environment_tag` (prod / staging / dev / other), `expires_at`, `status`, `created_by`, `created_at`, `updated_at`, `deleted_at`.

### 10.2 Encryption Design

- **Algorithm:** AES-256-GCM (provides confidentiality + integrity)
- **Master key:** 32-byte hex string from `VAULT_MASTER_KEY` env var; application exits on startup if absent
- **Per-version nonce:** Unique random 12-byte nonce generated for every encryption operation
- **Storage format:** All sensitive fields serialised to JSON → encrypted → stored as `base64(nonce || ciphertext)` in `secret_versions.fields_enc TEXT`
- **Plaintext fields:** Label, tags, description, environment_tag, expires_at — safe for display and querying
- **Decryption trigger:** Explicit user action only (view or export) — never returned speculatively in list responses
- **Key rotation:** Out of scope for v1; design documented in `SECURITY.md`

### 10.3 Versioning

- Every save (create or update) auto-generates a new `secret_versions` row with an incremented `version_number`
- Users can attach a human-readable label to any version (e.g. `pre-rotation`, `backup-jan`)
- Restoring an old version creates a **new version** as a copy — history is never mutated
- Version retention: 30 days (free), unlimited (Pro)
- Viewing or restoring a version is recorded in the audit log

### 10.4 Expiry

- `expires_at` optional and custom per-secret — no system default
- Daily cron at 00:00 UTC transitions secrets past their `expires_at` to `status = expired`
- 7 days before expiry: email + WebSocket notification to creator and vault admins
- Expired secrets remain readable by authorised users (UI shows a banner) but access requests against them are blocked
- Expired secrets are not auto-deleted

### 10.5 Soft Delete & Purge

| Action     | Behaviour                                                                                             |
| ---------- | ----------------------------------------------------------------------------------------------------- |
| Delete     | Sets `deleted_at`; moves to Trash; hidden from normal views                                           |
| Restore    | Admin clears `deleted_at`; secret returns to active state; audit logged                               |
| Auto-purge | Worker permanently deletes secrets where `deleted_at` exceeds retention: 7 days (free), 30 days (Pro) |
| Hard purge | Removes `secrets` row + all `secret_versions` rows; irreversible                                      |

---

## 11. Access Request & Approval Workflow

### 11.1 State Machine

```
  Member submits request
          │
          ▼
       PENDING
          │
     ┌────┴────┐
     │         │
     ▼         ▼
 APPROVED   REJECTED
     │         │
     │    (reason stored,
     │     member notified)
     ▼
  [TTL set?]
   yes │        │ no
       ▼        ▼
   EXPIRED   ACTIVE (permanent)
 (auto-revoked
  by worker)
```

### 11.2 Rules

- Any member can request access to any vault in their org they don't currently have
- Only Admins and Owners can approve or reject
- On approval, admin sets a time-limited grant (hours/days) or permanent access
- Time-limited grants auto-revoked by the worker when TTL elapses
- Rejected requests include an optional reason message
- Member may re-request after rejection (no cooldown in v1)
- Access requests against expired secrets blocked at the service layer

### 11.3 Notifications Triggered

| Event             | Real-time (WS)    | Email             |
| ----------------- | ----------------- | ----------------- |
| Request submitted | All online admins | All admins        |
| Request approved  | Requesting member | Requesting member |
| Request rejected  | Requesting member | Requesting member |
| TTL grant expired | Affected member   | Affected member   |

---

## 12. Audit Log System

### 12.1 Design Principles

- Append-only `audit_logs` table — rows are **never updated or deleted**
- Written synchronously within the same DB transaction as the action where feasible; otherwise dispatched as an asynq job with at-least-once delivery
- Retention: last 30 days visible on free plan; unlimited on Pro (rows never physically deleted — old rows fall outside the query window on free)

### 12.2 Schema per Row

```
workspace_id    UUID NOT NULL
actor_id        UUID            -- NULL for system-generated events
actor_email     TEXT
action          TEXT NOT NULL   -- e.g. "secret.viewed"
resource_type   TEXT            -- e.g. "secret", "vault", "member"
resource_id     UUID
resource_label  TEXT            -- human-readable name at time of event
ip_address      INET
user_agent      TEXT
metadata        JSONB           -- action-specific extra fields
created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
```

### 12.3 Captured Events

| Event                       | Trigger                                     |
| --------------------------- | ------------------------------------------- |
| `secret.viewed`             | User decrypts and views a secret value      |
| `secret.copied`             | User clicks "Copy to clipboard"             |
| `secret.created`            | New secret saved                            |
| `secret.updated`            | Secret edited; new version created          |
| `secret.deleted`            | Secret moved to trash                       |
| `secret.restored`           | Secret restored from trash                  |
| `secret.purged`             | Permanently deleted by worker               |
| `secret.exported`           | Included in a vault export                  |
| `secret.version_restored`   | User restores an older version              |
| `secret.share_link_created` | Share link generated                        |
| `secret.share_link_viewed`  | Share link accessed (recipient IP captured) |
| `secret.share_link_revoked` | Share link manually revoked                 |
| `access.requested`          | Member submits request                      |
| `access.approved`           | Admin approves; TTL in metadata             |
| `access.rejected`           | Admin rejects; reason in metadata           |
| `access.revoked`            | TTL elapsed (system) or admin manual revoke |
| `vault.created`             | New vault created                           |
| `vault.deleted`             | Vault deleted                               |
| `vault.exported`            | Vault ZIP export initiated                  |
| `member.invited`            | Invite link generated                       |
| `member.joined`             | Invite accepted                             |
| `member.removed`            | Member removed from workspace               |
| `member.role_changed`       | Role updated; old + new role in metadata    |

### 12.4 Querying & Export

- Filterable by: `actor_id`, `resource_id`, `action`, date range
- Cursor-paginated (log tables grow large; offset pagination degrades)
- CSV export triggers a background job — file uploaded to S3, presigned download link emailed to requester

---

## 13. Real-Time Notifications (WebSockets)

### 13.1 Architecture

- Single `/ws` endpoint on the Go API server
- Auth: JWT passed as `?token=` query param on the WebSocket handshake (Bearer header not supported by browser WebSocket API)
- In-memory connection hub per API instance — sufficient for single-instance v1
- Scale-out path (documented, not built): replace hub with Redis pub/sub adapter
- Client reconnects with exponential backoff (max 30s interval)

### 13.2 Events Pushed to Client

| Event                     | Recipients                                                |
| ------------------------- | --------------------------------------------------------- |
| `access_request.new`      | All online Admins/Owners in the workspace                 |
| `access_request.approved` | Requesting member                                         |
| `access_request.rejected` | Requesting member                                         |
| `access.revoked`          | Member whose grant was revoked                            |
| `secret.expiry_warning`   | Secret creator + vault admins                             |
| `member.joined`           | All online members in the workspace                       |
| `member.removed`          | The removed member (triggers force-disconnect + redirect) |
| `vault.updated`           | All members with access to that vault                     |

### 13.3 Message Envelope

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

## 14. Email Notifications

**Provider:** Resend (`resendlabs/resend-go`)
**Dispatch:** All emails enqueued as asynq jobs, sent by the worker — never blocking an API response.
**Templates:** Go `html/template` files in `internal/email/templates/`, one per type, sharing a base layout.

| Email                           | Trigger                     | Recipients               |
| ------------------------------- | --------------------------- | ------------------------ |
| Email verification              | Signup                      | New user                 |
| Magic link                      | Magic link auth request     | Requesting user          |
| Invite                          | Admin sends invite          | Invited email address    |
| Member joined                   | Invite accepted             | Org admins               |
| Member removed                  | Admin removes member        | Removed member           |
| Access request submitted        | Member submits              | All org admins           |
| Access request approved         | Admin approves              | Requesting member        |
| Access request rejected         | Admin rejects               | Requesting member        |
| TTL grant expiring (1h warning) | Worker cron                 | Member holding the grant |
| Secret expiry warning           | 7 days before `expires_at`  | Creator + vault admins   |
| Weekly team digest              | Every Monday 08:00 UTC      | All active org members   |
| Export ready                    | Worker completes export     | Requesting user          |
| Audit log CSV ready             | Worker completes CSV export | Requesting admin         |

---

## 15. File Export & S3 Storage

### 15.1 Export Types

| Format              | Contents                                             | Notes                                                                            |
| ------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------------- |
| **Full vault ZIP**  | All secrets decrypted, one JSON file per secret type | AES-encrypted ZIP; decryption password emailed separately from the download link |
| **`.env` file**     | `API Key` and `Environment File` secrets only        | Standard `KEY=VALUE` format                                                      |
| **Per-secret JSON** | Single secret's decrypted fields                     | Direct download endpoint — not stored on S3                                      |

### 15.2 Async Export Flow

1. User calls `POST /api/v1/vaults/:id/export` with desired format
2. API validates permissions + plan quota, enqueues asynq export job, returns `202 Accepted` with `{ "job_id": "..." }`
3. Worker decrypts secrets, generates file, uploads to S3 (private ACL)
4. Worker generates presigned URL (1-hour TTL), enqueues email job
5. User receives "Export ready" email with presigned download link
6. `vault.exported` audit event written

### 15.3 S3 Structure

```
vaultly-exports/
  {workspace_id}/
    {export_id}/
      vault-{vault_name}-{date}.zip
      vault-{vault_name}-{date}.env
```

S3 lifecycle policy auto-deletes export files after **7 days**.

---

## 16. Subscription & Plan Limits

**Free plan:** Truly free — no credit card required, no billing info collected in v1.
**Pro plan:** Upgrade UI present (plan comparison, CTA) but no live Stripe processing in v1.

| Feature                      | Free       | Pro                         |
| ---------------------------- | ---------- | --------------------------- |
| Vaults per org               | 1          | Unlimited                   |
| Secrets per vault            | 20         | Unlimited                   |
| Secret version retention     | 30 days    | Unlimited                   |
| Audit log history            | 30 days    | Unlimited                   |
| Members per org              | 5          | Unlimited                   |
| Active cross-org share links | 3          | Unlimited                   |
| Vault exports per month      | 2          | Unlimited                   |
| Trash retention window       | 7 days     | 30 days                     |
| 2FA enforcement              | Optional   | Mandatory for Admins/Owners |
| API rate limit               | 60 req/min | 300 req/min                 |
| Priority support             | ✗          | ✓                           |

### Plan Enforcement Flow

```
Request hits create endpoint
         │
         ▼
  PlanGuardMiddleware
  loads workspace_usage view
  + workspace.plan
         │
  Limit breached?
   YES → HTTP 403
         { "error": { "code": "plan_limit_reached",
                      "limit": "vaults",
                      "current": 1,
                      "max": 1 } }
   NO  → pass to handler
```

Frontend reads `plan_limit_reached` code and surfaces an upgrade prompt modal.

---

## 17. Rate Limiting

**Package:** `ulule/limiter/v3` with Redis store
**Scope:** Per `user_id` for authenticated endpoints; per IP for auth endpoints.

| Endpoint Group                               | Free              | Pro               |
| -------------------------------------------- | ----------------- | ----------------- |
| All authenticated API endpoints              | 60 req/min        | 300 req/min       |
| Auth endpoints (login, register, magic link) | 10 req/min per IP | 10 req/min per IP |
| WebSocket concurrent connections             | 3 per user        | 10 per user       |

Rate limit headers on every response:

```
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 47
X-RateLimit-Reset: 1716000060
```

Exceeded limits → `HTTP 429 Too Many Requests`.

---

## 18. Frontend Pages & Sections

### 18.1 Public Pages (Server Components)

| Route             | Page                                                                      |
| ----------------- | ------------------------------------------------------------------------- |
| `/`               | Marketing homepage — hero, features, pricing preview, CTA                 |
| `/pricing`        | Full plan comparison table                                                |
| `/login`          | Login — email/pass, Google, GitHub, magic link tabs                       |
| `/register`       | Signup — no card required                                                 |
| `/invite/[token]` | Accept org invitation                                                     |
| `/share/[token]`  | Share link viewer — optional password gate, then decrypted secret display |

### 18.2 App Pages (authenticated)

| Route                            | Page                                                          |
| -------------------------------- | ------------------------------------------------------------- |
| `/app`                           | Dashboard — recent activity feed, quick stats                 |
| `/app/vaults`                    | Vault list + search                                           |
| `/app/vaults/[id]`               | Vault detail — secret list, filter by type / env / tag        |
| `/app/vaults/[id]/secrets/new`   | Create secret — type selector → structured form               |
| `/app/vaults/[id]/secrets/[sid]` | Secret detail — view, copy, version history, metadata, expiry |
| `/app/access-requests`           | Member view — submitted requests and statuses                 |
| `/app/audit-log`                 | Filterable, cursor-paginated audit log                        |
| `/app/settings/profile`          | Name, avatar, password change                                 |
| `/app/settings/2fa`              | TOTP setup/disable, email OTP toggle, backup codes            |
| `/app/settings/workspace`        | Workspace name, slug, logo, danger zone                       |
| `/app/settings/members`          | Member list, invite, role change, remove                      |
| `/app/settings/billing`          | Plan display, usage bars, upgrade CTA (v1: display only)      |

### 18.3 Admin Pages

| Route                        | Page                                                                |
| ---------------------------- | ------------------------------------------------------------------- |
| `/app/admin`                 | Org overview — counts, plan status                                  |
| `/app/admin/access-requests` | All pending requests — approve with TTL setter / reject with reason |
| `/app/admin/audit-log`       | Full audit log + CSV export trigger                                 |
| `/app/admin/share-links`     | Active share links — view, revoke                                   |
| `/app/admin/members`         | Full member management                                              |

### 18.4 Next.js Middleware (`middleware.ts`)

- Redirects unauthenticated users from `/app/*` to `/login`
- Transparently refreshes expired access tokens by calling Go API server-side; re-sets `HttpOnly` cookie
- Redirects authenticated users away from `/login` and `/register` to `/app`

---

## 19. API Design Guidelines

**Base path:** `/api/v1`
**Auth:** `Authorization: Bearer <access_token>`
**Workspace scope:** `X-Workspace-ID: <uuid>` header on all workspace-scoped requests

### Response Envelope

```json
{
  "data": { "..." },
  "meta": { "page": 1, "per_page": 20, "total": 142 },
  "error": null
}
```

### Error Format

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

**Standard error codes:** `unauthorized`, `forbidden`, `not_found`, `validation_error`, `plan_limit_reached`, `rate_limit_exceeded`, `internal_error`

### Pagination

- **Cursor-based** for audit logs
- **Offset-based** for secrets, members, vaults

### Key Endpoints

```
# Auth
POST   /api/v1/auth/register
POST   /api/v1/auth/login
POST   /api/v1/auth/logout
POST   /api/v1/auth/refresh
POST   /api/v1/auth/magic-link
POST   /api/v1/auth/verify-email
POST   /api/v1/auth/2fa/totp/setup
POST   /api/v1/auth/2fa/totp/verify
POST   /api/v1/auth/2fa/email/send
POST   /api/v1/auth/2fa/email/verify
GET    /api/v1/auth/oauth/:provider
GET    /api/v1/auth/oauth/:provider/callback

# Workspaces
GET    /api/v1/workspaces
POST   /api/v1/workspaces
GET    /api/v1/workspaces/:id
PATCH  /api/v1/workspaces/:id
DELETE /api/v1/workspaces/:id
GET    /api/v1/workspaces/:id/members
POST   /api/v1/workspaces/:id/invites
PATCH  /api/v1/workspaces/:id/members/:uid/role
DELETE /api/v1/workspaces/:id/members/:uid

# Vaults
GET    /api/v1/vaults
POST   /api/v1/vaults
GET    /api/v1/vaults/:id
PATCH  /api/v1/vaults/:id
DELETE /api/v1/vaults/:id
POST   /api/v1/vaults/:id/export

# Secrets
GET    /api/v1/vaults/:id/secrets
POST   /api/v1/vaults/:id/secrets
GET    /api/v1/vaults/:id/secrets/:sid
PATCH  /api/v1/vaults/:id/secrets/:sid
DELETE /api/v1/vaults/:id/secrets/:sid
POST   /api/v1/vaults/:id/secrets/:sid/restore
GET    /api/v1/vaults/:id/secrets/:sid/versions
POST   /api/v1/vaults/:id/secrets/:sid/versions/:vid/restore
POST   /api/v1/vaults/:id/secrets/:sid/share

# Access Requests
GET    /api/v1/access-requests
POST   /api/v1/access-requests
PATCH  /api/v1/access-requests/:id/approve
PATCH  /api/v1/access-requests/:id/reject
DELETE /api/v1/access-requests/:id

# Share Links
GET    /api/v1/share-links
DELETE /api/v1/share-links/:id
GET    /api/v1/share/:token            (public — no auth)
POST   /api/v1/share/:token/unlock     (public — password submission)

# Audit Log
GET    /api/v1/audit-logs
POST   /api/v1/audit-logs/export

# WebSocket
GET    /ws?token=<jwt>
```

---

## 20. Database Schema (Conceptual)

Full DDL with indexes and constraints lives in `docs/DATABASE_SCHEMA.md`.

```
users
  id, email, password_hash, full_name, avatar_url,
  email_verified_at, totp_secret_enc, totp_enabled,
  email_otp_enabled, created_at, updated_at, deleted_at

oauth_accounts
  id, user_id, provider, provider_user_id,
  access_token_enc, refresh_token_enc, created_at, updated_at

refresh_tokens
  id, user_id, token_hash, expires_at, revoked_at,
  ip_address, user_agent, created_at

workspaces
  id, name, slug, type, plan, owner_id,
  logo_url, created_at, updated_at, deleted_at

workspace_memberships
  id, workspace_id, user_id, role,
  invited_by, joined_at, removed_at

workspace_invites
  id, workspace_id, email, role, token_hash,
  invited_by, expires_at, accepted_at, created_at

vaults
  id, workspace_id, name, description, color,
  created_by, created_at, updated_at, deleted_at

vault_memberships
  id, vault_id, workspace_id, user_id,
  granted_by, expires_at, revoked_at, created_at

secrets
  id, vault_id, workspace_id, type,
  label, description, tags TEXT[], environment_tag,
  current_version_id, expires_at, status,
  created_by, created_at, updated_at, deleted_at

secret_versions
  id, secret_id, workspace_id, version_number,
  version_label, fields_enc TEXT,    ← base64(nonce || ciphertext)
  created_by, created_at

access_requests
  id, workspace_id, vault_id, requester_id, reviewed_by,
  status, ttl_hours, grant_expires_at,
  rejection_reason, created_at, updated_at

share_links
  id, workspace_id, secret_id, secret_version_id,
  token_hash, password_hash,         ← NULL if no password
  max_views, view_count,
  expires_at, revoked_at, created_by, created_at

audit_logs
  id, workspace_id, actor_id, actor_email,
  action, resource_type, resource_id, resource_label,
  ip_address, user_agent, metadata JSONB, created_at

workspace_usage                      ← materialized view, 5-min refresh
  workspace_id, vault_count, secret_count,
  member_count, active_share_link_count,
  monthly_export_count, refreshed_at
```

---

## 21. Docker Compose Setup

```yaml
# docker-compose.yml (repo root)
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
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U vaultly"]
      interval: 5s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 3s
      retries: 5

  api:
    build:
      context: ./apps/api
      dockerfile: ../../docker/api.Dockerfile
    ports:
      - "8080:8080"
    env_file: ./apps/api/.env
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy

  worker:
    build:
      context: ./apps/api
      dockerfile: ../../docker/worker.Dockerfile
    env_file: ./apps/api/.env
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy

  web:
    build:
      context: ./apps/web
      dockerfile: ../../docker/web.Dockerfile
    ports:
      - "3000:3000"
    env_file: ./apps/web/.env.local
    depends_on:
      - api

volumes:
  postgres_data:
```

**Top-level Makefile:**

```makefile
dev:              docker compose up --build
dev-api:          cd apps/api && go run cmd/api/main.go
dev-worker:       cd apps/api && go run cmd/worker/main.go
dev-web:          cd apps/web && npm run dev

migrate-up:       cd apps/api && migrate -path migrations -database $$DATABASE_URL up
migrate-down:     cd apps/api && migrate -path migrations -database $$DATABASE_URL down 1
migrate-create:   cd apps/api && migrate create -ext sql -dir migrations -seq $(name)

sqlc:             cd apps/api && sqlc generate

test:             cd apps/api && go test ./...
test-int:         cd apps/api && go test ./tests/integration/...
lint:             cd apps/api && golangci-lint run
type-check:       cd apps/web && npm run type-check

build-api:        cd apps/api && go build -o bin/api cmd/api/main.go
build-worker:     cd apps/api && go build -o bin/worker cmd/worker/main.go
```

---

## 22. Milestones & Build Order

### Milestone 0 — Documentation (Before Any Code)

- [ ] `docs/ENV_VARS.md`
- [ ] `docs/DATABASE_SCHEMA.md`
- [ ] `docs/SECURITY.md`
- [ ] `docs/API_SPEC.md`
- [ ] `docs/ARCHITECTURE.md`
- [ ] `docs/DECISIONS.md` — seed 7 entries from Section 23

### Milestone 1 — Foundation (Week 1)

- [ ] Monorepo scaffold — directories, root Makefile, root README
- [ ] `apps/api` — Go module init, linter config (`golangci-lint`)
- [ ] `apps/web` — Next.js 15 init (TypeScript, TailwindCSS, shadcn/ui)
- [ ] Docker compose — Postgres + Redis with healthchecks
- [ ] `api.Dockerfile`, `worker.Dockerfile`, `web.Dockerfile` (multi-stage)
- [ ] Config loader — Viper + godotenv → `Config` struct
- [ ] Structured logger — Zap setup
- [ ] DB connection pool + ping → `GET /healthz`
- [ ] First migration — `users` table
- [ ] Standard response envelope + typed error package

### Milestone 2 — Auth System (Week 1–2)

- [ ] Email + password register / login
- [ ] JWT access token (RS256) + refresh token lifecycle
- [ ] Email verification flow
- [ ] Google OAuth + GitHub OAuth (Go handler + Next.js API route proxy)
- [ ] Magic link flow
- [ ] TOTP 2FA — setup, verify, disable, backup codes
- [ ] Email OTP 2FA — send, verify, lockout
- [ ] Auth middleware (JWT validation + context injection)

### Milestone 3 — Workspaces & Members (Week 2)

- [ ] Personal workspace auto-creation on signup
- [ ] Org workspace CRUD
- [ ] Workspace + RBAC middleware
- [ ] `RequireRole` service guard
- [ ] Invite link — generate, email dispatch, acceptance
- [ ] Member role change + removal
- [ ] Plan guard middleware stub

### Milestone 4 — Vaults & Secrets (Week 3)

- [ ] Vault CRUD (workspace-scoped)
- [ ] Vault membership model
- [ ] `internal/crypto` — AES-256-GCM encrypt / decrypt
- [ ] Secret CRUD for all 5 types
- [ ] Auto-versioning + named labels
- [ ] Version restore (copy-on-restore)
- [ ] Soft delete + trash + restore
- [ ] `expires_at` + daily cron → `expired` status

### Milestone 5 — Access Requests (Week 3–4)

- [ ] Request submission
- [ ] Admin approve (permanent or TTL)
- [ ] Admin reject with reason
- [ ] TTL auto-revoke asynq job
- [ ] State machine validation

### Milestone 6 — Audit Log (Week 4)

- [ ] Append-only `audit_logs` repository
- [ ] Audit event emission wired into all service methods
- [ ] Paginated + filtered audit log endpoint
- [ ] CSV export job + S3 + email

### Milestone 7 — Real-Time WebSockets (Week 4–5)

- [ ] WebSocket hub + connection manager
- [ ] JWT auth on handshake
- [ ] All event broadcasts from Section 13
- [ ] Next.js WS client hook with exponential backoff
- [ ] Force-disconnect on member removal

### Milestone 8 — Worker Service (Week 5)

- [ ] `cmd/worker/main.go` entrypoint
- [ ] asynq task definitions for all async work
- [ ] All email dispatch tasks
- [ ] Cron jobs — daily expiry, Monday digest, purge, usage view refresh, TTL warning
- [ ] `worker.Dockerfile` + docker-compose wiring

### Milestone 9 — File Export & S3 (Week 5–6)

- [ ] S3 client helper (upload, presign)
- [ ] Vault ZIP export job
- [ ] `.env` file export job
- [ ] Per-secret JSON direct download endpoint
- [ ] `vault.exported` audit event

### Milestone 10 — Cross-Org Share Links (Week 6)

- [ ] Share link generation (signed token, TTL, max views, optional password)
- [ ] Password bcrypt hash + comparison on unlock
- [ ] Public view + unlock endpoints (no auth)
- [ ] Admin revocation
- [ ] `secret.share_link_*` audit events

### Milestone 11 — Plan Limits & Rate Limiting (Week 6)

- [ ] `workspace_usage` materialized view + 5-min refresh cron
- [ ] Full plan guard enforcement on all create routes
- [ ] Redis rate limiter middleware (per-user + per-IP tiers)
- [ ] Rate limit headers on all responses

### Milestone 12 — Next.js Frontend (Week 7–9)

- [ ] App Router layout structure (marketing / auth / app shells)
- [ ] Auth pages + OAuth callbacks + magic link landing
- [ ] 2FA setup and verify flows
- [ ] Vault + secret CRUD pages with structured forms per type
- [ ] Version history viewer + restore
- [ ] Access request flow — submit (member) + approve/reject with TTL picker (admin)
- [ ] Audit log viewer — filters, cursor pagination, CSV export trigger
- [ ] Share link viewer — password gate + decrypted display
- [ ] Admin dashboard pages
- [ ] Settings pages (profile, 2FA, workspace, members, billing placeholder)
- [ ] WebSocket integration — real-time toast notifications
- [ ] Next.js middleware — auth guard + transparent token refresh

### Milestone 13 — Polish & Testing (Week 9–10)

- [ ] Unit tests — all service layer methods with mock repositories
- [ ] Integration tests — testcontainers (real Postgres + Redis)
- [ ] API docs — swaggo/swag Swagger UI
- [ ] golangci-lint clean pass
- [ ] `docs/API_SPEC.md` reconciliation with final implementation
- [ ] Root README with complete local setup instructions

---

## 23. Design Decisions Log

Seed entries — full ADR format in `docs/DECISIONS.md`.

| #   | Decision                  | Chosen                                             | Rejected                      | Rationale                                                                                                 |
| --- | ------------------------- | -------------------------------------------------- | ----------------------------- | --------------------------------------------------------------------------------------------------------- |
| 1   | SQL access pattern        | `sqlc` (type-safe query codegen)                   | GORM                          | Forces real SQL knowledge; generated code is readable; no ORM magic to debug                              |
| 2   | Secret encryption storage | Single encrypted JSONB blob per version            | Per-field encryption          | Simpler implementation; no requirement for field-level search on encrypted values                         |
| 3   | Worker architecture       | Shared Go module, two binary entrypoints           | Separate Go module for worker | Avoids domain code duplication; independent container lifecycle with zero added complexity                |
| 4   | Frontend framework        | Next.js 15 App Router                              | Vite + React SPA              | Server Components for public pages; cleaner `HttpOnly` cookie handling; better SEO                        |
| 5   | Free plan billing         | Truly free, no card required                       | Stripe Setup Intent upfront   | Reduces signup friction; live billing deferred to post-v1                                                 |
| 6   | Share link access         | No account required + optional password protection | Account required              | Maximises usability for external recipients; optional password preserves security control                 |
| 7   | Plan limit checking       | Materialized view refreshed every 5 minutes        | Real-time COUNT query         | Avoids COUNT query on every create request; eventual consistency (≤5 min lag) is acceptable at this scale |

---

## 24. Out of Scope

Explicitly excluded from v1, documented for future consideration:

- **Live Stripe billing** — upgrade UI present; no charge processing
- **Encryption key rotation** — single master key via env var; rotation is post-v1
- **KMS / HSM key management**
- **CI/CD secret injection** — no GitHub Actions / GitLab CI integration
- **Mobile app**
- **Self-hosted deployment guide**
- **Slack / Teams notifications**
- **Secret import** — no CSV import from 1Password, LastPass, Bitwarden
- **SAML / SSO** for enterprise orgs
- **IP allowlist** per workspace
- **Redis pub/sub WebSocket scale-out** — documented as scale path, not built
- **Field-level secret encryption** — single blob model chosen

---

_End of Document — Vaultly PRD v1.1_
