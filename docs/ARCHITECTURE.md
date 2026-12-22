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
6. [Live Updates](#6-live-updates)
7. [Tenant Isolation Strategy](#7-tenant-isolation-strategy)
8. [Next.js Frontend Architecture](#8-nextjs-frontend-architecture)
9. [Data Flow: Secret Create](#9-data-flow-secret-create)
10. [Data Flow: Secret View (Reveal)](#10-data-flow-secret-view-reveal)
11. [Data Flow: Access Request Approval](#11-data-flow-access-request-approval)
12. [Data Flow: Vault Export](#12-data-flow-vault-export)
13. [Scale-Out Notes](#13-scale-out-notes)

---

## 1. System Overview

```mermaid
graph TD
    subgraph Client["Browser Client — Next.js 15 · React · TypeScript"]
        SC["Server Components"]
        CC["Client Components"]
    end

    subgraph API["Go API Server — :8080"]
        CHI["Chi Router & Middleware Chain"]
        SVC["Service Layer"]
        REPO["Repository Layer"]
        CRYPTO["Crypto Layer — AES-256-GCM"]
    end

    subgraph Data["Data Stores"]
        PG["PostgreSQL :5432"]
        REDIS["Redis :6379"]
    end

    subgraph Async["Background Processing"]
        WORKER["Go Worker — asynq"]
        S3["AWS S3"]
    end

    Client -- "HTTPS" --> API
    API --> PG
    API --> REDIS
    REDIS --> WORKER
    WORKER --> S3
```

---

## 2. Service Breakdown

| Service    | Language      | Entry Point          | Exposed Port | Role                                     |
| ---------- | ------------- | -------------------- | ------------ | ---------------------------------------- |
| `api`      | Go            | `cmd/api/main.go`    | `8080`       | HTTP REST API                            |
| `worker`   | Go            | `cmd/worker/main.go` | None         | Background job consumer + cron scheduler |
| `migrate`  | Go            | `cmd/migrate/main.go` | None        | One-shot, as the DB owner: migrations and the app role (ADR-057) |
| `caddy`    | Caddy         | `deploy/Caddyfile`   | `80`, `443`  | HTTPS, routes `/api/*` to `api`, the rest to `web` |
| `web`      | Next.js       | `app/` (App Router)  | `3000`       | Frontend — SSR + client SPA              |
| `postgres` | PostgreSQL 16 | —                    | `5432`       | Primary relational database              |
| `redis`    | Redis 7       | —                    | `6379`       | Job queue, cache, ephemeral state        |

`api` and `worker` are compiled from the **same Go module** (`apps/api/go.mod`) with different `main` packages. They share all `internal/` code — service, repository, crypto, email, storage layers.

---

## 3. Request Lifecycle (API)

Every authenticated, workspace-scoped API request passes through this middleware chain before reaching a handler:

```mermaid
flowchart TD
    REQ(["Incoming HTTP Request"])
    REC["Recovery Middleware"]
    LOG["Request Logger"]
    REALIP["RealIP Middleware"]
    CORS["CORS Middleware"]
    RL["Rate Limit Middleware"]
    AUTH["Auth Middleware"]
    WS["Workspace Middleware"]
    H(["Handler"])

    REQ --> REC
    REC -- "panic → 500" --> LOG
    LOG -- "attaches X-Request-ID" --> REALIP
    REALIP -- "resolves trusted client IP" --> CORS
    CORS -- "validates Origin" --> RL
    RL -- "429 if exceeded" --> AUTH
    AUTH -- "401 if invalid/missing" --> WS
    WS -- "403 if not a member" --> H
```

---

## 4. Layered Architecture (Go)

```mermaid
flowchart TD
    subgraph HL["Handler Layer — internal/api/handler/"]
        H1["Parse & validate request body"]
        H2["Extract user_id, workspace_id, role from context"]
        H3["Call one service method"]
        H4["Write JSON response envelope"]
    end

    subgraph SL["Service Layer — internal/service/"]
        S1["Enforce permissions via RequireRole()"]
        S2["Orchestrate repository calls"]
        S3["Encrypt / decrypt via crypto layer"]
        S4["Enqueue async jobs"]
        S5["Emit audit log events"]
    end

    subgraph RL["Repository Layer — internal/repository/"]
        R1["Interface defined in service package"]
        R2["Postgres impl — sqlc + pgx"]
        R3["Mock impl for unit tests"]
    end

    subgraph CL["Crypto Layer — internal/crypto/"]
        C1["Encrypt(plaintext) → ciphertext string"]
        C2["Decrypt(ciphertext) → []byte"]
        C3["AES-256-GCM · key loaded once at startup"]
    end

    HL -- "calls" --> SL
    SL -- "queries" --> RL
    SL -- "encrypts/decrypts" --> CL
```

### Dependency Rule

Dependencies only flow **downward**:

```mermaid
graph LR
    Handler --> Service
    Service --> Repository
    Service --> Crypto
    Service --> Storage["S3 Storage"]
    Service --> Email["Email Jobs"]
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
| `0 2 * * *`   | Purge deleted secrets | Hard-delete secrets where `deleted_at` exceeds `TRASH_RETENTION_DAYS` (Slice 6.5)                                                  |
| `0 2 * * *`   | Purge notifications   | Delete notifications older than 90 days (Slice 10.1), on `CRON_PURGE_SCHEDULE`                                                     |
| `0 2 * * *`   | Purge deliveries      | Delete webhook deliveries, and webhooks deleted, over 30 days ago (Slice 10.2), on `CRON_PURGE_SCHEDULE`                           |
| `0 2 * * *`   | Audit retention       | Delete audit entries older than `AUDIT_RETENTION_DAYS`, when it's set (Slice 10.4), on `CRON_PURGE_SCHEDULE`                       |
| `0 8 * * 1`   | Weekly digest         | Aggregate workspace activity for the past 7 days; enqueue digest emails                                                            |
| `*/1 * * * *` | TTL grant check       | Query `access_requests` where `grant_expires_at <= now()` and `status = approved`; revoke vault_membership; notify affected member |

### Webhook Deliveries (Slice 10.2, ADR-074)

Not an asynq job: the queue is the `webhook_deliveries` table. A trigger on
`audit_logs` adds a row per subscribed webhook in the event's transaction;
a loop in the worker (`service.WebhookDispatcher`) claims due rows every two
seconds, sends them through `internal/webhook` (which refuses private
addresses) and records the outcome.

```
event tx ── audit_logs row ── trigger ──▶ webhook_deliveries (pending)
worker   ── claim (lease) ── sign ── POST ──▶ delivered | retry later | failed
```

### Audit Stream (Slice 10.4, ADR-076)

Works the same way: while the operator has it on, triggers on `audit_logs`
and `instance_audit_logs` add each entry to `audit_stream_queue`, and one
worker at a time (`service.AuditStreamer`, holding an advisory lock) sends
the oldest to the collector through `internal/auditstream`, in order, and
removes them once it has them.

---

## 6. Live Updates

An open page hears that something changed within a second, and loads it again
(Slice 10.5, ADR-077).

```
change ── commit ── publish {workspace, topics} ──▶ Redis pub/sub
every API instance (internal/live.Hub) ── its streams in that workspace ──▶
GET /events (server-sent events): "vaults", "secrets", …
browser (lib/live) ── invalidates those queries ──▶ ordinary API requests
```

- **Events name topics, never what changed**, so a stream can't show what the
  API would refuse. Topics only owners and admins may see go only to them.
- **Publishing** hangs on the audit log: everything that changes a workspace is
  recorded, and the recorder publishes the entry's topic after the commit
  (`service.NewLiveAudit`). Notifications and sign-outs publish their own. The
  worker does the same.
- **Losing access ends the stream**: removal, a role change, signing out. The
  browser opens another, through every check a request goes through. Each
  stream also ends by itself after about five minutes.
- **It's an extra.** The web app goes on polling (the bell, badges and counts
  every minute), and an instance that loses Redis ends its streams.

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
│   └── page.tsx              ← Homepage (Server Component — full SSR)
│
├── (auth)/                   ← Route group — auth layout
│   ├── layout.tsx            ← Centered card layout
│   ├── signin/page.tsx       ← Client Component (form interactions)
│   └── signup/page.tsx       ← Client Component
│
├── (app)/                    ← Route group — authenticated app shell
│   ├── layout.tsx            ← Sidebar + topbar (Server+Client)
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

```mermaid
flowchart TD
    NAV(["Navigate to /vaults"])
    MW["proxy.ts\nmiddleware"]
    MISSING{"Token\npresent?"}
    EXPIRED{"Token\nexpired?"}
    REFRESH["Call /auth/refresh\nserver-side"]
    REFRESH_OK{"Refresh\nsuccessful?"}
    LOGIN(["Redirect to /signin"])
    SC["Server Component\nfetches initial data with token"]
    CC(["Client Component mounts\nZustand · TanStack Query"])

    NAV --> MW --> MISSING
    MISSING -- "missing" --> LOGIN
    MISSING -- "present" --> EXPIRED
    EXPIRED -- "no" --> SC
    EXPIRED -- "yes" --> REFRESH
    REFRESH --> REFRESH_OK
    REFRESH_OK -- "success" --> SC
    REFRESH_OK -- "failure" --> LOGIN
    SC --> CC
```

---

## 9. Data Flow: Secret Create

```mermaid
flowchart TD
    FORM(["User submits New Secret form"])
    VALIDATE["Client-side validation\nReact Hook Form · Zod"]
    POST["POST /api/v1/vaults/:id/secrets"]
    MW["Middleware chain\nAuth · Workspace"]
    HANDLER["SecretHandler.Create()\nBind & validate DTO"]
    SERVICE["SecretService.CreateSecret()\nRequireRole · verify vault membership"]
    ENCRYPT["crypto.Encrypt(fields JSON)\n→ fields_enc string"]
    REPO["SecretRepository\nCreateSecretWithVersion()\n— single transaction"]
    AUDIT["Enqueue audit_log job\naction: secret.created"]
    RESP(["201 · secret metadata returned\nfields_enc never leaves server"])
    CACHE["TanStack Query\ninvalidates vault secret list"]

    FORM --> VALIDATE --> POST --> MW --> HANDLER --> SERVICE --> ENCRYPT --> REPO --> AUDIT --> RESP --> CACHE
```

---

## 10. Data Flow: Secret View (Reveal)

```mermaid
flowchart TD
    CLICK(["User clicks Reveal"])
    GET["GET /api/v1/vaults/:vid/secrets/:sid\n?reveal=true"]
    MW["Middleware chain\nAuth · Workspace"]
    HANDLER["SecretHandler.Get()"]
    AUTHZ["RequireRole · verify vault membership\nviewer: read only · no copy"]
    DECRYPT["crypto.Decrypt(fields_enc)\n→ typed fields struct"]
    AUDIT["Enqueue audit_log job\naction: secret.viewed"]
    RESP(["200 · metadata + decrypted fields"])
    CLIENT["Render revealed fields"]
    COPY["Copy click → POST /secrets/:id/copy-event\nfire-and-forget audit"]

    CLICK --> GET --> MW --> HANDLER --> AUTHZ --> DECRYPT --> AUDIT --> RESP --> CLIENT --> COPY
```

---

## 11. Data Flow: Access Request Approval

```mermaid
flowchart TD
    ADMIN(["Admin approves request\nsets TTL: 24 hours"])
    PATCH["PATCH /api/v1/access-requests/:id/approve"]
    AUTHZ["RequireRole: admin · owner\nVerify request status = pending"]
    GRANT["Set status = approved\ngrant_expires_at = now() + 24h\nInsert vault_memberships row"]
    AUDIT["Emit audit log\naction: access.approved"]
    NOTIFY["BroadcastToUser(requester_id)\nEnqueue EmailAccessApproved job"]
    SCHEDULE["Enqueue RevokeTTLGrant job\ndelayed by 24h"]

    EMAIL_NOW(["Worker — immediate\nSend approval email to requester"])

    subgraph DEFERRED["Worker — 24 hours later"]
        REVOKE["Revoke vault_memberships row\nSet access_request.status = expired"]
        AUDIT2["Emit audit log\naction: access.revoked · actor: system"]
        NOTIFY2["BroadcastToUser(requester_id)\nEnqueue EmailAccessRevoked job"]
    end

    ADMIN --> PATCH --> AUTHZ --> GRANT --> AUDIT --> NOTIFY --> SCHEDULE
    NOTIFY --> EMAIL_NOW
    SCHEDULE --> DEFERRED
```

---

## 12. Data Flow: Vault Export

```mermaid
flowchart TD
    CLICK(["Admin clicks Export Vault as ZIP"])
    POST["POST /api/v1/vaults/:id/export"]
    AUTHZ["RequireRole: admin · owner"]
    ENQUEUE["Generate export_id\nEnqueue VaultExport job\nEmit audit log: vault.exported"]
    RESP(["202 · { job_id: export_id }"])

    subgraph WORKER["Worker — VaultExport job"]
        FETCH["Fetch all active secrets\ndecrypt each fields_enc"]
        ZIP["Build in-memory archive\nGenerate random ZIP password\nAES-encrypt ZIP"]
        UPLOAD["Upload to S3\nvaultly-exports/{workspace_id}/{export_id}/"]
        PRESIGN["Generate presigned URL\n1h TTL"]
        ENQUEUE2["Enqueue EmailExportReady job"]
    end

    subgraph EMAIL["Worker — EmailExportReady job"]
        EMAIL1["Email 1: download link\npresigned S3 URL"]
        EMAIL2["Email 2: ZIP password\nsent separately for security"]
    end

    CLICK --> POST --> AUTHZ --> ENQUEUE --> RESP
    ENQUEUE --> WORKER
    FETCH --> ZIP --> UPLOAD --> PRESIGN --> ENQUEUE2
    ENQUEUE2 --> EMAIL
```

---

## 13. Scale-Out Notes

The self-hosted Compose stack (`deploy/`, [SELF_HOSTING.md](SELF_HOSTING.md); Slice 6.3) is a **single-instance deployment**: one API container and one worker. Caddy terminates HTTPS and routes `/api/*` to the API and everything else to the web app on the same origin; a one-shot `migrate` container applies migrations and the app role's grants as the database owner before the API and worker start as `vaultly_app` (ADR-039). The Helm chart (`deploy/helm/vaultly`, Slice 11.3, ADR-080) runs several API and web replicas and one worker on Kubernetes. What each part needs to scale out:

| Concern           | Today                                    | Scale-Out Path                                                                 |
| ----------------- | ---------------------------------------- | ------------------------------------------------------------------------------ |
| Live updates      | Server-sent events through Redis pub/sub | Any instance serves any stream; Redis carries one small message per change |
| Session state     | Stateless JWT; refresh token in Postgres | No change needed — already stateless                                           |
| Job queue         | Single asynq worker, with the scheduler  | asynq handles concurrent consumers via Redis, but the scheduler must stay a single instance: it would need a process of its own or leader election |
| Rate limiting     | Redis-backed (already distributed)       | No change needed                                                               |
| Database          | Single Postgres instance                 | Read replica for audit log queries; PgBouncer for connection pooling           |
| Encryption        | Single master key in env var             | AWS KMS with envelope encryption; no schema changes required                   |

---

_End of Document — Vaultly ARCHITECTURE.md_
