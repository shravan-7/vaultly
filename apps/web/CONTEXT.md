# Web Service — Domain Context

## Overview

The Web service (`apps/web/`) is a Next.js 16 frontend using TypeScript, React 19, and the App Router. It provides both public pages (marketing, share link viewer) and an authenticated application shell for managing secrets, vaults, and workspace settings.

**Key tech:** Next.js 16, React 19, TypeScript, TanStack Query, Zustand, React Hook Form, Zod

---

## Route Structure (App Router)

```
app/
├── (marketing)/           # Public pages — no auth required
│   ├── layout.tsx         # Marketing nav + footer (Server Component)
│   ├── page.tsx           # Homepage (Server Component)
│   └── pricing/page.tsx   # Pricing page
│
├── (auth)/                # Authentication flow
│   ├── layout.tsx         # Centered card layout
│   ├── signin/page.tsx     # Login form (Client Component)
│   └── signup/page.tsx  # Registration form
│
├── (app)/                 # Authenticated app shell
│   ├── layout.tsx         # Sidebar + topbar + WS Provider (Server+Client)
│   ├── dashboard/page.tsx
│   ├── vaults/
│   │   ├── page.tsx       # Vault list
│   │   └── [id]/
│   │       ├── page.tsx   # Vault detail
│   │       └── secrets/
│   │           ├── new/page.tsx
│   │           └── [sid]/page.tsx
│   ├── audit-log/page.tsx
│   ├── access-requests/page.tsx
│   ├── admin/
│   └── settings/
│
├── share/[token]/         # Public — Server Component
│   └── page.tsx           # Share link viewer
│
└── api/                   # Next.js API routes (server-side)
    └── auth/
        ├── google/callback/route.ts  # OAuth proxy → Go API
        └── github/callback/route.ts
```

### Route Groups

- **`(marketing)`** — Public-facing pages, SEO-optimized with Server Components
- **`(auth)`** — Authentication pages, centered card layout
- **`(app)`** — Protected application shell, requires authentication

---

## Data Fetching Strategy

| Component Type                         | Data Fetching                           | Notes                                           |
| -------------------------------------- | --------------------------------------- | ----------------------------------------------- |
| Server Components (marketing, share)   | `fetch()` directly to Go API            | No client JS; cached by Next.js                 |
| Server Components (app layout)         | `fetch()` with access token from cookie | Workspace list, user profile                    |
| Client Components (vault/secret lists) | TanStack Query + Axios                  | SWR caching; optimistic updates                 |
| Edge proxy (`proxy.ts`)                | (none — route gating only)              | Refresh-cookie presence check; client owns auth |

### Server Components

Used for:

- Marketing page, pricing page
- Share link viewer
- App layout initial data

Benefits:

- Zero client JS for initial render
- Better SEO
- Faster initial page load

### Client Components

Used for:

- Forms (signin, signup, secret create/edit)
- Interactive lists (vaults, secrets with optimistic updates)
- Real-time features (WebSocket integration)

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

### OAuth Callback Flow

1. Browser redirects to `https://accounts.google.com/o/oauth2/v2/auth`
2. Google redirects back to `http://localhost:3000/api/auth/google/callback?code=...`
3. Next.js API route exchanges code with Go API (avoiding CORS issues)
4. Go API returns tokens; Next.js sets HttpOnly cookies
5. Browser redirects to authenticated app

---

## State Management

### Zustand

Used for:

- **Session store** — current user + access token; internal to `lib/auth/`, consumed via `useSession()` (not imported directly)
- **UI store** — Modals, sidebars, theme
- **WS store** — WebSocket connection state

### TanStack Query (React Query)

Used for:

- **Server state** — Vaults, secrets, members, audit logs
- **Mutations** — Create/update/delete operations with optimistic updates
- **Cache invalidation** — Automatic refetch after mutations

---

## WebSocket Integration

### WebSocket Provider

Wraps the app layout and provides:

- **Connection state** — connecting, connected, disconnected
- **Event handlers** — Register callbacks for specific event types
- **Reconnection logic** — Auto-reconnect with backoff

### Event Types

- `member.joined` — New member added to workspace
- `member.removed` — Member removed from workspace
- `access_request.new` — New access request (admins only)
- `access_request.approved` — Request approved (requester)
- `access_request.rejected` — Request rejected (requester)
- `secret.created` — New secret created
- `secret.updated` — Secret updated
- `secret.expired` — Secret expired
- `vault.exported` — Export ready for download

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
  defaultValues: {
    /* ... */
  },
});
```

---

## UI Components

### Design Tokens

- **Colors** — Indigo primary, semantic colors for status
- **Spacing** — Tailwind spacing scale
- **Typography** — Inter font family

### Component Structure

- **Layout** — Sidebar, topbar, main content area
- **Forms** — Input, select, checkbox components with error states
- **Tables** — Sortable, filterable data tables
- **Cards** — Vault cards, secret cards
- **Modals** — Dialogs for confirmations, forms
- **Toasts** — Success/error notifications

---

## Environment Variables

Prefix conventions:

- `NEXT_PUBLIC_*` — Exposed to browser (safe values only)
- `*` (no prefix) — Server-side only (secrets)

Key variables:

- `NEXT_PUBLIC_API_URL` — Go API base URL
- `NEXT_PUBLIC_APP_URL` — Frontend base URL
- `NEXT_PUBLIC_WS_URL` — WebSocket URL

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
