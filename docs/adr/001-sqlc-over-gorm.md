# ADR 001 — SQL Access Pattern: sqlc over GORM

**Status:** Accepted
**Date:** 2026-05-16
**Context:** API Service

## Context

The project needs a way to interact with PostgreSQL from Go. The primary options in the Go ecosystem are full ORMs (GORM, ent), query builders (squirrel), and code generation from SQL (sqlc).

## Decision

Use **sqlc** — write raw SQL query files, run `sqlc generate` to produce fully type-safe Go functions.

## Alternatives Considered

### GORM

- **Pros:** Familiar to developers coming from ActiveRecord-style ORMs (Rails, Django); auto-migrations; associations.
- **Cons:** Magic — it is difficult to know what SQL is being generated without logging every query; tends to produce N+1 queries by default; the `interface{}` API was a footgun before generics; known rough edges with complex queries and PostgreSQL-specific features. Does not teach actual SQL.

### ent (by Meta)

- **Pros:** Schema-first, code-generation-based, type-safe, excellent for graph-like data.
- **Cons:** High learning curve; introduces a new schema DSL on top of Go; overkill for this domain; less idiomatic for learning Go.

### squirrel (query builder)

- **Pros:** Composable, avoids raw string concatenation.
- **Cons:** Still requires manual struct scanning; does not generate Go types from schema.

## Rationale

sqlc was chosen because:

1. It forces writing real SQL — a deliberate learning goal for this project.
2. The generated Go functions are readable, typed, and can be inspected and tested like any other Go code.
3. There is no ORM magic to debug — if a query is slow, `EXPLAIN ANALYZE` the exact SQL that is logged.
4. Tenant isolation is enforced at the query layer — every query in `.sql` files is reviewed for `WHERE workspace_id = $1` in code review. An ORM makes this discipline harder to enforce.
5. `sqlc` has first-class `pgx/v5` support — no adapter layer needed.

## Consequences

- All schema changes require a migration file **and** updated `sqlc` query files.
- `sqlc generate` must be run after any query file change (`make sqlc`).
- Complex dynamic filtering (e.g. audit log with optional filters) requires either multiple query variants or careful use of `CASE WHEN` / `COALESCE` in SQL — slightly more verbose than ORM `.Where()` chaining.

## References

- Query files: `apps/api/sqlc/queries/*.sql`
- Generated code: `apps/api/internal/database/sqlc/`
- Schema migrations: `apps/api/migrations/`
