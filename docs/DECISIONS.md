# Vaultly — Architecture Decision Records (ADR)

**Version:** 1.0
**Last Updated:** 2026-05-16

This document captures the major architectural and design decisions made during the planning of Vaultly v1. Each entry records what was decided, what alternatives were considered, and why the chosen option was selected. New entries are appended as decisions are made during development.

---

## ADR Index

| #   | Title                                                        | Status   | Date       |
| --- | ------------------------------------------------------------ | -------- | ---------- |
| 001 | SQL Access Pattern: sqlc over GORM                           | Accepted | 2026-05-16 |
| 002 | Secret Encryption: Single JSONB Blob per Version             | Accepted | 2026-05-16 |
| 003 | Worker Architecture: Shared Codebase, Two Binaries           | Accepted | 2026-05-16 |
| 004 | Frontend Framework: Next.js 15 over Vite + React SPA         | Accepted | 2026-05-16 |
| 005 | Free Plan: No Credit Card Required                           | Accepted | 2026-05-16 |
| 006 | Share Link Access: No Account Required + Optional Password   | Accepted | 2026-05-16 |
| 007 | Plan Limit Checking: Materialized View with 5-Minute Refresh | Accepted | 2026-05-16 |
| 008 | JWT Signing Algorithm: RS256 over HS256                      | Accepted | 2026-05-16 |
| 009 | Router: Gin over Chi for the API Server                      | Accepted | 2026-05-16 |
| 010 | Encryption Algorithm: AES-256-GCM from stdlib                | Accepted | 2026-05-16 |

---

## ADR 001 — SQL Access Pattern: sqlc over GORM

**Status:** Accepted
**Date:** 2026-05-16

### Context

The project needs a way to interact with PostgreSQL from Go. The primary options in the Go ecosystem are full ORMs (GORM, ent), query builders (squirrel), and code generation from SQL (sqlc).

### Decision

Use **sqlc** — write raw SQL query files, run `sqlc generate` to produce fully type-safe Go functions.

### Alternatives Considered

**GORM**

- Pros: Familiar to developers coming from ActiveRecord-style ORMs (Rails, Django); auto-migrations; associations.
- Cons: Magic — it is difficult to know what SQL is being generated without logging every query; tends to produce N+1 queries by default; the `interface{}` API was a footgun before generics; known rough edges with complex queries and PostgreSQL-specific features. Does not teach actual SQL.

**ent (by Meta)**

- Pros: Schema-first, code-generation-based, type-safe, excellent for graph-like data.
- Cons: High learning curve; introduces a new schema DSL on top of Go; overkill for this domain; less idiomatic for learning Go.

**squirrel (query builder)**

- Pros: Composable, avoids raw string concatenation.
- Cons: Still requires manual struct scanning; does not generate Go types from schema.

### Rationale

sqlc was chosen because:

1. It forces writing real SQL — a deliberate learning goal for this project.
2. The generated Go functions are readable, typed, and can be inspected and tested like any other Go code.
3. There is no ORM magic to debug — if a query is slow, `EXPLAIN ANALYZE` the exact SQL that is logged.
4. Tenant isolation is enforced at the query layer — every query in `.sql` files is reviewed for `WHERE workspace_id = $1` in code review. An ORM makes this discipline harder to enforce.
5. `sqlc` has first-class `pgx/v5` support — no adapter layer needed.

### Consequences

- All schema changes require a migration file **and** updated `sqlc` query files.
- `sqlc generate` must be run after any query file change (`make sqlc`).
- Complex dynamic filtering (e.g. audit log with optional filters) requires either multiple query variants or careful use of `CASE WHEN` / `COALESCE` in SQL — slightly more verbose than ORM `.Where()` chaining.

---

## ADR 002 — Secret Encryption: Single JSONB Blob per Version

**Status:** Accepted
**Date:** 2026-05-16

### Context

