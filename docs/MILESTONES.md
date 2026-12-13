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
- "Admins notified of every share link" becomes the creator's opt-in email on each open. Admins already have the audit log, and in-app notifications are M7.
- Branded public share pages are dropped: they need uploads (6.5). The public page names the sharer and the workspace instead.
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
