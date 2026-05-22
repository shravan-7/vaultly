# Vaultly

A secure, team-oriented credential and secret sharing SaaS platform.

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-15-black?style=flat&logo=next.js)](https://nextjs.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-336791?style=flat&logo=postgresql)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7.4-DC382D?style=flat&logo=redis)](https://redis.io/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Overview

Vaultly enables teams to securely store, share, and audit access to sensitive credentials including:

- API Keys
- Passwords
- SSH Keys
- Environment Files
- Database Credentials

Secrets are encrypted at rest using AES-256-GCM, organized in vaults, and access is controlled via role-based permissions with full audit logging.

## Quick Start

### Prerequisites

- Go 1.23+
- Node.js 22+ (LTS)
- Docker & Docker Compose (for infrastructure only)
- golang-migrate (`migrate`)
- sqlc

### Local Development

#### 1. Start Infrastructure

```bash
# Start Postgres and Redis in Docker
make dev-infra
# or
docker compose up -d postgres redis
```

#### 2. Configure Environment

```bash
# API environment
cp apps/api/.env.example apps/api/.env
# Edit apps/api/.env with your values

# Web environment
cp apps/web/.env.local.example apps/web/.env.local
# Edit apps/web/.env.local with your values
```

#### 3. Run Migrations

```bash
make migrate-up
```

#### 4. Start Services (in separate terminals)

```bash
# Terminal 1: API server
make dev-api

# Terminal 2: Worker
make dev-worker

# Terminal 3: Web app
make dev-web
```

The API will be available at http://localhost:8080 and the web app at http://localhost:3000.

### Production Deployment

For full containerized deployment:

```bash
# Set required environment variables
export POSTGRES_PASSWORD=your_secure_password
export REDIS_PASSWORD=your_secure_redis_password

# Start all services in Docker
make prod-up

# View logs
make prod-logs

# Stop services
make prod-down
```

**Production Stack:**
- **Nginx**: Reverse proxy, single entry point on port 80
- **API**: Go 1.23-alpine, multi-stage build, internal only
- **Worker**: Go 1.23-alpine, processes background jobs
- **Web**: Next.js 15 with Node.js 22 LTS, standalone output, internal only
- **PostgreSQL**: 17-alpine with health checks
- **Redis**: 7.4-alpine with password authentication

**Production Architecture:**
```
┌─────────────────────────────────────┐
│  External (Port 80)                  │
│  ┌─────────────────┐                │
│  │    Nginx        │                │
│  │  Reverse Proxy  │                │
│  └────────┬────────┘                │
└───────────┼──────────────────────────┘
            │
    ┌───────┴────────┐
    ▼                ▼
┌─────────┐    ┌──────────┐
│ API     │    │  Web     │
│ (Go)    │    │ (Node.js)│
└─────────┘    └──────────┘
```

## Development

### Available Commands

```bash
make help           # Show all available commands
make dev            # Start infrastructure
make dev-api        # Run API server locally
make dev-worker     # Run worker locally
make dev-web        # Run web app locally
make migrate-up     # Run database migrations
make migrate-down   # Rollback one migration
make sqlc           # Generate Go code from SQL
make test           # Run Go tests
make lint           # Run linter
make build-api      # Build API binary
make prod-up        # Start production containers
```

### Project Structure

```
vaultly/
├── apps/
│   ├── api/              # Go backend
│   │   ├── cmd/          # Entry points (api, worker)
│   │   ├── internal/     # Private application code
│   │   ├── migrations/   # Database migrations
│   │   └── sqlc/         # SQL query definitions
│   └── web/              # Next.js 15 frontend
├── docker/               # Dockerfiles (api, worker, web)
├── docs/                 # Project documentation
├── docker-compose.yml          # Infrastructure (dev)
└── docker-compose.prod.yml     # Full stack (production)
```

### Local Development Architecture

```
┌─────────────────────────────────────┐
│  Host System                         │
│  ┌─────────────────┐                │
│  │ API (Go 1.23)   │                │
│  │ Worker (Go 1.23)│                │
│  │ Web (Node 22)   │                │
│  └────────┬────────┘                │
└───────────┼──────────────────────────┘
            │
            ▼
┌─────────────────────────────────────┐
│  Docker Compose                      │
│  ┌──────────────┐  ┌─────────────┐  │
│  │ Postgres 17  │  │  Redis 7.4  │  │
│  └──────────────┘  └─────────────┘  │
└─────────────────────────────────────┘
```

## Documentation

- [PRD](docs/PRD.md) - Product Requirements
- [ARCHITECTURE](docs/ARCHITECTURE.md) - System Design
- [DATABASE_SCHEMA](docs/DATABASE_SCHEMA.md) - Database Schema
- [API_SPEC](docs/API_SPEC.md) - API Documentation
- [SECURITY](docs/SECURITY.md) - Security Design
- [ENV_VARS](docs/ENV_VARS.md) - Environment Variables
- [DECISIONS](docs/DECISIONS.md) - Architecture Decision Records

## License

MIT License - see [LICENSE](LICENSE) for details.