Each secret type has multiple sensitive fields (e.g. a database credential has host, port, username, password, ssl_mode). These need to be stored encrypted. There are two main approaches: encrypt all fields together as one blob, or encrypt each field individually.

### Decision

Encrypt all sensitive fields for a secret version together as a **single JSON blob**, using AES-256-GCM. Store as `base64(nonce || ciphertext)` in `secret_versions.fields_enc TEXT`.

### Alternatives Considered

**Per-field encryption**

- Pros: Enables field-level operations (e.g. "show only the username, not the password"); more granular access control is theoretically possible.
- Cons: Significantly more complex implementation — each field needs its own nonce and ciphertext column or a JSONB structure with per-field encrypted values; increases the number of decrypt operations per secret view; harder to reason about; no requirement in Vaultly's feature set that needs field-level access.

**Encrypting the entire `secret_versions` row**

- Pros: Simplest possible approach.
- Cons: Cannot query on version metadata (version_number, created_at, created_by) without decrypting; these metadata fields are not sensitive and should remain queryable.

### Rationale

The single-blob approach is the right balance:

- All sensitive fields are protected together in one decrypt operation.
- Metadata fields (label, tags, description, environment_tag) remain plaintext and queryable.
- Implementation is a single `Encrypt(json)` / `Decrypt(ciphertext)` call — easy to reason about, easy to test.
- No feature in Vaultly's spec requires field-level search or access on encrypted values.

### Consequences

- It is not possible to search for secrets by their encrypted field values (e.g. "find all secrets with username = admin"). This is accepted — the label, tags, and description fields are the intended search surface.
- Field-level encryption is documented as a future enhancement in `SECURITY.md` if granular access control becomes a requirement.

---

## ADR 003 — Worker Architecture: Shared Codebase, Two Binaries

**Status:** Accepted
**Date:** 2026-05-16

### Context

Vaultly needs background job processing (emails, exports, cron jobs). The worker needs access to the same domain logic as the API — the same service and repository code. There are three structural options: bundle worker into the API, a shared codebase with separate binaries, or a fully separate Go module.

### Decision

**Shared Go module, two binary entrypoints:**

- `apps/api/cmd/api/main.go` — starts Gin HTTP server
- `apps/api/cmd/worker/main.go` — starts asynq consumer + cron scheduler
- Both share all of `internal/` — services, repositories, crypto, email, storage

### Alternatives Considered

**Bundle worker goroutines into the API binary**

- Pros: Single container; simpler deployment.
- Cons: Cannot restart the worker independently of the API; if an export job causes high memory usage, it affects API latency; blurs the separation of concerns; harder to scale the worker independently.

**Separate Go module for the worker**

- Pros: Maximum isolation; worker and API can evolve independently.
- Cons: Duplicates all domain code (service, repository, crypto layers); any change to a service method must be mirrored in two modules; requires a shared library module or copy-paste; adds substantial maintenance overhead for near-zero benefit at this scale.

### Rationale

The shared-module, two-binary approach provides:

- Independent container lifecycle (restart worker without touching API)
- Independent resource allocation (worker can have more memory; API can have lower limits)
- Zero code duplication — all business logic is written once in `internal/`
- The pattern is idiomatic in Go — `cmd/` is the conventional place for multiple entrypoints in one module

### Consequences

- Both containers are built from the same source — the `docker-compose.yml` uses two Dockerfiles with different `CMD` instructions (`./bin/api` vs `./bin/worker`).
- A code change that touches `internal/service/` affects both the API and worker at the next deploy — this is intentional and desirable.

---

## ADR 004 — Frontend Framework: Next.js 15 over Vite + React SPA

**Status:** Accepted
**Date:** 2026-05-16

### Context

The frontend is a React application with both public pages (marketing, share link viewer) and an authenticated app shell. The choice is between a pure client-side SPA (Vite + React) and a hybrid framework (Next.js 15 with App Router).

### Decision

Use **Next.js 15 with App Router**.

### Alternatives Considered

