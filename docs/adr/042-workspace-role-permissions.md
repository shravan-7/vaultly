# ADR 042 — Workspace role permissions

**Status:** Accepted
**Date:** 2026-12-07
**Context:** API Service / Web

## Context

Memberships (ADR-041) give every member a role, but until this slice a
member could do almost anything in a workspace. PRD §3.1 sets out the roles,
and PRD §6 puts permission checks in the service layer, never in handlers,
against the role the workspace middleware loads. Before anyone can join a
workspace (invitations, Slice 2.5), each role must already be limited.

## Decision

1. **One matrix.** `service.rolePermissions` maps each role to its
   permissions. It is the only place that decides who may do what:

   | Permission | What it covers | Owner | Admin | Member | Viewer |
   |---|---|:-:|:-:|:-:|:-:|
   | `view` | the workspace, vaults, secret metadata, tags, version lists | ✓ | ✓ | ✓ | ✓ |
   | `reveal_secrets` | secret values, current or past | ✓ | ✓ | ✓ | |
   | `edit_secrets` | create and edit secrets; restore and label versions | ✓ | ✓ | ✓ | |
   | `trash_secrets` | trash secrets and restore them | ✓ | ✓ | | |
   | `manage_vaults` | create, rename and delete vaults | ✓ | ✓ | | |
   | `manage_vault_access` | grant and revoke vault access; open every vault (ADR-044) | ✓ | ✓ | | |
   | `share_secrets` | create share links; list and revoke your own | ✓ | ✓ | ✓ | |
   | `manage_share_links` | list and revoke anyone's links | ✓ | ✓ | | |
   | `view_audit` | read and export the audit log | ✓ | ✓ | | |
   | `manage_workspace` | rename and delete the workspace | ✓ | | | |

   These are recommended defaults taken when the slice was planned:
   - Viewers can't see values (PRD §3.1: "value masked").
   - Trash and vault management are admin and up (MILESTONES: "Admin:
     create/delete vaults and secrets").
   - The audit log is admin and up (PRD §18.3 `/admin/audit-log`).

2. **The role travels on the context.** After `RequireWorkspace` verifies
   the membership, it puts a `service.Actor{UserID, WorkspaceID, Role}` on
   the request context. Every workspace-scoped service method starts with
   `requirePermission(ctx, PermX)`, which returns `ErrForbidden` (403
   `forbidden`, "You don't have permission to do that."). Signatures don't
   change, and handlers never look at roles.

3. **It fails closed.**
   - A context without an actor is refused like a missing permission,
     whether it comes from a route that skipped the middleware or from a job
     that called a request-path method. The worker's jobs use their own
     services and stores, so they aren't affected.
   - The guard takes the workspace it's about to act in, and refuses an
     actor verified for another one. A role in one workspace never authorizes
     an action in another.
   - Only tests build unbound actors (no workspace), which skip that one
     comparison.

4. **Refused means untouched.** The guard runs before any read of values,
   any write or any audit record. A viewer's refused reveal decrypts nothing
   and leaves no `secret.viewed` row.

5. **Share links are owned.**
   - A member's list is filtered to the links they created
     (`created_by`, in SQL).
   - Revoking someone else's link answers 404, as if it didn't exist,
     unless the role has `manage_share_links`. A 403 would confirm another
     member's link id.

6. **Workspace routes.** `/workspaces/{id}` routes take the workspace from
   the path, not the middleware. Rename and delete check
   `manage_workspace` against the role `Authorize` returns.

7. **The web app mirrors the matrix** (`lib/workspace/permissions.ts`,
   `can` and `useCan`). It uses the mirror only to hide what a role can't
   do, including navigation entries. For typed URLs it shows a "not available to
   your role" state (`RequirePermission`, `NoPermission`), and the page body,
   with whatever it would fetch, never mounts. The API stays the authority. The Go test writes the
   matrix to `internal/service/testdata/permissions.json`, and a web test
   compares the TypeScript table to it, so the two can't drift.

8. **Managing members (Slice 2.6).** Who may change or remove whom is one
   rule, `mayManage`: the caller has `manage_members` and the target's
   role is one they could grant (`CanAssign`). So the owner manages
   admins, members and viewers; an admin manages members and viewers;
   nobody manages the owner. A role change also needs the new role to be
   one the caller could grant, and `owner` is never one: ownership moves
   only by transfer (Slice 2.7). Nobody changes their own role or removes
   themselves; anyone but the owner may leave.
   - **Decided under row locks.** Each change locks the caller's and the
     target's live memberships (`FOR UPDATE`, in user-id order so two
     changes can't deadlock) and re-reads both roles inside its
     transaction. An admin demoted mid-request can't still demote someone
     else, and two owners' actions on one member serialize.
   - **A departing member's share links are revoked**, in the same
     transaction as the removal or leaving: one `share_link.revoked` per
     link, with `reason` `member_removed` or `member_left`. Links are
     bearer credentials that outlive the session, so without this a removed
     member could keep reading secrets through links made before removal.
     Their secrets, versions and audit history stay with the workspace.
   - **Invites follow their sender's rights.** Removing or leaving ends
     every open invite the person sent; a demotion ends those for roles the
     new role can't grant (all of them for a member or viewer). Otherwise
     someone could join on the word of a person who no longer belongs, or
     as a role their inviter can no longer grant. The counts are in the
     audit metadata (`revokedInvites`).
   - **No link outlives a removal.** Creating a share link first takes a
     share lock on its creator's live membership. A removal running at the
     same time either waits and then revokes the new link, or has already
     committed, and the link is refused.
   - **No token revocation.** Every workspace request re-checks the
     membership (ADR-041), so a removed member's very next request is
     refused, with its own code, `workspace_access_denied`, distinct from
     `forbidden` (a member whose role can't do the action). The web app
     uses it to drop the workspace from the switcher and its cache, and to
     say "You no longer have access to (workspace)".

9. **Ownership transfer (Slice 2.7)** is the only way the owner role moves.
   The owner hands the workspace to a live admin: in one transaction the
   admin's membership becomes `owner`, the owner's becomes `admin`, and
   `workspaces.owner_id` moves. The old owner steps down first, so the
   one-owner index never sees two; the deferred owner trigger checks
   `owner_id` against the memberships at commit.
   - **Re-authenticated.** The owner's password is re-checked, because a
     stolen session shouldn't be able to give the workspace away. Attempts
     count toward the login lockout (ADR-027). A wrong password is a 400 and
     a lockout a 429, not 401s, which the web app would answer by refreshing
     the session and resubmitting.
   - **Serialized.** Both memberships are locked and re-checked as in §8, so
     two transfers started together can't both win: the second finds the
     caller is an admin now and is refused.
   - **Names stay unique per owner** (ADR-030 §4). If the new owner already
     owns a workspace with this name, the transfer is refused with 409
     `name_conflict`, and the owner renames first.
   - The former owner's open invites as admin end (§8): an admin can't
     grant admin.

## Consequences

- Adding a workspace-scoped service method means choosing its permission;
  the fail-closed guard makes forgetting it a 403 that tests catch, never an
  open door.
- Milestone 3 narrows member and viewer visibility to granted vaults (vault
  memberships). That plugs into the same guard.
- Invitations (Slice 2.5, ADR-043) and member management (Slice 2.6, §8
  above) reuse `CanAssign`. Ownership transfer is Slice 2.7.

## References

- MILESTONES.md Slice 2.4 (#90); PRD §3.1, §6; SECURITY.md §8
- Code: `internal/service/permissions.go`,
  `internal/api/middleware/workspace.go`, `internal/service/share.go`
- Tests: `internal/service/permissions_test.go`,
  `tests/integration/permissions_test.go`
- Web: `lib/workspace/permissions.ts`, `components/secrets/secret-detail.test.tsx`
