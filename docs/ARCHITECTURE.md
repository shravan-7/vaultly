# Vaultly — Architecture

**Version:** 1.0
**Last Updated:** 2026-05-16

---

## Table of Contents

1. [System Overview](#1-system-overview)
2. [Service Breakdown](#2-service-breakdown)
3. [Request Lifecycle (API)](#3-request-lifecycle-api)
4. [Layered Architecture (Go)](#4-layered-architecture-go)
5. [Worker & Background Jobs](#5-worker--background-jobs)
6. [WebSocket Hub Design](#6-websocket-hub-design)
7. [Tenant Isolation Strategy](#7-tenant-isolation-strategy)
8. [Next.js Frontend Architecture](#8-nextjs-frontend-architecture)
9. [Data Flow: Secret Create](#9-data-flow-secret-create)
10. [Data Flow: Secret View (Reveal)](#10-data-flow-secret-view-reveal)
11. [Data Flow: Access Request Approval](#11-data-flow-access-request-approval)
12. [Data Flow: Vault Export](#12-data-flow-vault-export)
13. [Scale-Out Notes](#13-scale-out-notes)

---

## 1. System Overview

```
                        ┌─────────────────────────────────┐
                        │         Browser Client           │
                        │  Next.js 15 · React · TS        │
                        │                                  │
                        │  Server Components (SSR)         │
                        │  Client Components (SPA shell)   │
                        │  WebSocket client                │
                        └────────┬───────────┬────────────┘
                                 │           │
                         HTTPS   │           │ WSS
                                 │           │
               ┌─────────────────▼───────────▼──────────────┐
               │              Go API Server                  │
               │                  :8080                      │
               │                                             │
               │   Gin router · Middleware chain             │
               │   Handler → Service → Repository            │
               │   Crypto layer (AES-256-GCM)                │
               │   WebSocket Hub (in-memory)                 │
               └──────────┬──────────────────┬──────────────┘
                          │                  │
              ┌───────────▼──┐     ┌─────────▼────────────┐
              │  PostgreSQL  │     │        Redis           │
              │     :5432    │     │        :6379           │
              │              │     │                        │
              │  Primary DB  │     │  Job queue (asynq)     │
              │  All tables  │     │  Rate limit counters   │
              │  Audit log   │     │  OTP / magic link TTLs │
              │  Schema ver. │     │  WS unlock sessions    │
              └──────────────┘     └──────────┬─────────────┘
                                              │
                              ┌───────────────▼──────────────┐
                              │       Go Worker Service       │
                              │           (asynq)             │
                              │                               │
                              │  Reads jobs from Redis queue  │
                              │  Shares domain code with API  │
                              │  No HTTP server               │
                              └───────────────┬───────────────┘
                                              │
                              ┌───────────────▼──────────────┐
                              │           AWS S3              │
                              │   vaultly-exports bucket      │
                              └──────────────────────────────┘
```

---

## 2. Service Breakdown

| Service    | Language      | Entry Point          | Exposed Port | Role                                     |
| ---------- | ------------- | -------------------- | ------------ | ---------------------------------------- |
| `api`      | Go            | `cmd/api/main.go`    | `8080`       | HTTP REST API + WebSocket server         |
| `worker`   | Go            | `cmd/worker/main.go` | None         | Background job consumer + cron scheduler |
| `web`      | Next.js       | `app/` (App Router)  | `3000`       | Frontend — SSR + client SPA              |
| `postgres` | PostgreSQL 16 | —                    | `5432`       | Primary relational database              |
| `redis`    | Redis 7       | —                    | `6379`       | Job queue, cache, ephemeral state        |

`api` and `worker` are compiled from the **same Go module** (`apps/api/go.mod`) with different `main` packages. They share all `internal/` code — service, repository, crypto, email, storage layers.

---

## 3. Request Lifecycle (API)

Every authenticated, workspace-scoped API request passes through this middleware chain before reaching a handler:

```
Incoming HTTP Request
        │
        ▼
┌──────────────────┐
│  RecoveryMiddle  │  Catches panics; returns 500 without crashing the server
│  ware            │
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  RequestLogger   │  Logs method, path, status, latency, request_id (Zap)
│  Middleware      │  Attaches X-Request-ID to every response
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  CORSMiddleware  │  Validates Origin against APP_CORS_ORIGINS; sets headers
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  RateLimit       │  Checks Redis counter for IP (auth routes) or user_id
│  Middleware      │  Returns 429 if exceeded; sets X-RateLimit-* headers
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  Auth            │  Parses + validates JWT; injects user_id into context
│  Middleware      │  Returns 401 if missing/expired/invalid
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  Workspace       │  Reads X-Workspace-ID header; loads membership row;
│  Middleware      │  injects workspace_id + role into context
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  PlanGuard       │  (create routes only) Loads workspace_usage view;
│  Middleware      │  returns 403 plan_limit_reached if limit exceeded
└────────┬─────────┘
         │
         ▼
┌──────────────────┐
│  Handler         │  Parses + validates request body (validator/v10)
│                  │  Calls service method
│                  │  Writes JSON response envelope
└──────────────────┘
```

---

## 4. Layered Architecture (Go)

```
┌────────────────────────────────────────────────────────────┐
│                        Handler Layer                        │
│  (internal/api/handler/)                                    │
│                                                             │
│  · Parse request body into DTO struct                       │
│  · Validate with go-playground/validator                    │
│  · Extract user_id, workspace_id, role from context         │
│  · Call ONE service method                                  │
│  · Write response envelope                                  │
│  · No business logic. No SQL. No crypto.                    │
└─────────────────────────────┬──────────────────────────────┘
                              │ calls
┌─────────────────────────────▼──────────────────────────────┐
│                       Service Layer                         │
│  (internal/service/)                                        │
│                                                             │
│  · All business logic lives here                            │
│  · Calls RequireRole() to enforce permissions               │
│  · Orchestrates repository calls                            │
│  · Calls crypto.Encrypt / crypto.Decrypt                   │
│  · Enqueues asynq jobs for async work                       │
│  · Emits audit log events                                   │
│  · Knows nothing about HTTP (no gin.Context)                │
│  · Depends on Repository INTERFACES, not concrete impls     │
└──────────────┬────────────────────┬────────────────────────┘
               │ calls              │ calls
┌──────────────▼────────┐  ┌───────▼────────────────────────┐
│   Repository Layer    │  │       Crypto Layer              │
│  (internal/           │  │  (internal/crypto/)             │
│   repository/)        │  │                                 │
│                       │  │  · Encrypt(plaintext) → string  │
│  · Interface defined  │  │  · Decrypt(ciphertext) → []byte │
│    in service package │  │  · Uses AES-256-GCM             │
│  · Postgres impl uses │  │  · Reads VAULT_MASTER_KEY       │
│    sqlc-generated     │  │    once at startup              │
│    functions + pgx    │  └─────────────────────────────────┘
│  · Mock impl for      │
│    unit tests         │
│  · All queries        │
│    scoped by          │
│    workspace_id       │
└───────────────────────┘
```

### Dependency Rule

Dependencies only flow **downward**:

```
Handler → Service → Repository (interface)
                 → Crypto
                 → Storage (S3)
                 → Email (enqueue job)
                 → WebSocket Hub (broadcast)
```

The handler never touches the repository directly. The repository never calls the service. This means:

- Services are 100% unit-testable with mock repositories (no database, no HTTP)
- Handlers are thin and easily swappable
- The crypto layer has no dependencies on the rest of the app

---

## 5. Worker & Background Jobs

The worker is an asynq consumer. It reads jobs from Redis queues and executes them. It shares all of `internal/` with the API — same service and repository code.

### Queue Priority

| Queue      | Priority | Job types                                                     |
| ---------- | -------- | ------------------------------------------------------------- |
| `critical` | 5        | Magic link email, OTP email, email verification, invite email |
| `default`  | 1        | Access request notifications, expiry warnings, member events  |
| `low`      | 1        | Weekly digest, vault export, CSV export, audit log cleanup    |

### Job Definitions

All jobs are defined in `internal/worker/tasks/`. Each job type has:

- A `TaskType` constant (e.g. `"email:magic_link"`)
- A payload struct (serialised to JSON for Redis)
- A handler function that the asynq server calls on dequeue

```
internal/worker/tasks/
  email_magic_link.go
  email_otp.go
  email_verification.go
  email_invite.go
  email_access_request.go
  email_expiry_warning.go
  email_weekly_digest.go
  email_export_ready.go
  vault_export.go
  audit_csv_export.go
  revoke_ttl_grant.go
  purge_deleted_secrets.go
```

### Cron Jobs

Registered in `internal/worker/scheduler/scheduler.go` using `robfig/cron/v3`:

| Schedule      | Job                   | Action                                                                                                                             |
| ------------- | --------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `0 0 * * *`   | Expiry check          | Query secrets where `expires_at <= now()` and `status = active`; set `status = expired`; enqueue expiry warning emails             |
| `0 2 * * *`   | Purge deleted secrets | Hard-delete secrets where `deleted_at` exceeds plan retention window                                                               |
| `0 8 * * 1`   | Weekly digest         | Aggregate workspace activity for the past 7 days; enqueue digest emails                                                            |
| `*/5 * * * *` | Usage view refresh    | `REFRESH MATERIALIZED VIEW CONCURRENTLY workspace_usage`                                                                           |
| `*/1 * * * *` | TTL grant check       | Query `access_requests` where `grant_expires_at <= now()` and `status = approved`; revoke vault_membership; notify affected member |

---

## 6. WebSocket Hub Design

The hub manages all active WebSocket connections in memory. Each connection is associated with a `user_id` and `workspace_id`.

```
┌──────────────────────────────────────────────────┐
│                    WS Hub                         │
│  (internal/websocket/hub.go)                      │
│                                                   │
│  clients map[workspace_id]map[user_id]*Client     │
│  broadcast chan Message                            │
│  register  chan *Client                            │
│  unregister chan *Client                           │
│                                                   │
│  Run() loop:                                      │
│    select {                                       │
│      case c := <-register:   clients[ws][u] = c  │
│      case c := <-unregister: delete(clients...)  │
│      case m := <-broadcast:  fan out to targets  │
│    }                                              │
└──────────────────────────────────────────────────┘
         ▲                    ▲
         │ register           │ BroadcastToWorkspace(ws_id, msg)
         │                    │ BroadcastToUser(user_id, msg)
         │                    │ DisconnectUser(user_id)
┌────────┴────────┐   ┌───────┴────────────────────┐
│  Client         │   │  Service Layer              │
│  (per conn)     │   │  (calls Hub after action)   │
│                 │   └────────────────────────────┘
│  user_id        │
│  workspace_id   │
│  send chan []byte│
│  conn *ws.Conn  │
│                 │
│  writePump()    │  reads from send channel, writes to ws
│  readPump()     │  reads pings/pongs, detects disconnect
└─────────────────┘
```

**Fan-out targeting:**

- `BroadcastToWorkspace(id, msg)` — sends to all connected users in a workspace (e.g. `member.joined`)
- `BroadcastToUser(id, msg)` — sends to a specific user across all their connections (e.g. `access_request.approved`)
- `BroadcastToRole(ws_id, role, msg)` — sends to all admins/owners in a workspace (e.g. `access_request.new`)
- `DisconnectUser(id)` — closes all connections for a user (called on member removal)

**Scale-out path (post-v1):** Replace the in-memory `clients` map with a Redis pub/sub adapter. Each API instance subscribes to its workspace channels. The service layer publishes to Redis instead of calling the hub directly. The hub receives from Redis and fans out to local connections.

---

## 7. Tenant Isolation Strategy

Three independent enforcement layers — all three must be in place:

### Layer 1: Repository Query Scoping

Every `sqlc` query for tenant-scoped data requires `workspace_id` as a parameter. The generated Go function signature makes it impossible to call without providing it:

```go
// Generated by sqlc — you cannot call this without workspace_id
func (q *Queries) GetSecretByID(ctx context.Context, arg GetSecretByIDParams) (Secret, error)

type GetSecretByIDParams struct {
    ID          uuid.UUID
    WorkspaceID uuid.UUID  // required — no default, no omitempty
}
```

### Layer 2: Middleware Context Injection

`WorkspaceMiddleware` verifies that the calling user is an active member of the requested workspace before any handler runs. The `workspace_id` injected into context comes from this verified membership check — not from a user-supplied request body field.

```go
// Handler extracts from verified context — not from request body
workspaceID := middleware.WorkspaceIDFromCtx(ctx)  // safe
// NOT: workspaceID := req.WorkspaceID             // unsafe — user-controlled
```

### Layer 3: No Cross-Tenant Joins

No SQL query joins across workspaces. There are no queries of the form:

```sql
SELECT * FROM secrets WHERE type = 'api_key'  -- missing workspace_id — forbidden pattern
```

`sqlc` YAML config enforces that all query files in the `queries/` directory are reviewed in code review for the presence of `workspace_id` filters.

---

## 8. Next.js Frontend Architecture

```
apps/web/app/
│
├── (marketing)/              ← Route group — public layout (no auth)
│   ├── layout.tsx            ← Marketing nav + footer (Server Component)
│   ├── page.tsx              ← Homepage (Server Component — full SSR)
│   └── pricing/page.tsx      ← Pricing page (Server Component)
│
├── (auth)/                   ← Route group — auth layout
│   ├── layout.tsx            ← Centered card layout
│   ├── login/page.tsx        ← Client Component (form interactions)
│   └── register/page.tsx     ← Client Component
│
├── (app)/                    ← Route group — authenticated app shell
│   ├── layout.tsx            ← Sidebar + topbar + WS Provider (Server+Client)
│   ├── dashboard/page.tsx
│   ├── vaults/
│   │   ├── page.tsx          ← Vault list
│   │   └── [id]/
│   │       ├── page.tsx      ← Vault detail
│   │       └── secrets/
│   │           ├── new/page.tsx
│   │           └── [sid]/page.tsx
│   ├── audit-log/page.tsx
│   ├── access-requests/page.tsx
│   ├── admin/
│   └── settings/
│
├── share/[token]/            ← Public — Server Component fetches link metadata
│   └── page.tsx              ← Renders password gate or secret viewer
│
└── api/                      ← Next.js API routes (server-side only)
    └── auth/
        ├── google/callback/route.ts   ← OAuth proxy → Go API
        └── github/callback/route.ts
```

### Data Fetching Strategy

| Component type                              | Data fetching                           | Notes                           |
| ------------------------------------------- | --------------------------------------- | ------------------------------- |
| Server Components (marketing, share link)   | `fetch()` directly to Go API            | No client JS; cached by Next.js |
| Server Components (app layout initial data) | `fetch()` with access token from cookie | Workspace list, user profile    |
| Client Components (vault/secret lists)      | TanStack Query + Axios                  | SWR caching; optimistic updates |
| Next.js middleware                          | `fetch()` for token refresh             | Transparent; user never sees it |

### Authentication Flow (Next.js side)

```
Browser navigates to /app/vaults
         │
         ▼
middleware.ts runs (edge runtime)
  → Check for access token in memory (Zustand hydrated from cookie on first load)
  → If missing: redirect to /login
  → If expired: call Go API /auth/refresh server-side
       → success: set new access token; continue
       → failure: redirect to /login
         │
         ▼
Server Component renders with access token
  → Fetches initial data from Go API
  → Passes to Client Component as props
         │
         ▼
Client Component mounts
  → Zustand store hydrated
  → TanStack Query takes over for subsequent fetches
  → WebSocket connection established
```

---

## 9. Data Flow: Secret Create

```
User fills "New Secret" form (Client Component)
         │
         ▼
React Hook Form validates (client-side, Zod schema)
         │
         ▼
POST /api/v1/vaults/:id/secrets  { type, label, fields: {...} }
Authorization: Bearer <token>
X-Workspace-ID: <uuid>
         │
         ▼
[Middleware chain: Recovery → Logger → CORS → RateLimit → Auth → Workspace → PlanGuard]
         │
         ▼
SecretHandler.Create()
  → Binds + validates DTO (go-playground/validator)
  → Calls SecretService.CreateSecret(ctx, workspaceID, vaultID, dto)
         │
         ▼
SecretService.CreateSecret()
  → RequireRole(member, admin, owner)
  → Verifies user is a vault member
  → Serialises dto.Fields to JSON
  → crypto.Encrypt(json) → fields_enc string
  → Calls SecretRepository.CreateSecretWithVersion(ctx, params)
         │
         ▼
SecretRepository (Postgres, single transaction):
  → INSERT INTO secrets (...)
  → INSERT INTO secret_versions (fields_enc, ...)
  → UPDATE secrets SET current_version_id = <new version id>
         │
         ▼
SecretService:
  → Enqueues audit_log job: action="secret.created"
         │
         ▼
Handler:
  → Returns 201 { data: secret metadata (no fields_enc) }
         │
         ▼
TanStack Query invalidates vault secret list cache
```

---

## 10. Data Flow: Secret View (Reveal)

```
User clicks "Reveal" on secret detail page
         │
         ▼
GET /api/v1/vaults/:vid/secrets/:sid?reveal=true
         │
         ▼
[Middleware chain]
         │
         ▼
SecretHandler.Get()
  → Calls SecretService.GetSecret(ctx, wsID, vaultID, secretID, reveal=true)
         │
         ▼
SecretService.GetSecret()
  → RequireRole(viewer, member, admin, owner)
  → Verifies vault membership (viewer: can read but not copy)
  → Fetches secret + current version from repository
  → crypto.Decrypt(fields_enc) → JSON bytes
  → Deserialises to typed fields struct
  → Enqueues audit_log job: action="secret.viewed"
         │
         ▼
Handler:
  → Returns 200 { data: { ...metadata, fields: { key: "sk_live_..." } } }
         │
         ▼
Client Component:
  → Renders revealed fields
  → Copy button triggers separate audit event via POST to a lightweight
    /secrets/:id/copy-event endpoint (fire-and-forget from client)
```

---

## 11. Data Flow: Access Request Approval

```
Admin sees pending request in /app/admin/access-requests
Admin clicks "Approve" and sets TTL to "24 hours"
         │
         ▼
PATCH /api/v1/access-requests/:id/approve  { ttl_hours: 24 }
         │
         ▼
AccessRequestService.Approve()
  → RequireRole(admin, owner)
  → Loads access_request; verifies status = pending
  → Sets status = approved, grant_expires_at = now() + 24h
  → Inserts vault_memberships row for the requester
  → Enqueues asynq job: RevokeTTLGrant (delayed by 24h)
  → Emits audit log: action="access.approved", metadata={ ttl_hours: 24 }
  → Hub.BroadcastToUser(requester_id, { type: "access_request.approved", ... })
  → Enqueues email job: EmailAccessApproved
         │
         ▼
Worker (immediately):
  → Sends "Your access request was approved" email to requester

Worker (24 hours later — RevokeTTLGrant job runs):
  → Sets vault_memberships.revoked_at = now()
  → Sets access_requests.status = expired
  → Emits audit log: action="access.revoked", actor_id=NULL (system)
  → Hub.BroadcastToUser(requester_id, { type: "access.revoked", ... })
  → Enqueues email job: EmailAccessRevoked
```

---

## 12. Data Flow: Vault Export

```
Admin clicks "Export Vault as ZIP" in vault settings
         │
         ▼
POST /api/v1/vaults/:id/export  { format: "zip" }
         │
         ▼
VaultService.RequestExport()
  → RequireRole(admin, owner)
  → Checks plan limit (monthly_export_count)
  → Generates export_id (UUID)
  → Enqueues asynq job: VaultExport { vault_id, export_id, format, user_id }
  → Emits audit log: action="vault.exported"
  → Returns 202 { job_id: export_id }
         │
         ▼
Worker picks up VaultExport job:
  → Fetches all active secrets in vault
  → For each secret: fetches current version, decrypts fields_enc
  → Builds in-memory file structure
  → Generates random ZIP password (32 hex chars)
  → Creates AES-encrypted ZIP archive
  → Uploads ZIP to S3: vaultly-exports/{workspace_id}/{export_id}/vault-name-date.zip
  → Generates presigned URL (1h TTL)
  → Enqueues email job: EmailExportReady {
      user_id, presigned_url, zip_password, vault_name
    }
         │
         ▼
Worker picks up EmailExportReady job:
  → Sends two emails:
      1. "Your export is ready" — contains presigned download URL
      2. "Your export password" — contains the ZIP password (separate email for security)
```

---

## 13. Scale-Out Notes

Vaultly v1 is designed for a **single-instance deployment** (one API container, one worker container). The following notes document what changes if scale-out becomes necessary:

| Concern           | v1 Approach                              | Scale-Out Path                                                                 |
| ----------------- | ---------------------------------------- | ------------------------------------------------------------------------------ |
| WebSocket fan-out | In-memory hub on single API instance     | Redis pub/sub adapter; each instance subscribes to workspace channels          |
| Session state     | Stateless JWT; refresh token in Postgres | No change needed — already stateless                                           |
| Job queue         | Single asynq worker                      | Multiple worker containers; asynq handles concurrent consumers via Redis       |
| Rate limiting     | Redis-backed (already distributed)       | No change needed                                                               |
| Database          | Single Postgres instance                 | Read replica for audit log queries; PgBouncer for connection pooling           |
| Plan limit checks | Materialized view on single Postgres     | No change at moderate scale; add caching layer if refresh becomes a bottleneck |
| Encryption        | Single master key in env var             | AWS KMS with envelope encryption; no schema changes required                   |

---

_End of Document — Vaultly ARCHITECTURE.md v1.0_
