# ADR 003 — Worker Architecture: Shared Codebase, Two Binaries

**Status:** Accepted
**Date:** 2026-05-16
**Context:** API Service

## Context

Vaultly needs background job processing (emails, exports, cron jobs). The worker needs access to the same domain logic as the API — the same service and repository code. There are three structural options: bundle worker into the API, a shared codebase with separate binaries, or a fully separate Go module.

## Decision

**Shared Go module, two binary entrypoints:**

- `apps/api/cmd/api/main.go` — starts Gin HTTP server
- `apps/api/cmd/worker/main.go` — starts asynq consumer + cron scheduler
- Both share all of `internal/` — services, repositories, crypto, email, storage

## Alternatives Considered

### Bundle worker goroutines into the API binary

- **Pros:** Single container; simpler deployment.
- **Cons:** Cannot restart the worker independently of the API; if an export job causes high memory usage, it affects API latency; blurs the separation of concerns; harder to scale the worker independently.

### Separate Go module for the worker

- **Pros:** Maximum isolation; worker and API can evolve independently.
- **Cons:** Duplicates all domain code (service, repository, crypto layers); any change to a service method must be mirrored in two modules; requires a shared library module or copy-paste; adds substantial maintenance overhead for near-zero benefit at this scale.

## Rationale

The shared-module, two-binary approach provides:

- Independent container lifecycle (restart worker without touching API)
- Independent resource allocation (worker can have more memory; API can have lower limits)
- Zero code duplication — all business logic is written once in `internal/`
- The pattern is idiomatic in Go — `cmd/` is the conventional place for multiple entrypoints in one module

## Consequences

- Both containers are built from the same source — the `docker-compose.yml` uses two Dockerfiles with different `CMD` instructions (`./bin/api` vs `./bin/worker`).
- A code change that touches `internal/service/` affects both the API and worker at the next deploy — this is intentional and desirable.

## References

- API entrypoint: `apps/api/cmd/api/main.go`
- Worker entrypoint: `apps/api/cmd/worker/main.go`
- Worker tasks: `apps/api/internal/worker/tasks/`
- Worker scheduler: `apps/api/internal/worker/scheduler/`
