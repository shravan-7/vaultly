# ADR 015 — Own the refresh-cookie policy (internal/api/cookie)

**Status:** Accepted (revised 2026-07-27)
**Date:** 2026-07-14
**Context:** API Service

> **Revision (2026-07-27) — Gin→Chi migration ([ADR-023](023-router-chi-over-gin.md)).**
> The module no longer imports Gin: `Set`/`Clear` take
> `(w http.ResponseWriter, …)` and `Get` takes `(*http.Request)`, implemented
> with `http.SetCookie` / `r.Cookie`. That removes the premise of Decision 5 —
> "gin-coupled HTTP-layer policy" — so the `internal/api/cookie` **location is
> now framework-agnostic** and could move to `internal/pkg/cookie`. The location
> is **kept** here to minimize migration churn; relocating is a documented
> follow-up. The §3.2 flag-pinning tests (Secure per env, HttpOnly,
> SameSite=Strict, Path, MaxAge) are preserved verbatim — the wire contract is
> unchanged.

## Context

The refresh-cookie ceremony in `handler/user.go` was copy-pasted across **Login,
Refresh, and Logout**. Each site repeated two interlocked pieces of
security-sensitive policy:

```go
secureCookie := h.cfg.AppEnv != envDevelopment       // the Secure derivation
c.SetSameSite(http.SameSiteStrictMode)               // the §3.2 ceremony
c.SetCookie("vaultly_refresh", <token>, <ttl>, "/", "", secureCookie, true)
```

The deletion test failed on both levels: delete any one inline block and you
must re-type the flags *and* re-derive `secureCookie`. The `"vaultly_refresh"`
magic string sat at 4 production sites (Login/Refresh-set/Refresh-read/Logout)
plus 2 test assertions; the `secureCookie` derivation was itself triplicated.

This is the same shallow-by-duplication class #5 (ADR-013) and #4 (ADR-014)
fixed elsewhere — the §3.2 policy scattered across call sites with no owning
module. #6 was **Strong** in the backlog (not "Worth exploring" like #4): the
payoff was concrete from the start.

