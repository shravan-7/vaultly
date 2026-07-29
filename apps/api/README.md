# Vaultly API

Go backend service for Vaultly. Handles authentication, vault management, secret encryption, WebSocket notifications, and background job processing.

---

## Overview

| Aspect | Details |
|--------|---------|
| Language | Go 1.23+ |
| Framework | Gin (gin-gonic/gin) |
| Database | PostgreSQL 17 with pgx/v5 driver |
| SQL Codegen | sqlc (type-safe queries from SQL) |
| Migrations | golang-migrate/migrate |
| Job Queue | asynq with Redis backend |
| Email | Resend (resend-go) |
| Storage | AWS S3 (aws-sdk-go-v2) |
| Logging | uber-go/zap |

---

## Project Structure

```
apps/api/
├── cmd/
│   ├── api/          # HTTP + WebSocket server entrypoint
│   └── worker/       # Background job consumer entrypoint
├── internal/
│   ├── api/
│   │   ├── handler/      # Gin HTTP handlers
│   │   ├── middleware/   # Auth, RBAC, rate limiting, CORS
│   │   ├── router/       # Route registration
│   │   └── dto/          # Request/response structs
│   ├── service/          # Business logic layer
│   ├── repository/       # Data access layer (sqlc + hand-written)
│   ├── domain/           # Core types, enums, domain errors
│   ├── worker/
│   │   ├── tasks/        # asynq task definitions & handlers
│   │   └── scheduler/    # Cron job registrations
│   ├── websocket/        # Hub, client, message types
│   ├── email/
│   │   ├── templates/    # HTML email templates
│   │   └── sender.go
│   ├── storage/          # S3 upload/download/presign
│   ├── crypto/           # AES-256-GCM encryption helpers
│   └── config/           # Config struct (env-tag loader)
├── pkg/                  # Shared utilities (errors, logger, pagination)
├── migrations/           # Database migration files
├── sqlc/
│   ├── sqlc.yaml
│   └── queries/          # SQL query files per domain
└── tests/
    └── integration/      # testcontainers-based tests
```

---

## Local Development

### Prerequisites

- Go 1.23+
- PostgreSQL 17
- Redis 7.4
- golang-migrate (`migrate`)
- sqlc
- make

### Setup

1. **Install dependencies**

```bash
cd apps/api
go mod download
```

2. **Configure environment**

```bash
cp .env.example .env
# Edit .env with your configuration
```

Key environment variables:

| Variable | Required | Description |
|----------|----------|-------------|
| `DATABASE_URL` | Yes | PostgreSQL connection string |
| `REDIS_ADDR` | Yes | Redis address (e.g., `localhost:6379`) |
| `VAULT_MASTER_KEY` | Yes | 32-byte hex key for secret encryption |
| `JWT_PRIVATE_KEY` | Yes | Base64-encoded RSA private key |
| `JWT_PUBLIC_KEY` | Yes | Base64-encoded RSA public key |
| `RESEND_API_KEY` | Yes | Resend API key for emails |
| `AWS_ACCESS_KEY_ID` | Yes | AWS access key for S3 |
| `AWS_SECRET_ACCESS_KEY` | Yes | AWS secret key for S3 |
| `AWS_REGION` | Yes | AWS region for S3 |
| `AWS_S3_BUCKET` | Yes | S3 bucket name for exports |

For all environment variables, see [docs/ENV_VARS.md](../../docs/ENV_VARS.md).

3. **Generate RSA keys** (first time only)

```bash
openssl genrsa -out private.pem 2048
openssl rsa -in private.pem -pubout -out public.pem
```

Update `.env` with base64-encoded keys:

```bash
export JWT_PRIVATE_KEY=$(base64 -w 0 private.pem)
export JWT_PUBLIC_KEY=$(base64 -w 0 public.pem)
```

4. **Run database migrations**

```bash
make migrate-up
```

5. **Generate sqlc code** (after modifying `.sql` files)

```bash
make sqlc
```

### Running the Services

The API and Worker share the same codebase but run as separate processes.

**API Server**

```bash
make dev-api
# or
go run cmd/api/main.go
```

The API server listens on port 8080 by default.

**Worker**

```bash
make dev-worker
# or
go run cmd/worker/main.go
```

The worker processes background jobs from Redis queues.

---

## Development Commands

These `make` targets delegate to `apps/api/Makefile` (run from the repo root or
from `apps/api/`). They require these CLIs on your PATH:

- `migrate` — `go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest`
- `sqlc` — `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`
- `golangci-lint` v2.12.2 (matches CI) — `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2`

| Command | Description |
|---------|-------------|
| `make dev-api` | Run the API server |
| `make dev-worker` | Run the background worker |
| `make test` | Run all tests |
| `make test-unit` | Run unit tests only |
| `make test-integration` | Run integration tests (requires Docker) |
| `make migrate-up` | Apply all pending migrations |
| `make migrate-down` | Rollback one migration |
| `make migrate-create NAME=name` | Create a new migration |
| `make sqlc` | Generate Go code from SQL queries |
| `make lint` | Run golangci-lint |
| `make build-api` | Build API binary to `./bin/api` |
| `make build-worker` | Build worker binary to `./bin/worker` |

---

## Architecture Layers

```
Handler ( Gin HTTP handlers )
    ↓
Service ( Business logic, RBAC, encryption )
    ↓
Repository ( sqlc-generated + hand-written queries )
    ↓
PostgreSQL
```

- **Handlers**: Thin HTTP layer — parse request, call service, write response
- **Services**: Core business logic — permissions, encryption, audit logging
- **Repositories**: Data access — type-safe SQL queries via sqlc
- **Domain**: Shared types, enums, and error definitions

---

## WebSocket

The API server includes a WebSocket hub for real-time notifications.

**Connect:** `ws://localhost:8080/ws?token=<jwt>`

Events pushed to clients:
- `access_request.new` — New access request (admins only)
- `access_request.approved` — Request approved (requester)
- `access_request.rejected` — Request rejected (requester)
- `access.revoked` — Access grant revoked
- `secret.expiry_warning` — Secret expiring soon
- `member.joined` — New member joined workspace
- `member.removed` — Member removed
- `vault.updated` — Vault modified

See [API_SPEC.md - WebSocket](../../docs/API_SPEC.md#14-websocket) for details.

---

## Background Jobs

The worker processes jobs from Redis queues using asynq.

**Job queues:**

| Queue | Priority | Jobs |
|-------|----------|------|
| `critical` | 5 | Magic links, OTP emails, email verification, invites |
| `default` | 1 | Access request notifications, expiry warnings |
| `low` | 1 | Weekly digest, exports, CSV exports, cleanup |

**Cron jobs:**

- `0 0 * * *` — Transition expired secrets to `expired` status
- `0 2 * * *` — Purge soft-deleted secrets past retention window
- `0 8 * * 1` — Send weekly team digest emails
- `*/5 * * * *` — Refresh `workspace_usage` materialized view
- `*/1 * * * *` — Revoke expired TTL grants

---

## Testing

**Unit tests** (use mock repositories):

```bash
go test ./internal/service/...
```

**Integration tests** (use testcontainers with real Postgres/Redis):

```bash
go test ./tests/integration/...
```

---

## API Documentation

For complete API endpoint documentation, see [docs/API_SPEC.md](../../docs/API_SPEC.md).

Interactive API docs (Swagger UI) are served at http://localhost:8080/docs in development and staging only — disabled when `APP_ENV=production`. The backing OpenAPI 3.1 spec is at `/docs/openapi.yaml` (`apps/api/internal/api/swagger/openapi.yaml`).
