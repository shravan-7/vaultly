# ADR 028 — Per-user rate limit on authenticated endpoints

**Status:** Accepted
**Date:** 2026-12-05
**Context:** API Service
**Amended by:** ADR-056 (no plans: one per-user limit for everyone, the plan seam goes)

## Context

PRD §17 sets a per-user budget on every authenticated endpoint: free 60/min,
pro 300/min. ADR-026 built only the per-IP auth-endpoint limit, because plans
don't exist yet. Per the PRD every user gets a free personal workspace
(ADR-005), so everyone is effectively on the free plan today.

## Decision

1. **Enforce the free-plan budget for everyone now.** `RATE_LIMIT_FREE_RPM`
   (default 60) per user per minute, across the authenticated route group.

2. **A plan seam for later.** `middleware.UserRateLimit` gets each user's
   limit from a `PlanLimits` port. Today's implementation,
   `ratelimit.FreePlanLimits`, returns the free limit for every user. The
   workspace/plan slices replace it with a plan-aware implementation that
   adds the Pro limit, with no change to the middleware. `RATE_LIMIT_PRO_RPM`
   is not read until then, so no config value is silently ignored.

3. **Key by user, mounted after `RequireAuth`.** The budget follows the user
   across IPs, and unauthenticated requests are rejected before they can
   spend anyone's budget. If the middleware is mounted without a user on the
   context, it keys by client IP rather than lumping everyone together.

4. **Shared core with the per-IP limit.** Both limiters use one fixed-window
   implementation: the same Redis store with in-process fallback, the same
   headers and 429, and the same fail-open behavior (also on a plan lookup
   error). `router.RateLimits` bundles them, so `router.Setup` takes one value
   instead of a parameter per limiter.

## Consequences

- A runaway client or script on one account is capped at 60 requests/min.
  The web app's background polling is far below that.
- When plans land, Pro users get 300/min by swapping the `PlanLimits`
  implementation.
- The E2E stack raises the budget, since every scenario is one test user.

## References

- PRD §17; ADR-005 (free plan); ADR-026 (per-IP limit, store, fallback)
- Code: `internal/api/middleware/ratelimit.go` (`UserRateLimit`),
  `internal/ratelimit/plans.go`, `internal/api/router/router.go` (`RateLimits`)
