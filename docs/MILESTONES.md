# Vaultly — Development Milestones

**Version:** 2.0
**Last Updated:** 2026-12-06
**Total Timeline:** ~20 weeks

---

## Table of Contents

1. [Milestone 1: MVP — Personal Password Manager](#milestone-1-mvp--personal-password-manager)
2. [Milestone 2: Team Collaboration](#milestone-2-team-collaboration)
3. [Milestone 3: Access Control & Governance](#milestone-3-access-control--governance)
4. [Milestone 4: Security Hardening](#milestone-4-security-hardening)
5. [Milestone 5: Advanced Features](#milestone-5-advanced-features)
6. [Milestone 6: Platform Readiness](#milestone-6-platform-readiness)
7. [Milestone 7: Real-Time Notifications](#milestone-7-real-time-notifications)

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
- [ ] A member or viewer can request access to a vault they can't open, with an optional message
- [ ] A duplicate pending request is refused (409); someone with access can't request (422)
- [ ] Owners and admins see pending requests; members see only their own
- [ ] Approval creates a live grant (permanent or until the chosen time) in the same transaction; rejection stores the optional reason
- [ ] Two admins acting on one request at once: exactly one wins, the other gets 409
- [ ] The requester can withdraw a pending request, and can request again after a rejection
- [ ] Admins are emailed on a new request; the requester is emailed on approval or rejection
- [ ] `access.requested`, `access.approved`, `access.rejected` and `access.withdrawn` are audited with their metadata
- [ ] Integration tests cover every transition, every role and the races
- [ ] E2E: a member requests access, an admin approves it for 1 day, and the member opens the vault and sees "Access until …"

---

### Slice 3.3: Grant Expiry

**Type:** AFK · **Blocked by:** 3.2 · **Issue:** [#104](https://github.com/shravan-7/vaultly/issues/104)

Everything around a time-limited grant running out: a worker job that revokes expired grants and their share links and marks their requests expired; a warning email an hour before and a notice after; admins extending or shortening grants; and "Request again" in the UI.

**Acceptance Criteria:**
- [ ] A grant past its expiry is revoked by the job within a minute, its request becomes `expired`, and `vault.access_expired` is audited with the system as actor
- [ ] The person's share links into that vault are revoked when the grant expires
- [ ] The member is warned by email about an hour before expiry (once) and told when access has ended
- [ ] Owners and admins can extend or shorten a live grant (`vault.access_changed`)
- [ ] An expired grant shows as expired in the UI, and the member can request access again
- [ ] Running the job twice, or in two workers at once, revokes each grant once and sends each email once
- [ ] Integration tests cover expiry, the warning window, extension, and concurrent job runs
- [ ] E2E: a short grant expires, the member is locked out and requests again

---

### Slice 3.4: Access Review & Audit

**Type:** AFK · **Blocked by:** 3.3 · **Issue:** [#105](https://github.com/shravan-7/vaultly/issues/105)

Governance views: an access overview for owners and admins (every live grant, filterable, with inline revoke and extend, and CSV export), "My access" for everyone, and audit log filters and plain-language descriptions for every access event.

**Acceptance Criteria:**
- [ ] Owners and admins see every live grant in the workspace, filterable by vault, person and upcoming expiry
- [ ] Members see their own access and expiries; they can't see anyone else's
- [ ] The overview can revoke and extend grants inline
- [ ] The grants export downloads as CSV and is audited
- [ ] The audit log filters by the access event types and describes each M3 event, including the system actor for expiries
- [ ] Integration tests cover the overview's filters and role restrictions, and the export
- [ ] E2E: an admin finds a member's grant in the overview by filtering, and revokes it

---

## Milestone 4: Security Hardening

**Goal:** Strong authentication, email verification required, OAuth options.

**Target:** 2 weeks

**Prerequisites:** Milestone 3 complete

### Slice 4.1: Email Verification Required

**Type:** AFK
**Blocked by:** Milestone 3

Make email verification mandatory for all users.

**Backend (Go):**
- Middleware: check email_verified_at on all authenticated routes
- Block unverified users from most features (allow only verify-email endpoint)
- Enqueue verification email on signup
- Unit tests

**Frontend (Next.js):**
- Verification wall: overlay/block for unverified users
- "Resend verification email" button
- Verification success state
- Settings: show verified status

**Acceptance Criteria:**
- [ ] Unverified users are blocked from most features
- [ ] Verification email sent automatically on signup
- [ ] Users can resend verification email
- [ ] Verification wall shows clear call-to-action
- [ ] Verified status shown in settings

---

### Slice 4.2: TOTP 2FA

**Type:** AFK
**Blocked by:** Slice 4.1

Time-based one-time password (TOTP) two-factor authentication.

**Backend (Go):**
- Migration: users table already has totp_secret_enc, totp_enabled columns
- TOTP service: generate secret, generate QR code URI, verify code
- pquerna/otp integration
- Backup codes generation (8 codes, bcrypt hashed)
- HTTP handlers: POST /auth/2fa/totp/setup, POST /auth/2fa/totp/verify, POST /auth/2fa/totp/disable
- Unit tests

**Frontend (Next.js):**
- 2FA setup flow: QR code display, backup codes (show once), verify code
- 2FA login step: enter TOTP code
- 2FA settings page: enable/disable, regenerate backup codes
- Backup codes display (after setup only)

**Acceptance Criteria:**
- [ ] User can enable TOTP 2FA
- [ ] QR code rendered correctly
- [ ] 8 backup codes generated and shown once
- [ ] Login requires TOTP code after password
- [ ] TOTP codes are validated correctly
- [ ] User can disable TOTP 2FA
- [ ] Backup codes work for login

**Technical Notes:** TOTP secret encrypted at rest. Backup codes single-use, deleted on use.

---

### Slice 4.3: Email OTP 2FA

**Type:** AFK
**Blocked by:** Slice 4.2

Email-based one-time password as 2FA fallback.

**Backend (Go):**
- Migration: users table already has email_otp_enabled, email_otp_attempts, email_otp_locked_until columns
- Email OTP service: generate 6-digit code, store in Redis with bcrypt hash
- Lockout protection: max 5 attempts, 15-minute lockout
- HTTP handlers: POST /auth/2fa/email/send, POST /auth/2fa/email/verify, POST /auth/2fa/email/enable, POST /auth/2fa/email/disable
- Email job: enqueue OTP email to worker
- Unit tests

**Frontend (Next.js):**
- "Send me a code" button on login (if email OTP enabled)
- OTP input: 6-digit code entry
- Lockout message: "Too many attempts. Try again in 15 minutes."
- 2FA settings: enable/disable email OTP

**Acceptance Criteria:**
- [ ] User can enable email OTP as 2FA method
- [ ] Email OTP sent when requested
- [ ] 6-digit code validated correctly
- [ ] Lockout enforced after 5 failed attempts
- [ ] Locked for 15 minutes after lockout
- [ ] Email OTP can be disabled

**Technical Notes:** Code stored in Redis with 10-minute TTL. Lockout stored in users table.

---

### Slice 4.4: 2FA Mandatory for Admins/Owners

**Type:** AFK
**Blocked by:** Slice 4.2, Slice 4.3

Enforce 2FA requirement for workspace administrators.

**Backend (Go):**
- Workspace middleware: check role, check 2FA status
- Block admins/owners without 2FA from workspace actions
- Allow them to access 2FA setup page
- HTTP handlers: additional checks on workspace-scoped routes
- Unit tests

**Frontend (Next.js):**
- "Enable 2FA required" prompt for admins/owners
- Block access to workspace features until 2FA enabled
- Clear messaging: "As an admin, you must enable 2FA to continue"
- Setup flow引导

**Acceptance Criteria:**
- [ ] Admins/Owners are prompted to enable 2FA
- [ ] Workspace features blocked until 2FA enabled
- [ ] Members and Viewers not affected
- [ ] Clear messaging explains requirement
- [ ] Can still access account settings and 2FA setup

---

### Slice 4.5: 2FA UI

**Type:** AFK
**Blocked by:** Slice 4.2, Slice 4.3

Complete 2FA user interface.

**Frontend (Next.js):**
- 2FA settings page: status, enable/disable toggles
- TOTP setup: QR code, verify code, backup codes display
- Email OTP setup: enable toggle, test send
- Recovery codes management: show, regenerate, download
- 2FA login flow: code input after password
- Reauth prompt: verify 2FA before sensitive actions

**Acceptance Criteria:**
- [ ] 2FA settings page shows current status
- [ ] TOTP setup flow is intuitive
- [ ] Backup codes displayed prominently and only once
- [ ] Email OTP can be enabled/disabled
- [ ] Login flow handles 2FA step correctly
- [ ] Sensitive actions require 2FA re-verification

---

### Slice 4.6: Google OAuth

**Type:** AFK
**Blocked by:** Slice 4.1

Google OAuth2 integration.

**Backend (Go):**
- Migration: oauth_accounts table (id, user_id, provider, provider_user_id, access_token_enc, refresh_token_enc)
- Google OAuth: golang.org/x/oauth2
- HTTP handlers: GET /auth/oauth/google, GET /auth/oauth/google/callback
- Account linking: link to existing user or create new
- Token encryption: store OAuth tokens encrypted
- Unit tests

**Frontend (Next.js):**
- "Continue with Google" button on login/signup
- OAuth callback route: /api/auth/oauth/google/callback
- Account linking flow: if user exists, link account; if not, create new
- Settings: show linked Google account

**Acceptance Criteria:**
- [ ] "Continue with Google" button works
- [ ] OAuth flow redirects to Google and back
- [ ] Existing users can link Google account
- [ ] New users can sign up with Google
- [ ] Linked accounts shown in settings
- [ ] Can unlink Google account (if password set)

**Technical Notes:** Support multiple OAuth providers per user. Tokens encrypted at rest.

---

### Slice 4.7: GitHub OAuth

**Type:** AFK
**Blocked by:** Slice 4.1

GitHub OAuth2 integration.

**Backend (Go):**
- GitHub OAuth: golang.org/x/oauth2
- HTTP handlers: GET /auth/oauth/github, GET /auth/oauth/github/callback
- Account linking: same logic as Google
- Token encryption
- Unit tests

**Frontend (Next.js):**
- "Continue with GitHub" button on login/signup
- OAuth callback route: /api/auth/oauth/github/callback
- Account linking flow
- Settings: show linked GitHub account

**Acceptance Criteria:**
- [ ] "Continue with GitHub" button works
- [ ] OAuth flow redirects to GitHub and back
- [ ] Existing users can link GitHub account
- [ ] New users can sign up with GitHub
- [ ] Linked accounts shown in settings
- [ ] Can unlink GitHub account (if password set)

**Technical Notes:** User can have both Google AND GitHub linked. Tokens encrypted at rest.

---

## Milestone 5: Advanced Features

**Goal:** Secret sharing, advanced secret management features.

**Target:** 3 weeks

**Prerequisites:** Milestone 4 complete

### Slice 5.1: Share Links (Backend Enhancement)

**Type:** AFK
**Blocked by:** Milestone 4

Enhanced share link functionality (basic version was in Milestone 1).

**Backend (Go):**
- Enhanced queries: filter by active, expired, revoked
- Share link analytics: view count, last viewed timestamp
- Admin notifications: when share link is created/viewed
- Unit tests

**Acceptance Criteria:**
- [ ] Share links can be filtered by status
- [ ] View count tracking is accurate
- [ ] Admin notified of share link activity
- [ ] Share link analytics available

---

### Slice 5.2: Share Links UI (Enhancement)

**Type:** AFK
**Blocked by:** Slice 5.1

Enhanced share link user interface.

**Frontend (Next.js):**
- Share link creation: enhanced TTL options, advanced settings
- Share link list: analytics, last viewed, view count
- Share link detail: full history, views over time
- Public share page: enhanced design, branding options

**Acceptance Criteria:**
- [ ] More granular TTL options (custom hours/days)
- [ ] Share link analytics dashboard
- [ ] Share link view history
- [ ] Branded public share pages

---

### Slice 5.3: Secret Expiry Cron & Email

**Type:** AFK
**Blocked by:** Milestone 4

Expiry cron job with email warnings.

**Backend (Go):**
- Cron job: daily check for expiring secrets (7 days before)
- Email job: enqueue expiry warning emails to worker
- Expiry check: transition secrets to expired status
- Worker email template: expiry warning
- Register cron in worker

**Frontend (Next.js):**
- Expiry warning banner on secrets expiring soon
- Expiry date editor
- "Extend expiry" quick action

**Acceptance Criteria:**
- [ ] Daily cron checks for expiring secrets
- [ ] Warning emails sent 7 days before expiry
- [ ] Creator and vault admins receive warnings
- [ ] Expiry status transitions correctly
- [ ] UI shows expiry warnings

**Technical Notes:** Cron runs daily at 00:00 UTC. Checks for secrets expiring in next 7 days.

---

### Slice 5.4: Advanced Filtering

**Type:** AFK
**Blocked by:** Milestone 4

Enhanced filtering and search capabilities.

**Backend (Go):**
- Enhanced queries: filter by multiple tags, environment combinations
- Full-text search: across label, description, notes fields
- Pagination: cursor-based for large result sets
- Performance: optimize queries with proper indexes
- Unit tests

**Frontend (Next.js):**
- Advanced filter panel: multi-select tags, environments, statuses
- Saved filters: save common filter combinations
- Search: full-text across secret fields
- Filter chips: show active filters, remove individually
- Keyboard shortcuts: quick filter access

**Acceptance Criteria:**
- [ ] Multiple tags can be selected (AND/OR logic)
- [ ] Environment and status filters work together
- [ ] Full-text search returns relevant results
- [ ] Filters can be saved and reused
- [ ] Cursor pagination works smoothly

---

### Slice 5.5: Version History UI

**Type:** AFK
**Blocked by:** Milestone 4

Enhanced version history interface.

**Frontend (Next.js):**
- Version history timeline: visual representation
- Version comparison: side-by-side diff of fields
- Restore confirmation: show what will change
- Version labels: add/edit inline
- Bulk actions: compare multiple versions
- Version search: find version by label/date

**Acceptance Criteria:**
- [ ] Version history shown as timeline
- [ ] Versions can be compared side-by-side
- [ ] Restore shows clear preview of changes
- [ ] Version labels editable inline
- [ ] Versions can be searched

---

## Milestone 6: Platform Readiness

**Goal:** Production-ready features: rate limiting, plan limits, export functionality.

**Target:** 3 weeks

**Prerequisites:** Milestone 5 complete

### Slice 6.1: Plan Limits Enforcement

**Type:** AFK
**Blocked by:** Milestone 5

Enforce free vs pro plan limits.

**Backend (Go):**
- Migration: workspace_usage materialized view
- Cron job: refresh view every 5 minutes
- PlanGuard middleware: check limits before create operations
- Limit checks: vaults, secrets, members, share links, exports
- HTTP 403 plan_limit_reached with structured error
- Unit tests

**Frontend (Next.js):**
- Upgrade prompts when limit hit
- Usage bars in settings
- Limit countdown: "3 of 5 vaults used"
- Graceful degradation: clear messaging at limits

**Acceptance Criteria:**
- [ ] Materialized view refreshed every 5 minutes
- [ ] Create routes enforce limits before creation
- [ ] Clear 403 error when limit reached
- [ ] Upgrade prompts shown at limits
- [ ] Usage displayed in settings

**Technical Notes:** Free limits: 1 vault, 20 secrets, 5 members, 3 share links, 2 exports/month. Pro: unlimited.

---

### Slice 6.2: Rate Limiting

**Type:** AFK
**Blocked by:** Milestone 5

Redis-backed rate limiting per user.

**Backend (Go):**
- ulule/limiter/v3 with Redis store
- Per-user rate limits: 60/min (free), 300/min (pro)
- Per-IP rate limits: 10/min for auth endpoints
- Rate limit headers on all responses
- HTTP 429 with Retry-After header
- Unit tests

**Frontend (Next.js):**
- Rate limit notification toast
- Countdown: "Try again in 30 seconds"
- Graceful handling of 429 responses

**Acceptance Criteria:**
- [ ] Rate limits enforced per user
- [ ] Rate limit headers present on responses
- [ ] 429 responses include Retry-After
- [ ] UI shows rate limit notifications
- [ ] Auth endpoints have stricter limits

---

### Slice 6.3: Worker Cron Jobs

**Type:** AFK
**Blocked by:** Milestone 5

Expanded worker cron job functionality.

**Backend (Go):**
- Expiry check: transition expired secrets (daily 00:00)
- Purge deleted: hard-delete secrets past retention (daily 02:00)
- Usage refresh: refresh workspace_usage materialized view (every 5 min)
- Register all crons in worker scheduler
- Worker health check endpoint

**Acceptance Criteria:**
- [ ] Expiry cron runs daily at 00:00
- [ ] Purge cron runs daily at 02:00
- [ ] Usage refresh runs every 5 minutes
- [ ] Worker health check returns status
- [ ] Cron execution logged

**Technical Notes:** Free retention: 7 days. Pro retention: 30 days.

---

### Slice 6.4: Vault Export

**Type:** AFK
**Blocked by:** Slice 6.3

Vault export functionality with encryption.

**Backend (Go):**
- Export job: decrypt all secrets, generate ZIP
- ZIP encryption: AES-256 with random password
- S3 upload: upload encrypted ZIP
- Presigned URL: 1-hour expiry
- Email job: send download link and ZIP password separately
- .env export: generate KEY=VALUE format
- Unit tests

**Frontend (Next.js):**
- Export button: "Export this vault"
- Format selector: ZIP or .env
- Export queued: "You'll receive an email when ready"
- Export history: recent exports, download links

**Acceptance Criteria:**
- [ ] Vault can be exported as encrypted ZIP
- [ ] ZIP password emailed separately from download link
- [ ] .env export includes API Key and Environment File secrets
- [ ] Export enqueued as background job
- [ ] Email sent with download link
- [ ] Export counted against monthly limit

---

### Slice 6.5: S3 Integration

**Type:** AFK
**Blocked by:** Slice 6.4

AWS S3 integration for file storage.

**Backend (Go):**
- S3 client helper: upload, download, presigned URLs
- Lifecycle policy: auto-delete after 7 days
- Bucket structure: vaultly-exports/{workspace_id}/{export_id}/
- Error handling: S3 failures, retry logic
- Unit tests with mocks

**Acceptance Criteria:**
- [ ] S3 client configured with env vars
- [ ] Upload handler works correctly
- [ ] Presigned URLs generated with 1-hour expiry
- [ ] Lifecycle policy auto-deletes old files
- [ ] S3 errors handled gracefully

**Technical Notes:** AWS credentials via env vars. Region configurable. Bucket created manually.

---

## Milestone 7: Real-Time Notifications

**Goal:** Real-time updates for team collaboration activities.

**Target:** 2 weeks

**Prerequisites:** Milestone 6 complete

### Slice 7.1: WebSocket Hub

**Type:** AFK
**Blocked by:** Milestone 6

In-memory WebSocket connection manager.

**Backend (Go):**
- Hub structure: clients map by workspace_id and user_id
- Register/unregister channels
- Broadcast methods: BroadcastToWorkspace, BroadcastToUser, BroadcastToRole
- DisconnectUser: force disconnect all connections
- Run loop: select over channels
- Unit tests

**Acceptance Criteria:**
- [ ] Hub tracks active connections per workspace
- [ ] Clients can register on connect
- [ ] Clients can unregister on disconnect
- [ ] Broadcast methods target correct recipients
- [ ] DisconnectUser closes all user connections

**Technical Notes:** In-memory for single-instance deployment. Redis pub/sub for scale-out (future).

---

### Slice 7.2: WS Authentication

**Type:** AFK
**Blocked by:** Slice 7.1

WebSocket authentication and connection lifecycle.

**Backend (Go):**
- WebSocket endpoint: GET /ws?token=<jwt>
- JWT validation on handshake
- Connection lifecycle: ping every 30s, expect pong
- Disconnect on pong timeout
- Client structure: user_id, workspace_id, send channel
- Unit tests

**Frontend (Next.js):**
- WebSocket client: connect with token
- Reconnect logic: exponential backoff (max 30s)
- Ping/pong handling
- Connection status indicator

**Acceptance Criteria:**
- [ ] WebSocket requires valid JWT
- [ ] Invalid token rejected with 401
- [ ] Ping sent every 30 seconds
- [ ] Connection closes if pong not received
- [ ] Client reconnects with backoff
- [ ] Connection status shown in UI

---

### Slice 7.3: Event Broadcasting

**Type:** AFK
**Blocked by:** Slice 7.1

Broadcast workspace events to connected clients.

**Backend (Go):**
- Event types: member.*, secret.*, vault.*, access.*
- Service integration: call hub.Broadcast* on events
- Message envelope: type, payload, sent_at
- Event metadata: relevant IDs, labels
- Unit tests

**Acceptance Criteria:**
- [ ] Member events broadcast to workspace
- [ ] Secret events broadcast to vault members
- [ ] Vault events broadcast to workspace
- [ ] Access events broadcast to requesters and admins
- [ ] Messages include relevant metadata

---

### Slice 7.4: Frontend WS Client

**Type:** AFK
**Blocked by:** Slice 7.2

Next.js WebSocket client integration.

**Frontend (Next.js):**
- WebSocket hook: useWebSocket(workspace_id)
- Event handlers: register callbacks for event types
- Toast notifications: show for relevant events
- Connection status: online/offline indicator
- Event logging: for debugging
- Reconnection handling: seamless on reconnect

**Acceptance Criteria:**
- [ ] WebSocket connects with valid token
- [ ] Event handlers receive messages
- [ ] Toast notifications appear for events
- [ ] Connection status shown in UI
- [ ] Reconnect happens automatically
- [ ] Events logged in dev mode

---

### Slice 7.5: Force Disconnect

**Type:** AFK
**Blocked by:** Slice 7.1

Force disconnect users on specific events.

**Backend (Go):**
- Service method: DisconnectUser(user_id)
- Hub implementation: close all connections for user
- Trigger events: member removed, workspace deleted
- Log disconnect events

**Frontend (Next.js):**
- Handle force disconnect gracefully
- Redirect to home/workspace list
- Show notification: "You have been removed from workspace"

**Acceptance Criteria:**
- [ ] DisconnectUser closes all user connections
- [ ] Member removal triggers disconnect
- [ ] Workspace deletion triggers disconnect
- [ ] Client handles disconnect gracefully
- [ ] User redirected appropriately

---

## Deferred Features (Post-MVP)

The following features are explicitly out of scope for all milestones and deferred to post-MVP consideration:

### Authentication
- Magic link authentication (backend exists, UI not built)
- SAML / SSO for enterprise

### Collaboration
- Slack / Teams bot notifications
- IP allowlist per workspace

### Secret Management
- Secret import from 1Password/LastPass/Bitwarden
- Field-level secret encryption (single blob model chosen)
- CI/CD secret injection (GitHub Actions integration)

### Platform
- Live Stripe billing (plan UI only, no charge processing)
- Self-hosted deployment guide
- KMS / HSM key management
- Encryption key rotation

### Infrastructure
- Redis pub/sub for WebSocket scale-out
- Hardware security modules

### Testing
- Penetration testing
- Third-party security audit

---

## Timeline Summary

| Milestone | Goal | Duration | Dependencies |
|-----------|------|----------|--------------|
| M1 | MVP: Personal Password Manager | 4 weeks | None |
| M2 | Team Collaboration | 3 weeks | M1 |
| M3 | Access Control & Governance | 3 weeks | M2 |
| M4 | Security Hardening | 2 weeks | M3 |
| M5 | Advanced Features | 3 weeks | M4 |
| M6 | Platform Readiness | 3 weeks | M5 |
| M7 | Real-Time Notifications | 2 weeks | M6 |

**Total:** 20 weeks

---

_End of Document — Vaultly MILESTONES.md v2.0_
