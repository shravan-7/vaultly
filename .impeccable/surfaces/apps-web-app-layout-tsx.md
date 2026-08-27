---
version: 2
slug: "apps-web-app-layout-tsx"
primary_target: "apps/web/app/(app)/layout.tsx"
related_targets: ["apps/web/components/app/sidebar.tsx","apps/web/components/app/sidebar-nav.tsx","apps/web/components/app/user-menu.tsx","apps/web/components/app/mobile-shell.tsx","apps/web/components/app/page-stub.tsx","apps/web/app/(app)/*/page.tsx"]
---

# Surface brief — Authenticated app shell (apps/web/app/(app)/layout.tsx)

Scope: the shell (sidebar, mobile top bar + drawer, page frame) and the
five app pages as pending-surface stubs. Page bodies are unimplemented
(no API services beyond auth exist) and must not invent data.

Visitor mode: Operate.

- Audience: an authenticated user mid-task — the shell is a quiet second
  surface (ink-2) ruled off from the working ground; it disappears into
  the work.
- Job: orient instantly (where am I, who am I), move between the five
  destinations, leave cleanly.
- Structure: industry standard — 256px sidebar (identity / icon+label
  nav / user block at the bottom edge), no global top bar on desktop;
  below lg, a slim top bar whose menu opens the same contents as an
  overlay drawer (backdrop dismiss, Escape returns focus, route change
  retires it).
- Selection: the current route carries the seal — indigo fill, cream
  icon+label; everything else quiet until hover. Icons are lucide,
  16px, 1.75 stroke.
- Identity: the initials seal (the world's one round object) in the user
  block; menu via Base UI (portal, keyboard-navigable) with Settings and
  Sign out. Signing out is reversible — an ordinary item, never red.
- Honesty: the session prints only what the token carries; unbuilt
  pages state "Not built yet" with a planned-capability list, zero
  fabricated rows.
- Unresolved: workspace context has no API yet — the sidebar identity
  block reserves no selector; add one when it exists.
