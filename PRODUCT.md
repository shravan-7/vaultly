# Product

## Register

product

## Users

### Primary Users
- **Solo Developer** — Manages personal API keys, SSH keys, and environment files. Needs quick access, version history, and expiry reminders.
- **Engineering Team Lead (Org Admin)** — Manages multiple project vaults, approves access requests, reviews audit logs for compliance. Needs oversight and control.
- **Junior Developer (Org Member)** — Requests access to vaults, retrieves credentials once approved. Needs clear permission boundaries and request workflows.
- **External Collaborator** — Receives secure share links without a Vaultly account. Needs frictionless access to shared secrets.

### Context
Users work in technical environments (IDEs, terminals, dashboards) and value efficiency. Security is critical but should never feel bureaucratic. The interface should respect their technical literacy.

## Product Purpose

Vaultly provides a secure, auditable platform for storing, sharing, and monitoring access to sensitive credentials. Secrets are encrypted at rest using AES-256-GCM, organized in project vaults, and access is controlled via role-based permissions with full audit logging.

Success means: teams stop sharing secrets through chat, email, or unencrypted spreadsheets while maintaining productivity. The interface should make security operations feel natural, not administrative.

## Brand Personality

**Technical Precision** — Confidence through restraint. Precise, purposeful, no-nonsense. Every element earns its place. The interface should feel like a tool built by engineers who understand the workflow, not a marketing surface.

**Three words:** Exact, Controlled, Transparent

**Voice:** Direct and functional. Avoid enthusiasm, reassurance, or marketing fluff. Write for people who read documentation. Status is clear, actions are explicit, errors explain what happened and what to do next.

**References:** Linear's surgical efficiency. The interface steps back, puts the content forward. Information density balanced with clarity. Not sterile, but never decorative.

## Anti-references

**SaaS-cream clichés** — Generic startup aesthetics that signal "we didn't make design choices." Avoid:
- Gradient text, gradient buttons, gradient accents used decoratively
- Indigo as the "tech SaaS default" primary color
- Hero metric templates (big number, small label, supporting stats, gradient accent)
- Identical card grids with icon + heading + text repeated endlessly
- Side-stripe borders as colored accents (border-left > 1px)
- Glassmorphism used as default backdrop treatment

**Consumer-warm** — Overly playful, emoji-heavy, casual copy that undermines security messaging. This is a security tool, not a social app.

**Overly terminal** — Heavy brutalist dark mode that ignores light environments. Engineers work in varied lighting; the interface should work everywhere.

## Design Principles

### 1. Security State is Visible
Encryption, access control, and audit logging are the product. Don't hide security behind marketing language. Show permissions, expose audit trails, make state transparent.

### 2. Precision Over Persuasion
Every UI element should communicate exact state. Labels describe what things *are*, not how great they are. Actions are explicit: "Revoke access" not "Manage access."

### 3. Workflow Efficiency
Secret retrieval, access requests, and approval flows are high-frequency operations. Optimize for the path that happens most often. Never gate common tasks behind modals or multi-step flows.

### 4. Error as Information
Errors explain what happened and what to do next. No generic "something went wrong." Reference the specific resource, the constraint that was hit, and the action to resolve.

### 5. Test in Real Context
Design for the environment where it's used: IDE side-panels, terminal splits, 27-inch monitors with multiple windows. High information density is acceptable when organized. White space serves readability, not aesthetics.

## Accessibility & Inclusion

**WCAG 2.1 AA** — Target compliance across all interfaces. Minimum contrast 4.5:1 for normal text, 3:1 for large text and UI components. Focus indicators visible on all interactive elements. Semantic HTML with ARIA where components are custom.

**Keyboard navigation:** All actions available without a mouse. Focus order follows logical reading flow. Modals trap focus appropriately.

**Reduced motion:** Respect `prefers-reduced-motion`. Animations are functional (state transitions, loading feedback), never decorative.

**Color blindness:** Don't rely on color alone to convey state. Combine color with icons, labels, or patterns. Status indicators work without color vision.
