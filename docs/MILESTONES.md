# Vaultly — Development Milestones

**Version:** 3.0
**Last Updated:** 2026-12-17
**Total Timeline:** ~43 weeks to v1.0.0 (19 done, 24 to go)

---

## Table of Contents

1. [Milestone 1: MVP — Personal Password Manager](#milestone-1-mvp--personal-password-manager)
2. [Milestone 2: Team Collaboration](#milestone-2-team-collaboration)
3. [Milestone 3: Access Control & Governance](#milestone-3-access-control--governance)
4. [Milestone 4: Security Hardening](#milestone-4-security-hardening)
5. [Milestone 5: Advanced Features](#milestone-5-advanced-features)
6. [Milestone 6: Open Source & Self-Hosting](#milestone-6-open-source--self-hosting)
7. [Milestone 7: Hardening & Self-Service](#milestone-7-hardening--self-service)
8. [Milestone 8: Programmatic Access](#milestone-8-programmatic-access)
9. [Milestone 9: Onboarding & Administration](#milestone-9-onboarding--administration)
10. [Milestone 10: Notifications & Integrations](#milestone-10-notifications--integrations)
11. [Milestone 11: Operations & Scale](#milestone-11-operations--scale)
12. [Milestone 12: Road to 1.0](#milestone-12-road-to-10)
13. [Out of Scope](#out-of-scope)

---

## Milestone 1: MVP — Personal Password Manager

**Status:** Complete. All eight slices shipped (issues #7–#14); GitHub milestone closed 2026-12-06.

**Goal:** User can sign up, create workspaces, organize credentials into vaults, and store/retrieve secrets.

**Target:** 4 weeks

**User Journey:** Sign up → Login → Create workspace → Create vault → Store secret → View/reveal secret

### Slice 1.1: Auth UI (Frontend)

**Type:** AFK
**Blocked by:** None

Build the Next.js authentication pages that connect to the existing JWT backend.

**Backend (already complete):**
- JWT access tokens (RS256, 15min expiry)
- Refresh token rotation (7-day expiry, HttpOnly cookie)
- Login endpoint (POST /auth/signin)
- Register endpoint (POST /auth/signup)
- Logout endpoint (POST /auth/logout)

**Frontend (to be built):**
- `/signup` page: email + password form (8 char min password), validation, error handling
- `/signin` page: email + password form, validation, error handling
- Logout functionality: clear HttpOnly cookie, redirect to /signin
- Session management: access token in memory (Zustand), refresh token in HttpOnly cookie managed by Next.js middleware
- Auth middleware: redirect unauthenticated users from protected routes to /signin
- Auth middleware: redirect authenticated users away from /signin and /signup to /dashboard

**Acceptance Criteria:**
- [ ] User can register with email/password (password min 8 chars)
- [ ] User can login with registered credentials
- [ ] Unauthenticated users accessing protected routes are redirected to /signin
- [ ] Authenticated users are redirected away from /signin and /signup to /dashboard
- [ ] Logout clears session and redirects to /signin
- [ ] Form validation shows appropriate error messages
- [ ] Access token stored in memory (not localStorage)
- [ ] Refresh token stored in HttpOnly Secure SameSite=Strict cookie

**Defer to post-MVP:** Email verification flow, OAuth (Google/GitHub), Magic link authentication, 2FA (TOTP/Email OTP)

---

### Slice 1.2: Workspaces

**Type:** AFK
**Blocked by:** Slice 1.1

Backend and frontend for workspace CRUD. Users can create multiple workspaces.

**Backend (Go):**
- Migration: `workspaces` table (id, name, slug, type, plan, owner_id, logo_url, created_at, updated_at, deleted_at)
- Use existing `workspace_type` and `workspace_plan` enums, but set `type='org'` and `plan='free'` for all workspaces (ignore these fields for now)
- sqlc queries: CreateWorkspace, ListWorkspacesByOwner, GetWorkspaceByID, UpdateWorkspace, DeleteWorkspace (soft delete)
- Workspace service: business logic, slug generation (name → slugify), ownership checks
- HTTP handlers: POST /workspaces, GET /workspaces, GET /workspaces/:id, PATCH /workspaces/:id, DELETE /workspaces/:id
- Workspace middleware: inject workspace_id from X-Workspace-ID header, verify user is owner
- Unit tests with mock repositories
- Integration tests with testcontainers

**Frontend (Next.js):**
- Workspace list page: show all user's workspaces with vault/secrets counts
- Workspace creation form: name input, auto-generate slug, validation
- Workspace settings page: rename workspace, delete workspace with confirmation
- Sidebar navigation: workspace selector, show current workspace
- Empty state: "Create your first workspace" when none exist

**Acceptance Criteria:**
- [x] User can create multiple workspaces
- [x] Each workspace has a unique name and URL-safe slug
- [x] Only workspace owner can access/manage their workspaces
- [x] Workspace list shows all workspaces with counts (vaults: 0, secrets: 0)
- [x] Workspace can be renamed
- [x] Workspace can be soft-deleted with confirmation dialog
- [x] X-Workspace-ID header is sent with all workspace-scoped requests
- [x] Non-owner accessing workspace returns 403

**Technical Notes:** No `workspace_memberships` table needed yet (deferred to Milestone 2). No plan enforcement needed (deferred to Milestone 6).

---

### Slice 1.3: Vaults

**Type:** AFK
**Blocked by:** Slice 1.2

Backend and frontend for vault CRUD within workspaces.

**Backend (Go):**
- Migration: `vaults` table (id, workspace_id, name, description, color, created_by, created_at, updated_at, deleted_at)
- sqlc queries: CreateVault, ListVaultsByWorkspace, GetVaultByID, UpdateVault, DeleteVault (soft delete)
- Vault service: workspace scoping, ownership verification
- HTTP handlers: POST /vaults, GET /vaults, GET /vaults/:id, PATCH /vaults/:id, DELETE /vaults/:id
- Authorization: verify workspace ownership via X-Workspace-ID header
- Unit tests with mock repositories
- Integration tests with testcontainers

**Frontend (Next.js):**
- Vault list page within workspace: show all vaults with secret counts
- Vault creation form: name, description, color picker
- Vault detail page: show vault info, empty "No secrets yet" state
- Vault edit form: update name, description, color
- Delete vault with confirmation dialog
- Workspace selector in navigation

**Acceptance Criteria:**
- [x] User can create vaults within their workspace
- [x] Vaults are scoped to workspace (no cross-workspace leakage)
- [x] Vault list shows all vaults in current workspace with secret counts
- [x] Vault can be renamed and have description/color updated
- [x] Vault can be soft-deleted with confirmation
- [x] Non-owner accessing vault returns 403
- [x] Vault detail shows empty state for secrets

**Technical Notes:** No `vault_memberships` table needed (deferred to Milestone 3). Workspace owner has access to all vaults.

---

### Slice 1.4: Secret CRUD with Encryption

**Type:** AFK
**Blocked by:** Slice 1.3

Core secret management with AES-256-GCM encryption. Support for all 5 secret types.

**Backend (Go):**
- Migration: `secrets` table (id, vault_id, workspace_id, type, label, description, tags[], environment_tag, current_version_id, expires_at, status, created_by, created_at, updated_at, deleted_at)
- Migration: `secret_versions` table (id, secret_id, workspace_id, version_number, version_label, fields_enc TEXT, created_by, created_at)
  - fields_enc stores base64(nonce || ciphertext)
- Crypto layer: internal/crypto/ with AES-256-GCM encrypt/decrypt, nonce generation
- sqlc queries: CreateSecret, ListSecretsByVault, GetSecretByID, UpdateSecret, DeleteSecret (soft delete), GetCurrentVersion
- Secret service: encrypt on save, decrypt only on explicit reveal (reveal=true query param)
- HTTP handlers: POST /vaults/:id/secrets, GET /vaults/:id/secrets, GET /vaults/:id/secrets/:sid?reveal=true, PATCH /vaults/:id/secrets/:sid, DELETE /vaults/:id/secrets/:sid
- Vault authorization: verify workspace ownership
- Unit tests with mock repositories
- Integration tests with encryption

**Frontend (Next.js):**
- Secret list page within vault: filter by type, environment_tag, tags, search
- Secret creation flow: type selector (5 types) → type-specific form
- Type-specific forms:
  - Password: label, username, password, url, notes
  - API Key: label, service, key, environment, notes
  - Environment File: label, environment, content (textarea)
  - SSH Key: label, private_key, public_key, passphrase, host, username
  - DB Credential: label, host, port, database, username, password, ssl_mode, notes
- Secret detail page: show metadata, masked values, reveal button
- Reveal on click: decrypt and show sensitive fields
- Edit secret: creates new version
- Delete secret: moves to trash
- Tag input: add/remove tags

**Acceptance Criteria:**
- [x] All 5 secret types work end-to-end
- [x] Secret values are AES-256-GCM encrypted at rest
- [x] Secret list shows metadata only (values not leaked)
- [x] Reveal button decrypts and shows sensitive fields
- [x] Creating/editing secrets creates new version
- [x] Tags can be added/removed
- [x] Environment tag (production/staging/development/other) can be set
- [x] Secret can be soft-deleted (moved to trash)
- [x] Non-owner accessing secret returns 403

**Technical Notes:** fields_enc format: base64(12-byte-nonce || ciphertext). Decrypt only when reveal=true query param is passed.

---

### Slice 1.5: Versioning

**Type:** AFK
**Blocked by:** Slice 1.4

Version history viewer and restore functionality.

**Backend (Go):**
- sqlc queries: ListVersionsBySecret, GetVersionByID, RestoreVersion
- RestoreVersion: create new version as copy of old version (copy-on-restore)
- HTTP handlers: GET /vaults/:id/secrets/:sid/versions, GET /vaults/:id/secrets/:sid/versions/:vid?reveal=true, POST /vaults/:id/secrets/:sid/versions/:vid/restore
- Version service: list history, restore logic
- Unit tests

**Frontend (Next.js):**
- Version history viewer on secret detail page
- Show: version number, version label, created date, created by
- View old version: decrypt and show fields (without restoring)
- Restore button: creates new version as copy
- Version label editor: add/edit labels (e.g., "pre-rotation")
- Current version indicator

**Acceptance Criteria:**
- [x] User can view full version history for a secret
- [x] Each version shows: number, label, date, creator
- [x] Old versions can be viewed (decrypted) without restoring
- [x] Restore button creates new version as copy of selected version
- [x] Version numbers auto-increment
- [x] Version labels can be edited
- [x] Current version is clearly indicated

**Technical Notes:** Restore is copy-on-write: never mutates history. Version label is optional.

---

### Slice 1.6: Expiry & Tags

**Type:** AFK
**Blocked by:** Slice 1.4

Secret expiry functionality and tag-based filtering.

**Backend (Go):**
- Expiry cron job: daily check (00:00 UTC) for secrets where expires_at <= now(), set status = 'expired'
- sqlc queries: UpdateExpiredSecretsStatus (cron job), filter by tags
- HTTP handlers: extend list/filter handlers to support tag filtering, expired status filtering
- Secret service: check expiry status
- Worker: register cron job in internal/worker/scheduler/

**Frontend (Next.js):**
- Expiry date picker in secret create/edit forms
- Filter secret list by: tags, environment_tag, status (active/expired/trashed)
- Tag input with autocomplete: add/remove tags
- Expired secret banner: "This secret expired on {date}"
- Search/filter sidebar: show active filters, clear all button
- Tag chips in secret list: click to filter by tag
- Environment badge: production/staging/development/other indicator

**Acceptance Criteria:**
- [x] Secrets can have optional expiry date
- [x] Daily cron job transitions expired secrets to status='expired'
- [x] Expired secrets show banner on detail page
- [x] Secret list can be filtered by tags (multi-select)
- [x] Secret list can be filtered by environment_tag
- [x] Secret list can be filtered by status
- [x] Clicking a tag chip filters to show only secrets with that tag
- [x] Search works across label, description, tags

**Technical Notes:** Cron job runs daily at 00:00 UTC. Expired secrets remain readable (just status change). Tags stored as TEXT[] with GIN index.

---

### Slice 1.7: Audit Logging

**Type:** AFK
**Blocked by:** Slice 1.4

Append-only audit logging for all operations.

**Backend (Go):**
- Migration: `audit_logs` table (id, workspace_id, actor_id, actor_email, action, resource_type, resource_id, resource_label, ip_address, user_agent, metadata JSONB, created_at)
  - No UPDATE or DELETE grants (append-only)
- sqlc queries: InsertAuditLog, ListAuditLogs (cursor-based pagination), filter by actor, resource, action, date range
- Audit middleware/service: emit events for all operations
- Captured events: secret.*, vault.*, share_link.*
- HTTP handlers: GET /audit-logs (cursor pagination, filters)
- Cursor pagination: base64-encoded timestamp for next page

**Frontend (Next.js):**
- Audit log viewer page
- Filters: actor, action, resource type, date range
- Cursor-based infinite scroll pagination
- Table columns: date, actor, action, resource, details
- Action badges: color-coded by action type

**Acceptance Criteria:**
- [x] All secret operations emit audit log entries
- [x] Vault operations emit audit log entries
- [x] Share link operations emit audit log entries
- [x] Audit log viewer shows all events with pagination
- [x] Filters work: by actor, action, resource type, date range
- [x] Audit logs are append-only (no update/delete)
- [x] Cursor pagination handles large datasets efficiently

**Technical Notes:** No retroactive logging (operations before this slice won't be logged). System-generated events have actor_id=NULL.

---

### Slice 1.8: Share Links

**Type:** AFK
**Blocked by:** Slice 1.4

Cross-org secret sharing via secure, time-limited links.

**Backend (Go):**
- Migration: `share_links` table (id, workspace_id, secret_id, secret_version_id, token_hash, password_hash, max_views, view_count, expires_at, revoked_at, created_by, created_at)
- Token generation: 32 random bytes, hex-encoded, SHA-256 hashed
- sqlc queries: CreateShareLink, GetShareLinkByToken, RevokeShareLink, ListShareLinks, IncrementViewCount
- HTTP handlers: POST /vaults/:id/secrets/:sid/share, GET /share-links, DELETE /share-links/:id
- Public endpoints: GET /share/:token, POST /share/:token/unlock, GET /share/:token?reveal=true
- Password protection: bcrypt comparison, unlock session in Redis (5min TTL)
- Unit tests

**Frontend (Next.js):**
- Share link generation form: TTL (1h/24h/7d), optional password, max views
- Share link list page: active links, view counts, expiry, revoke button
- Public share view: /share/[token]
  - Password gate if protected
  - Secret display (no Vaultly account needed)
  - Expired/revoked messaging
- Copy link button
- Revoke confirmation

**Acceptance Criteria:**
- [x] User can generate share link for any secret
- [x] Share link has configurable TTL (1h, 24h, 7d)
- [x] Share link can have optional password protection
- [x] Share link can have optional max view limit
- [x] Public share view works without Vaultly account
- [x] Password-protected links require unlock before viewing
- [x] Expired links show "expired" message
- [x] View limits are enforced
- [x] Share links can be revoked
- [x] Share link views are logged

**Technical Notes:** token_hash uses SHA-256 (fast lookup). password_hash uses bcrypt. Unlock session in Redis with 5min TTL. Links tied to specific secret_version (snapshot).

---

## Milestone 2: Team Collaboration

**Goal:** Multiple users can collaborate in the same workspace with role-based access control.

**Target:** 3 weeks

**Prerequisites:** Milestone 1 complete

Each slice is a vertical cut (migration → service → API → web → tests) tracked as a GitHub issue under the "M2: Team Collaboration" milestone. The issue holds the full backend and frontend breakdown; the acceptance criteria are repeated here.

**Order:** 2.1 and 2.3 can start in parallel. 2.2 follows 2.1, and 2.4 follows 2.3. 2.5 needs both 2.1 and 2.4, then 2.6 and 2.7 follow in sequence. Permissions (2.4) land before anyone can join a workspace (2.5), so no role ever has more access than the matrix allows.

**Changes from the original plan:**
- The worker already exists from Milestone 1, so "Minimal Worker Service" is folded into 2.1.
- Password reset by email (2.2) fills a Milestone 1 gap: the reset API had no way to deliver its link.
- The backend-only memberships slice, the UI-only management slice and the cross-cutting RBAC slice are re-cut into vertical slices.

### Slice 2.1: Email Delivery & Verification

**Type:** AFK · **Blocked by:** None · **Issue:** [#87](https://github.com/shravan-7/vaultly/issues/87)

The email pipeline: an `email:send` worker task, a Resend adapter and an SMTP adapter for local Mailpit, and templates. It's proven end to end with email verification: registration sends the email, `/verify-email` verifies it, and a banner and Settings → Profile offer resend.

**Acceptance Criteria:**
- [x] Registering sends a verification email; locally it appears in Mailpit
- [x] The emailed link verifies the account (`emailVerified: true`)
- [x] Expired, used or malformed tokens show an invalid state with Resend
- [x] Resend works from the banner and from Profile, with a 60s cooldown (429)
- [x] The public request endpoint stays enumeration-safe
- [x] Email jobs retry and log type, task ID and outcome, never tokens or links
- [x] No token appears in API or worker logs in any environment
- [x] Resend adapter unit tests, template golden tests, and an integration test of register → verify
- [x] E2E test of sign-up → Mailpit → verify

---

### Slice 2.2: Password Reset by Email

**Type:** AFK · **Blocked by:** 2.1 · **Issue:** [#89](https://github.com/shravan-7/vaultly/issues/89)

Wire the existing reset API to email, add `/forgot-password` and `/reset-password`, and send a "password changed" notice.

**Acceptance Criteria:**
- [x] Requesting a reset sends an email (Mailpit locally)
- [x] The confirmation is the same whether or not the email has an account
- [x] The link sets a new password; the old one stops working
- [x] Existing sessions are signed out after the reset
- [x] Used, expired or malformed tokens show the invalid state
- [x] A "password changed" notice is emailed after every reset
- [x] E2E test of request → Mailpit → reset → sign in

---

### Slice 2.3: Workspace Memberships

**Type:** AFK · **Blocked by:** None · **Issue:** [#88](https://github.com/shravan-7/vaultly/issues/88)

A `workspace_memberships` table with the owner as its first row (backfilled). Access is decided by membership instead of `owner_id` (supersedes ADR-030 §1–2), and Settings → Members shows a read-only member list.

**Acceptance Criteria:**
- [x] Every existing workspace has exactly one owner membership after the migration; the down migration restores the old state
- [x] Creating a workspace adds its owner membership atomically
- [x] Workspace access is decided by membership; non-members and removed members get 403
- [x] `GET /workspaces` returns only the caller's live memberships, with their real role
- [x] `GET /workspaces/:id/members` works for any member and returns 403 to non-members
- [x] The database refuses two live owners or a mismatched `owner_id`
- [x] All M1 tests pass unchanged
- [x] The Members page shows the member list

---

### Slice 2.4: Role-Based Permissions

**Type:** AFK · **Blocked by:** 2.3 · **Issue:** [#90](https://github.com/shravan-7/vaultly/issues/90)

One permission matrix, enforced in the service layer and mirrored in the web app:

| Action | Owner | Admin | Member | Viewer |
|---|:-:|:-:|:-:|:-:|
| See workspace, vaults, secret metadata, tags, version list | ✓ | ✓ | ✓ | ✓ |
| Reveal secret values | ✓ | ✓ | ✓ | ✗ |
| Create and edit secrets, restore or label versions | ✓ | ✓ | ✓ | ✗ |
| Trash and restore secrets | ✓ | ✓ | ✗ | ✗ |
| Create, rename and delete vaults | ✓ | ✓ | ✗ | ✗ |
| Create share links | ✓ | ✓ | ✓ | ✗ |
| List and revoke share links | all | all | own | ✗ |
| View and export the audit log | ✓ | ✓ | ✗ | ✗ |
| Rename or delete workspace | ✓ | ✗ | ✗ | ✗ |

**Acceptance Criteria:**
- [x] Every matrix row is enforced by the API, with a table-driven integration test per role
- [x] A viewer gets 403 on reveal and no `secret.viewed` row is written
- [x] A member gets 403 on trash, vault management and the audit log
- [x] A member sees and revokes only their own share links
- [x] An admin can do everything except rename or delete the workspace
- [x] Owner behaviour is unchanged
- [x] The web app hides actions the role can't take; viewers see no reveal or copy control
- [x] The web permission table is tested against the API matrix

---

### Slice 2.5: Member Invitations

**Type:** AFK · **Blocked by:** 2.1, 2.4 · **Issue:** [#91](https://github.com/shravan-7/vaultly/issues/91)

Owners and admins invite by email with a role. The invitee signs in with that address, verifies it and accepts at `/invite` (the link carries the token in its fragment, `/invite#token=…`). Pending invites can be resent and cancelled. Tokens are SHA-256 hashed (ADR-011) and travel only in request bodies.

**Acceptance Criteria:**
- [x] An owner or admin can invite an email with a role, and the email is sent
- [x] Admins can't invite as admin; nobody invites as owner
- [x] Unverified users can't send or accept invites
- [x] Only the invited email can accept
- [x] Accepting creates exactly one membership and marks the invite accepted (single-use)
- [x] Invites expire after 48 hours; cancelled and resent-over links stop working
- [x] Pending invites can be listed, resent and cancelled
- [x] `member.invited`, `member.invite_canceled` and `member.joined` are audited
- [x] The invite token never appears in API paths or logs
- [x] E2E test of invite → Mailpit → sign up → verify → accept as viewer

---

### Slice 2.6: Member Management

**Type:** AFK · **Blocked by:** 2.5 · **Issue:** [#92](https://github.com/shravan-7/vaultly/issues/92)

Change roles, remove members and leave a workspace. Removal or leaving revokes that person's share links. Access ends on the next request.

**Acceptance Criteria:**
- [x] The owner changes any non-owner's role; an admin changes only members and viewers
- [x] Nobody changes their own role or sets `owner` here
- [x] The owner removes anyone but themselves; an admin removes only members and viewers; the UI asks for confirmation
- [x] A removed member gets 403 on their next request and the web app moves them out cleanly
- [x] A removed or departing member's share links are revoked, with the reason audited
- [x] Non-owners can leave; the owner can't
- [x] `member.role_changed`, `member.removed` and `member.left` are audited
- [x] A removed user can be re-invited
- [x] E2E test: demoting to viewer removes the reveal control

---

### Slice 2.7: Ownership Transfer

**Type:** AFK · **Blocked by:** 2.6 · **Issue:** [#93](https://github.com/shravan-7/vaultly/issues/93)

The owner transfers the workspace to an admin, re-entering their password and typing the workspace name. The old owner becomes an admin, in one transaction.

**Acceptance Criteria:**
- [x] Only the owner can transfer, and only to a current admin
- [x] Explicit confirmation in the UI and the owner's password in the API; a wrong password is refused and counted
- [x] Afterwards the old owner is an admin and the new owner is the owner (memberships and `owner_id`)
- [x] The database refuses two owners or a mismatched `owner_id`, even under concurrency
- [x] A name clash for the new owner returns 409 with a clear message
- [x] `workspace.ownership_transferred` is audited
- [x] The former owner can then leave
- [x] An E2E test covers the full transfer

---

## Milestone 3: Access Control & Governance

**Goal:** Members reach only the vaults they've been granted. They request access to others, and owners and admins approve it, permanently or for a limited time.

**Target:** 3 weeks

**Prerequisites:** Milestone 2 complete

Each slice is a vertical cut (migration → service → API → web → tests) tracked as a GitHub issue under the "M3: Access Control & Governance" milestone. The issue holds the full backend and frontend breakdown; the acceptance criteria are repeated here.

**Order:** 3.1 → 3.2 → 3.3 → 3.4. Grants (3.1) are the access boundary, and everything else builds on them: requests create grants, expiry ends them, and review shows them.

**Changes from the original plan:**
- The backend-only "Vault Memberships" slice and the UI-only "Access Request UI" slice are re-cut into vertical slices. Grants come with direct grant and revoke in the UI (3.1), so the boundary is usable before requests exist.
- Expiry is enforced by the access check itself (3.1). The worker job (3.3) cleans up and sends email; it isn't what locks people out.
- There is no separate "Audit Log Enhancements" slice. Each slice audits its own events, and 3.4 adds the review views and filters.
- **Design fixes:**
  - `vault_memberships`' unique index can't use `now()` (Postgres refuses non-immutable index predicates). It is unique on live, unrevoked grants instead.
  - Requests are no longer blocked by expired secrets, since a request is for a vault, not a secret.

### Slice 3.1: Vault Access Grants

**Type:** AFK · **Blocked by:** None · **Issue:** [#102](https://github.com/shravan-7/vaultly/issues/102)

Per-vault access. Owners and admins keep every vault; members and viewers open only vaults they hold a live grant for. Admins grant (permanent or until a date) and revoke from a vault's Access panel. Existing members are backfilled so nobody loses access on deploy.

**Acceptance Criteria:**
- [x] Owners and admins see and open every vault; members and viewers open only vaults they hold a live grant for
- [x] Every secret, version and share-link route for a vault without access returns 403 `vault_access_denied`, and workspace-wide reads leak nothing from it
- [x] Locked vaults are listed by name with `access: none` and no contents
- [x] Existing members and viewers keep their access after the migration
- [x] Owners and admins can grant (permanent or until a date) and revoke; a grant past its expiry stops working immediately
- [x] One live grant per person per vault, enforced by the database
- [x] Revoking a grant revokes that person's share links into the vault, and removing a member revokes all their grants
- [x] `vault.access_granted` and `vault.access_revoked` are audited
- [x] Integration tests cover every vault-scoped route for each role with and without a grant, including expired and revoked grants
- [x] E2E: an admin grants a member access to a vault and the member opens it; the admin revokes it and the member is locked out

---

### Slice 3.2: Access Requests

**Type:** AFK · **Blocked by:** 3.1 · **Issue:** [#103](https://github.com/shravan-7/vaultly/issues/103)

Members request access to a locked vault, with an optional message. Owners and admins approve (permanent or time-limited, which creates the grant) or reject (with an optional reason). Requests can be withdrawn. Admins are emailed on new requests and requesters on decisions.

**Acceptance Criteria:**
- [x] A member or viewer can request access to a vault they can't open, with an optional message
- [x] A duplicate pending request is refused (409); someone with access can't request (422)
- [x] Owners and admins see pending requests; members see only their own
- [x] Approval creates a live grant (permanent or until the chosen time) in the same transaction; rejection stores the optional reason
- [x] Two admins acting on one request at once: exactly one wins, the other gets 409
- [x] The requester can withdraw a pending request, and can request again after a rejection
- [x] Admins are emailed on a new request; the requester is emailed on approval or rejection
- [x] `access.requested`, `access.approved`, `access.rejected` and `access.withdrawn` are audited with their metadata
- [x] Integration tests cover every transition, every role and the races
- [x] E2E: a member requests access, an admin approves it for 1 day, and the member opens the vault and sees "Access until …"

---

### Slice 3.3: Grant Expiry

**Type:** AFK · **Blocked by:** 3.2 · **Issue:** [#104](https://github.com/shravan-7/vaultly/issues/104)

Everything around a time-limited grant running out: a worker job that revokes expired grants and their share links and marks their requests expired; a warning email an hour before and a notice after; admins extending or shortening grants; and "Request again" in the UI.

**Acceptance Criteria:**
- [x] A grant past its expiry is revoked by the job within a minute, its request becomes `expired`, and `vault.access_expired` is audited with the system as actor
- [x] The person's share links into that vault are revoked when the grant expires
- [x] The member is warned by email about an hour before expiry (once) and told when access has ended
- [x] Owners and admins can extend or shorten a live grant (`vault.access_changed`)
- [x] An expired grant shows as expired in the UI, and the member can request access again
- [x] Running the job twice, or in two workers at once, revokes each grant once and sends each email once
- [x] Integration tests cover expiry, the warning window, extension, and concurrent job runs
- [x] E2E: a short grant expires, the member is locked out and requests again

---

### Slice 3.4: Access Review & Audit

**Type:** AFK · **Blocked by:** 3.3 · **Issue:** [#105](https://github.com/shravan-7/vaultly/issues/105)

Governance views: an access overview for owners and admins (every live grant, filterable, with inline revoke and extend, and CSV export), "My access" for everyone, and audit log filters and plain-language descriptions for every access event.

**Acceptance Criteria:**
- [x] Owners and admins see every live grant in the workspace, filterable by vault, person and upcoming expiry
- [x] Members see their own access and expiries; they can't see anyone else's
- [x] The overview can revoke and extend grants inline
- [x] The grants export downloads as CSV and is audited
- [x] The audit log filters by the access event types and describes each M3 event, including the system actor for expiries
- [x] Integration tests cover the overview's filters and role restrictions, and the export
- [x] E2E: an admin finds a member's grant in the overview by filtering, and revokes it

---

## Milestone 4: Security Hardening

**Goal:** Strong authentication: a verified email to use workspaces, two-factor authentication (required for owners and admins), re-verification before sensitive actions, and Google and GitHub sign-in.

**Target:** 2 weeks

**Prerequisites:** Milestone 3 complete

Each slice is a vertical cut (migration → service → API → web → tests) tracked as a GitHub issue under the "M4: Security Hardening" milestone. The issue holds the full backend and frontend breakdown; the acceptance criteria are repeated here.

**Order:** 4.1 → 4.2 → 4.3 → 4.4 → 4.5 → 4.6 → 4.7.

**Changes from the original plan:**
- The UI-only "2FA UI" slice is folded into the slices that need it:
  - setup and the sign-in step go with TOTP (4.2) and email codes (4.3);
  - the "re-verify before sensitive actions" prompt becomes its own slice (4.4).
- OAuth never links to an existing account by email alone, and it stores no provider tokens: only the identity is needed.

### Slice 4.1: Email Verification Required

**Type:** AFK · **Blocked by:** Milestone 3 · **Issue:** [#111](https://github.com/shravan-7/vaultly/issues/111)

Workspaces need a verified email; an unverified account sees a verification wall (ADR-048).

**Acceptance Criteria:**
- [x] Unverified users get 403 `email_not_verified` on workspace features, and the app shows the verification wall
- [x] Unverified users can still verify, resend, edit their profile, reset their password and sign out
- [x] A verification email is sent on signup, and it can be resent from the wall, subject to the cooldown
- [x] Verifying lifts the wall without signing in again
- [x] Verified status is shown in settings
- [x] Integration tests cover the gated and allowed routes for verified and unverified users
- [x] E2E: sign up, see the wall, verify from Mailpit, land in the app

---

### Slice 4.2: TOTP 2FA

**Type:** AFK · **Blocked by:** 4.1 · **Issue:** [#112](https://github.com/shravan-7/vaultly/issues/112)

Authenticator-app two-factor: setup with a QR code, a second sign-in step, single-use backup codes, and turning it off.

**Acceptance Criteria:**
- [x] A user can set up TOTP by scanning a QR code and confirming a code; it isn't on until confirmed
- [x] 10 backup codes are shown once, and each works once
- [x] Sign-in requires the code after the password; no session exists until it's given
- [x] Wrong codes are limited, and a code can't be reused
- [x] A user can disable TOTP with their password and a code, and regenerate backup codes
- [x] The TOTP secret is encrypted at rest, and backup codes are hashed
- [x] Integration tests cover setup, sign-in, backup codes, limits and replay
- [x] E2E: set up TOTP, sign out, sign in with a generated code, then with a backup code

---

### Slice 4.3: Email OTP 2FA

**Type:** AFK · **Blocked by:** 4.2 · **Issue:** [#113](https://github.com/shravan-7/vaultly/issues/113)

An emailed one-time code as a second factor.

**Acceptance Criteria:**
- [x] A user can enable email codes (confirmed by a code) and disable them
- [x] At sign-in, a code is emailed on request and validated
- [x] Codes expire after 10 minutes and are replaced by a new send
- [x] 5 wrong codes lock email codes for 15 minutes, with a clear message
- [x] Sends are rate-limited
- [x] Integration tests cover enable, send, verify, expiry, lockout and limits
- [x] E2E: enable email codes, sign in with a code read from Mailpit

---

### Slice 4.4: Re-verification for Sensitive Actions

**Type:** AFK · **Blocked by:** 4.3 · **Issue:** [#114](https://github.com/shravan-7/vaultly/issues/114)

Password or code again, within 10 minutes, before account and workspace takeover-grade actions.

**Acceptance Criteria:**
- [x] The listed sensitive actions require recent verification (403 `reverification_required` otherwise)
- [x] Verifying lasts 10 minutes, for that session only
- [x] The app prompts once and retries the action
- [x] Integration tests cover the gate, the window and session scoping
- [x] E2E: deleting a workspace prompts for re-verification, then succeeds

Gated: deleting and transferring a workspace, and the audit and vault-access CSV exports. Turning 2FA off and new backup codes already take the password and a code. Password and email changes have no endpoints yet; they go behind the gate when added (ADR-051).

---

### Slice 4.5: 2FA Mandatory for Owners and Admins

**Type:** AFK · **Blocked by:** 4.4 · **Issue:** [#115](https://github.com/shravan-7/vaultly/issues/115)

**Acceptance Criteria:**
- [x] Owners and admins without 2FA are blocked from workspace features, with a clear message
- [x] They can still reach their account settings and set up 2FA, then continue
- [x] Members and viewers are not affected
- [x] The last second factor can't be turned off while you're an owner or admin
- [x] Integration tests cover the gate per role and the refusal
- [x] E2E: an admin without 2FA hits the gate, sets up TOTP, and gets in

Gated: header-scoped and `/workspaces/{id}` routes; leaving, account and 2FA settings stay open. Turning 2FA on or off now swaps the web session without a sign-out race (ADR-052).

---

### Slice 4.6: Google OAuth

**Type:** AFK · **Blocked by:** 4.5 · **Issue:** [#116](https://github.com/shravan-7/vaultly/issues/116)

**Acceptance Criteria:**
- [x] "Continue with Google" signs in a linked user, and signs up a new one
- [x] An existing account isn't linked by email alone; the user links from Settings after signing in
- [x] Users can link and unlink Google; unlinking the last way in is refused
- [x] The flow checks state, PKCE and the ID token, and 2FA still applies
- [x] Linked accounts are shown in settings
- [x] Integration tests run against a fake OIDC provider
- [x] E2E: sign up with Google (fake provider), sign out, sign back in

The flow is bound to the browser that started it, and the callback hands a single-use code to the web app, which signs in like a password would. An account made with Google sets its first password by the reset link (ADR-053).

---

### Slice 4.7: GitHub OAuth

**Type:** AFK · **Blocked by:** 4.6 · **Issue:** [#117](https://github.com/shravan-7/vaultly/issues/117)

**Acceptance Criteria:**
- [x] "Continue with GitHub" signs in a linked user, and signs up a new one with a verified primary email
- [x] An account can have both Google and GitHub linked
- [x] Link and unlink work, and unlinking the last way in is refused
- [x] Integration tests run against a fake GitHub API
- [x] E2E: sign up with GitHub (fake), then link Google too

Routes now take the provider from the path. An account without a password confirms it's you with an emailed code, which is how a GitHub-only account links Google (ADR-054).

---

## Milestone 5: Advanced Features

**Goal:** Share-link activity and options, warnings before secrets expire, better search and saved filters, and version comparison.

**Target:** 3 weeks

**Prerequisites:** Milestone 4 complete

Each slice is a vertical cut (migration → service → API → web → tests) tracked as a GitHub issue under the "M5: Advanced Features" milestone. The issue holds the full backend and frontend breakdown; the acceptance criteria are repeated here.

**Order:** 5.1 → 5.2, 5.3, 5.4 → 5.5, 5.6. Only 5.2 and 5.5 depend on another slice.

**Changes from the original plan:**
- The backend-only and UI-only share slices are recut into two vertical ones: activity (5.1) and creation options (5.2).
- "Admins notified of every share link" becomes the creator's opt-in email on each open. Admins already have the audit log, and in-app notifications are M10.
- Branded public share pages are dropped: they need file uploads, which nothing else in Vaultly stores. The public page names the sharer and the workspace instead.
- Links can last up to 30 days, so wrong passwords get a lifetime cap per link; 5.2 amends ADR-036 in a new ADR.
- Expiry itself (the daily job, the date editor, the expired banner) shipped in 1.6, so 5.3 adds only the warnings, "expiring soon" and extending.
- Saved filters are their own slice (5.5), after filtering and search (5.4).

### Slice 5.1: Share Link Activity

**Type:** AFK · **Blocked by:** Milestone 4 · **Issue:** [#137](https://github.com/shravan-7/vaultly/issues/137)

A link's view history and last view, a status filter, and an opt-in email to the creator when it's opened.

**Acceptance Criteria:**
- [x] Share links can be filtered by status, and the status shown matches what the public page does
- [x] The view count, last viewed time and view history agree, including under concurrent views (on a link with no view limit, the history holds only the newest 1,000)
- [x] The creator can opt in to an email on each open, rate-limited per link
- [x] The detail view and the list follow the existing visibility rules: a member asking for another member's link gets 404, and nobody sees links into vaults they can't open
- [x] The view history pages, and an unlimited link keeps at most its newest 1,000 view rows
- [x] Integration tests cover the status filter, view recording (including the 1,001st view of a link with no view limit, which succeeds and leaves 1,000 rows), the notification throttle under concurrent views, and visibility
- [x] E2E: share with notifications on, open the public link, then see the view in the detail sheet and the email in Mailpit

---

### Slice 5.2: Share Link Options

**Type:** AFK · **Blocked by:** 5.1 · **Issue:** [#138](https://github.com/shravan-7/vaultly/issues/138)

A custom expiry of up to 30 days, sharing an older version, and a public page that says who shared it.

**Acceptance Criteria:**
- [x] A link can expire at any time from 5 minutes to 30 days ahead, and the server rejects anything outside that range
- [x] A link accepts at most 700 wrong passwords over its life, then refuses unlocks
- [x] A link can share an older version, and the public page shows that version's values
- [x] The public page names the sharer (display name) and the workspace, and nothing else about either; on a password link, only after unlocking
- [x] Integration tests cover the expiry bounds, the lifetime cap, version ownership (a version of another secret is rejected), and the public metadata with and without a password
- [x] E2E: share version 1 of a two-version secret with a custom expiry, open the link, and see version 1's values

---

### Slice 5.3: Secret Expiry Warnings

**Type:** AFK · **Blocked by:** Milestone 4 · **Issue:** [#139](https://github.com/shravan-7/vaultly/issues/139)

An email 7 days before a secret expires, "expiring soon" in the app, and a one-click extend.

**Acceptance Criteria:**
- [x] A secret expiring within 7 days is warned of once per expiry date, by email to each recipient
- [x] The creator (while they can still open the vault) and the workspace's owners and admins receive it; a creator who lost access doesn't
- [x] Changing or clearing the expiry date re-arms the warning; setting one less than 7 days away doesn't send one
- [x] Trashed secrets and those in deleted vaults or workspaces aren't warned of
- [x] Extending makes an expired secret active again
- [x] The list, detail page and dashboard show secrets that expire soon
- [x] Integration tests cover claiming (no double sends when runs overlap), recipients including a creator whose grant was revoked, arming rules on create and update, and extending; the existing daily expiry stays covered
- [x] E2E: a secret whose expiry is moved into the 7-day window (by the E2E database helper, since the app marks a date set that close as already warned) shows the banner; the job sends the warning to Mailpit; extending clears the banner

---

### Slice 5.4: Advanced Filtering & Search

**Type:** AFK · **Blocked by:** Milestone 4 · **Issue:** [#140](https://github.com/shravan-7/vaultly/issues/140)

Multi-value filters, Any/All tags, indexed and ranked search, cursor pagination, and search across the workspace.

**Acceptance Criteria:**
- [x] Several environments, types and statuses can be selected together
- [x] Tags match on Any or All
- [x] Search finds substrings of the label, description and tags, with label matches first
- [x] Paging through a list never returns a secret twice, and returns every secret that isn't edited meanwhile; one edited meanwhile moves to the top and shows on refresh. During a search, an edited secret's rank can change, so it may repeat; the web app drops repeats by id
- [x] Workspace search returns only secrets from vaults the caller can open, never from deleted vaults or the trash
- [x] On a seeded vault of 50,000 secrets, `EXPLAIN` shows the trigram index for queries of 3 or more characters, and the sort index for the plain list (recorded in the PR)
- [x] Integration tests cover each filter, combinations, the cursor (including an edit between pages) and access scoping
- [x] E2E: filter by two environments and a tag, remove a chip, then find a secret in another vault with ⌘K

---

### Slice 5.5: Saved Filters

**Type:** AFK · **Blocked by:** 5.4 · **Issue:** [#141](https://github.com/shravan-7/vaultly/issues/141)

Name a combination of 5.4's filters and get back to it in one click.

**Acceptance Criteria:**
- [x] A user can save, apply, rename and delete filters
- [x] Saved filters are private and kept per workspace
- [x] Invalid filter JSON is rejected, and the limit of 25 is enforced
- [x] Integration tests cover CRUD, privacy, validation, the limit, vault scoping (including lost access) and removal from the workspace
- [x] E2E: build a filter, save it, clear it, then re-apply it from the menu

---

### Slice 5.6: Version Comparison

**Type:** AFK · **Blocked by:** Milestone 4 · **Issue:** [#142](https://github.com/shravan-7/vaultly/issues/142)

Compare two versions field by field, preview a restore, a timeline, inline labels and finding versions.

**Acceptance Criteria:**
- [x] Two versions can be compared, with changed fields highlighted and no values in the response until revealed
- [x] Comparing needs `reveal_secrets`, and each comparison is audited once
- [x] Restoring shows which fields will change before it's confirmed, and the preview needs `edit_secrets`
- [x] Restored versions show which version they came from
- [x] Labels can be edited inline
- [x] Versions can be found by label and date
- [x] Integration tests cover comparing (masked and revealed), permissions for compare and preview, the audit event, the filters, a refused update of `restored_from_version_id`, a refused restore source from another secret, and deleting a secret with restored versions
- [x] E2E: edit a secret twice, compare v1 with v3, then restore v1 after seeing the preview

---

## Milestone 6: Open Source & Self-Hosting

**Status:** Complete. All seven slices shipped (issues #150–#156); v0.1.0 released 2026-12-15 and the repository made public.

**Goal:** Anyone can run Vaultly on their own machine from a published release (ADR-056).

**Target:** 4 weeks

**Prerequisites:** Milestone 5 complete

Each slice is a vertical cut tracked as a GitHub issue under the "M6: Open Source & Self-Hosting" milestone. The issue holds the full breakdown; the acceptance criteria are repeated here.

**Order:** 6.1, 6.2, 6.4, 6.5 can start at once → 6.3 (needs 6.2) → 6.6 (needs 6.3, 6.5) → 6.7 (needs all). The repository is made public after 6.7.

**Changes from the original plan (ADR-056):**
- Vaultly is open source under AGPL-3.0-only and self-hosted first; there are no plans. "Plan Limits Enforcement" becomes removing plans (6.1).
- Rate limiting shipped in M1/M4 (ADR-026, ADR-028). What was left of it, one limit for everyone and the 429 message in the web app, moves into 6.1.
- New slices for what a self-hoster needs: instance settings (6.2), container images (6.3), master key rotation (6.4, previously post-v1) and releases (6.7).
- Export storage is local disk by default, with S3-compatible storage optional: 6.4 "Vault Export" and 6.5 "S3 Integration" become one slice (6.6).
- The worker jobs slice drops the usage-view refresh (no plans) and adds the trash purge with one retention setting (6.5).

### Slice 6.1: Remove Plans

**Type:** AFK · **Blocked by:** Milestone 5 · **Issue:** [#150](https://github.com/shravan-7/vaultly/issues/150)

No Free or Pro tier anywhere: the `workspaces.plan` column, the plan field in the API, the pricing and billing pages and the plan seam of the rate limiter go. One per-user limit, `RATE_LIMIT_USER_RPM` (default 300), replaces `RATE_LIMIT_FREE_RPM`. The old name is still read for one release, with a warning, so an instance that set it keeps its value; `RATE_LIMIT_USER_RPM` wins when both are set. The documented WebSocket limits (`RATE_LIMIT_WS_FREE`, `RATE_LIMIT_WS_PRO`, not read by any code yet) become one `RATE_LIMIT_WS_CONNECTIONS` (default 10) for the real-time slice (now 10.5). The web app explains a 429 with the time to wait.

**Acceptance Criteria:**
- [x] No API response, page or email mentions a plan, tier, pricing or billing, and neither do the current docs (API_SPEC, ENV_VARS, ARCHITECTURE, DATABASE_SCHEMA, the app CONTEXT and README files, openapi.yaml). Superseded ADRs stay as history
- [x] A migration drops `workspaces.plan`, and its down migration restores it
- [x] `RATE_LIMIT_USER_RPM` sets the per-user limit; when only `RATE_LIMIT_FREE_RPM` is set, its value is used and a deprecation warning is logged
- [x] A 429 shows a message with the wait from `Retry-After`, and the request isn't retried before then
- [x] Unit, integration and E2E suites pass with the plan code gone

### Slice 6.2: Instance Settings

**Type:** AFK · **Blocked by:** Milestone 5 · **Issue:** [#151](https://github.com/shravan-7/vaultly/issues/151)

What an operator has to control on their own instance: email through their own SMTP server, who can sign up, and where the source is.

**Acceptance Criteria:**
- [x] `MAIL_DRIVER=smtp` works in production, with authentication (`SMTP_USERNAME`, `SMTP_PASSWORD`) and TLS (`SMTP_TLS=starttls|tls|none`); production refuses `none` unless `SMTP_ALLOW_INSECURE=true`
- [x] `SIGNUP_MODE=open|invite|closed`: invite-only registers only an email with a pending invitation; closed registers nobody; social sign-in follows the same rule
- [x] The first account on an empty instance can always register
- [x] `SIGNUP_ALLOWED_DOMAINS` restricts registration to a list of email domains
- [x] The sign-up page explains a refused registration and hides itself when signup is closed
- [x] The marketing pages no longer describe a hosted service: the contact, privacy and terms pages and the sign-up terms checkbox are gone, and vulnerability reports go to the project's private GitHub advisories
- [x] The web app's footer links to the source (`SOURCE_URL`, default this repository) and the license. It's read when the server runs, not baked in at build time, so it works with the published images (6.3)
- [x] Integration tests cover each signup mode, the first-account rule and the domain list; an E2E covers a closed instance

### Slice 6.3: Container Images & Compose

**Type:** AFK · **Blocked by:** 6.2 · **Issue:** [#152](https://github.com/shravan-7/vaultly/issues/152)

Images for the API, the worker and the web app, and a Compose file a self-hoster can run.

**Acceptance Criteria:**
- [x] Multi-stage Dockerfiles build small images that run as a non-root user: the API and worker as static Go binaries, the web app as a Next.js standalone server
- [x] Migrations run as the database owner, never as the app role: a one-shot `migrate` service (owner credentials) applies them and the app role's grants (`scripts/db/app-role.sql`, embedded in the binary) before the API and worker start, and those connect as `vaultly_app` (ADR-039)
- [x] A fresh Compose stack creates both roles; the app role's password is separate from the owner's
- [x] `deploy/docker-compose.yml` runs Postgres, Redis, the API, the worker and the web app behind Caddy with automatic HTTPS; one `.env` configures everything
- [x] The web image is configured at run time: one image works for any domain
- [x] The Compose file has a volume for export files, used by 6.6
- [x] The worker has a health check, and every service has a Compose health check
- [x] `docs/SELF_HOSTING.md`: requirements, generating keys, first start, the first account, email, social sign-in, backups and upgrades
- [x] Starting from an empty machine with the guide reaches a working sign-up, and this is tested by a script

### Slice 6.4: Master Key Rotation

**Type:** AFK · **Blocked by:** Milestone 5 · **Issue:** [#153](https://github.com/shravan-7/vaultly/issues/153)

An operator can replace the master key without losing data or stopping the instance.

**Acceptance Criteria:**
- [x] Every value sealed with the master key records which key sealed it; values from before this slice are read as key 1
- [x] `VAULT_MASTER_KEYS` holds several keys by id and `VAULT_MASTER_KEY_ID` picks the one that seals; `VAULT_MASTER_KEY` alone still works
- [x] A rotation command re-encrypts everything sealed with an old key in batches, can be stopped and resumed, and reports progress
- [x] Decryption fails closed: a value whose key is missing is an error, never a fallback
- [x] Version history stays immutable (ADR-039, amended by this slice's ADR): a migration lets the trigger accept a change to `fields_enc` only (the key id is part of the value), and only from the owner role, which runs the rotation command; the app role still can't change either. Re-encrypted values decrypt to the same fields and stay bound to their version (ADR-038)
- [x] An integration test shows every other update of a version is still refused, and the app role can't re-encrypt
- [x] Unit tests for the key ring; an integration test rotates a database with secrets, share links and pending emails and reads them all back
- [x] docs/SECURITY.md and the self-hosting guide describe the rotation procedure

### Slice 6.5: Worker Jobs

**Type:** AFK · **Blocked by:** Milestone 5 · **Issue:** [#154](https://github.com/shravan-7/vaultly/issues/154)

**Acceptance Criteria:**
- [x] Secrets in the trash longer than `TRASH_RETENTION_DAYS` (default 30, at least 1) are deleted with their versions and share links; the audit log keeps the record
- [x] The app role still can't delete a secret (ADR-039). The worker purges through one `SECURITY DEFINER` function owned by the owner role, with a fixed `search_path` and `EXECUTE` granted only to `vaultly_app`, which deletes only secrets trashed longer ago than its argument and refuses an argument under a day; an ADR amends ADR-039 for it
- [x] The purge runs daily, in batches, and is logged
- [x] The worker answers a health check (`/healthz` on `WORKER_HEALTH_ADDR`) that fails when it can't reach Redis or Postgres (shipped in 6.3, which needed it)
- [x] Every scheduled job logs its start, its result and its duration
- [x] Integration tests cover the purge boundary and a restore racing the purge

### Slice 6.6: Vault Export

**Type:** AFK · **Blocked by:** 6.3, 6.5 · **Issue:** [#155](https://github.com/shravan-7/vaultly/issues/155)

Export a vault as an encrypted ZIP or a `.env` file, stored on local disk or S3-compatible storage.

**Acceptance Criteria:**
- [x] A vault can be exported as an encrypted ZIP; its password is emailed separately from the download link
- [x] The `.env` export includes API key and environment file secrets
- [x] Exports run in the worker; the requester gets an email when the file is ready
- [x] `EXPORT_STORAGE=local` (default) writes to a volume and serves the file through a signed link valid for 1 hour; `EXPORT_STORAGE=s3` uses presigned URLs on any S3-compatible service
- [x] Export files are deleted after 7 days, with either storage
- [x] Exporting needs the reveal permission and is audited as `vault.exported`

### Slice 6.7: Releases

**Type:** AFK · **Blocked by:** 6.1–6.6 · **Issue:** [#156](https://github.com/shravan-7/vaultly/issues/156)

**Acceptance Criteria:**
- [x] Pushing a `v*` tag builds multi-architecture images (amd64, arm64), pushes them to GitHub Container Registry and creates a GitHub release with notes (v0.1.0, 2026-12-15)
- [x] Images are signed and carry an SBOM (v0.1.0: `cosign verify` passes with the guide's identity; SPDX SBOMs for amd64 and arm64)
- [x] `CHANGELOG.md` follows Keep a Changelog; the release notes call out breaking configuration changes
- [x] Pull requests are checked for DCO sign-off, on commits made after the change to open source (ADR-056); earlier history isn't signed off
- [x] Before the repository is made public: a full-history scan with gitleaks finds no credentials, and GitHub private vulnerability reporting is enabled (SECURITY.md). Done 2026-12-14: 9 findings across all refs, all test fixtures (`.gitleaksignore`); the repository is public
- [x] The self-hosting guide pins image versions and describes upgrading and rolling back
- [x] An upgrade test starts the previous release, writes data, upgrades to the new images and reads the data back

---

## Milestone 7: Hardening & Self-Service

**Status:** Complete. All six slices shipped (issues #181–#186); v0.2.0 released 2026-12-18.

**Goal:** Close the gaps a self-hoster or a new user hits first: the browser's own defences, the account settings everyone expects, and a way back in for anyone who loses their second factor. Released as v0.2.0.

**Target:** 3 weeks

**Prerequisites:** Milestone 6 complete

Each slice is a vertical cut tracked as a GitHub issue under the "M7: Hardening & Self-Service" milestone. The issue holds the full breakdown; the acceptance criteria are repeated here.

**Order:** All six slices can start at once. 7.2 and 7.3 touch the same settings pages, so land one before starting the other's UI.

**Changes from the original plan:** The real-time WebSocket milestone that was M7 was written for a hosted service. For a self-hosted instance it is the least valuable work left, and an in-memory hub would tie the API to a single instance. It is replaced by notifications and integrations (M10), with live updates over server-sent events through Redis.

### Slice 7.1: Security Headers

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#181](https://github.com/shravan-7/vaultly/issues/181)

**Acceptance Criteria:**
- [x] Every page carries a strict Content-Security-Policy with a per-request nonce: no `unsafe-inline` or `unsafe-eval` for scripts, `object-src 'none'`, `base-uri 'none'`, `form-action 'self'`, and `connect-src` limited to the app's own origin and the configured API URL
- [x] No page can be framed (`frame-ancestors 'none'`, and `X-Frame-Options: DENY` for older browsers), the share page included
- [x] `Permissions-Policy` turns off camera, microphone, geolocation and the rest the app never uses; `Referrer-Policy` and `X-Content-Type-Options` are set by the web app too, not only by Caddy
- [x] The API sets `Cache-Control: no-store` on every response that carries a secret value, a token or a code
- [x] Every protected route redirects a signed-out visitor to sign-in (`/access` is missing from `proxy.ts` today); a test lists the `(app)` routes and fails when one isn't protected
- [x] An E2E test checks the headers on the main pages and that a page with an inline script from outside the nonce is blocked; docs/SECURITY.md drops the CSP limitation (§10) and its post-v1 entry (§11)

### Slice 7.2: Account Self-Service

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#182](https://github.com/shravan-7/vaultly/issues/182)

**Acceptance Criteria:**
- [x] A signed-in user can change their password after re-verifying (ADR-051); other sessions are signed out and a "password changed" email is sent
- [x] A user can change their display name
- [x] A user can change their email: the new address gets a verification link and the change only applies once it's followed; the old address is told of the change. Accounts linked to Google or GitHub keep working
- [x] A user can delete their account after re-verifying. It's refused while they own a workspace with other members (they transfer it first); workspaces they own alone are deleted with it
- [x] Deleting is a tombstone, not a row delete: what they created (vaults, secrets, immutable versions under ADR-039, share links) keeps pointing at the user row, so the row stays with `deleted_at` set and its email, name, password, two-factor, linked accounts and sessions erased. Their memberships and grants end, their pending requests are withdrawn, their share links are revoked, and the address can register again. Their audit entries keep the email as recorded. An ADR records it
- [x] Everywhere a deleted user is shown (creator, version author, member lists) reads "Deleted user"
- [x] Each change is audited, and the settings pages show them (the profile page drops "come later")
- [x] Integration tests for each change and refusal; E2E: change password and sign in with the new one, change email through Mailpit

### Slice 7.3: Active Sessions

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#183](https://github.com/shravan-7/vaultly/issues/183)

**Acceptance Criteria:**
- [x] Settings → Security lists the user's active sessions (one per refresh family, ADR-051, migration 000024): browser and OS from the user agent, IP address, when it started and when it was last used, and which one is this session
- [x] A user can sign out any one session; its access tokens stop working at once (ADR-024)
- [x] "Sign out everywhere else" keeps the current session
- [x] A migration adds what the list needs and `refresh_tokens` lacks: a family's last use, and a per-browser device marker (a long-lived random cookie, stored hashed) to tell a known browser from a new one
- [x] A new sign-in from a browser the account hasn't used before sends an email notice (can be turned off by the user)
- [x] Integration tests for listing and revoking, including another user's session id being refused; E2E: two browsers, revoke one

### Slice 7.4: Two-Factor Recovery

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#184](https://github.com/shravan-7/vaultly/issues/184)

A self-hosted instance has no support desk, so someone who loses their authenticator and backup codes needs a way back in. Two-factor belongs to the account, not to a workspace: anyone can invite anyone, so a workspace owner or admin must never be able to strip it. Recovery is the operator's, who already holds the keys to the instance; an admin area for it follows in 9.3.

**Acceptance Criteria:**
- [x] An operator command (`migrate reset-2fa --email ...`, run with the owner role like `rotate-keys`) turns off a user's two-factor, signs them out everywhere and emails them; it asks for confirmation and prints what it did
- [x] On next sign-in, a user who must have two-factor (Slice 4.5) is sent straight to setting it up again
- [x] An instance audit log (append-only like ADR-035, with no workspace) records the reset with the operator command as the actor; 9.3's admin actions use the same log. An ADR records it
- [x] The workspaces the user belongs to also record a system `user.two_factor_reset` event, so their owners see it
- [x] docs/SECURITY.md (§4.4's "contact support" and the §10 backup-code row) and the self-hosting guide describe the procedure, including checking the person's identity out of band first
- [x] Integration tests for the command, the audit entries and the forced setup; the app role can't write to or change the instance audit log

### Slice 7.5: Dashboard

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#185](https://github.com/shravan-7/vaultly/issues/185)

**Acceptance Criteria:**
- [x] The dashboard replaces its placeholder with: counts of vaults, secrets and active share links the user can see; access requests waiting on the user (admins) or their own pending ones (members); secrets expiring soon (the existing card); recent activity from the audit log for those who may read it
- [x] Every number and list respects the user's role and vault grants, the same as the pages they link to
- [x] One API call fills the counts; each section has empty and error states
- [x] Integration tests for the counts per role; an E2E covers an admin's and a viewer's dashboard

### Slice 7.6: Open-Source Housekeeping

**Type:** AFK · **Blocked by:** Milestone 6 · **Issue:** [#186](https://github.com/shravan-7/vaultly/issues/186)

**Acceptance Criteria:**
- [x] No page or current doc says the source is unpublished or describes a hosted service (the security page's "not yet published", PRD and docs/SECURITY.md "v1" wording); superseded ADRs stay as history
- [x] Current docs no longer describe the WebSocket hub as planned (docs/SECURITY.md §10–11, ARCHITECTURE §6, API_SPEC §14, the apps' CONTEXT and README files); they point at 10.5 and server-sent events
- [x] Good first issues are labelled, and CONTRIBUTING.md explains how to find them
- [x] `make seed` fills a local database with a demo workspace (members of each role, vaults, secrets of each type, a share link, an access request) for contributors and screenshots

---

## Milestone 8: Programmatic Access

**Goal:** Scripts, CI jobs and servers read secrets without a person signing in. Released as v0.3.0.

**Status:** Complete. All four slices shipped (issues #187–#190); v0.3.0 released 2026-12-19.

**Target:** 4 weeks

**Prerequisites:** Milestone 7 complete

**Order:** 8.1 → 8.2 → 8.3 → 8.4. The policy text in 8.4 can be drafted early, but it closes once the CLI and the action have fixed the routes they use.

### Slice 8.1: Service Accounts

**Type:** AFK · **Blocked by:** Milestone 7 · **Issue:** [#187](https://github.com/shravan-7/vaultly/issues/187)

**Acceptance Criteria:**
- [x] Owners and admins create service accounts in a workspace. A service account is a `users` row of a new kind that can't sign in, so memberships, grants and the audit log's actor work unchanged
- [x] Grants stay binary (ADR-044) and the role decides what a grant allows (ADR-042). A service account holds one of two roles: `member` (reveal and write) or a new `reader` role (reveal, no write) that only service accounts can hold. An ADR amends ADR-042 and ADR-044 for it
- [x] A service account has one or more tokens: shown once, stored hashed, with an optional expiry and a last-used time; tokens can be revoked one by one
- [x] A token authenticates the API with `Authorization: Bearer`; it can never sign in to the web app, manage members, grants or other service accounts, create share links or export
- [x] Every read and change made with a token is audited with the service account as the actor and the token's id in the metadata
- [x] Tokens have their own rate limit, separate from users'
- [x] Reading one field of a secret is possible without the rest (`?field=password`), decrypting the single blob server-side (ADR-002 stays)
- [x] Integration tests for scope, revocation, expiry and the refused routes; E2E: create a service account and a token in the UI

### Slice 8.2: Command-Line Client

**Type:** AFK · **Blocked by:** 8.1 · **Issue:** [#188](https://github.com/shravan-7/vaultly/issues/188)

A `vaultly` CLI in Go, in this repository (`apps/cli`), released with the images.

**Acceptance Criteria:**
- [x] `vaultly login` signs a person in through the browser (a device-style flow with a short code); tokens are kept in the OS keychain, with a file fallback readable only by the user
- [x] A service-account token works from `VAULTLY_TOKEN` with no login
- [x] `vaultly list`, `vaultly get <vault>/<secret> [field]`, `vaultly env <vault>` (dotenv output) and `vaultly run --vault <vault> -- <command>` (values injected as environment variables, never written to disk)
- [x] Output is plain text for people and `--json` for scripts; errors exit non-zero with the API's message
- [x] Released for Linux, macOS and Windows (amd64, arm64) with checksums and signatures on each GitHub release
- [x] Unit tests and an integration test against a live API

### Slice 8.3: CI Integrations

**Type:** AFK · **Blocked by:** 8.2 · **Issue:** [#189](https://github.com/shravan-7/vaultly/issues/189)

**Acceptance Criteria:**
- [x] A GitHub Action loads chosen secrets into a job as masked environment variables or outputs, with a service-account token from the repository's secrets
- [x] Documented recipes for GitLab CI, Docker Compose and systemd using the CLI
- [x] The action is tested in this repository's CI against a live API

### Slice 8.4: API Stability Policy

**Type:** AFK · **Blocked by:** 8.3 · **Issue:** [#190](https://github.com/shravan-7/vaultly/issues/190)

**Acceptance Criteria:**
- [x] A documented policy for `/api/v1`: what may change in a minor release, how fields and endpoints are deprecated, and how long they stay
- [x] CI fails when `openapi.yaml` changes incompatibly without a changelog entry
- [x] The OpenAPI document covers every route the CLI and the action use

---

## Milestone 9: Onboarding & Administration

**Goal:** A team can move into Vaultly from another tool, and an operator can run the instance without the database shell. Released as v0.4.0.

**Status:** Complete. All four slices shipped (issues #191–#194); v0.4.0 released 2026-12-22.

**Target:** 4 weeks

**Prerequisites:** Milestone 8 complete

**Order:** 9.1 and 9.2 together (import needs the new types), 9.3 and 9.4 at once.

### Slice 9.1: Import

**Type:** AFK · **Blocked by:** 9.2 · **Issue:** [#191](https://github.com/shravan-7/vaultly/issues/191)

**Acceptance Criteria:**
- [x] Import into a vault from a `.env` file, a Bitwarden JSON export (unencrypted), a 1Password CSV and a generic CSV with a column mapping (ADR-070)
- [x] A preview shows what will be created, mapped to secret types, with rows that can't be imported and why; nothing is written until it's confirmed
- [x] The import runs in one transaction, is audited as one event with a count, and needs the write permission on the vault
- [x] Uploaded files are processed in memory and never stored
- [x] Unit tests per format with sample files; an E2E imports a `.env` file

### Slice 9.2: More Secret Types and Generator

**Type:** AFK · **Blocked by:** Milestone 8 · **Issue:** [#192](https://github.com/shravan-7/vaultly/issues/192)

**Acceptance Criteria:**
- [x] A secure note type and custom fields (name, value, hidden or not) on every type, inside the same encrypted blob (ADR-002, ADR-069)
- [x] A password generator in the secret form: length, character sets, passphrase mode, using the browser's crypto
- [x] Old versions without custom fields still open and compare correctly
- [x] Unit and integration tests; E2E creates a note with a custom field

### Slice 9.3: Instance Administration

**Type:** AFK · **Blocked by:** Milestone 8 · **Issue:** [#193](https://github.com/shravan-7/vaultly/issues/193)

**Acceptance Criteria:**
- [x] An instance-admin role: the first account, plus anyone an admin promotes (or `migrate make-admin --email ...`) (ADR-071)
- [x] An admin area lists users (email, sign-in methods, two-factor, last seen, workspaces), and can disable and re-enable a user (signed out at once), reset two-factor with 7.4's safeguards (re-verification, confirmation, the user emailed and signed out, the instance audit log; an admin can't reset their own or another admin's), and resend verification
- [x] It shows the instance settings in effect (sign-up mode, mail driver, export storage, version) without revealing secrets, and the worker's job health
- [x] An instance admin sees no workspace's secrets by being an admin
- [x] Every admin action is audited in an instance audit log
- [x] Integration tests for each action and for an admin's lack of access to secrets

### Slice 9.4: Generic OIDC Sign-In

**Type:** AFK · **Blocked by:** Milestone 8 · **Issue:** [#194](https://github.com/shravan-7/vaultly/issues/194)

**Acceptance Criteria:**
- [x] Any OpenID Connect provider (Keycloak, Authentik, Okta, Entra ID) can be configured by issuer URL, client id and secret, with a display name (ADR-072)
- [x] The same rules as Google: no linking by email alone, PKCE, state and ID token checks, sign-up mode applies (ADR-053)
- [x] A provider that doesn't send `email_verified` (Entra ID) is accepted only when the operator marks it as trusted for email (`OIDC_TRUST_EMAIL=true`); an ADR amends ADR-053 for it
- [x] `SSO_REQUIRED=true` makes new accounts come through the provider, and an account linked to it can no longer use a password. An existing account not yet linked still signs in with its password and is asked to link before anything else; the admin area (9.3) lists who hasn't. Instance admins always keep a password, so a broken provider can't lock everyone out
- [x] Integration tests against the fake OIDC provider; an E2E signs in through it

---

## Milestone 10: Notifications & Integrations

**Goal:** People hear about what needs them, inside the app and in the tools they already use. Replaces the original real-time milestone. Released as v0.5.0.

**Status:** Complete. All five slices shipped (issues #195–#199); v0.5.0 released 2026-12-22.

**Target:** 4 weeks

**Prerequisites:** Milestone 9 complete

**Order:** 10.1 → 10.5; 10.2 → 10.3; 10.4 can start at once.

### Slice 10.1: Notification Center

**Type:** AFK · **Blocked by:** Milestone 9 · **Issue:** [#195](https://github.com/shravan-7/vaultly/issues/195)

**Acceptance Criteria:**
- [x] Notifications are stored per user for: an access request to review, a request approved or rejected, a grant expiring, a secret expiring, an invitation, a role change, a two-factor reset
- [x] A bell in the app shows unread ones; they can be marked read one by one or all at once
- [x] Each user chooses per kind whether it also comes by email
- [x] Old notifications are purged after 90 days by the worker

**Note:** the two-factor reset email is the one that can't be turned off (ADR-073).

### Slice 10.2: Webhooks

**Type:** AFK · **Blocked by:** Milestone 9 · **Issue:** [#196](https://github.com/shravan-7/vaultly/issues/196)

**Acceptance Criteria:**
- [x] Owners and admins add webhooks per workspace for chosen audit event types
- [x] Each delivery is signed (HMAC-SHA256 with a per-webhook secret and a timestamp) and never carries a secret value
- [x] Deliveries run in the worker with retries and backoff; the last deliveries and their responses are shown; a webhook that keeps failing is turned off and its owner told
- [x] Webhook URLs can't reach the instance's private network unless the operator allows it (SSRF)

### Slice 10.3: Chat Notifications

**Type:** AFK · **Blocked by:** 10.2 · **Issue:** [#197](https://github.com/shravan-7/vaultly/issues/197)

**Acceptance Criteria:**
- [x] Slack, Discord and Microsoft Teams incoming webhooks are a webhook format: messages are formatted for each
- [x] Access requests in Slack link straight to the review page

### Slice 10.4: Audit Streaming and Retention

**Type:** AFK · **Blocked by:** Milestone 9 · **Issue:** [#198](https://github.com/shravan-7/vaultly/issues/198)

**Acceptance Criteria:**
- [x] The operator can stream every audit event to syslog (RFC 5424, TLS) or as JSON lines over HTTP to a SIEM
- [x] `AUDIT_RETENTION_DAYS` (default: keep forever; at least 30, checked at startup) lets the worker purge older entries. This reverses ADR-035's "never physically deleted", so an ADR amends it
- [x] A migration changes the purge guard (migration 000016 refuses any login role but the owner, so a definer function called by the app is refused today) to allow exactly one owner-defined purge function, which deletes only rows older than its argument and refuses an argument under 30 days
- [x] An integration test shows the app role still can't update or delete an audit row directly
- [x] Integration tests for the stream and the retention boundary

### Slice 10.5: Live Updates

**Type:** AFK · **Blocked by:** 10.1 · **Issue:** [#199](https://github.com/shravan-7/vaultly/issues/199)

**Acceptance Criteria:**
- [x] The web app receives notifications and changes to what's on screen over server-sent events, authenticated like any request
- [x] Events go through Redis pub/sub, so they reach users on any API instance
- [x] A user removed from a workspace, or signed out, loses the stream at once
- [x] The app works the same, a little later, when the stream is down (it reconnects with backoff)
- [x] `RATE_LIMIT_WS_CONNECTIONS` becomes the stream connection limit per user

---

## Milestone 11: Operations & Scale

**Goal:** An operator can watch, back up, restore and scale an instance with standard tools. Released as v0.6.0.

**Status:** Complete. All four slices shipped (issues #200–#203); v0.6.0 released 2026-12-22.

**Target:** 3 weeks

**Prerequisites:** Milestone 10 complete

### Slice 11.1: Metrics and Tracing

**Issue:** [#200](https://github.com/shravan-7/vaultly/issues/200)

**Acceptance Criteria:**
- [x] The API and worker expose Prometheus metrics on an internal address: requests by route and status, latency, rate-limit refusals, job runs and failures, queue depth, database pool use
- [x] OpenTelemetry tracing can be turned on with the standard `OTEL_*` variables
- [x] A sample Grafana dashboard ships in `deploy/`

### Slice 11.2: Backup and Restore

**Issue:** [#201](https://github.com/shravan-7/vaultly/issues/201)

**Acceptance Criteria:**
- [x] A `backup` command writes a consistent dump of the database and the export volume, encrypted with a key or passphrase separate from the master keys; `restore` brings it back on an empty instance
- [x] Backups never contain the master keys or the JWT key. `restore` checks that the configured keys open the restored data before it finishes, and the guide says how to keep the keys and which backups older keys are still needed for (ADR-058)
- [x] CI restores a backup taken from the previous release and reads the data back
- [x] The self-hosting guide's backup section uses the commands, with an example schedule

### Slice 11.3: Kubernetes

**Issue:** [#202](https://github.com/shravan-7/vaultly/issues/202)

**Acceptance Criteria:**
- [x] A Helm chart runs the API, worker and web app, with migrations as a pre-upgrade job, against an external Postgres and Redis
- [x] Several API and web replicas work behind one ingress; the guide says what must be shared (Redis, export storage) and what mustn't (the worker's scheduler, a single instance)
- [x] CI installs the chart in kind and runs the smoke test

### Slice 11.4: Performance Baseline

**Issue:** [#203](https://github.com/shravan-7/vaultly/issues/203)

**Acceptance Criteria:**
- [x] A load test (k6) for sign-in, listing, search and reveal, with numbers recorded for a reference machine
- [x] Slow queries found by it are fixed or recorded

---

## Milestone 12: Road to 1.0

**Goal:** What a team needs to trust Vaultly with production credentials for years: keys outside the server, phishing-resistant sign-in, an outside review, and a promise of stability. Released as v1.0.0.

**Target:** 6 weeks

**Prerequisites:** Milestone 11 complete

### Slice 12.1: External Key Providers

**Issue:** [#204](https://github.com/shravan-7/vaultly/issues/204)

**Acceptance Criteria:**
- [x] Envelope encryption: data keys sealed by AWS KMS, Google Cloud KMS or HashiCorp Vault Transit instead of a master key in the environment; the env key stays the default
- [x] Moving an instance from the env key to a provider, and back, uses the rotation command (ADR-058)

### Slice 12.2: Passkeys

**Issue:** [#205](https://github.com/shravan-7/vaultly/issues/205)

**Acceptance Criteria:**
- [x] WebAuthn passkeys as a second factor and as a passwordless sign-in; they count for mandatory two-factor (Slice 4.5)

### Slice 12.3: IP Allowlist

**Issue:** [#206](https://github.com/shravan-7/vaultly/issues/206)

**Acceptance Criteria:**
- [x] A workspace can be limited to IP ranges, for people and service accounts separately; the trusted-proxy rules decide the client IP (ADR-020)

### Slice 12.4: Assurance

**Issue:** [#207](https://github.com/shravan-7/vaultly/issues/207)

**Acceptance Criteria:**
- [x] Go fuzz tests for the crypto, the blob format, import parsers and export, run in CI
- [x] The OpenSSF Best Practices badge (passing): [project 18664](https://www.bestpractices.dev/projects/18664)
- [ ] A third-party security review, its findings fixed or recorded, and its report published. Set aside for now (December 2026)
- [x] The API stability policy (8.4) applies from 1.0; upgrading from every 0.x release is tested

---

## Out of Scope

Decided against, so they aren't re-argued without new reasons:

- **Client-side (zero-knowledge) encryption.** Vaultly encrypts on the server, for an operator who is also the customer (ADR-056). It is what makes reveal permissions, share links, export, rotation and the CLI's single-field reads work as they do.
- **Field-level encryption or a table per secret type.** One encrypted blob per version stays (ADR-002); new types and custom fields go inside it.
- **A hosted Vaultly.** Possible later under the same license, after the security review and KMS work (ADR-056).
- **A mobile app** and **translations** — not before 1.0.
- **HSMs** other than through a KMS (12.1).

---

## Timeline Summary

| Milestone | Goal | Duration | Dependencies | Release |
|-----------|------|----------|--------------|---------|
| M1 | MVP: Personal Password Manager | 4 weeks | None | — |
| M2 | Team Collaboration | 3 weeks | M1 | — |
| M3 | Access Control & Governance | 3 weeks | M2 | — |
| M4 | Security Hardening | 2 weeks | M3 | — |
| M5 | Advanced Features | 3 weeks | M4 | — |
| M6 | Open Source & Self-Hosting | 4 weeks | M5 | v0.1.0 |
| M7 | Hardening & Self-Service | 3 weeks | M6 | v0.2.0 |
| M8 | Programmatic Access | 4 weeks | M7 | v0.3.0 |
| M9 | Onboarding & Administration | 4 weeks | M8 | v0.4.0 |
| M10 | Notifications & Integrations | 4 weeks | M9 | v0.5.0 |
| M11 | Operations & Scale | 3 weeks | M10 | v0.6.0 |
| M12 | Road to 1.0 | 6 weeks | M11 | v1.0.0 |

**Total:** 19 weeks to v0.1.0; 24 more to v1.0.0. Patch releases go out between milestones as needed.

---

_End of Document — Vaultly MILESTONES.md v3.0_
