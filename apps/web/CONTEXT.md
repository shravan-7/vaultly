# Web Service — Domain Context

## Overview

The Web service (`apps/web/`) is a single-page app in TypeScript and React 19, built to static files by Vite and served by Caddy (ADR-104). It has public pages (sign-in, share link viewer) and an authenticated application shell for managing secrets, vaults, and workspace settings.

**Key tech:** React 19, Vite, TanStack Router and Query, TypeScript, Zustand, React Hook Form, Zod

---

## Routes

`app/router.tsx` lists every page: its address, title and component. Four layouts in `app/layouts/` go around them:

- **auth** — Sign-in, sign-up, password reset, return from a provider: a centered form
- **public** — What an emailed or shared link leads to (`/share`, `/send`, `/invite`, `/verify-email`, `/confirm-email`): no account needed, and no referrer sent
- **app** — Signed in: sidebar and top bar. `settings` and `admin` have a layout of their own inside it

`/` has no page: it leads to the dashboard, or to sign-in.

Components don't import the router. They use `<Link>` (`components/link.tsx`) and `lib/navigation.ts`; only a page
whose address has a parameter reads it with TanStack Router's typed `useParams`.

---

## Data Fetching Strategy

The browser fetches everything: TanStack Query for caching, one Axios client
(`services/`) for the API. The web server only has files. The share link page calls the public API with `fetch`,
uncached. Views that others can change are also refreshed live (below).

---

## Authentication Flow

The session is owned by a single deep module, `lib/auth/`, whose public surface
is just `useSession()` (read state + `login`/`logout` actions) and
`registerAuthInterceptors()` (called once, in `app/main.tsx`). Everything else — the Zustand store,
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

### Before a page opens (`app/session.ts`)

No script can read the refresh cookie, so an app page first asks the API to renew the session. Refused, it leads to
`/signin?next=…` (path and query only: what follows a `#` can be a token). No answer, the page opens and
`<SessionBootstrap>` keeps asking. `/signin` and `/signup` send someone signed in on, and ask nothing in a browser
nobody has signed in with (`vaultly.signed-in` in local storage says so; it opens nothing).

### OAuth

The API runs the whole flow (ADR-053): "Continue with Google" links to it, and it
redirects back to `/oauth/$provider`.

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

- `VITE_API_URL` — the API's address, built into the files. `VITE_` variables are public
- `SOURCE_URL` — where the "Source code" links point; the web server reads it when it starts and answers it in `/config.json`
- `CONNECT_SRC` — the API's origin, for the Content-Security-Policy, when it isn't the web app's own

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

- [ADR 006 — Share Link Access](../../docs/adr/006-share-link-no-account-required.md)
- [ADR 012 — Web Session module](../../docs/adr/012-web-session-module.md)
- [ADR 104 — The web app as files](../../docs/adr/104-the-web-app-as-files.md)

---

## External Documentation References

- [Vite](https://vite.dev/guide/)
- [TanStack Router](https://tanstack.com/router/latest)
- [TanStack Query](https://tanstack.com/query/latest)
- [React Hook Form](https://react-hook-form.com)
- [Zod](https://zod.dev)
