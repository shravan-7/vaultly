# Vaultly — Product Requirements Document

**Version:** 1.2
**Status:** Historical: the plan as first written, not what Vaultly does today
**Last Updated:** 2026-12-14
**Author:** Engineering

> **This describes intentions, not the product.** Parts were never built (magic
> link sign-in, the weekly digest, personal workspaces) or were built
> differently (Argon2id rather than bcrypt, chi rather than Gin). For what
> Vaultly does, read [ARCHITECTURE](ARCHITECTURE.md), [API_SPEC](API_SPEC.md),
> [SECURITY](SECURITY.md) and the [ADRs](adr/); for what's next, the
> [milestones](MILESTONES.md) and the GitHub issues.

### Changelog

| Version | Date       | Changes                                                                                                                                     |
| ------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| 1.0     | 2026-05-16 | Initial draft                                                                                                                               |
| 1.1     | 2026-05-16 | Monorepo structure; Next.js 15 frontend; 5 design clarifications resolved; additional docs plan added; free plan updated (no card required) |
| 1.2     | 2026-12-14 | Open source under AGPL-3.0, self-hosted first; Free/Pro plans removed; M6 re-planned around self-hosting (ADR-056)                       |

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
13. [Live Updates](#13-live-updates)
14. [Email Notifications](#14-email-notifications)
15. [File Export & Storage](#15-file-export--storage)
16. [Deployment & Licensing](#16-deployment--licensing)
17. [Rate Limiting](#17-rate-limiting)
18. [Frontend Pages & Sections](#18-frontend-pages--sections)
19. [API Design Guidelines](#19-api-design-guidelines)
20. [Database Schema (Conceptual)](#20-database-schema-conceptual)
21. [Milestones & Build Order](#22-milestones--build-order)
22. [Design Decisions Log](#23-design-decisions-log)
23. [Out of Scope](#24-out-of-scope)

---

## 1. Overview

**Vaultly** is an open-source, self-hosted, team-oriented credential and secret sharing platform, licensed under AGPL-3.0 (ADR-056). Teams store, share, and audit access to sensitive credentials — API keys, passwords, SSH keys, environment configs, and database credentials — organised by project vaults.

Secrets are encrypted at rest using AES-256-GCM at the application layer, with sensitive fields stored as a single encrypted JSONB blob per version. Members request access to vault collections; admins approve with optional time-limited grants. Every interaction with a secret is immutably logged. Secrets carry custom expiry dates with automated rotation reminders.

Vaultly serves both **individual users** (personal vaults) and **organisations** (team workspaces with RBAC), with secrets shareable within an org or cross-org via secure, optionally password-protected links — no Vaultly account required for recipients.

The project is structured as a **monorepo** containing a Go API backend, a Next.js 15 frontend, and all supporting documentation.

---

## 2. Goals & Non-Goals

### Goals

- Provide a secure, auditable credential store for individuals and teams
- Enforce strict tenant isolation — zero data bleed between organisations
- Make secret lifecycle management (create, version, expire, delete) first-class
- Tell people promptly about approvals and team activity: by email today, in the app and their own tools in Milestone 10
- Demonstrate production-grade Go backend patterns end-to-end
- Be easy to self-host: one machine, Docker Compose, Postgres and Redis; every external service optional

### Non-Goals

Decided against (docs/MILESTONES.md, "Out of Scope"):

- Client-side (zero-knowledge) encryption: Vaultly encrypts on the server, for an operator who is also the customer (ADR-056)
- Field-level secret encryption (single encrypted blob per version, by design)
- A hosted Vaultly run by the project (possible later under the same license, after the security review and KMS work)
- A mobile app and translations, not before 1.0
- Plans, billing or usage limits by tier — every instance is unlimited (ADR-056)

---

## 3. Users & Personas

### 3.1 Roles (per workspace)

| Role       | Permissions                                                                        |
| ---------- | ---------------------------------------------------------------------------------- |
| **Owner**  | Full control — delete org, transfer ownership, assign admins                          |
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

```mermaid
graph TD
    subgraph FE["Browser — Next.js 15 · TypeScript · TailwindCSS"]
        SSR["Server Components\nmarketing · share link view"]
        CSR["Client Components\nvault UI · real-time · forms"]
    end

    subgraph API["Go API Server — Chi"]
        HANDLERS["Auth · Vault · Secret · Audit Log Handlers"]
        LAYERS["Service → Repository — sqlc + pgx\nCrypto — AES-256-GCM"]
    end

    subgraph STORES["Data Stores"]
        PG["PostgreSQL — primary"]
        REDIS["Redis — cache + queue"]
    end

    subgraph WORKER["Go Worker — asynq · separate container"]
        JOBS["Email dispatch · Secret expiry checks\nAuto-revoke TTL grants · Soft-delete purge\nWeekly digest · Usage view refresh · Vault export"]
    end

    S3["AWS S3\nVault exports · .env exports · JSON downloads"]

    FE -- "HTTPS / WSS" --> API
    API --> PG
    API --> REDIS
    REDIS --> WORKER
    WORKER --> S3
```

**Two backend containers** share the same Go module but have different entrypoints:

- `cmd/api/main.go` — HTTP API server
- `cmd/worker/main.go` — asynq job consumer + cron scheduler

This keeps the codebase unified (shared service, repository, and crypto layers) while allowing independent restarts of the worker without touching the API.

---

## 5. Tech Stack

### Backend (Go)

| Concern                     | Package                                 |
| --------------------------- | --------------------------------------- |
| Router & middleware         | `go-chi/chi/v5`                         |
| PostgreSQL driver           | `jackc/pgx/v5`                          |
| Type-safe SQL codegen       | `sqlc-dev/sqlc`                         |
| DB migrations               | `golang-migrate/migrate/v4`             |
| Background jobs             | `hibiken/asynq`                         |
| Cron scheduling             | `robfig/cron/v3`                        |
| JWT                         | `golang-jwt/jwt/v5`                     |
| TOTP 2FA                    | `pquerna/otp`                           |
| Email                       | SMTP (`net/smtp`), `resendlabs/resend-go` |
| AWS S3                      | `aws/aws-sdk-go-v2`                     |
| Structured logging          | `uber-go/zap`                           |
| Config                      | `caarlos0/env/v11`                      |
| Env loading                 | `joho/godotenv`                         |
| Validation                  | `go-playground/validator/v10`           |
| Rate limiting               | Redis fixed-window counter (ADR-026)    |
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

**Why Next.js 15 over Vite + React:**

- Server Components handle the marketing pages and public `/share/[token]` view with zero client JS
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
│   │   │   │   └── main.go           ← HTTP server entrypoint
│   │   │   └── worker/
│   │   │       └── main.go           ← asynq worker entrypoint
│   │   ├── internal/
│   │   │   ├── api/
│   │   │   │   ├── handler/          ← HTTP handlers
│   │   │   │   ├── middleware/       ← auth, RBAC, rate limit         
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
│   │   │   ├── email/
│   │   │   │   ├── templates/        ← html/template files per email type
│   │   │   │   └── sender.go
│   │   │   ├── storage/              ← S3 upload / download / presign
│   │   │   ├── crypto/               ← AES-256-GCM encrypt / decrypt helpers
│   │   │   └── config/               ← env-tag loader, Config struct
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
│       │   ├── (auth)/               ← login, register, magic link
│       │   ├── (app)/                ← authenticated layout
│       │   │   ├── layout.tsx        ← sidebar, nav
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
│   └── adr/                         ← Architecture Decision Records (individual files)
│
├── docker/
│   ├── server.Dockerfile             ← the api and worker images
│   └── web.Dockerfile
│
├── deploy/                           ← the self-hosted Compose stack (Caddy)
│
├── docker-compose.yml                ← development infrastructure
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
| **`SECURITY.md`**        | M2, M4  | AES-256-GCM design (key source, nonce strategy, storage format), token lifecycle (JWT + refresh rotation), 2FA flows, share link threat model, and key rotation (M6).  |
| **`API_SPEC.md`**        | M2–M10  | Every endpoint — method, path, auth requirement, request body, response shape, error codes. Frontend and backend must agree on this contract before either side builds against it. |
| **`ARCHITECTURE.md`**    | M1      | Expanded system diagram, data flow narrative, live updates, worker task flow, tenant isolation strategy, scale-out notes.                                                  |
| **`docs/adr/`**          | ongoing | Architecture Decision Records (ADRs). Individual files per decision; new entries added as major choices are made during development.                                              |

**Recommended writing order:**
`ENV_VARS.md` → `DATABASE_SCHEMA.md` → `SECURITY.md` → `API_SPEC.md` → `ARCHITECTURE.md` → `docs/adr/`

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
- **Passkeys** — WebAuthn; the second step, or a whole sign-in with the device's PIN or biometric (ADR-082)
- 2FA optional for members and viewers; mandatory for Owners and Admins (ADR-052)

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
| **Personal**     | Auto-created on signup. Single user. No invites. Cannot be deleted while the account exists.              |
| **Organisation** | Created manually. Supports members, RBAC, invites.                                                        |

### 9.3 Signup Control

There are no plan limits (ADR-056). The operator decides who can create an account:

- `SIGNUP_MODE=open` — anyone can register (the default)
- `SIGNUP_MODE=invite` — only someone holding a pending workspace invitation can register
- `SIGNUP_MODE=closed` — nobody can register
- On an instance with no accounts yet, the first registration is always allowed, so a closed or invite-only instance can be set up
- Optionally, `SIGNUP_ALLOWED_DOMAINS` restricts registration to email domains (for example, the company's)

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
| **Secure Note**         | `label`, `content` (Slice 9.2)                                                   |

Any type can also carry custom fields (name, value, hidden), encrypted with its values (Slice 9.2, ADR-069).

Common metadata on all secrets (plaintext — not sensitive, used for display and search): `tags[]`, `description`, `environment_tag` (prod / staging / dev / other), `expires_at`, `status`, `created_by`, `created_at`, `updated_at`, `deleted_at`.

### 10.2 Encryption Design

- **Algorithm:** AES-256-GCM (provides confidentiality + integrity)
- **Master key:** 32-byte hex string from `VAULT_MASTER_KEY` env var; application exits on startup if absent
- **Per-version nonce:** Unique random 12-byte nonce generated for every encryption operation
- **Storage format:** All sensitive fields serialised to JSON → encrypted → stored as `base64(nonce || ciphertext)` in `secret_versions.fields_enc TEXT`
- **Plaintext fields:** Label, tags, description, environment_tag, expires_at — safe for display and querying
- **Decryption trigger:** Explicit user action only (view or export) — never returned speculatively in list responses
- **Key rotation:** key ids per encrypted value and a re-encryption command (Slice 6.4, ADR-056)

### 10.3 Versioning

- Every save (create or update) auto-generates a new `secret_versions` row with an incremented `version_number`
- Users can attach a human-readable label to any version (e.g. `pre-rotation`, `backup-jan`)
- Restoring an old version creates a **new version** as a copy — history is never mutated
- Version retention: versions are kept until the secret itself is purged
- Viewing or restoring a version is recorded in the audit log

### 10.4 Expiry

- `expires_at` optional and custom per-secret — no system default
- Daily cron at 00:00 UTC transitions secrets past their `expires_at` to `status = expired`
- 7 days before expiry: email to the workspace's owners and admins (Slice 5.3), and a notification in the app (Slice 10.1)
- Expired secrets remain readable by authorised users (UI shows a banner) but access requests against them are blocked
- Expired secrets are not auto-deleted

### 10.5 Soft Delete & Purge

| Action     | Behaviour                                                                                             |
| ---------- | ----------------------------------------------------------------------------------------------------- |
| Delete     | Sets `deleted_at`; moves to Trash; hidden from normal views                                           |
| Restore    | Admin clears `deleted_at`; secret returns to active state; audit logged                               |
| Auto-purge | Worker permanently deletes secrets where `deleted_at` exceeds `TRASH_RETENTION_DAYS` (default 30)     |
| Hard purge | Removes `secrets` row + all `secret_versions` rows; irreversible                                      |

---

## 11. Access Request & Approval Workflow

### 11.1 State Machine

```mermaid
stateDiagram-v2
    [*] --> PENDING : Member submits request
    PENDING --> APPROVED : Admin approves (grant created)
    PENDING --> REJECTED : Admin rejects (reason stored, member notified)
    PENDING --> WITHDRAWN : Requester withdraws
    APPROVED --> EXPIRED : Time-limited grant runs out
    APPROVED --> [*] : Permanent grant
    EXPIRED --> [*]
    REJECTED --> [*]
    WITHDRAWN --> [*]
```

### 11.2 Rules

- Any member can request access to any vault in their org they don't currently have
- Only Admins and Owners can approve or reject
- On approval, admin sets a time-limited grant (hours/days) or permanent access
- Time-limited grants auto-revoked by the worker when TTL elapses
- Rejected requests include an optional reason message
- Member may re-request after rejection (no cooldown in v1), and may withdraw a pending request
- One pending request per person per vault; at most 20 new requests per person per hour
- A permanent approval is simply `approved` with no expiry (the separate `ACTIVE` state is folded into it, Slice 3.2)
- Requests are for vaults, not secrets: a vault whose secrets have all expired can still be requested (the earlier "blocked against expired secrets" rule was dropped in Slice 3.2)

### 11.3 Notifications Triggered

| Event             | In-app (Slice 10.1) | Email (unless turned off) |
| ----------------- | ------------------- | ------------------------- |
| Request submitted | Owner and admins    | Owner and admins          |
| Request approved  | Requesting member   | Requesting member         |
| Request rejected  | Requesting member   | Requesting member         |
| TTL grant ending  | Affected member     | Affected member           |
| TTL grant expired | Affected member     | Affected member           |

Secrets about to expire, invitations, role changes, two-factor resets and
webhooks turned off notify the same way. Each person chooses per kind whether it also comes by
email; the two-factor reset email always does (ADR-073).

### 11.4 Webhooks (Slice 10.2)

- Owners and admins send a workspace's audit events, chosen one by one, to
  their own URLs: who did what, to what, signed, never a secret's value
- Or to a Slack, Discord or Microsoft Teams channel, as a message; an access
  request links to where it's reviewed (Slice 10.3)
- Failed deliveries are retried for about 11 hours; the latest are shown with
  the receiver's answer and can be sent again
- One that keeps failing for three days is turned off, and the owner and
  admins are told
- They reach only the public internet unless the operator allows a network

---

## 12. Audit Log System

### 12.1 Design Principles

- Append-only `audit_logs` table — rows are **never updated**, and deleted only by the operator's retention, if there is one
- Written synchronously within the same DB transaction as the action where feasible; otherwise dispatched as an asynq job with at-least-once delivery
- Retention: unlimited by default. `AUDIT_RETENTION_DAYS` (at least 30) has the worker delete older rows (Slice 10.4, ADR-076)
- Streaming: the operator can send every entry to a SIEM, as JSON lines over HTTP or syslog over TLS (Slice 10.4)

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
| `access.withdrawn`          | Requester withdraws a pending request       |
| `access.revoked`            | TTL elapsed (system) or admin manual revoke |
| `vault.created`             | New vault created                           |
| `vault.deleted`             | Vault deleted                               |
| `vault.access_granted`      | Admin grants vault access; user + expiry in metadata (Slice 3.1) |
| `vault.access_revoked`      | Admin revokes vault access; the person's share links into it revoked |
| `vault.exported`            | Vault ZIP export initiated                  |
| `member.invited`            | Invite link generated                       |
| `member.joined`             | Invite accepted                             |
| `member.removed`            | Member removed from workspace               |
| `member.role_changed`       | Role updated; old + new role in metadata    |
| `member.left`               | Member left; share links revoked            |
| `workspace.ownership_transferred` | Owner handed the workspace to an admin; from + to in metadata |

### 12.4 Querying & Export

- Filterable by: `actor_id`, `resource_id`, `action`, date range
- Cursor-paginated (log tables grow large; offset pagination degrades)
- CSV export triggers a background job — file uploaded to S3, presigned download link emailed to requester

---

## 13. Live Updates

Notifications and changes to what's on screen reach an open page over
**server-sent events** (`GET /events`, Slice 10.5, ADR-077), authenticated like
any request and published through **Redis pub/sub**, so they reach a user on
any API instance. Events say which kind of thing changed; the page loads it
again. Removing someone from a workspace or signing them out ends their stream
at once. Without the stream the app polls, and is the same a little later. The
in-memory WebSocket hub this section once specified was written for a hosted
service and was dropped (MILESTONES.md, "Changes from the original plan").

---

## 14. Email Notifications

**Provider:** any SMTP server, or Resend (`resendlabs/resend-go`), chosen by `MAIL_DRIVER` (ADR-040, ADR-056)
**Dispatch:** All emails enqueued as asynq jobs, sent by the worker — never blocking an API response.
**Templates:** Go `html/template` files in `internal/email/templates/`, one per type, sharing a base layout.

| Email                           | Trigger                     | Recipients               |
| ------------------------------- | --------------------------- | ------------------------ |
| Email verification              | Signup                      | New user                 |
| Magic link                      | Magic link auth request     | Requesting user          |
| Invite                          | Admin sends invite          | Invited email address    |
| Member joined                   | Invite accepted             | Org admins               |
| Member removed                  | Admin removes member        | Removed member           |
| Role changed                    | Role change or transfer     | The person               |
| Access request submitted        | Member submits              | All org admins           |
| Access request approved         | Admin approves              | Requesting member        |
| Access request rejected         | Admin rejects               | Requesting member        |
| TTL grant expiring (1h warning) | Worker cron                 | Member holding the grant |
| Secret expiry warning           | 7 days before `expires_at`  | Creator + vault admins   |
| Weekly team digest              | Every Monday 08:00 UTC      | All active org members   |
| Export ready                    | Worker completes export     | Requesting user          |
| Audit log CSV ready             | Worker completes CSV export | Requesting admin         |

---

## 15. File Export & Storage

### 15.1 Export Types

| Format              | Contents                                             | Notes                                                                            |
| ------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------------- |
| **Full vault ZIP**  | All secrets decrypted, one JSON file per secret type | AES-encrypted ZIP; decryption password emailed separately from the download link |
| **`.env` file**     | `API Key` and `Environment File` secrets only        | Standard `KEY=VALUE` format                                                      |
| **Per-secret JSON** | Single secret's decrypted fields                     | Direct download endpoint — never stored                                          |

### 15.2 Async Export Flow

1. User calls `POST /api/v1/vaults/:id/export` with desired format
2. API validates permissions, enqueues asynq export job, returns `202 Accepted` with `{ "job_id": "..." }`
3. Worker decrypts secrets, generates file, writes it to export storage
4. Worker creates a download link (1-hour TTL), enqueues email job
5. User receives "Export ready" email with the download link
6. `vault.exported` audit event written

### 15.3 Storage

Export files go to **local disk** by default (`EXPORT_STORAGE=local`, a directory on a mounted volume), served by the API through a short-lived signed download link. `EXPORT_STORAGE=s3` uses any S3-compatible service (AWS S3, MinIO, R2) with presigned URLs instead.

```
{workspace_id}/
  {export_id}/
    vault-{vault_name}-{date}.zip
    vault-{vault_name}-{date}.env
```

The worker deletes export files after **7 days**, whichever storage is used.

---

## 16. Deployment & Licensing

Vaultly is free software under **AGPL-3.0-only** (ADR-056). Anyone may run, change and share it; whoever offers a modified Vaultly to users over a network must offer them its source. The web app's footer links to the source of the running version (`SOURCE_URL`, read at run time).

There are **no plans, tiers or billing**. Every instance has every feature, without limits.

**Supported deployment:** Docker Compose on one machine — API, worker, web app, PostgreSQL 17 and Redis 7, behind a TLS reverse proxy. Published container images are versioned with each release.

| Dependency       | Required | Notes                                                        |
| ---------------- | -------- | ------------------------------------------------------------ |
| PostgreSQL 17    | Yes      | The only data store                                          |
| Redis 7          | Yes      | Job queue, rate limits, short-lived codes                    |
| Email            | Yes      | Any SMTP server, or Resend                                   |
| Google / GitHub  | No       | Social sign-in, on when the client credentials are set       |
| S3-compatible    | No       | Export storage; local disk otherwise                         |

**Upgrades:** migrations run on start-up and must upgrade cleanly from any earlier release. Breaking configuration changes are called out in the release notes.

---

## 17. Rate Limiting

**Implementation:** Redis fixed-window counter on go-redis (ADR-026; replaces the originally planned `ulule/limiter/v3`, which is unmaintained and pulls in gin)
**Scope:** Per `user_id` for authenticated endpoints; per IP for auth endpoints.

| Endpoint Group                               | Default limit     | Setting                 |
| -------------------------------------------- | ----------------- | ----------------------- |
| All authenticated API endpoints              | 300 req/min/user  | `RATE_LIMIT_USER_RPM`   |
| Auth endpoints (login, register, magic link) | 10 req/min per IP | `RATE_LIMIT_AUTH_RPM`   |

Rate limit headers on every response:

```
X-RateLimit-Limit: 300
X-RateLimit-Remaining: 287
X-RateLimit-Reset: 1716000060
```

Exceeded limits → `HTTP 429 Too Many Requests`.

---

## 18. Frontend Pages & Sections

### 18.1 Public Pages (Server Components)

| Route             | Page                                                                      |
| ----------------- | ------------------------------------------------------------------------- |
| `/`               | Homepage — what Vaultly is, features, link to the source                  |
| `/signin`         | Sign in — email/pass, Google, GitHub, magic link tabs                    |
| `/signup`         | Sign up — subject to the instance's signup mode                           |
| `/invite/[token]` | Accept org invitation                                                     |
| `/share/[token]`  | Share link viewer — optional password gate, then decrypted secret display |

### 18.2 App Pages (authenticated)

| Route                            | Page                                                          |
| -------------------------------- | ------------------------------------------------------------- |
| `/dashboard`                    | Dashboard — recent activity feed, quick stats                 |
| `/vaults`                       | Vault list + search                                           |
| `/vaults/[id]`                  | Vault detail — secret list, filter by type / env / tag        |
| `/vaults/[id]/secrets/new`      | Create secret — type selector → structured form               |
| `/vaults/[id]/secrets/[sid]`    | Secret detail — view, copy, version history, metadata, expiry |
| `/access-requests`              | Member view — submitted requests and statuses                 |
| `/audit-log`                    | Filterable, cursor-paginated audit log                        |
| `/settings/profile`             | Name, avatar, password change                                 |
| `/settings/2fa`                 | TOTP setup/disable, email OTP toggle, backup codes            |
| `/settings/workspace`           | Workspace name, slug, logo, danger zone                       |
| `/settings/members`             | Member list, invite, role change, remove                      |

### 18.3 Admin Pages

| Route                        | Page                                                                |
| ---------------------------- | ------------------------------------------------------------------- |
| `/admin`                 | Org overview — counts                                               |
| `/admin/access-requests` | All pending requests — approve with TTL setter / reject with reason |
| `/admin/audit-log`       | Full audit log + CSV export trigger                                 |
| `/admin/share-links`     | Active share links — view, revoke                                   |
| `/admin/members`         | Full member management                                              |

### 18.4 Next.js Middleware (`proxy.ts`)

- Redirects unauthenticated users from protected routes to `/signin`
- Redirects authenticated users away from `/signin` and `/signup` to `/dashboard`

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

**Standard error codes:** `unauthorized`, `forbidden`, `not_found`, `validation_error`, `rate_limit_exceeded`, `internal_error`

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
  id, name, slug, type, owner_id,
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

## 22. Milestones

Vaultly development is organized into **7 milestones**, each delivering vertical slices of functionality. Each milestone is demoable and provides incremental value.

**Total Timeline:** ~20 weeks

### Milestone Overview

| Milestone | Goal | Status |
|-----------|------|--------|
| **M1** | MVP: Personal Password Manager | ✅ Complete |
| **M2** | Team Collaboration | ✅ Complete |
| **M3** | Access Control & Governance | ✅ Complete |
| **M4** | Security Hardening | ✅ Complete |
| **M5** | Advanced Features | ✅ Complete |
| **M6** | Open Source & Self-Hosting | ✅ Complete (v0.1.0) |
| **M7** | Hardening & Self-Service | ✅ Complete (v0.2.0) |
| **M8** | Programmatic Access | ✅ Complete (v0.3.0) |
| **M9** | Onboarding & Administration | ✅ Complete (v0.4.0) |
| **M10** | Notifications & Integrations | ✅ Complete (v0.5.0) |
| **M11** | Operations & Scale | ✅ Complete (v0.6.0) |
| **M12** | Trust & Assurance | ✅ Complete (v0.7.0) |

### Milestone 1: MVP — Personal Password Manager (4 weeks)

**User Journey:** Sign up → Login → Create workspace → Create vault → Store secret → View/reveal secret

**Vertical Slices:**
- Auth UI (login/register pages)
- Workspaces (multiple workspaces per user)
- Vaults (organize credentials into vaults)
- Secret CRUD (5 types with AES-256-GCM encryption)
- Versioning (history and restore)
- Expiry & Tags (optional expiry, tag filtering)
- Audit Logging (append-only event log)
- Share Links (secure cross-org sharing)

**Scope:** Single-user only (workspace owner only). No team features, no 2FA, no rate limiting.

### Milestone 2: Team Collaboration (3 weeks)

**Goal:** Multiple users can collaborate in the same workspace with role-based access control.

**Vertical Slices:**
- Email Verification Integration (required for team features)
- Minimal Worker Service (email dispatch via asynq)
- Workspace Memberships Backend (multiple users per workspace)
- Member Invitations (invite links, email dispatch)
- Member Management UI (member list, invite form, role changer)
- Role-Based Access Control (RequireRole service guard)
- Workspace Transfer (transfer ownership)

**Roles:** Owner, Admin, Member, Viewer. Email verification required for invites.

### Milestone 3: Access Control & Governance (3 weeks)

**Goal:** Members can request access to specific vaults; admins approve with optional time-limited grants.

**Vertical Slices:**
- Vault Access Grants (per-vault access, direct grant and revoke)
- Access Requests (request, approve with optional expiry, reject, withdraw)
- Grant Expiry (auto-revoke, warning and expiry emails, extension)
- Access Review & Audit (access overview, my access, audit filters)

**Capabilities:** Per-vault access control, time-limited grants, access request workflow.

### Milestone 4: Security Hardening (2 weeks)

**Goal:** Strong authentication, email verification required, OAuth options.

**Vertical Slices:**
- Email Verification Required (mandatory for all users)
- TOTP 2FA (authenticator app, backup codes)
- Email OTP 2FA (fallback 2FA method)
- 2FA Mandatory for Admins/Owners (enforced at app level)
- 2FA UI (setup, verify, settings)
- Google OAuth (OAuth2 integration)
- GitHub OAuth (OAuth2 integration)

**Security:** Email verification mandatory, 2FA mandatory for admins, multiple OAuth providers supported.

### Milestone 5: Advanced Features (3 weeks)

**Goal:** Enhanced secret management features.

**Vertical Slices:**
- Share Link Activity (view history, status filter, opt-in email when a link is opened)
- Share Link Options (custom expiry, sharing older versions, the sharer named on the public page)
- Secret Expiry Warnings (warning emails, "expiring soon", extend)
- Advanced Filtering & Search (multi-value filters, ranked search, cursor paging, workspace search)
- Saved Filters
- Version Comparison (timeline, field-by-field comparison, restore preview)

**Features:** Enhanced share links, expiry warnings, advanced filtering, version comparison.

### Milestone 6: Open Source & Self-Hosting (4 weeks)

**Goal:** Anyone can run Vaultly on their own machine from a published release (ADR-056).

**Vertical Slices:**
- Remove Plans (plan column, pricing and billing pages; one configurable rate limit)
- Instance Settings (SMTP in production, signup modes, source link)
- Container Images & Compose (Dockerfiles, migrations on start-up, self-hosting guide)
- Master Key Rotation (key ids per blob, re-encryption command)
- Worker Jobs (purge, health)
- Vault Export (encrypted ZIP, .env; local disk or S3-compatible storage)
- Releases (versioned images, changelog, upgrade and backup guide)

### Milestones 7–12

The plan after the open-source release (M7 Hardening & Self-Service, M8
Programmatic Access, M9 Onboarding & Administration, M10 Notifications &
Integrations, M11 Operations & Scale, M12 Trust & Assurance) is kept in
[MILESTONES.md](MILESTONES.md) and ROADMAP.md, not repeated here. The
original real-time WebSocket milestone was replaced by M10, with live
updates over server-sent events (Slice 10.5).

### Documentation

See **[MILESTONES.md](MILESTONES.md)** for complete details on each milestone, including:
- Detailed slice descriptions
- Acceptance criteria for each slice
- Technical notes and implementation guidance
- Scope boundaries and deferred features

---

## 23. Design Decisions Log

Seed entries — full ADR format in `docs/adr/` (individual files, numbered sequentially).

| #   | Decision                  | Chosen                                             | Rejected                      | Rationale                                                                                                 |
| --- | ------------------------- | -------------------------------------------------- | ----------------------------- | --------------------------------------------------------------------------------------------------------- |
| 1   | SQL access pattern        | `sqlc` (type-safe query codegen)                   | GORM                          | Forces real SQL knowledge; generated code is readable; no ORM magic to debug                              |
| 2   | Secret encryption storage | Single encrypted JSONB blob per version            | Per-field encryption          | Simpler implementation; no requirement for field-level search on encrypted values                         |
| 3   | Worker architecture       | Shared Go module, two binary entrypoints           | Separate Go module for worker | Avoids domain code duplication; independent container lifecycle with zero added complexity                |
| 4   | Frontend framework        | Next.js App Router                                 | Vite + React SPA              | Server Components for public pages; cleaner `HttpOnly` cookie handling; better SEO                        |
| 5   | Free plan billing         | ~~Truly free, no card required~~ Superseded by #8  | —                             | —                                                                                                         |
| 6   | Share link access         | No account required + optional password protection | Account required              | Maximises usability for external recipients; optional password preserves security control                 |
| 7   | Plan limit checking       | ~~Materialized view refreshed every 5 minutes~~ Superseded by #8 | Real-time COUNT query | Avoids COUNT query on every create request; eventual consistency (≤5 min lag) is acceptable at this scale |
| 8   | Distribution model        | Open source (AGPL-3.0-only), self-hosted first, no plans | Hosted SaaS with Free/Pro plans | Server-side encryption fits an operator who is the customer; trust through readable code (ADR-056) |

---

## 24. Out of Scope

Decided against, so they aren't re-argued without new reasons (the same list
as [MILESTONES.md](MILESTONES.md)):

- **Client-side (zero-knowledge) encryption** — Vaultly encrypts on the server (ADR-056)
- **Field-level secret encryption or a table per secret type** — single blob model chosen (ADR-002)
- **A hosted Vaultly** — possible later under the same license, after the security review and KMS work
- **A mobile app** and **translations** — not before 1.0
- **HSMs** other than through a KMS (Slice 12.1)

Once listed here and since built or planned: KMS (12.1), CI/CD secret access (Milestone 8), secret import (9.1), chat notifications (10.3), SSO through OIDC (9.4), live updates (10.5) and IP allowlists (12.3).

---

_End of Document — Vaultly PRD_
