---
version: 7
slug: "apps-web-app-layout-tsx"
primary_target: "apps/web/app/(app)/layout.tsx"
related_targets: ["apps/web/components/app/top-bar.tsx","apps/web/components/app/sidebar.tsx","apps/web/components/app/sidebar-nav.tsx","apps/web/components/app/user-menu.tsx","apps/web/components/app/command-palette.tsx","apps/web/components/app/page-stub.tsx","apps/web/app/(app)/*/page.tsx"]
---

# Surface brief — Authenticated app shell (apps/web/app/(app)/layout.tsx)

Scope: the shell (top bar, sidebar, mobile drawer, page frame) and the
app pages as pending-surface stubs. Page bodies are unimplemented
(beyond auth and workspaces, no page services exist) and must not
invent data.

Visitor mode: Operate.

- Audience: an authenticated user mid-task — the shell is a quiet second
  surface (ink-2) ruled off from the working ground; it disappears into
  the work.
- Job: orient instantly (where am I, who am I, which workspace), move
  between the five destinations, leave cleanly.
- Structure: a full-height sidebar (brand row, Search row, nav,
  session pinned to the foot) beside the working surface; the h-14 top
  bar spans the surface only, holding the drawer toggle (mobile), the
  rail's width control (desktop, both states), the workspace
  switcher, and — below lg only — the compact session in the corner.
  Nothing else in the bar by design; the app is named in the sidebar
  only. The rail's right edge is a draggable
  seam: past a 28px threshold left it collapses to the icon width
  (Search row and session reduce to their marks), right it expands.
  Below lg the sidebar's contents move into the bar's drawer (backdrop
  dismiss, Escape focus return, route change retires it), with the
  session and switcher in the drawer's foot.
- Selection: the current route carries the seal — indigo fill, cream
  icon+label; everything else quiet until hover. Icons are lucide,
  16px, 1.75 stroke. Live counts surface as a mono chip (pending
  access requests today), a dot on the collapsed rail.
- Workspace: the effective membership (persisted choice, else first)
  drives X-Workspace-ID on every request; logout clears choice + cache.
  The endpoint is spec-only for now (404), so the switcher renders a
  quiet placeholder in the trigger's shape until the API answers -
  contracts stay wired.
- Honesty: the session prints only what the token carries; unbuilt
  pages state "Not built yet" with a planned-capability list, zero
  fabricated rows; the switcher falls back to the wordmark offline.
- Unresolved: none. Collapse persists via localStorage read through
  useSyncExternalStore; toggle writes the store and pings it.