**Vite + React (pure SPA)**

- Pros: Simpler mental model; faster local development iteration; no SSR complexity.
- Cons: All pages are client-rendered — marketing page has poor SEO; share link view requires a JS bundle load before rendering; refresh token handling requires client-side cookie management which is messier; CORS setup for OAuth callbacks is more complex in development.

**Remix**

- Pros: Excellent data loading model; built-in form actions.
- Cons: Less widely used; smaller ecosystem; less relevant to the target learning goal (most Go + frontend stacks in the industry use Next.js).

### Rationale

Next.js 15 was chosen because:

1. **Server Components** for the marketing page, pricing page, and share link viewer — rendered on the server with zero client JS, better SEO and initial load performance.
2. **App Router route groups** give a clean architectural split: `(marketing)`, `(auth)`, `(app)` — each with their own layout, without complex router configuration.
3. **Next.js middleware** handles transparent refresh token rotation server-side — the `HttpOnly` cookie is attached and replaced without any client JS, which is cleaner and more secure than managing it in Zustand or Axios interceptors.
4. **Next.js API routes** act as an OAuth callback proxy — the browser redirects to `localhost:3000/api/auth/google/callback` (Next.js), which exchanges the code with the Go API, avoiding CORS issues in development.
5. Next.js is the dominant framework in the React ecosystem — learning it has direct career relevance.

### Consequences

- The frontend is now a hybrid SSR + client app — understanding when to use Server Components vs Client Components is an additional learning requirement.
- The Go API must set `CORS` to allow requests from the Next.js origin (already handled via `APP_CORS_ORIGINS`).
- `NEXT_PUBLIC_` prefix discipline must be maintained — secrets must never appear in `NEXT_PUBLIC_` variables.

---

## ADR 005 — Free Plan: No Credit Card Required

**Status:** Accepted
**Date:** 2026-05-16

### Context

The original plan was for the free tier to require a credit card upfront (Stripe Setup Intent — card stored but not charged). This was reconsidered during the Q&A phase.

### Decision

The free plan requires **no credit card and no billing information**.

### Alternatives Considered

**Free plan with card required (Stripe Setup Intent)**

- Pros: Reduces abuse and throwaway accounts; makes conversion to paid easier (card already on file).
- Cons: Significantly increases signup friction — many developers abandon signup when asked for a card for a free tier; requires a live Stripe integration even for v1; adds substantial implementation complexity (Stripe Elements, Setup Intents, webhook handling) that distracts from the core Go learning goals of this project.

### Rationale

- Removing the card requirement reduces signup friction and lets developers evaluate the product immediately.
- The billing UI (plan comparison page, upgrade CTA, usage bars) is built in v1 as a placeholder — no live Stripe processing.
- Live billing is explicitly deferred to post-v1, at which point a proper Stripe Payment Intent or Setup Intent flow can be implemented with full attention.
- For a learning project, this simplification lets the developer focus on the Go backend patterns (encryption, RBAC, WebSockets) rather than Stripe integration.

### Consequences

- The `settings/billing` page and upgrade CTA are display-only in v1.
- No `stripe_customer_id` or payment method fields in the database schema for v1.
- A future ADR will document the Stripe integration when billing is implemented.

---

## ADR 006 — Share Link Access: No Account Required + Optional Password

**Status:** Accepted
**Date:** 2026-05-16

### Context

Cross-org share links need to be accessible by external recipients. The question is whether recipients must have a Vaultly account, and whether password protection should be available.

### Decision

- Recipients **do not need a Vaultly account** to view a share link.
- Share links support **optional password protection** — the link creator can set a password that the recipient must enter before the decrypted secret is shown.

### Alternatives Considered

**Require a Vaultly account**

- Pros: Strong access control; recipient is authenticated and auditable by name.
- Cons: Defeats the purpose of cross-org sharing — external collaborators, clients, or contractors should not need to create an account just to receive one credential.

