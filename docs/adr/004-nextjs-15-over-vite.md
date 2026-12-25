# ADR 004 — Frontend Framework: Next.js 15 over Vite + React SPA

**Status:** Superseded by [ADR-104](104-the-web-app-as-files.md)
**Date:** 2026-05-16
**Context:** Web Service

## Context

The frontend is a React application with both public pages (marketing, share link viewer) and an authenticated app shell. The choice is between a pure client-side SPA (Vite + React) and a hybrid framework (Next.js 15 with App Router).

## Decision

Use **Next.js 15 with App Router**.

## Alternatives Considered

### Vite + React (pure SPA)

- **Pros:** Simpler mental model; faster local development iteration; no SSR complexity.
- **Cons:** All pages are client-rendered — marketing page has poor SEO; share link view requires a JS bundle load before rendering; refresh token handling requires client-side cookie management which is messier; CORS setup for OAuth callbacks is more complex in development.

### Remix

- **Pros:** Excellent data loading model; built-in form actions.
- **Cons:** Less widely used; smaller ecosystem; less relevant to the target learning goal (most Go + frontend stacks in the industry use Next.js).

## Rationale

Next.js 15 was chosen because:

1. **Server Components** for the marketing page, pricing page, and share link viewer — rendered on the server with zero client JS, better SEO and initial load performance.
2. **App Router route groups** give a clean architectural split: `(marketing)`, `(auth)`, `(app)` — each with their own layout, without complex router configuration.
3. **Next.js middleware** handles transparent refresh token rotation server-side — the `HttpOnly` cookie is attached and replaced without any client JS, which is cleaner and more secure than managing it in Zustand or Axios interceptors.
4. **Next.js API routes** act as an OAuth callback proxy — the browser redirects to `localhost:3000/api/auth/google/callback` (Next.js), which exchanges the code with the Go API, avoiding CORS issues in development.
5. Next.js is the dominant framework in the React ecosystem — learning it has direct career relevance.

## Consequences

- The frontend is now a hybrid SSR + client app — understanding when to use Server Components vs Client Components is an additional learning requirement.
- The Go API must set `CORS` to allow requests from the Next.js origin (already handled via `APP_CORS_ORIGINS`).
- `NEXT_PUBLIC_` prefix discipline must be maintained — secrets must never appear in `NEXT_PUBLIC_` variables.

## References

- Next.js app structure: `apps/web/app/`
- Middleware: `apps/web/middleware.ts`
- Route groups: `(marketing)`, `(auth)`, `(app)`
