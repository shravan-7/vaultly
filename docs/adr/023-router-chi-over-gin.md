# ADR 023 — Router: Chi over Gin for the API Server

**Status:** Accepted
**Date:** 2026-07-27
**Context:** API Service

Supersedes [ADR-009 — Router: Gin over Chi](009-router-gin-over-chi.md).

## Context

ADR-009 chose **Gin** over Chi for a single, explicit reason: it was "the most
widely adopted Go web framework — the most relevant for building
portfolio-demonstrable experience." That was the right call for the goal that
held at the time (job-market Gin fluency). The goal has since changed.

The project now optimizes for **minimal abstraction and working close to
`net/http`**, and the module is on `go 1.26.2` — well past Go 1.22's enhanced
`ServeMux` (method-based patterns `GET /vaults/{id}` and path wildcards, with
specificity-based matching). That release closed the routing gap that originally
made a framework's router the headline reason to reach for one.

A re-analysis against the roadmap confirmed the swap is safe and well-motivated:

- **Gin's coupling here is shallow.** It is confined to ~13 files in
  `internal/api/...` and `pkg/response`. Services, repositories, crypto,
  `httperr`, `apperrors`, JWT, and the transactor are already gin-free by prior
  ADR design (ADR-013/014/016/021). The used Gin surface is narrow:
  `ShouldBindJSON` + `binding:` tags, `ClientIP` + `SetTrustedProxies`,
  `gin.Logger/Recovery`, `c.Set/Get`, `c.JSON`, and the cookie helpers. The
  unused surface (multipart, SSE, websockets, templates, static serving,
  `gin-contrib/*`) is large but costs nothing to keep — so its presence is not an
  argument either way; its *abstraction* is.
- **No planned milestone needs a Gin-only feature.** M1–M6 are framework-neutral;
  M5's query filtering is the only mild friction (solved by a small helper); and
  M7 (websockets) actively favors Chi, whose handler signature `(w, r)` matches
  `Upgrader.Upgrade` natively. SSE, webhook receivers, multipart uploads, CSV
  import, gRPC/GraphQL, template-rendered HTTP, static serving, and large
  streamed responses are all absent or explicitly out of scope.
- **The used Gin features all have idiomatic net/http equivalents.**
  `ShouldBindJSON` → `json.NewDecoder` + explicit `validator.Struct` (validator
  is already a direct, gin-independent dependency); `c.Set/Get` → `context.Context`
  with typed keys; `c.JSON` → `json.NewEncoder(w)` after `WriteHeader`;
  `c.SetCookie` → `http.SetCookie`. The one piece with no drop-in equivalent —
  trusted-proxy `ClientIP` — is hand-rolled (see ADR-020 revision).

## Decision

Migrate the API HTTP layer from Gin to **go-chi/chi/v5**.

- Handlers are plain `func(http.ResponseWriter, *http.Request)`.
- Middleware is plain `func(http.Handler) http.Handler`, composed with
  `r.Use` / `r.With` / `r.Group`.
- Request-scoped values (user ID, resolved client IP) live in `context.Context`
  via typed keys + accessor helpers — not a framework-owned map.
- `router.Setup` returns an `http.Handler` (a `chi.Router`) and keeps its
  fail-fast error return for a malformed `TRUSTED_PROXIES` entry (ADR-020).

The migration is **behavior-preserving**: the response envelope, every
status↔code↔message pairing, the refresh-cookie §3.2 attributes, and the
trusted-proxy `ClientIP` semantics are all unchanged. A phased plan drives it
(Phase 0 ADRs → Phase 1 additive foundation → Phase 2 atomic HTTP-layer cutover
→ Phase 3 tidy + verify).

### Why Chi rather than pure stdlib

Go 1.26's `http.ServeMux` can route this API alone. Chi is chosen over pure
stdlib for three concrete returns that cost almost no abstraction:

1. **Middleware composition and route groups** that M2 (workspace/role
   middleware) and M6 (create-only `PlanGuard`) need, with a cleaner shape than
   hand-rolled `http.ServeMux` sub-routers.
2. **WebSocket ergonomics** in M7 — `(w, r)` is exactly `Upgrader.Upgrade`'s
   expected signature.
3. **`net/http`-compatibility** — Chi handlers and middleware *are* stdlib
   signatures, so adopting Chi does not abstract away `net/http`; a future move
   to pure stdlib would be a search-and-replace, not a rewrite.

Pure stdlib remains a documented future simplification if even Chi's thin layer
is later judged unnecessary.

## Alternatives considered

- **Stay on Gin (ADR-009).** Rejected: the goal ADR-009 optimized for no longer
  holds, no roadmap feature needs Gin, and Gin's unused surface does not justify
  the abstraction it imposes on the used surface.
- **Pure stdlib `net/http.ServeMux` (no router library).** Viable on Go 1.26 and
  the most minimal option. Rejected in favor of Chi for middleware composition,
  route groups, and M7 ergonomics; documented as a future simplification.
- **Echo / Fiber.** Rejected: both add abstraction (the opposite of the goal);
  Fiber is `fasthttp`-based and breaks `net/http` compatibility entirely.

## Consequences

- **~13 files rewritten** (`router`, `middleware/{auth,cors}`, `cookie`,
  `pkg/response`, `handler/{validation,health,user}`, `cmd/api/main`, and the
  gin-importing tests). Services, repositories, crypto, `httperr`, `apperrors`,
  JWT, and the transactor are **untouched** by design.
- **Trusted-proxy `ClientIP` is hand-rolled** as `internal/api/middleware/realip`
  (see the ADR-020 revision). Chi's `middleware.RealIP` was rejected: it checks
  only the immediate peer and takes the leftmost `X-Forwarded-For`, without the
  right-to-left walk that prevents chained-proxy spoofing. The loopback-only
  default and fail-fast startup validation are preserved.
- **Binding becomes explicit.** `ShouldBindJSON` is replaced by
  `json.NewDecoder(r.Body).Decode` + a package-level `validator.New()` +
  `.Struct()` (two lines instead of one). The gin-free `validationDetails` /
  `validationMessage` helpers are reused unchanged; DTO tags change
  `binding:` → `validate:`.
- **The dependency tree shrinks.** `go mod tidy` drops `gin`, `gin-contrib/sse`,
  and Gin's transitive JSON/encoding stack (`bytedance/sonic`, `goccy/go-json`,
  `ugorji/go/codec`, `json-iterator/go`, `modern-go/*`, `pelletier/go-toml/v2`,
  and related).
- **Trade-off: a little more boilerplate per handler** (explicit decode +
  validate; setting `Content-Type`/`WriteHeader` inside `pkg/response`). Accepted
  as the explicit cost of removing the framework — the code reads as `net/http`.
- **ADR-015's cookie module becomes framework-agnostic** (it now takes
  `(http.ResponseWriter, *http.Request)`). Its `internal/api/cookie` location is
  kept to minimize churn; see the ADR-015 revision.

## References

- Supersedes [ADR-009 — Router: Gin over Chi](009-router-gin-over-chi.md)
- [ADR-015 — Refresh-cookie module](015-refresh-cookie-module.md) (revision: now
  framework-agnostic)
- [ADR-016 — Handler error resolver](016-handler-error-resolver.md) (revision:
  `response.*` writes via `net/http`)
- [ADR-020 — Session IP + trusted proxies](020-session-ip-trusted-proxies.md)
  (revision: trusted-proxy logic ported to a hand-rolled `realip` middleware)
