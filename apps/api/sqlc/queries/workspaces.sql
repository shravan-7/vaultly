-- Workspace queries (Slice 1.2). Every read filters deleted_at IS NULL: a
-- soft-deleted workspace is gone for every caller.

-- name: CreateWorkspace :one
INSERT INTO workspaces (name, slug, owner_id, type)
VALUES (@name, @slug, @owner_id, 'org')
RETURNING *;

-- name: ListWorkspacesForMember :many
-- Every live workspace the user is a live member of, with their role there
-- (ADR-041).
SELECT w.*,
       m.role AS member_role,
       (SELECT count(*) FROM vaults v
        WHERE v.workspace_id = w.id AND v.deleted_at IS NULL)::int AS vault_count,
       (SELECT count(*) FROM secrets s
        WHERE s.workspace_id = w.id AND s.status <> 'trashed'
          -- Decided once per vault, not once per secret (Slice 11.4).
          AND s.vault_id = ANY(ARRAY(
              SELECT v.id FROM vaults v
              WHERE v.workspace_id = w.id AND v.deleted_at IS NULL
                AND can_open_vault(v.id, @user_id))))::int AS secret_count,
       (SELECT count(*) FROM workspace_memberships pm
        JOIN users pu ON pu.id = pm.user_id
        WHERE pm.workspace_id = w.id AND pm.removed_at IS NULL AND pu.kind = 'person')::int AS member_count
FROM workspaces w
JOIN workspace_memberships m
  ON m.workspace_id = w.id
 AND m.user_id = @user_id
 AND m.removed_at IS NULL
WHERE w.deleted_at IS NULL
ORDER BY w.created_at, w.id;

-- name: GetWorkspaceForUser :one
-- A workspace and user_id's role in it, null if they're no member: not
-- filtered, as the service must tell "no such workspace" (404) from "not
-- yours" (403). Runs on every workspace request, so it counts nothing
-- (Slice 11.4).
SELECT sqlc.embed(w), m.role
FROM workspaces w
LEFT JOIN workspace_memberships m
       ON m.workspace_id = w.id AND m.user_id = @user_id AND m.removed_at IS NULL
WHERE w.id = @id
  AND w.deleted_at IS NULL;

-- name: GetWorkspaceByID :one
SELECT *
FROM workspaces
WHERE id = @id
  AND deleted_at IS NULL;

-- name: CountWorkspaceContents :one
-- A workspace's live vaults, and the secrets in those user_id can open
-- (ADR-044).
SELECT (SELECT count(*) FROM vaults v
        WHERE v.workspace_id = @id AND v.deleted_at IS NULL)::int AS vault_count,
       (SELECT count(*) FROM secrets s
        WHERE s.workspace_id = @id AND s.status <> 'trashed'
          -- Decided once per vault, not once per secret (Slice 11.4).
          AND s.vault_id = ANY(ARRAY(
              SELECT v.id FROM vaults v
              WHERE v.workspace_id = @id AND v.deleted_at IS NULL
                AND can_open_vault(v.id, @user_id))))::int AS secret_count;

-- name: RenameWorkspace :one
UPDATE workspaces
SET name = @name,
    updated_at = now()
WHERE id = @id
  AND owner_id = @owner_id
  AND deleted_at IS NULL
RETURNING *;

-- name: SetWorkspaceOwner :execrows
-- Ownership transfer (Slice 2.7): only from the current owner, of a live
-- workspace. Names are unique per owner, so this can hit
-- workspaces_owner_name_unique_idx when the new owner has one of that name.
UPDATE workspaces
SET owner_id = @new_owner_id,
    updated_at = now()
WHERE id = @id
  AND owner_id = @owner_id
  AND deleted_at IS NULL;

-- name: SoftDeleteWorkspace :execrows
UPDATE workspaces
SET deleted_at = now(),
    updated_at = now()
WHERE id = @id
  AND owner_id = @owner_id
  AND deleted_at IS NULL;

-- name: SetWorkspaceIPRanges :execrows
UPDATE workspaces
SET people_ip_ranges = @people,
    service_account_ip_ranges = @service_accounts,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL;

-- name: GetWorkspaceBySlug :one
SELECT *
FROM workspaces
WHERE slug = @slug
  AND deleted_at IS NULL;

-- name: LockWorkspace :one
-- GetWorkspaceByID, held until the transaction ends.
SELECT *
FROM workspaces
WHERE id = @id
  AND deleted_at IS NULL
FOR UPDATE;

-- name: ListDeletedWorkspaces :many
-- The workspaces this owner deleted since a time, last deleted first: the ones
-- they can still restore (ADR-085).
SELECT *
FROM workspaces
WHERE owner_id = @owner_id
  AND deleted_at > @since::timestamptz
ORDER BY deleted_at DESC, id;

-- name: RestoreWorkspace :one
UPDATE workspaces
SET deleted_at = NULL,
    updated_at = now()
WHERE id = @id
  AND owner_id = @owner_id
  AND deleted_at > @since::timestamptz
RETURNING *;

-- name: EndDeletedUsersAccess :exec
-- The memberships, grants and open invites, in a workspace being restored, of people whose
-- account was deleted meanwhile: deleting it ended only those in live
-- workspaces.
WITH gone AS (
    SELECT m.user_id
    FROM workspace_memberships m
    JOIN users u ON u.id = m.user_id AND u.deleted_at IS NOT NULL
    WHERE m.workspace_id = @workspace_id AND m.removed_at IS NULL
), grants AS (
    UPDATE vault_memberships AS g
    SET revoked_at = greatest(now(), g.created_at)
    WHERE g.workspace_id = @workspace_id AND g.revoked_at IS NULL
      AND g.user_id IN (SELECT user_id FROM gone)
), groups_left AS (
    DELETE FROM group_members gm
    USING groups gr
    WHERE gr.id = gm.group_id AND gr.workspace_id = @workspace_id
      AND gm.user_id IN (SELECT user_id FROM gone)
), invites AS (
    -- Nobody joins on the word of someone who is gone.
    UPDATE workspace_invites AS i
    SET revoked_at = now()
    WHERE i.workspace_id = @workspace_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL
      AND i.invited_by IN (SELECT user_id FROM gone)
)
UPDATE workspace_memberships AS m
SET removed_at = greatest(now(), m.joined_at)
WHERE m.workspace_id = @workspace_id AND m.removed_at IS NULL
  AND m.user_id IN (SELECT user_id FROM gone);
