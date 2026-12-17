---
version: 2
slug: "apps-web-app-app-layout-tsx"
primary_target: "apps/web/app/(app)/layout.tsx"
related_targets: ["apps/web/components/app/top-bar.tsx","apps/web/components/app/sidebar.tsx","apps/web/components/app/sidebar-nav.tsx","apps/web/components/app/user-menu.tsx","apps/web/components/app/command-palette.tsx","apps/web/components/app/page-stub.tsx","apps/web/app/(app)/*/page.tsx"]
---

# Surface brief — Authenticated app shell (apps/web/app/(app)/layout.tsx)

Scope: the shell (rail, page frame) and the app pages. The console is
being redesigned as a replacement world; the old Security Envelope look
is the anti-reference (paper gimmicks and cramped mono-ledger density
rejected by the user). A single-page interactive prototype settles the
world and structure before app code changes.

Visitor mode: Operate.

- Audience: an authenticated user mid-task, all-day mixed light; the
  shell is quiet machined chrome, and the work happens on the floor.
- Job: orient instantly (where am I, who am I, which workspace), move
  between the destinations, read each secret's security state at a
  glance, open, approve, revoke.
- Structure: a full-height rail (brand, workspace, nav with live
  counts, theme toggle, session at foot) beside the airy working
  ground. Screens: dashboard (gauges, needs-attention, custody feed),
  vaults (plate grid), vault detail (secret rows + reveal moment,
  holders, links), access requests (queue + grants), share links
  (active/expired), audit log. Density: airy and calm — generous
  padding, display-scale counts, no micro-ledger.
- Selection: the current route carries the orange edge and inlay;
  everything else quiet until hover. Icons lucide 16px, 1.75 stroke.
- Workspace: effective membership drives X-Workspace-ID on every
  request; logout clears choice + cache (unchanged wiring).
- Honesty: session prints only what the token carries; prototype data
  is synthetic and labeled; no fabricated product claims.
- Unresolved: light-mode token values are provisional until judged in
  the interactive prototype.

## Direction contract

- THESIS: The console is a machine room — every secret is equipment
  with an engraved spec plate and an indicator lamp; the category
  default (dark SaaS dashboard with neon accents and glass panels) is
  the refused rut, and the retired envelope's paper conceit is the
  anti-reference.
- OWN-WORLD: brushed-steel dark ground with a brushed-aluminum light
  variant; engraved inlay plates with hairline seams; safety orange as
  the single accent; green/amber/red lamps carrying state only;
  Barlow + Barlow Semi Condensed + Chivo Mono.
- STORY: the visitor reads each secret's security state at a glance
  (lamp, spec line, custody), opens it through the one authored reveal
  moment, and every open, approval, and revocation is visibly logged.
- FIRST VIEWPORT: rail of destinations beside an airy field of engraved
  vault plates; display-scale counts; one amber lamp visible (expiring
  key); the reveal moment one click away.
- FORM: pinned whole by the user's words — "i did like the machine room
  prototype", "build some more prototypes similar to machine room",
  and "create a single page mockup for machine room, so that i can feel
  the UI/UX for real". seed: none (pinned). Position: refined
  rail-and-floor structure from the round-1 sketch (the three dealt
  alternatives — status column, command bar, control board — were seen
  and rejected).
- FINISH: "unreviewed and undocumented is unfinished; this build ends
  with the finish review, the verdict, DESIGN.md, and every shipping
  raster carrying its provenance"
