# Web Service — Domain Context

## Overview

The Web service (`apps/web/`) is a Next.js 15 frontend using TypeScript, React, and the App Router. It provides both public pages (marketing, share link viewer) and an authenticated application shell for managing secrets, vaults, and workspace settings.

**Key tech:** Next.js 15, React, TypeScript, TanStack Query, Zustand, React Hook Form, Zod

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
│   ├── login/page.tsx     # Login form (Client Component)
│   └── register/page.tsx  # Registration form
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

| Component Type                         | Data Fetching                           | Notes                           |
| -------------------------------------- | --------------------------------------- | ------------------------------- |
| Server Components (marketing, share)   | `fetch()` directly to Go API            | No client JS; cached by Next.js |
| Server Components (app layout)         | `fetch()` with access token from cookie | Workspace list, user profile    |
| Client Components (vault/secret lists) | TanStack Query + Axios                  | SWR caching; optimistic updates |
| Next.js middleware                     | `fetch()` for token refresh             | Transparent; user never sees it |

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

- Forms (login, register, secret create/edit)
- Interactive lists (vaults, secrets with optimistic updates)
- Real-time features (WebSocket integration)

---

## Authentication Flow

### Middleware (`middleware.ts`)

Next.js middleware runs on the Edge runtime and handles:

1. **Token validation** — Checks if access token is present and valid
2. **Token refresh** — If expired, calls `/auth/refresh` server-side
3. **Route protection** — Redirects unauthenticated users to `/login`

### Token Storage

- **Access token** — HttpOnly cookie (set by Go API, managed transparently)
- **Refresh token** — HttpOnly cookie (rotated on every use)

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

- **Auth store** — Current user, session state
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

---

## External Documentation References

- [Next.js App Router](https://nextjs.org/docs/app)
- [TanStack Query](https://tanstack.com/query/latest)
- [React Hook Form](https://react-hook-form.com)
- [Zod](https://zod.dev)