**No account required, no password option**

- Pros: Simplest implementation.
- Cons: Anyone who intercepts or receives the URL can view the secret — no second factor.

### Rationale

The "no account + optional password" model is the right balance:

- Anyone can receive a link — maximises usability for external recipients.
- The optional password adds a meaningful second factor for sensitive secrets — the link URL and the password are two independent channels.
- The password is never stored plaintext — only a bcrypt hash.
- Short TTLs (1h / 24h / 7d) and view count limits provide additional defence-in-depth.
- Every view is recorded in the audit log with the recipient's IP and user agent — even unauthenticated access is observable.

### Consequences

- The share link view endpoint (`GET /share/:token`) is public — no `Authorization` header required.
- Rate limiting on share link endpoints must be IP-based (no user_id available).
- Too many failed password attempts on a share link lock out that IP for 15 minutes (same lockout as OTP).

---

## ADR 007 — Plan Limit Checking: Materialized View with 5-Minute Refresh

**Status:** Accepted
**Date:** 2026-05-16

### Context

Plan limits (vault count, secret count, member count, etc.) must be enforced on every resource-creation request. The implementation choice is between running a COUNT query on each request or using a cached/pre-computed value.

### Decision

Use a PostgreSQL **materialized view** (`workspace_usage`) refreshed every 5 minutes by the worker service's cron scheduler. The `PlanGuardMiddleware` reads from this view — a simple `SELECT` by `workspace_id`, not a COUNT query.

### Alternatives Considered

**Real-time COUNT query per request**

- Pros: Always accurate — no lag.
- Cons: A COUNT query on `secrets` or `vault_memberships` for every resource-creation request adds latency proportional to table size; at scale, this becomes a meaningful overhead on hot creation paths.

**Redis counter per workspace**

- Pros: Fast reads; can be incremented atomically.
- Cons: Risk of drift between Redis and Postgres if a counter increment fails (e.g. after a successful DB insert but before the Redis INCR); requires careful cache invalidation logic; adds operational complexity.

**Application-level in-memory cache**

- Pros: Fastest reads.
- Cons: Not shared across multiple API instances; invalidation is complex.

### Rationale

The materialized view approach:

- Uses PostgreSQL natively — no extra cache layer, no drift risk.
- `REFRESH MATERIALIZED VIEW CONCURRENTLY` does not block reads during refresh.
- The 5-minute eventual consistency is explicitly acceptable — a user hitting a limit may briefly create one extra resource before the view refreshes. This is a known, bounded, and acceptable tradeoff.
- The `workspace_usage` view is a single point of truth for all plan enforcement — easy to reason about and audit.

### Consequences

- Plan limits are eventually consistent (up to 5-minute lag).
- The `CONCURRENTLY` refresh requires a unique index on `workspace_id` in the materialized view.
- If the worker is down, the usage view will become stale. The API should log a warning if `refreshed_at` is more than 10 minutes old.

---

## ADR 008 — JWT Signing Algorithm: RS256 over HS256

**Status:** Accepted
**Date:** 2026-05-16

### Context

JWTs can be signed with either a symmetric algorithm (HS256 — shared secret) or an asymmetric algorithm (RS256 — private key signs, public key verifies).

### Decision

Use **RS256** (RSA-2048 + SHA-256).

### Alternatives Considered

**HS256 (HMAC-SHA256)**

- Pros: Simpler — one shared secret; faster computation; no key generation ceremony.
- Cons: Any service that needs to verify tokens must hold the same secret used to sign them. In Vaultly, the worker service verifies tokens (e.g. for WebSocket connections initiated from the worker context) — this would mean the worker holds the signing key, which is unnecessary privilege.

### Rationale

RS256 was chosen because:

- The API server is the only service that needs to **sign** tokens — it holds the private key.
- The worker service only needs to **verify** tokens — it holds only the public key.
- This principle of least privilege means a compromised worker cannot forge tokens.
- Future services (e.g. a separate auth service) can verify tokens with only the public key.

