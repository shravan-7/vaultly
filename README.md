# Vaultly

A secure, team-oriented credential and secret sharing SaaS platform.

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-15-black?style=flat&logo=next.js)](https://nextjs.org/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-336791?style=flat&logo=postgresql)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7.4-DC382D?style=flat&logo=redis)](https://redis.io/)
[![License](https://img.shields.io/badge/license-Proprietary-red.svg)](LICENSE)

## The Problem

Teams need to share sensitive credentials—API keys, passwords, SSH keys, environment files, and database credentials—but existing solutions are either too complex, expensive, or lack proper audit trails. Sharing secrets via chat, email, or unencrypted spreadsheets creates security risks and compliance headaches.

## The Solution

Vaultly provides a secure, auditable platform for storing, sharing, and monitoring access to sensitive credentials. Secrets are encrypted at rest using AES-256-GCM, organized in project vaults, and access is controlled via role-based permissions with full audit logging.

Teams can grant time-limited access to vaults, approve requests through a formal workflow, and track every interaction with secrets. Cross-org sharing enables secure collaboration with external partners without requiring them to create accounts.

## Key Features

### Secret Management

- **Five secret types**: Passwords, API Keys, Environment Files, SSH Keys, Database Credentials
- **Version history**: Every change is tracked; restore previous versions anytime
- **Encryption at rest**: AES-256-GCM encryption with per-version nonces
- **Flexible expiry**: Set custom expiration dates with automatic reminders

### Access Control

- **Role-based permissions**: Owner, Admin, Member, Viewer roles per workspace
- **Vault membership model**: Fine-grained access control at the vault level
- **Access request workflow**: Members request access, admins approve (with optional time limits)
- **Time-limited grants**: Auto-revoking access after hours or days

### Cross-Org Sharing

- **Secure share links**: Share secrets with external partners via time-limited links
- **Optional password protection**: Add a second factor for sensitive shares
- **No account required**: Recipients don't need Vaultly accounts to view shared secrets
- **Full audit trail**: Every share link view is logged with IP and user agent

### Observability

- **Immutable audit log**: Every secret interaction is recorded and never deleted
- **Real-time notifications**: WebSocket-based updates for approvals, member changes, and expiry warnings
- **Email alerts**: Weekly digests, expiry warnings, and export completion notices

### Security

- **Two-factor authentication**: TOTP (authenticator app) and email OTP fallback
- **Multiple auth methods**: Email/password, Google OAuth, GitHub OAuth, magic links
- **Token rotation**: Refresh tokens rotated on every use for enhanced security

---

## Architecture

```mermaid
graph LR
    B["Browser - Next.js"]
    A["Go API - Chi"]
    P["PostgreSQL"]
    W["WebSocket Hub"]
    R["Redis - asynq"]
    WK["Go Worker"]

    B -->|HTTPS| A
    B -->|WSS| W
    A --> P
    A --> R
    A --> W
    R --> WK
```

For detailed architecture, data flows, and scaling considerations, see [ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Quick Start

### Prerequisites

- Docker & Docker Compose (for infrastructure)
- Go 1.23+ (for API/Worker)
- Node.js 22+ LTS (for Web app)

### 1. Start Infrastructure

```bash
docker compose up -d postgres redis
```

### 2. Run Migrations

```bash
make migrate-up
```

### 3. Start Services

```bash
# Terminal 1: API server
make dev-api

# Terminal 2: Worker
make dev-worker

# Terminal 3: Web app
make dev-web
```

The API will be available at http://localhost:8080 and the web app at http://localhost:3000.

---

## Documentation

| Document                                   | Description                                             |
| ------------------------------------------ | ------------------------------------------------------- |
| [PRD](docs/PRD.md)                         | Product requirements, user personas, and milestones     |
| [ARCHITECTURE](docs/ARCHITECTURE.md)       | System design, data flows, and scaling strategy         |
| [API_SPEC](docs/API_SPEC.md)               | Complete API endpoint documentation                     |
| [SECURITY](docs/SECURITY.md)               | Threat model, encryption design, and security decisions |
| [DATABASE_SCHEMA](docs/DATABASE_SCHEMA.md) | Full database schema with indexes and constraints       |
| [ADRs](docs/adr/)                           | Architecture Decision Records                           |

---

## Tech Stack

| Component      | Technology             | Purpose                           |
| -------------- | ---------------------- | --------------------------------- |
| Backend        | Go 1.23, Chi           | REST API + WebSocket server       |
| Frontend       | Next.js 15, TypeScript | React web application             |
| Database       | PostgreSQL 17          | Primary data store                |
| Cache/Queue    | Redis 7.4              | Job queue + cache + rate limiting |
| Encryption     | AES-256-GCM (stdlib)   | Secret encryption at rest         |
| Auth           | JWT (RS256), bcrypt    | Token-based authentication        |
| Job Processing | asynq                  | Background job worker             |
| Email          | Resend                 | Transactional email delivery      |

---

## Development

For detailed setup and development instructions for each service:

- [API/Worker README](apps/api/README.md) - Backend development guide
- [Web README](apps/web/README.md) - Frontend development guide

For contribution guidelines, see [CONTRIBUTING.md](CONTRIBUTING.md).

---

## License

Proprietary - All rights reserved. See [LICENSE](LICENSE) for details.
