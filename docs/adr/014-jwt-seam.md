# ADR 014 — Extract a real JWT seam (consumer-side token ports)

**Status:** Accepted
**Date:** 2026-07-14
**Context:** API Service

## Context

The auth read/write paths (middleware + handler) depended on the concrete
`*jwt.Manager` (`internal/pkg/jwt/jwt.go`). There was a *hypothetical* seam — a
mock package (`internal/pkg/jwt/mock`) intended as the second adapter — but it
could not substitute: `Manager.ValidateToken` returns the domain `*Claims`,
while the mock returned `jwt.MapClaims` (`map[string]interface{}`). The
signatures didn't match, so the mock satisfied no `Manager`-shaped interface and
had **0 importers**. Worse, consumers reach into the typed `Claims` fields
(`claims.UserID` in middleware, `claims.RefreshTokenID` in handler), so even a
signature bridge wouldn't help — the divergence was structural, not just
nominal.

This is the same class of latent divergence #5 surfaced (ADR-013): a seam that
looks like it exists but is silently broken because the two sides drifted. Per
the seam-discipline rule, a port is justified only at two adapters; here there
was one adapter plus a broken fake.

Re-deriving against current code surfaced two further facts:

1. **No test anywhere referenced the jwt package** — `GenerateAccessToken` /
   `ValidateToken` (crypto-bearing) had zero coverage, and no handler or
   middleware test existed.
2. **Validation didn't bind `iss`.** SECURITY.md §3.1 lists `iss` as a
   first-class claim and issuance sets `cfg.JWTIssuer`, but `jwt/v5` does not
   verify `iss` by default — so validation accepted any `iss`. Not a dead-code
   defect like #5's replay bug, but a spec/implementation gap.

## Decision

Extract a consumer-side token seam and make it real (two adapters). Seven
decisions were locked (grilled to shared understanding before code):

1. **Motion — extract the seam for consumer testability; do NOT "deepen" the
   Manager.** The Manager is Category-1 (in-process, pure crypto), already a
   thin wrapper over `jwt/v5`; there is no fat policy to hide. "Deepening the
   Manager" would be the narrow-only reshuffle ADR-013 decision 1 rejected.
   The depth win is at the *consumer*: handler + middleware become testable
   through a narrow port. The consumer tests are the justification for the port
   (seam discipline: two adapters).

2. **Return type — `*jwt.Claims`.** The validator returns the existing domain
   `*Claims` (already exported). Consumers keep `claims.UserID` /
   `claims.RefreshTokenID` field access; a stub hands back a `*Claims` it was
   given. (Rejected: abstracted `ClaimsView` interface — adds surface, hides no
   complexity = shallow module; `jwt.MapClaims` — loses type safety, breaks
   field access.)

3. **Shape — split + composite.** `TokenIssuer` (`GenerateAccessToken`) and
   `TokenValidator` (`ValidateToken`) are the narrow ports;
   `TokenManager = interface { TokenIssuer; TokenValidator }` for the handler.
   Middleware depends on `TokenValidator` only (Interface Segregation: it never
   issues). The concrete `*jwt.Manager` satisfies all three structurally — zero
   adapter glue.

4. **Location — consumer-side, split by consumer.** `TokenValidator` lives in
   `package middleware` (shared; handler already imports middleware, so no new
   dependency edge); `TokenIssuer` + `TokenManager` live in `package handler`.
   No new package, no duplication. Matches ADR-013 decision 4's consumer-side
   precedent. (Rejected: producer-side in `pkg/jwt` — breaks consistency; a
   shared neutral package — a package for three one-method interfaces.)

5. **Mock — replace, don't layer.** Delete the dead `jwt/mock` (0 importers,
   parallel real implementation). Add policy-free consumer stubs (a
   `TokenValidator` stub for middleware tests, a `TokenManager` stub for handler
   tests) that inject outcomes — no crypto. Add `internal/pkg/jwt/jwt_test.go`
   for the real Manager's first coverage (round-trip, malformed, wrong-issuer,
   wrong-key, alg-confusion).

6. **Hardening — fold in `iss`-binding; defer the `sub` collision.** Add
   `jwt.WithIssuer(m.cfg.JWTIssuer)` to the parser (safe — every issued token
   already carries the correct `iss`, so no legitimate token, including one
   mid-session in the wild, breaks; spec-aligned; tested via wrong-issuer
   rejection). The `Claims` `json:"sub"` collision (`UserID` vs embedded
   `RegisteredClaims.Subject`) is cosmetic (nobody reads `.Subject`) and its
   fix is under-specified — deferred. This mirrors #5 folding a security
   hardening into the refactor it surfaced.

7. **Worth doing now — yes.** The locked scope delivers testability (the layer
   #1–#5 built toward: services were tested, handlers/middleware were a black
   box) + a real hardening (`iss`) + dead-code removal, and it de-risks #6
   (refresh-cookie policy), which refactor-touches the same Login/Refresh/
   Logout handlers.

## Consequences

- **The handler no longer imports `internal/pkg/jwt` at all.** It depends on
  `middleware.TokenValidator` and its own `TokenIssuer` — dependency inversion
  made literal. Only `cmd/api/main.go` (wiring) and `middleware` (the
  interface's return type) reference the producer.
- **Testable auth tier.** Middleware is tested through a 5-line stub; the
  handler through the existing service-test harness (real services over
  in-memory stores) + a `TokenManager` stub. The real Manager has its first
  tests, including the alg-confusion guard that nothing previously covered.
- **`main.go` is unchanged.** It still passes the concrete `*jwt.Manager`,
  which satisfies both ports — Go adapts at the call site.
- **Security: `iss` now bound.** A token with a foreign/missing issuer is
  rejected at validation. No rollout risk (existing tokens carry the correct
  `iss`).
- **Trade-off: two consumer packages each own a piece of the seam.** A reader
  must look in `middleware` for the read port and `handler` for the write port.
  This is the cost of consumer-side discipline, accepted for consistency with
  #5.

## Alternatives considered

- **Deepen the Manager (collapse issue+validate into a richer interface).**
  Rejected: no fat logic to hide (Category-1 thin wrapper); narrow-only
  reshuffle. (Decision 1.)
- **Single `TokenManager` interface.** Rejected: couples middleware to
  `GenerateAccessToken`, a method it never calls — Interface Segregation
  violation. (Decision 3.)
- **Producer-side ports in `internal/pkg/jwt`.** Rejected: breaks consistency
  with #5's consumer-side ports; "producer defines its own interface" tension.
  (Decision 4.)
- **Repair the existing mock (fix its return type to `*Claims`).** Rejected:
  perpetuates a parallel real implementation that consumer tests don't want —
  they want controllable outcomes, not crypto round-trips. (Decision 5.)
- **Fold in the `sub` collision cleanup.** Rejected for this PR: cosmetic, and
  the fix is under-specified (remove `UserID`? remove the `Subject` assignment?
  stop embedding `RegisteredClaims`?) — risks turning #4 into a `Claims`
  redesign. (Decision 6, out of scope.)

## Out of scope

- `Claims` `json:"sub"` collision cleanup (deferred; cosmetic, under-specified
  fix).
- `workspace_id` claim drift vs SECURITY.md §3.1 (future; the spec marks it
  optional / workspace-scoped).
- Atomic rotation (was #5's deferral) — resolved in [ADR 017](017-atomic-refresh-rotation.md).