### Consequences

- Key generation is a one-time setup step — documented in `ENV_VARS.md` Section 3.4.
- RS256 is slightly slower than HS256 for signing — negligible at the scale of login operations.
- Both `JWT_PRIVATE_KEY` and `JWT_PUBLIC_KEY` must be base64-encoded PEM strings in the env.

---

## ADR 009 — Router: Gin over Chi for the API Server

**Status:** Accepted
**Date:** 2026-05-16

### Context

Previous milestones recommended `chi` for earlier projects (to stay close to stdlib), then graduating to `gin` for the more complex project. Vaultly is the complex project.

### Decision

Use **Gin** (`gin-gonic/gin`) for the Vaultly API server.

### Alternatives Considered

**Chi**

- Pros: Very close to stdlib `net/http`; composable middleware; idiomatic.
- Cons: Less built-in convenience (no automatic JSON binding, no built-in validator integration); slightly more boilerplate per handler; smaller ecosystem of ready-made middleware.

**Echo**

- Pros: Similar feature set to Gin; good middleware; slightly cleaner API.
- Cons: Less widely used than Gin in the Go ecosystem; fewer examples and community resources.

### Rationale

Gin was chosen because:

1. It is the most widely adopted Go web framework — the most relevant for building portfolio-demonstrable experience.
2. Built-in JSON binding (`c.ShouldBindJSON`), automatic validator integration, and group-based middleware assignment reduce boilerplate.
3. Large ecosystem of Gin-compatible middleware (rate limiting, CORS, logging, etc.).
4. The learning goal is to build confidence with the idiom that appears most frequently in Go backend job descriptions and open-source projects.

### Consequences

- Handlers receive `*gin.Context` rather than `(http.ResponseWriter, *http.Request)` — slightly more abstracted from stdlib.
- Gin's `context.Context` is wrapped — must use `c.Request.Context()` to get the standard `context.Context` for passing to services.

---

## ADR 010 — Encryption: AES-256-GCM from Go stdlib

**Status:** Accepted
**Date:** 2026-05-16

### Context

Secret values need to be encrypted at rest. Multiple encryption approaches and libraries are available.

### Decision

Use **AES-256-GCM** implemented via Go's standard library (`crypto/aes` + `crypto/cipher`). No third-party crypto library.

### Alternatives Considered

**Third-party library (e.g. libsodium via Go bindings, age)**

- Pros: Higher-level API; some libraries handle nonce management automatically.
- Cons: External dependency; libsodium requires CGO which complicates cross-compilation and Docker builds; `age` is designed for file encryption, not database field encryption.

**AES-256-CBC**

- Pros: Widely understood.
- Cons: CBC does not provide authentication — it only ensures confidentiality. An attacker with write access to the database could tamper with ciphertext without detection. GCM provides both confidentiality and integrity (authenticated encryption).

**ChaCha20-Poly1305**

- Pros: Faster than AES on systems without hardware AES acceleration; also authenticated encryption.
- Cons: Less familiar; AES-256-GCM is the industry standard for this use case and has hardware acceleration on virtually all modern CPUs (AES-NI). The performance difference is negligible for this workload.

### Rationale

AES-256-GCM from stdlib was chosen because:

- It is the industry standard for authenticated encryption at rest.
- Go's `crypto/cipher` package is well-tested, part of the standard library, and requires no CGO.
- Authenticated encryption (GCM) detects tampering — critical for a security-sensitive application.
- Using stdlib means one fewer dependency to audit, update, and trust.

### Consequences

- The application is responsible for correct nonce generation (`crypto/rand`, 12 bytes per operation) — documented and tested.
- Key rotation is out of scope for v1 — documented in `SECURITY.md` and `DECISIONS.md` as a post-v1 enhancement.

---

_End of Document — Vaultly DECISIONS.md v1.0_
_New ADR entries are appended below as decisions are made during development._
