# ADR 009 — Router: Gin over Chi for the API Server

**Status:** Superseded by [ADR-023](023-router-chi-over-gin.md) (2026-07-27)
**Date:** 2026-05-16
**Context:** API Service

> **Superseded (2026-07-27):** This decision was reversed by
> [ADR-023](023-router-chi-over-gin.md). The goal it optimized for — job-market
> Gin fluency — no longer holds; the project now prioritizes minimal abstraction
> and closeness to `net/http`, and no roadmap feature needs Gin. The text below
> is preserved as the original rationale.

## Context

Previous milestones recommended `chi` for earlier projects (to stay close to stdlib), then graduating to `gin` for the more complex project. Vaultly is the complex project.

## Decision

Use **Gin** (`gin-gonic/gin`) for the Vaultly API server.

## Alternatives Considered

### Chi

- **Pros:** Very close to stdlib `net/http`; composable middleware; idiomatic.
- **Cons:** Less built-in convenience (no automatic JSON binding, no built-in validator integration); slightly more boilerplate per handler; smaller ecosystem of ready-made middleware.

### Echo

- **Pros:** Similar feature set to Gin; good middleware; slightly cleaner API.
- **Cons:** Less widely used than Gin in the Go ecosystem; fewer examples and community resources.

## Rationale

Gin was chosen because:

1. It is the most widely adopted Go web framework — the most relevant for building portfolio-demonstrable experience.
2. Built-in JSON binding (`c.ShouldBindJSON`), automatic validator integration, and group-based middleware assignment reduce boilerplate.
3. Large ecosystem of Gin-compatible middleware (rate limiting, CORS, logging, etc.).
4. The learning goal is to build confidence with the idiom that appears most frequently in Go backend job descriptions and open-source projects.

## Consequences

- Handlers receive `*gin.Context` rather than `(http.ResponseWriter, *http.Request)` — slightly more abstracted from stdlib.
- Gin's `context.Context` is wrapped — must use `c.Request.Context()` to get the standard `context.Context` for passing to services.

## References

- Router setup: `apps/api/cmd/api/main.go`
- Handler implementations: `apps/api/internal/api/handler/`
- Middleware: `apps/api/internal/api/middleware/`
