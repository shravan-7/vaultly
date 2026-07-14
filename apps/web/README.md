# Vaultly Web

Next.js 15 frontend for Vaultly. Provides vault management, secret viewing, access request workflows, and real-time notifications.

---

## Overview

| Aspect           | Details                        |
| ---------------- | ------------------------------ |
| Framework        | Next.js 15 (App Router)        |
| Language         | TypeScript                     |
| Styling          | TailwindCSS + shadcn/ui        |
| State Management | Zustand (client state)         |
| Data Fetching    | TanStack Query + Next.js fetch |
| Forms            | React Hook Form + Zod          |
| HTTP Client      | Axios                          |
| WebSocket        | Native browser WebSocket API   |

---

## Project Structure

```
apps/web/
├── app/
│   ├── (marketing)/          # Public layout (Server Components)
│   │   ├── page.tsx          # Homepage
│   │   └── pricing/page.tsx  # Pricing page
│   ├── (auth)/               # Auth layout
│   │   ├── signin/page.tsx
│   │   └── signup/page.tsx
│   ├── (app)/                # Authenticated app shell
│   │   ├── layout.tsx        # Sidebar + topbar + WS Provider
│   │   ├── dashboard/
│   │   ├── vaults/
│   │   ├── audit-log/
│   │   ├── access-requests/
│   │   ├── admin/
│   │   └── settings/
│   ├── share/[token]/        # Public share link viewer
│   └── api/                  # Next.js API routes (OAuth proxy)
├── components/
│   ├── ui/                   # shadcn/ui primitives
│   └── features/             # Domain-specific components
├── lib/
│   ├── api.ts                # Axios instance + interceptors
│   ├── websocket.ts          # WS client + reconnect logic
│   └── store/                # Zustand stores
├── hooks/                    # Custom React hooks
├── types/                    # Shared TypeScript types
└── proxy.ts                  # Auth guard (middleware)
```

---

## Local Development

### Prerequisites

- Node.js 22+ (LTS)
- Vaultly API server running on http://localhost:8080

### Setup

1. **Install dependencies**

```bash
cd apps/web
npm install
```

2. **Configure environment**

```bash
cp .env.local.example .env.local
# Edit .env.local with your configuration
```

Required environment variables:

| Variable                             | Description                                    |
| ------------------------------------ | ---------------------------------------------- |
| `NEXT_PUBLIC_API_URL`                | API server URL (e.g., `http://localhost:8080`) |
| `NEXT_PUBLIC_APP_URL`                | Frontend URL (e.g., `http://localhost:3000`)   |
| `NEXT_PUBLIC_GOOGLE_OAUTH_CLIENT_ID` | Google OAuth client ID                         |
| `NEXT_PUBLIC_GITHUB_OAUTH_CLIENT_ID` | GitHub OAuth client ID                         |

3. **Run the development server**

```bash
npm run dev
```

The app will be available at http://localhost:3000.

---

## Development Commands

| Command              | Description                  |
| -------------------- | ---------------------------- |
| `npm run dev`        | Start development server     |
| `npm run build`      | Build for production         |
| `npm run start`      | Start production server      |
| `npm run lint`       | Run ESLint                   |
| `npm run type-check` | Run TypeScript type checking |

---

## Architecture

### App Router Structure

Next.js 15 uses route groups to organize layouts:

- **(marketing)**: Public pages with marketing layout (nav + footer). Server Components for SEO.
- **(auth)**: Signin/signup pages with centered card layout.
- **(app)**: Authenticated pages with sidebar navigation. Requires valid session.
- **share/[token]**: Public share link viewer — no auth required.

### Data Fetching Strategy

| Context           | Method                    | Notes                           |
| ----------------- | ------------------------- | ------------------------------- |
| Server Components | `fetch()` directly to API | No client JS; cached by Next.js |
| Client Components | TanStack Query + Axios    | SWR caching; optimistic updates |
| Middleware        | Server-side fetch         | Token refresh; auth guard       |

### Authentication Flow

```
User navigates to /vaults
    ↓
Next.js middleware checks session
    ↓
If no session: redirect to /signin
If session expired: call /auth/refresh server-side
    ↓
Server Component fetches initial data
    ↓
Client Component mounts with Zustand + TanStack Query + WebSocket
```

The refresh token is stored in an `HttpOnly; Secure; SameSite=Strict` cookie managed by middleware. Access tokens live in memory only (Zustand store).

### WebSocket Integration

Real-time notifications use the native WebSocket API:

