# ADR 016 — Handler-layer error resolver (internal/api/httperr)

**Status:** Accepted (revised 2026-07-27)
**Date:** 2026-07-14
**Context:** API Service

> **Revision (2026-07-27) — Gin→Chi migration ([ADR-023](023-router-chi-over-gin.md)).**
> `response.Error` / `Success` / `SuccessWithMeta` / `ValidationError` now write
> via `net/http` (`json.NewEncoder(w)` after `WriteHeader`) instead of `c.JSON`,
> and take `(w http.ResponseWriter, …)` rather than `*gin.Context`. The envelope
> contract (`{data, meta, error}` with `omitempty`), the `invalid_auth` /
> `unauthorized` split (Decision 5), and `httperr.FromService`'s status↔code
> pairings are all unchanged. `httperr` itself was already gin-free and is
> untouched.

> **Revision (2026-12-05) — message variant removed (#44).** Decision 3 cites
> `ErrUserNotFound` in `RequestEmailVerification` as the one message variant
> and calls it "a deliberate enumeration-protection phrasing". The opposite was
> true: the 404 "No account found with this email." *was* the enumeration leak.
> `RequestEmailVerification` is now enumeration-safe like password reset. The
> service returns `(nil, nil)` for an unknown email, and the handler sends the
> same 200 either way. The variant branch is gone, so every handler error now
> goes through `FromService` or an infrastructure constructor. See
> SECURITY.md §3.6.

## Context

`pkg/apperrors` defined a rich error type — `AppError{Code, Message, HTTPStatus, Err, Field}` plus 12 constructors (`Conflict`, `NotFound`, `Unauthorized`, `Internal`, …) — but it had **zero call sites**. The seam was dead. Meanwhile handlers hand-mapped every service error to an HTTP response at 30+ sites:

```go
case errors.Is(err, service.ErrUserAlreadyExists):
    response.SendError(c, http.StatusConflict, string(apperrors.ErrConflict), "A user with this email already exists.")
```

Two problems. First, the `http.StatusX ↔ string(apperrors.ErrY)` pairing was re-derived independently at every site — a status/code mismatch (e.g. `StatusUnauthorized` paired with `ErrConflict`) was a silent API bug waiting to happen (Shotgun Surgery: change a pairing, find every site). Second, the status↔code↔message mapping was **untested anywhere** — the handler tests (ADR-014) cover only happy paths.

The backlog framed this as "finish the dead seam," which reads as *revive `AppError`*. But re-derivation showed that reviving it **in the service layer** would couple services to `net/http` (they would return HTTP-status-bearing errors) — a layering violation against the `Handler → Service → Repository` split `CONTEXT.md` documents and ADR-013 reinforced. The seam is dead for a reason: it was a premature abstraction placed in the wrong layer.

## Decision

Revive `AppError` as the **HTTP-layer carrier**, produced by a dedicated handler-layer resolver. Services stay HTTP-agnostic. Five decisions were locked (grilled to shared understanding before code):

1. **Handler-layer resolver; services untouched.** Services keep returning bare domain sentinels (`ErrUserAlreadyExists`, etc.) — no `net/http`, no `AppError`. A new `internal/api/httperr` package maps sentinels → `*apperrors.AppError`. The HTTP status lives in the HTTP layer (the adapter), never the domain. (Rejected: revive `AppError` in services — layering violation; skip — leaves the scattered pairing and the untested mapping.)

2. **Location — new package `internal/api/httperr`.** The resolver must import `service` (the sentinels it adapts) and `apperrors` (the carrier). That `service` dependency is the decisive constraint: it rules out `pkg/apperrors` and `pkg/response` (both generic; a `service` import would be a layering inversion, and `response` would have to grow for every new service error — Shotgun Surgery in reverse). `httperr` is the only package that legitimately sees both sides — the adapter at the seam. `response` imports only `apperrors` (to unwrap the carrier), staying generic and reusable.

3. **Carrier shape — Option B: the resolver owns status + code + canonical message.** `FromService(err, internalMsg) *apperrors.AppError`: recognized errors → their constructor with a **canonical** message (the `internalMsg` is ignored); unknown → `Internal(err, internalMsg)`, preserving each handler's operation-specific 500 wording ("Failed to authenticate user.", etc.). The handler common case collapses to one line. The one message-variant (`ErrUserNotFound` in `RequestEmailVerification` — a deliberate enumeration-protection phrasing) and known infrastructure failures (JWT signing, refresh-token issuance) use the constructors directly — the escape hatch that also gives the revived constructors their callers. (Rejected: Option A, resolver message-free — the handler still branches and `AppError` stays a shell; Option C, resolver owns all messages — changes the operation-specific 500 messages, not behavior-preserving.)

4. **Response interface — add `response.Error`, delete `SendError`.** `response.Error(c, *apperrors.AppError)` unwraps the carrier into the envelope — the single error-response path. `SendError` (the old hand-mapping interface) is deleted so the seam is load-bearing (replace-don't-layer: keeping it would invite a future handler to bypass the resolver and re-introduce the mismatch). `ValidationError` stays — it carries binding-error `Details` that don't fit `AppError`; its hardcoded `"validation_error"` becomes `string(apperrors.ErrValidation)`. The struct type `Error` was renamed `ErrorBody` to free the `Error` name for the function (grep confirmed no external references). `ErrorWithField` is deleted (0 callers; `AppError.Field` + `response.Error` subsume it).

5. **Preserve the `invalid_auth` / `unauthorized` split.** 401 responses use two codes today: handlers send `invalid_auth` (`ErrInvalidAuth`) for auth *failures* (bad credentials, expired/invalid tokens); middleware sends `unauthorized` (`ErrUnauthorized`) for missing/malformed tokens. There was no `InvalidAuth` constructor, so naively mapping the auth-failure sentinels to `Unauthorized(...)` would silently change 10 response codes. Added `apperrors.InvalidAuth(msg)`; the resolver uses it for the five auth-failure sentinels, middleware keeps `Unauthorized`. The split is **preserved as-is** — resolving it is a separate API-contract decision (which code do clients depend on?) outside a refactor's scope.

The mapping table is pinned at `httperr`'s interface (`httperr_test.go`): each sentinel → its `(HTTPStatus, Code, canonical Message)`; unknown → `(500, ErrInternal, internalMsg)`; `%w`-wrapped sentinels resolve via `errors.Is`. ADR-014's handler tests stay green (happy paths; behavior unchanged).

No port/interface is introduced: `httperr` is a concrete package with one function (the mapping is constant policy). The carrier is a concrete `*apperrors.AppError` rather than an interface + `errors.As` — simpler for Vaultly's single-carrier scale; the interface variant is a documented alternative (below).

## Consequences

- **The status↔code pairing is correct by construction.** It lives once, in `FromService`'s switch; a handler can no longer pair `StatusUnauthorized` with `ErrConflict`. The mapping is now **tested** — previously it was untested anywhere.
- **`AppError` and its constructors are alive**, in the correct layer — `Conflict`, `NotFound`, `InvalidAuth`, `Internal`, `Unauthorized` have real callers. The dead seam is resolved by revival, not deletion.
- **`response.SendError` is gone**; `response.Error` is the only error path. Middleware, handlers, and the resolver all flow through it.
- **The handler shrank** (~49 net lines in `user.go`); each catch-switch-map block collapsed to a one-liner. `errors.Is` / `service.ErrX` now appear in only one handler (the `ErrUserNotFound` variant).
- **Trade-off: two codes for 401.** `invalid_auth` (handlers) and `unauthorized` (middleware) coexist — a pre-existing wart, now documented, deliberately not resolved here.
- **Trade-off: `httperr` depends on `service`** (one-way; no cycle). When a service adds a sentinel, `httperr`'s switch grows — inherent to the adapter pattern; accepted as the cost of centralizing the mapping.
- **Not every constructor/sentinel gained callers.** `Newf`, `WithField`, `BadRequest`, `Forbidden`, `ValidationError`, and the remaining `ErrorCode` sentinels remain unused-but-coherent API surface for future handlers (vault-access-denied, 2FA; `PlanLimitReached` was removed with plans, ADR-056). Kept as the revived type's toolkit; trimming is a separate cleanup.

## Alternatives considered

- **Revive `AppError` in the service layer** (services return `apperrors.Conflict(...)`; `response` unwraps). Rejected: couples services to `net/http`; violates the layering ADR-013 reinforced. (Decision 1.)
- **Skip #3** (the dead code is harmless). Rejected: leaves the scattered, untested, mismatch-prone status↔code pairing. (Decision 1.)
- **Resolver in `pkg/apperrors` or `pkg/response`.** Rejected: both would depend on `internal/service` — a layering inversion. (Decision 2.)
- **Option A** (resolver owns status+code only; handler always supplies message). Rejected: handler still branches; barely revives `AppError`. (Decision 3.)
- **Option C** (resolver owns all messages; handler passes nothing). Rejected: changes the operation-specific 500 messages — not behavior-preserving. (Decision 3.)
- **Keep `SendError` alongside `response.Error`.** Rejected: two error paths re-introduce the drift the resolver exists to prevent. (Decision 4.)
- **Resolve the `invalid_auth`/`unauthorized` split now.** Rejected for this PR: a behavior change needing API-contract analysis. (Decision 5.)
- **Interface carrier** (`HTTPError` interface + `errors.As` at the boundary) instead of concrete `*AppError`. A mainstream variant (more `errors.As`-idiomatic, supports multiple error types through one writer). Not chosen: speculative generality for Vaultly's single-carrier scale; a cheap migration later if a second error shape appears.

## Out of scope

- Resolving the `invalid_auth` / `unauthorized` code split (separate API-contract decision).
- Trimming the unused constructors / sentinels (separate cleanup; they are the revived type's coherent API).
- Routing `ValidationError`'s binding `Details` through `AppError` (would add a `Details` field used by exactly one case).
