# Web Service — Domain Context

## Overview

The Web service (`apps/web/`) is a Next.js 16 frontend using TypeScript, React 19, and the App Router. It provides both public pages (sign-in, share link viewer) and an authenticated application shell for managing secrets, vaults, and workspace settings.

**Key tech:** Next.js 16, React 19, TypeScript, TanStack Query, Zustand, React Hook Form, Zod

---

## Route Structure (App Router)

```
app/
├── (auth)/               # Sign-in, sign-up, password reset, return from a provider
├── (app)/                # Signed in: sidebar and top bar
│   ├── dashboard/
│   ├── vaults/           # Vaults, their secrets, imports and exports
│   ├── share-links/
│   ├── access/           # Who can open which vault
│   ├── access-requests/
│   ├── audit-log/
│   ├── workspaces/
│   ├── settings/         # Profile, security, members, webhooks, service accounts, …
│   ├── admin/            # Instance admins only
│   └── device/           # Approve a CLI sign-in
├── share/[token]/        # A share link, no account needed
├── invite/               # Accept an invitation
├── verify-email/, confirm-email/
└── healthz/route.ts      # Health check
```

`/` has no page: `proxy.ts` sends it to the dashboard, or to sign-in.

### Route Groups

- **`(auth)`** — Authentication pages, centered card layout
- **`(app)`** — Protected application shell, requires authentication

---

## Data Fetching Strategy

The browser fetches everything: TanStack Query for caching, one Axios client
(`services/`) for the API. Server Components render layouts and never hold a
token or a secret. The share link page calls the public API with `fetch`,
uncached. Views that others can change are also refreshed live (below).

---

## Authentication Flow

The session is owned by a single deep module, `lib/auth/`, whose public surface
is just `useSession()` (read state + `login`/`logout` actions) and
`SessionProvider` (wires the interceptors). Everything else — the Zustand store,
JWT-expiry decode, the refresh strategy, single-flight, and the request/401
interceptors — is internal. See [ADR 012](../../docs/adr/012-web-session-module.md).

### Token storage

- **Access token** — held **in memory only** (the internal Zustand store; never
  persisted, never a cookie). Its expiry is read from the JWT `exp` claim.
- **Refresh token** — `vaultly_refresh` **HttpOnly cookie**, set by the Go API
  and rotated on every refresh. The client never reads it; it travels via
  `withCredentials`.

### Proactive refresh & 401 recovery (client-side, in the request interceptor)

1. **Proactive** — before each non-auth request, `ensureValidAccessToken()`
   refreshes if the token is missing or within the 60s skew of its `exp`. A
   single in-flight refresh is shared by every concurrent caller (refresh-token
   rotation makes concurrent refreshes destructive).
2. **Reactive** — on a 401, the response interceptor refreshes once and retries
   the original request; a 401 on `/auth/refresh` itself (refresh token dead) is
   terminal → clear session and redirect to `/signin`. Login/register 401s are
   surfaced to the caller, not recovered.

### Edge proxy (`proxy.ts`)

`proxy.ts` runs on the Edge runtime and does a **refresh-cookie presence check
only** — it does not validate or decode any token, and does not call the API.
It gates routes: authenticated users are redirected away from `/signin`/`/signup`;
unauthenticated users are redirected away from protected routes. Real session
enforcement happens client-side (above) and at the API.

### OAuth

The API runs the whole flow (ADR-053): "Continue with Google" links to it, and it
redirects back to `/oauth/[provider]`.

---

## State Management

### Zustand

Used for:

- **Session store** — current user + access token; internal to `lib/auth/`, consumed via `useSession()` (not imported directly)
- **Workspace store** — the chosen workspace (`lib/workspace/store.ts`)

### TanStack Query (React Query)

Used for:

- **Server state** — Vaults, secrets, members, audit logs
- **Mutations** — Create/update/delete operations with optimistic updates
- **Cache invalidation** — Automatic refetch after mutations

---

## Live Updates

`<LiveUpdates>` in the signed-in layout keeps one stream open to
`GET /events` (`lib/live/stream.ts`, ADR-077) and invalidates the queries of
the topics it hears of (`lib/live/topics.ts`). A query for something others
can change needs its key under a topic there. Views still poll as well (the
bell, badges and counts every minute), so nothing depends on the stream.

---

## Forms & Validation

### React Hook Form + Zod

- Form state management — React Hook Form
- Schema validation — Zod schemas
- Client-side validation — Instant feedback
- Server-side validation — DTOs in Go API

### Form Patterns

```typescript
// Secret create form
const schema = z.object({
  label: z.string().min(1).max(100),
  type: z.enum(["password", "api_key", "env_file", "ssh_key", "db_credential"]),
  environmentTag: z.enum(["production", "staging", "development", "other"]),
  // Type-specific fields...
});

const form = useForm<SecretFormData>({
  resolver: zodResolver(schema),
  defaultValues: {/* ... */},
});
```

---

## UI Components

### Design Tokens

DESIGN.md in the repository's root has the design. The colors, type sizes and
corners are CSS variables in `app/globals.css`.

- **Colors** — One blue for what can be pressed or is chosen; amber and red for states
- **Spacing** — Tailwind spacing scale
- **Typography** — Instrument Sans, and JetBrains Mono for values and codes

### Component Structure

- **Layout** — Sidebar, page top (a trail or tabs), page
- **Forms** — Input, select, checkbox components with error states
- **Sections and lists** — `components/app/section.tsx`: open, with a line between rows
- **Tables** — The secrets and the vaults, which fold on a small screen
- **Modals** — Dialogs for confirmations, forms
- **Toasts** — Success/error notifications

---

## Environment Variables

Prefix conventions:

- `NEXT_PUBLIC_*` — Exposed to browser (safe values only)
- `*` (no prefix) — Server-side only (secrets)

Key variables:

- `NEXT_PUBLIC_API_URL` — Go API base URL
- `SOURCE_URL` — where the "Source code" links point (read at run time)

---

## Development

```bash
# Run dev server
make dev-web

# Run type checking
npx tsc --noEmit

# Run linting
npm run lint

# Run tests
npm test
```

---

## Related ADRs

- [ADR 004 — Next.js 15 over Vite](../../docs/adr/004-nextjs-15-over-vite.md)
- [ADR 006 — Share Link Access](../../docs/adr/006-share-link-no-account-required.md)
- [ADR 012 — Web Session module](../../docs/adr/012-web-session-module.md)

---

## External Documentation References

- [Next.js App Router](https://nextjs.org/docs/app)
- [TanStack Query](https://tanstack.com/query/latest)
- [React Hook Form](https://react-hook-form.com)
- [Zod](https://zod.dev)
