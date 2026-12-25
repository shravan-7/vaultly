# Vaultly

Open-source (AGPL-3.0-only), self-hosted credential and secret sharing for teams.

**Tech Stack:** Go 1.26 (API; exact version in `apps/api/go.mod`), React 19 with Vite (Web), PostgreSQL 17, Redis 7.4

**Purpose:** Teams can securely store, share, and monitor access to sensitive credentials with AES-256-GCM encryption, role-based permissions, and full audit logging.

---

## Quick Reference

| Document | Description |
|----------|-------------|
| [PRD](docs/PRD.md) | Historical: the original requirements, not what's built |
| [ARCHITECTURE](docs/ARCHITECTURE.md) | System design, data flows, and scaling strategy |
| [API_SPEC](docs/API_SPEC.md) | Complete API endpoint documentation |
| [SECURITY](docs/SECURITY.md) | Threat model, encryption design, and security decisions |
| [DATABASE_SCHEMA](docs/DATABASE_SCHEMA.md) | Full database schema with indexes and constraints |
| [ADRs](docs/adr/) | Architecture Decision Records |

---

## Development

```bash
make setup      # New checkout: settings, packages, database
make dev        # API on :8080, worker and web app on :3000, together

# Or each in a terminal of its own, after `make dev-infra migrate-up`
make dev-api
make dev-worker
make dev-web

make help       # Everything else
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for contribution guidelines, including the branch and release rules: changes reach `main` only through pull requests that pass `CI result` and `DCO sign-off`, merged with a merge commit; commits are signed off (`git commit -s`).

---

## Agent skills

### Issue tracker

Issues are tracked in the GitHub repository using the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Uses default triage label vocabulary. See `docs/agents/triage-labels.md`.

### Domain docs

Multi-context layout with separate domain documentation per service. See `docs/agents/domain.md`.
