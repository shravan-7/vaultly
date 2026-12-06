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

## Consequences

- Adding a workspace-scoped service method means choosing its permission;
  the fail-closed guard makes forgetting it a 403 that tests catch, never an
  open door.
- Milestone 3 narrows member and viewer visibility to granted vaults (vault
  memberships). That plugs into the same guard.
- Member management (invite, change role, remove) has its own rules in
  Slices 2.5–2.6. Ownership transfer is Slice 2.7.

## References

- MILESTONES.md Slice 2.4 (#90); PRD §3.1, §6; SECURITY.md §8
- Code: `internal/service/permissions.go`,
  `internal/api/middleware/workspace.go`, `internal/service/share.go`
- Tests: `internal/service/permissions_test.go`,
  `tests/integration/permissions_test.go`
- Web: `lib/workspace/permissions.ts`, `components/secrets/secret-detail.test.tsx`
