# ADR 031 — Workspace-scoped vaults

**Status:** Accepted
**Amended by:** ADR-085 (a deleted vault can be restored, then is purged)
**Date:** 2026-12-05
**Context:** API Service / Web

## Context

Slice 1.3 adds vaults, the first resource that lives *inside* a workspace and
so the first user of `RequireWorkspace` (ADR-030). There are no vault
memberships until Milestone 3: the workspace owner can open every vault.

## Decision

1. **Scoped at every layer.** Vault routes sit behind `RequireWorkspace`.
   The handler takes the workspace only from the verified scope, and every
   vault query filters on `workspace_id` as well as `id`.

2. **Another workspace's vault is 404, not 403.** A caller naming someone
   else's workspace in the header gets 403 from the middleware. But a vault
   id that isn't in the caller's (verified) workspace simply matches nothing,
   so it is "not found", even when it belongs to another workspace of the
   same user. A response never confirms that a vault exists elsewhere.

3. **Names unique per workspace, case-insensitively,** among live vaults
   (`vaults_name_workspace_unique_idx` on `lower(name)`). Deleting frees the
   name. Names are 1–64 characters on one line; descriptions ≤ 500; colors
   are `#rrggbb`, stored lowercase, default `#6366f1`. CHECK constraints
   repeat the rules.

4. **PATCH is partial.** Omitted fields are unchanged (SQL `COALESCE` over
   nullable arguments); an empty patch is a 400.

5. **Offset pagination with a real total.** `GET /vaults` takes `page`,
   `perPage` (≤ 100; `per_page` accepted) and `search` (case-insensitive
   substring of name or description; LIKE wildcards are escaped). The meta
   always carries `page`, `perPage` and `total`, including `total: 0` and a
   page past the end (`pagination.Meta`; the older `response.Meta` omitted
   zero values).

6. **Soft delete; the cascade is reachability.** Deleting a vault sets
   `deleted_at`. Slice 1.4 makes its secrets unreachable by requiring a live
   vault on every secret route. A deleted workspace hides its vaults through
   the middleware (ADR-030).

7. **Counts are computed, not stored.** The workspace's `vaultCount` (and,
   from Slice 1.4, `secretCount`) are subqueries over live rows. Milestone
   6's plan limits can move them to the planned `workspace_usage` view
   (ADR-007) if they get expensive.

8. **Web.** Vault queries are keyed `["ws", workspaceId, "vaults", …]`, so
   switching workspace can't show the previous workspace's vaults. Colors come
   from a fixed nine-swatch palette chosen to read on the ink ground. A user
   with no workspace sees "Create your first workspace" in place of the page
   (`WorkspaceGate`).

## Consequences

- Vault access control (Milestone 3) adds a membership check inside
  `VaultService`; the routes and scoping don't change.
- The web list asks for up to 100 vaults at once and says so when there are
  more; infinite scroll can come later if workspaces grow that large.

## References

- MILESTONES.md Slice 1.3; SECURITY.md §8; API_SPEC.md §8; ADR-030
- Code: `internal/service/vault.go`, `internal/api/handler/vault.go`,
  `internal/repository/postgres/vault_store.go`, `pkg/pagination/`,
  `migrations/000009_vaults.*`
- Web: `lib/vaults/`, `components/vaults/`, `components/app/workspace-gate.tsx`
