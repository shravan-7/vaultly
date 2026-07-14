# ADR 012 — Deepen the web session into one owning module

**Status:** Accepted
**Date:** 2026-07-14
**Context:** Web Service

## Context

The concept of "the logged-in user's session" was smeared across 11 files in
`apps/web/` — a Zustand store, a service object, an Axios client with its own
interceptors, two hooks (`useAuth`/`useSilentRefresh`), two providers
(`AuthProvider`/`AuthPersistence`), the edge `proxy.ts`, and call sites in the
signin page and app header. Six independent sources of truth described one
concept (refresh cookie, `isAuthenticated`, in-memory `accessToken`, a global
Axios default header, a `useRef` guard, and the mount status of
`AuthPersistence`), with no single owner.

The module was wide and shallow, and worse, **its interface lied** in three
places:

1. The README claimed the Axios response interceptor "triggers token refresh"
   on 401 — it was a no-op stub (`services/api-client.ts`). A 401 simply
   rejected.
2. The type system plumbed `expiresAt` end-to-end (`types/api/auth.ts`), but
   `services/auth.ts` silently discarded it. Inspection showed that field was
   the **refresh token's** 7-day expiry — not the access token's. The
   15-minute access-token TTL lived only inside the JWT `exp` claim.
3. A `vaultly_access_token` client cookie was cleared and read in two files but
   never set by anyone.

Together these hid a **latent session-break bug**: access tokens expire every
15 minutes, and the only thing that refreshed one was a full page reload (the
silent-refresh hook fired when the in-memory token was `null`). A user who sat
on a page for 16 minutes would get a 401 on the next request, which the no-op
interceptor swallowed — the request just failed.

The "refresh predicate" an earlier review hoped to extract was not an expiry
check at all; it was `isAuthenticated && user && !accessToken && !alreadyTried`
trapped inside a `useEffect`, untestable.

## Decision

Collapse the session into one deep module, `lib/auth/`, and make it actually
own the refresh strategy — not just relocate files. Seven decisions were locked:

1. **Scope** — structural consolidation **plus** correctness (a real expiry
   predicate + working 401 recovery) **plus** testability (add vitest). A purely
   structural move would leave the module shallow and its interface dishonest.
2. **Expiry source** — decode the access token's JWT `exp` client-side (base64url
   payload; no signature verification — the API verifies on each request). Keeps
   the change web-only; the response `expiresAt` was the wrong expiry (refresh
   token) and is dropped from the web types.
3. **Refresh strategy** — lazy, interceptor-driven. `ensureValidAccessToken()`
   runs before each non-auth request and refreshes if the token is missing or
   within a 60s skew of `exp`. **Single-flighted**, because refresh-token
   rotation makes concurrent refreshes destructive. The 401 interceptor is the
   safety net. This deletes the silent-refresh hook and `AuthPersistence` — the
   interceptor covers the reload case too.
4. **Module boundary** — absorb the store, JWT decode, predicate, single-flight,
   the auth HTTP calls, and both interceptors. Public surface is `useSession()`
   + `SessionProvider`. The shared Axios instance stays a dumb transport
   (`services/api-client.ts`); the module enhances it.
5. **401 policy** — loop-safe: a 401 on `/auth/refresh` itself is terminal
   (clear session → redirect `/signin`); login/register 401s propagate to the
   caller; any other 401 refreshes once and retries, with a re-entrancy guard so
   a retried request can never loop.
6. **Tests** — add vitest + happy-dom + @testing-library/react. Cover the pure
   pieces (`shouldRefresh`, JWT-exp decode, single-flight) directly, and
   `useSession()`/`SessionProvider` via RTL. (The web had zero tests and no
   runner before.)
7. **Naming / mechanics** — `lib/auth/` + `useSession()` + `SessionProvider`;
   store internal with `sessionStorage` persist of `{user, isAuthenticated}`
   only; delete the dead `vaultly_access_token` cookie code and the redundant
   token-attach path; centralize `"vaultly_refresh"` as a constant shared with
   `proxy.ts`; `proxy.ts` is unchanged in behavior (presence check only).

## Consequences

- **Behavior fixed.** Sessions no longer silently break after 15 minutes;
  expired/near-expiry tokens are refreshed transparently; 401s recover with one
  retry instead of failing. The README's claim is now true.
- **Smaller, truthful surface.** Consumers see two things (`useSession`,
  `SessionProvider`) instead of six; the store and interceptors are no longer
  importable. The latent bug and the dead cookie are gone.
- **Testable.** The centerpiece logic (predicate, single-flight, decode) is pure
  and unit-tested; the runner is in place for future coverage.
- **Trade-off: complexity moved, not removed.** The module now owns real
  concurrency (single-flight) and a stateful 401 state machine; these are tested
  but are more subtle than the old mount-accident refresh.
- **Out of scope.** Server/client session sync (the `proxy.ts` presence check vs.
  client state) is unchanged and remains a known gap; a future deepening could
  give the edge proxy real validation or add server-component session access.

## Alternatives considered

- **Structural-only** (move files, keep behavior). Rejected: leaves the module
  shallow and the 401 bug live. (Decision 1.)
- **Backend returns `accessTokenExpiresAt`.** Rejected: couples a web deepening
  to an API change for a value already inside the JWT. (Decision 2.)
- **Proactive timer (`setInterval`) or 401-only refresh.** Rejected: harder to
  test / not truly proactive / pays a round-trip on the first expired request.
  (Decision 3.)
- **Keep `services/auth.ts` as a sibling service / keep the interceptors in
  `api-client.ts`.** Rejected: two modules for one concept; leaves the
  token-attach smeared across two places. (Decision 4.)
