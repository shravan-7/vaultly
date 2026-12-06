# ADR 030 — Owner-only workspaces and the X-Workspace-ID check

**Status:** Accepted; §1–2 superseded by ADR-041 (workspace memberships)
**Date:** 2026-12-05
**Context:** API Service / Web

## Context

Slice 1.2 adds workspaces, the tenancy boundary every vault, secret, share
link and audit entry will hang off. Milestone 1 is single-user: memberships,
roles other than owner, and plan enforcement arrive in Milestones 2 and 6.
SECURITY.md §8 describes three isolation layers: tenant-scoped queries, a
workspace middleware, and services that take the workspace only from the
verified context. The middleware layer has to work before memberships exist.

## Decision

1. **The owner is the only principal.** `workspaces.owner_id` decides access;
   there is no `workspace_memberships` table yet. Every workspace is created
   with `type='org'`, `plan='free'`. API responses still carry `role`
   (always `owner`) so the web contract doesn't change when memberships land.

2. **One ownership check, `WorkspaceService.Authorize`.** It returns the
   workspace, `ErrWorkspaceNotFound` (missing or soft-deleted → 404) or
   `ErrWorkspaceForbidden` (someone else's → 403, per the slice's acceptance
   criteria). Both the `/workspaces/{id}` routes and the header middleware go
   through it. Rename and delete are also owner-scoped in SQL, so a bug above
   the store can't reach another user's row. Telling 404 from 403 reveals
   that a workspace id exists, but ids are random UUIDs, so that isn't a
   practical oracle.

3. **`middleware.RequireWorkspace` (layer 2).** Workspace-scoped routes
   (vaults onward) read `X-Workspace-ID`, authorize it, and put a
   `WorkspaceScope{ID, Role}` on the context. A missing or malformed header is
   a 400. Handlers read the workspace only from the scope, never from a body
   or query string. The `/workspaces` routes themselves take the id from the
   path: they manage workspaces rather than act in one.

4. **Names and addresses.** Names are 1–64 characters, trimmed, unique per
   owner case-insensitively. Slugs are 2–48 characters of `[a-z0-9]` in
   hyphen-separated runs, globally unique (they're addresses). Without an
   explicit slug the server slugifies the name, and if that's taken it
   appends a 4-character random suffix instead of failing: users pick names,
   not addresses. An explicit slug that's taken is a 409. The slug never
   changes on rename. Uniqueness only counts live rows, so deleting frees
   both. CHECK constraints repeat the format rules in the table.

5. **Soft delete is the cascade.** Deleting sets `deleted_at`. Since every
   workspace-scoped request is authorized against a live workspace, its
   vaults and secrets become unreachable at once, with no row-by-row cascade.

6. **Web: the current workspace is client state.** The explicit choice
   persists in localStorage. The effective workspace is that choice if it
   still exists, else the first one. The existing interceptor attaches it as
   `X-Workspace-ID` to every request. Workspace-scoped query keys start with
   `["ws", workspaceId]`, so switching or deleting never serves another
   workspace's cached rows.

## Consequences

- Milestone 2 replaces the owner check inside `Authorize` with a membership
  lookup, and the scope's `Role` becomes real; callers don't change.
- A user can create any number of workspaces until plan limits arrive
  (Milestone 6).
- Registration does not create a workspace; a new user starts from the
  "Create your first workspace" empty state. (PRD/ADR-005's automatic
  personal workspace is deferred with the `personal` type.)

## References

- MILESTONES.md Slice 1.2; SECURITY.md §8; API_SPEC.md §6
- Code: `internal/service/workspace.go`, `internal/api/middleware/workspace.go`,
  `internal/api/handler/workspace.go`, `migrations/000008_workspaces.*`
- Web: `lib/workspace/`, `components/workspaces/`
