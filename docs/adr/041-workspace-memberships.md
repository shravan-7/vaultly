# ADR 041 — Workspace memberships

**Status:** Accepted (supersedes ADR-030 §1–2)
**Date:** 2026-12-07
**Context:** API Service / Web / Database

## Context

ADR-030 made the workspace owner the only principal: `workspaces.owner_id`
decided access, and every response said `role: "owner"`. Milestone 2 brings
teams. PRD §6 puts the role on a `workspace_memberships` row, never on the
user, and has `WorkspaceMiddleware` load the caller's membership and inject
their role.

## Decision

1. **`workspace_memberships` holds who belongs and with which role.**
   - One row per person per stint: `workspace_id`, `user_id`, `role`
     (`owner`, `admin`, `member` or `viewer`), `invited_by` (NULL for the
     creator), `joined_at` and `removed_at`.
   - Leaving or being removed sets `removed_at`. Rows are never deleted
     (`vaultly_app` has no DELETE on the table). Rejoining is a new row.
   - A partial unique index keeps one live membership per person per
     workspace.

2. **The owner is a member, and `owner_id` stays.** Creating a workspace
   inserts its owner membership in the same transaction. Migration 000018
   backfilled one for every existing workspace. `owner_id` stays as the owner
   pointer, so the per-owner name uniqueness (ADR-030 §4) keeps working. The
   database keeps the two in agreement:
   - A partial unique index allows at most one live `owner` per workspace.
   - A deferred constraint trigger requires the user `owner_id` names to
     hold that live owner membership. It's checked at commit, so the
     workspace and its owner membership, or both sides of an ownership
     transfer (Slice 2.7), can be written in either order inside one
     transaction.
   - A guard trigger makes a membership's identity immutable (workspace,
     user, inviter, join time) and a removal final. Only `role` and
     `removed_at` move.

3. **Access is membership.** `WorkspaceService.Authorize` is still the single
   check, now in two steps:
   - The workspace must exist, else 404.
   - The caller must have a live membership, else 403.

   It returns the workspace with the caller's `Role`. `RequireWorkspace` puts
   that role on the `WorkspaceScope`, and `/workspaces` responses carry it. A
   removed member is refused on their very next request: every request
   re-checks the membership, so no token or cache has to be revoked.

4. **`GET /workspaces` lists memberships.** These are the live workspaces the
   caller is a live member of, each with their role.

5. **Renaming and deleting a workspace stay with the owner.** The service
   checks the membership role, and the SQL stays scoped by `owner_id` as
   defense in depth.

6. **`GET /workspaces/{id}/members`** is open to any member. It's
   offset-paginated (`page`, `perPage`) with an optional `role` filter. The
   owner comes first, then members in join order. Each entry has user ID,
   email, full name, avatar, role and join date. Members of one team can see
   each other's addresses.

## Consequences

- Until Slice 2.4 lands the permission matrix, a non-owner member can do
  everything inside a workspace except rename or delete it. Nobody can
  become a non-owner member yet (invitations are Slice 2.5); tests seed them
  directly.
- Members and viewers see every vault in the workspace. Per-vault grants are
  Milestone 3.
- Personal workspaces stay deferred (ADR-030).
- Memberships keep their workspace, user and inviter references without
  `ON DELETE` actions, and the guard won't null `invited_by`. So
  hard-deleting a user who was ever a member or inviter, or a workspace, is
  refused, even by the table owner. That is deliberate: workspaces are
  soft-deleted, and the app holds no DELETE on these tables. Account
  deletion, when it's built, must anonymize the user row instead of
  deleting it.

## References

- MILESTONES.md Slice 2.3 (#88); PRD §6; SECURITY.md §8
- Migration `000018_workspace_memberships`
- Code: `internal/service/membership.go`, `internal/service/workspace.go`,
  `internal/repository/postgres/membership_store.go`,
  `internal/api/middleware/workspace.go`, `internal/api/handler/workspace.go`
- Web: `components/workspaces/members-view.tsx`, `lib/workspace/hooks.ts`
