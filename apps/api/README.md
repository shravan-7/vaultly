# Vaultly API

Go backend service for Vaultly. Handles authentication, vault management, secret encryption, and background job processing.

---

## Overview

| Aspect | Details |
|--------|---------|
| Language | Go (version in `go.mod`) |
| Router | chi (go-chi/chi/v5) |
| Database | PostgreSQL 17 with pgx/v5 driver |
| SQL Codegen | sqlc (type-safe queries from SQL) |
| Migrations | golang-migrate/migrate |
| Job Queue | asynq with Redis backend |
| Email | Any SMTP server, or Resend |
| Export storage | A local directory, or an S3-compatible bucket |
| Logging | uber-go/zap |

---

## Project Structure

```
apps/api/
├── cmd/
│   ├── api/          # HTTP server
│   ├── worker/       # Background jobs
│   ├── migrate/      # Migrations, database roles, backup and restore
│   └── seed/         # Demo data
├── internal/
│   ├── api/
│   │   ├── handler/      # HTTP handlers
│   │   ├── middleware/   # Auth, workspace, rate limiting, CORS
│   │   ├── router/       # Route registration
│   │   ├── swagger/      # openapi.yaml
│   │   └── dto/          # Request/response structs
│   ├── service/          # Business logic, and the ports it needs
│   ├── repository/       # postgres/ (over sqlc) and mock/
│   ├── jobs/             # Job types, queues and handlers
│   ├── mail/             # Email templates and senders
│   ├── export/           # Vault export files (local or S3)
│   ├── crypto/           # AES-256-GCM and the master key ring
│   └── config/           # Settings from the environment
├── pkg/                  # Errors, logger, pagination, responses
├── migrations/           # Database migrations
├── sqlc/queries/         # SQL query files
└── tests/integration/    # Tests against real Postgres and Redis
```

---

## Local Development

### Prerequisites

- Go (version in `go.mod`)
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
| `REDIS_URL` | Yes | Redis connection string |
| `VAULT_MASTER_KEY` | Yes | 32-byte hex key for secret encryption |
| `JWT_PRIVATE_KEY` | Yes | Base64-encoded RSA private key |
| `JWT_PUBLIC_KEY` | Yes | Base64-encoded RSA public key |
| `APP_CORS_ORIGINS` | Yes | The web app's origin (e.g., `http://localhost:3000`) |

Email goes to Mailpit and exports to a local directory unless you change them.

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
go run ./cmd/api
```

The API server listens on port 8080 by default.

**Worker**

```bash
make dev-worker
# or
go run ./cmd/worker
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
Handler ( chi HTTP handlers )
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

---

## Live updates

`GET /events` sends server-sent events, through Redis pub/sub; there is no
WebSocket endpoint. See
[API_SPEC.md - Live Updates](../../docs/API_SPEC.md#14-live-updates) and
[ADR-077](../../docs/adr/077-live-updates.md).

---

## Background Jobs

The worker processes jobs from Redis queues using asynq.

See [ARCHITECTURE.md §5](../../docs/ARCHITECTURE.md#5-worker--background-jobs)
for the queues, jobs and schedules.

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
