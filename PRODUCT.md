# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Solo developer** — keeps personal API keys, SSH keys, and environment files in a personal vault; needs fast retrieval, version history, and expiry reminders.
- **Engineering team lead (org admin)** — runs project vaults for a team, approves access requests with optional time-limited grants, reviews audit logs; needs oversight and control.
- **Junior developer (org member)** — requests access to vault collections and retrieves credentials once approved; needs clear permission boundaries and a legible request workflow.
- **External collaborator** — opens a secure share link without a Vaultly account; needs frictionless access to exactly what was shared and nothing more.

All primary users work in technical environments (IDEs, terminals, dashboards) and value efficiency. Security is critical to them but must never feel bureaucratic.

## Product Purpose

Vaultly is open-source (AGPL-3.0-only), self-hosted credential and secret sharing for teams. Teams store, share, and audit access to sensitive credentials — API keys, passwords, SSH keys, environment configs, database credentials — organized in project vaults, encrypted at rest with AES-256-GCM at the application layer, with role-based permissions and immutable audit logging of every interaction.

Success means: teams stop moving secrets through chat, email, and unencrypted spreadsheets without losing speed. The product is **open source and self-hosted** (ADR-056): an operator runs it on their own machine under their own master key, and there are no plans, pricing or hosted offering. It is intended for real teams and real trust decisions, using only evidence that actually exists today.

## Positioning

**Visible security.** Vaultly's differentiating claim is that security state is surfaced, not buried: encryption status, who has access to what, and a complete, immutable audit trail are verifiable at a glance in the interface itself. Neighboring products (1Password, Doppler, HashiCorp Vault) also encrypt, but they keep that machinery invisible; Vaultly turns a verifiable security posture into the product experience.

## Operating Context

- Daily use happens inside technical workflows: IDE side-panels, terminal splits, dense dashboards on large monitors. High information density is acceptable when organized.
- Core loops: create/version/rotate secrets; request access → admin approval (optionally time-limited) → retrieve; share via link cross-org with optional password; review audit trails for compliance.
- Recipients of share links are outside the product's accounts entirely — the share page is their only Vaultly surface.
- Email carries approval workflow and team activity and an in-app notification center with email preferences per kind (Slice 10.1); live updates (server-sent events) come later in Milestone 10.
- Early open-source stage: the marketing pages, onboarding and share pages are first-impression surfaces for teams and operators with no prior trust in the product.

## Capabilities and Constraints

Confirmed (from docs/PRD.md and the implemented repo):

- AES-256-GCM application-layer encryption; sensitive fields stored as one encrypted JSONB blob per secret version
- Project vaults with role-based access control; multiple workspaces per instance with strict isolation
- Secret lifecycle as first-class: versioning, custom expiry dates, automated rotation reminders, trash retention
- Access request → approval workflow with optional time-limited grants
- Immutable audit logging of every secret interaction
- Cross-org share links, optionally password-protected, requiring no Vaultly account for recipients
- No plans, tiers or billing: every instance has every feature (ADR-056); one configurable per-user rate limit

Constraints: web only, no mobile app before 1.0. CI/CD access to secrets is planned (Milestone 8).

Open decisions:

- Brand voice and visual identity — a prior PRODUCT.md/DESIGN.md pair was deliberately discarded (recoverable from git history); nothing from it is binding until explicitly re-committed.
- Release cadence beyond the plan in docs/MILESTONES.md.

## Brand Commitments

- The name **Vaultly** is binding.
- Existing identity assets: `apps/web/app/icon.png`, `apps/web/app/apple-icon.png`, `apps/web/app/manifest.ts`. No other brand assets exist.

## Evidence on Hand

- Approved product documentation: `docs/PRD.md`, `docs/MILESTONES.md`, `docs/ARCHITECTURE.md`, `docs/SECURITY.md`, `docs/DATABASE_SCHEMA.md`, `docs/API_SPEC.md`, ADRs in `docs/adr/`
- Hand-written OpenAPI 3.1 spec with Swagger UI (commit 47fd350 lineage)
- Integration test suite covering token expiry, enumeration-safety, and exact error codes
- Working web app: marketing, auth, app, and share surfaces under `apps/web/app/`
- Icon assets listed under Brand Commitments

Absences future work must not fabricate: no customers, testimonials, case studies, usage metrics, benchmarks, or third-party security audits exist. Trust surfaces may only use the evidence above.

## Product Principles

1. **Security state is visible.** Encryption, permissions, and audit trails are product surfaces, not implementation details — a user can verify the security posture at a glance.
2. **Evidence over assertion.** Trust is earned only with what actually exists: real docs, real architecture, real specs. No invented customers, metrics, or claims.
3. **The secure path is the fast path.** Security without bureaucracy: retrieval, request, and approval take the shortest honest path, and sharing works even for people without accounts.
4. **Every action leaves a trace.** The audit log is a first-class surface — who did what, when, is always answerable.
