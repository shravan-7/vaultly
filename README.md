# Vaultly

A secure, team-oriented credential and secret sharing SaaS platform.

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-15-black?style=flat&logo=next.js)](https://nextjs.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-336791?style=flat&logo=postgresql)](https://www.postgresql.org/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Overview

Vaultly enables teams to securely store, share, and audit access to sensitive credentials including:

- API Keys
- Passwords
- SSH Keys
- Environment Files
- Database Credentials

Secrets are encrypted at rest using AES-256-GCM, organized in vaults, and access is controlled via role-based permissions with full audit logging.

## Architecture

```
┌─────────────────────────────────────┐
│         Next.js 15 Frontend         │
│   (App Router + TypeScript)         │
└─────────────┬───────────────────────┘
              │ HTTPS / WSS
┌─────────────▼───────────────────────┐
│          Go API Server              │
│    (Gin + PostgreSQL + Redis)       │
└─────────────┬───────────────────────┘
              │
    ┌─────────┴─────────┐
    ▼                   ▼
┌─────────┐      ┌──────────────┐
│  PostgreSQL      │    Redis     │
└─────────┘      └──────────────┘
```

## Quick Start

### Prerequisites

- Go 1.22+
- Node.js 20+
- Docker & Docker Compose
- golang-migrate (`migrate`)
- sqlc

### Using Docker Compose (Recommended)

```bash
# Start all services
make dev

# The API will be available at http://localhost:8080
# The web app will be available at http://localhost:3000
```

### Local Development

#### 1. Start Infrastructure

```bash
docker compose up postgres redis -d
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

#### 4. Start Services

```bash
# Terminal 1: API server
make dev-api

# Terminal 2: Worker
make dev-worker

# Terminal 3: Web app
make dev-web
```

## Development

### Available Commands

```bash
make help           # Show all available commands
make dev            # Start all services with Docker
make migrate-up     # Run database migrations
make migrate-down   # Rollback one migration
make sqlc           # Generate Go code from SQL
make test           # Run Go tests
make lint           # Run linter
make build-api      # Build API binary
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
│   └── web/              # Next.js frontend
├── docker/               # Dockerfiles
├── docs/                 # Project documentation
└── docker-compose.yml    # Local development stack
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