Re-deriving against current code (post-#4) surfaced three facts that reshaped
the work:

1. **The web-side drift the backlog suspected did not exist.** The review
   expected `apps/web/proxy.ts` to hardcode `"vaultly_refresh"`; it actually
   imports `REFRESH_COOKIE`. #6 is **API-only** — the web has a single source of
   truth (`apps/web/lib/auth/constants.ts`) and no drift.
2. **The `secureCookie` derivation was triplicated too**, not just the ceremony.
   Two duplications, tangled — so the module must own both, or it only
   half-solves the problem.
3. **`#4`'s handler tests pinned only the cookie *name* and *MaxAge*.** The four
   §3.2 flags (Secure / HttpOnly / SameSite / Path) — the actual security policy
   — were entirely untested. A silent `Secure=false` flip in production would
   pass CI. Moving untested policy from 3 sites to 1 improves locality, not
   safety.

## Decision

Collapse the triplicated ceremony + secure-derivation + magic string into one
owning HTTP-layer module. Six decisions were locked (grilled to shared
understanding before code):

1. **Scope — API-only; mass-revocation web behavior excluded.** The deferred #5
   "web cookie reaction to mass-revocation" (ADR-013 out-of-scope) is a
   *behavioral feature* (clear-on-401? redirect? invalidation signal?), not a
   ceremony refactor. Different concern, different risk profile, different ADR.
   #6 is behavior-preserving: the observable cookie contract is unchanged; only
   *where the policy lives* moves.

2. **Shape — a stateful `*RefreshCookie` value owning the secure derivation.**
   The constructor captures `secure = appEnv != "development"` once; the handler
   never touches `cfg.AppEnv` for cookies again. (Rejected: stateless functions
   `SetRefresh(c, token, ttl, secure)` — they dedupe the ceremony but leave the
   secure derivation triplicated at the call sites; the deletion test still fails
   for `secure`. The stateful value is the only shape that kills both
   duplications.)

3. **Interface — `Set(c, token, ttl)` / `Clear(c)` / `Get(c) string`; name
   unexported.** `Get` returns `""` and absorbs `http.ErrNoCookie` — real work,
   not a shallow wrapper, since the handler already treated `err != nil` and
   `refreshToken == ""` identically (the `Refresh` handler shed its `err != nil
   ||` clause). (Rejected: exporting a `Name` constant and dropping `Get` —
   asymmetric encapsulation: `Set`/`Clear` would hide the name while the read
   reached past the seam to `c.Cookie(cookie.Name)`. Either the module owns the
   cookie lifecycle or it doesn't.)

4. **Construction — built inside `NewUserHandler` from `cfg.AppEnv`; no signature
   or `main.go` change.** Unlike `tokenManager` (two adapters — the real
   `*jwt.Manager` plus the test stub — so it is injected), `RefreshCookie` has
   **one adapter**: it is pure, deterministic policy with no I/O and nothing to
   substitute. By seam discipline, injecting it would be indirection for a single
   adapter. The handler already holds `cfg`; `#4`'s tests already build
   `&config.Config{AppEnv: "development"}`, so the module is wired for free.

5. **Location — new package `internal/api/cookie` (sibling of handler /
   middleware / router).** gin-coupled HTTP-layer policy. (Rejected:
   `internal/pkg/cookie` — that folder is pure by convention (`jwt`,
   `opaquetoken`, `password` import zero gin); a `c.SetSameSite`-calling module
   would be the odd one out. Top-level `pkg/cookie` — `pkg/` holds *generic*
   helpers (`response` shapes any handler's JSON); this module bakes in
   Vault-specific policy (the name, §3.2 flags, the dev concession), so it is
   deliberately *not* generic. Handler-local — conflates request-handling with
   cookie policy and denies the module an identity.) The module imports only
   `gin` + stdlib (the constructor takes `appEnv string`, not `*config.Config`),
   so its dependency footprint is minimal and it cannot cycle with `handler`.

6. **Tests — flag-pinning unit tests at the module interface are the centre of
   gravity.** The §3.2 flags (Secure per env, HttpOnly, SameSite=Strict, Path,
   MaxAge) move from *untested anywhere* to load-bearing at the seam: a
   development case pins `Secure=false` (the documented concession), staging +
   production cases pin `Secure=true` (the security-critical pin), and `Clear`
   pins `MaxAge=-1` with flags intact. `#4`'s handler tests stay **unchanged** —
   they test handler→module wiring ("does Login invoke Set?"), a different
   concern, and keeping their literal `"vaultly_refresh"` independently pins the
   wire-level name. Replace-don't-layer: nothing to delete (no prior cookie
   policy tests existed — the policy was simply inline and untested).

No port/interface is introduced. `gin.Context` is local-substitutable
(`httptest`), so by the one-adapter rule the module is a concrete type tested
through the same `httptest` surface `#4`'s handler tests already use — a
Category-2 deepenable module with an internal seam, not an external port.

## Consequences

- **The §3.2 cookie policy lives in one place.** `user.go` lost 33 net lines
  (−47/+14); the handler's auth methods got shorter *and* safer. The
  `envDevelopment` const migrated from `handler` to `cookie`.
- **Security: the flags are now load-bearing at the seam.** A silent
  `Secure=false` flip can no longer pass CI — the staging/production tests pin
  `Secure=true`. The dev-insecure concession (Secure relaxed for local HTTP),
  previously an undocumented handler-local convention, is now explicit in code
  and named here.
- **The handler no longer touches `cfg.AppEnv`** for cookie purposes; only
  `cfg.JWTRefreshTTL` remains (passed as the `ttl` arg to `Set`). The Secure
  derivation happens once, at construction.
- **`main.go` and `NewUserHandler`'s signature are unchanged.** Go adapts at the
  call site; the cookie module is an implementation detail of how this handler
  does auth.
- **Trade-off: `Get` has lower leverage than `Set`/`Clear`** (one call site, and
  it wraps `c.Cookie`). It exists for encapsulation symmetry — the cookie name is
  never referenced outside the module. The cost is one shallow method; the gain
  is a single owner for the cookie's full lifecycle.

## Alternatives considered

- **Stateless functions taking a `secure bool`.** Rejected: leaves the secure
  derivation triplicated at the call sites. (Decision 2.)
- **Inject `*RefreshCookie` via `NewUserHandler` / `main.go` (like `tokenManager`).**
  Rejected: one adapter — a pure derived value — so injection is indirection.
  (Decision 4.)
- **Top-level `pkg/cookie`.** Rejected: Vault-specific policy, not a generic
  helper like `response`. (Decision 5.)
- **`internal/pkg/cookie`.** Rejected: would be the only gin-coupled module in a
  folder of pure crypto/policy modules. (Decision 5.)
- **Export a `Name` constant and drop `Get`.** Rejected: asymmetric
  encapsulation; the read would bypass the seam. (Decision 3.)
- **Functions taking `*config.Config`.** Rejected: couples the module to a
  20-field struct to read one string — large interface, small need. (Decision 4.)

## Out of scope

- The deferred #5 "web cookie reaction to mass-revocation" — a separate
  behavioral feature needing its own design.
- Any change to the cookie name or the §3.2 flags themselves. The policy is
  unchanged; only its *location* moved. (This is what makes #6 safe to merge
  mid-session — no in-flight browser session is affected.)
- A port/interface abstraction over gin. No second adapter justifies it.