```typescript
// lib/websocket.ts
const ws = new WebSocket(`${WS_URL}/ws?token=${accessToken}`);

ws.onmessage = (event) => {
  const message = JSON.parse(event.data);
  // Handle: access_request.approved, member.joined, etc.
};
```

Reconnect strategy: Exponential backoff starting at 1s, capped at 30s.

---

## Component Patterns

### Server Components

Use for:

- Marketing pages (homepage, pricing)
- Share link viewer (public, SEO-sensitive)
- Initial data loading in app layout

```typescript
// app/(marketing)/page.tsx
export default async function HomePage() {
  const features = await fetch(`${API_URL}/features`).then(r => r.json());
  return <FeatureList features={features} />;
}
```

### Client Components

Use for:

- Interactive forms (signin, secret creation)
- Real-time data (WebSocket, polling)
- User-specific state (Zustand stores)

```typescript
// app/(app)/vaults/[id]/page.tsx
'use client';

export default function VaultDetail() {
  const { data } = useVaultSecrets(vaultId);
  return <SecretList secrets={data} />;
}
```

---

## State Management

### Zustand Stores

Located in `lib/store/`:

- `authStore.ts` — User session, access token, logout
- `workspaceStore.ts` — Current workspace, member list
- `uiStore.ts` — Sidebar state, modals, toasts

### TanStack Query

Handles server state with caching and invalidation:

```typescript
const { data, refetch } = useQuery({
  queryKey: ["vaults", workspaceId],
  queryFn: () => api.vaults.list(workspaceId),
});
```

---

## Forms

All forms use React Hook Form + Zod validation:

```typescript
const schema = z.object({
  email: z.string().email(),
  password: z.string().min(8),
});

const { signup, handleSubmit } = useForm({ schema });
```

---

## Styling

- **TailwindCSS**: Utility-first CSS framework
- **shadcn/ui**: Component library (installed locally, not npm package)
- **Theme**: Configured in `app/globals.css`

To add a new shadcn/ui component:

```bash
npx shadcn@latest add [component-name]
```

---

## HTTP & Session

The app talks to the Go API through a single shared Axios instance
(`services/api-client.ts`), which is deliberately free of auth concerns. The
session module (`lib/auth/`) enhances it:

- **Request interceptor** — attaches a fresh `Authorization: Bearer <token>`,
  refreshing proactively if the access token is missing or within its 60s skew
  (single-flighted, since refresh tokens rotate).
- **Response interceptor** — on a 401, refreshes once and retries the original
  request; a 401 on `/auth/refresh` itself clears the session and redirects to
  `/signin`.
- **Error decoding** — `lib/api-errors.ts` (`getErrorMessage`/`getErrorCode`)
  surfaces the API's standard error shape to forms.

Interceptors are registered exactly once by `<SessionProvider>` (mounted in
`app/layout.tsx`). Components read session state through `useSession()`. See
[ADR 012](../../docs/adr/012-web-session-module.md).

---

## TypeScript Types

Shared types live in `types/`:

- `api/auth.ts` — auth request/response shapes
- `api/common.ts` — `ApiResponse`, `ApiError`, `ErrorResponse` envelope
- `entities/user.ts` — `User` entity + zod schema

These stay in sync with the backend API spec.

---

## Edge Proxy (`proxy.ts`)

`proxy.ts` handles:

1. **Auth guard**: Redirects unauthenticated users from protected routes to `/signin`
2. **Auth redirect**: Redirects authenticated users from `/signin` to `/dashboard`

---

## Pages

### Public Pages

| Route            | Purpose                           |
| ---------------- | --------------------------------- |
| `/`              | Homepage with features overview   |
| `/pricing`       | Plan comparison                   |
| `/signin`        | Email/password, OAuth, magic link |
| `/signup`        | New user signup                   |
| `/share/[token]` | Public share link viewer          |

### App Pages (authenticated)

| Route                      | Purpose                                   |
| -------------------------- | ----------------------------------------- |
| `/dashboard`               | Dashboard with recent activity            |
| `/vaults`                  | Vault list and search                     |
| `/vaults/[id]`             | Vault detail with secrets                 |
| `/vaults/[id]/secrets/new` | Create new secret                         |
| `/access-requests`         | My access requests                        |
| `/audit-log`               | Audit log viewer (filtered by role)       |
| `/admin`                   | Admin dashboard                           |
| `/admin/access-requests`   | Approve/reject requests                   |
| `/settings/*`              | Profile, 2FA, workspace, members, billing |
