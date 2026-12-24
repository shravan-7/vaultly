-- Groups (ADR-090). A group's access is each person's own grant with its
-- group_id. Locks go member, group, group_members, grants, share links.

-- name: CreateGroup :one
INSERT INTO groups (workspace_id, name, created_by)
SELECT @workspace_id, @name, @created_by
WHERE (SELECT count(*) FROM groups WHERE workspace_id = @workspace_id AND deleted_at IS NULL) < @max_groups::int
RETURNING *;

-- name: ListGroups :many
SELECT g.id, g.name, g.created_at,
       (SELECT count(*) FROM group_members m WHERE m.group_id = g.id)::int AS member_count,
       (SELECT count(*) FROM group_vaults gv JOIN vaults v ON v.id = gv.vault_id AND v.deleted_at IS NULL
        WHERE gv.group_id = g.id)::int AS vault_count
FROM groups g
WHERE g.workspace_id = @workspace_id
  AND g.deleted_at IS NULL
ORDER BY lower(g.name);

-- name: GetGroup :one
SELECT * FROM groups
WHERE id = @id AND workspace_id = @workspace_id AND deleted_at IS NULL;

-- name: LockGroup :one
SELECT * FROM groups
WHERE id = @id AND workspace_id = @workspace_id AND deleted_at IS NULL
FOR UPDATE;

-- name: RenameGroup :exec
UPDATE groups SET name = @name WHERE id = @id;

-- name: DeleteGroup :exec
UPDATE groups SET deleted_at = now() WHERE id = @id;

-- name: ListGroupMembers :many
SELECT gm.user_id, gm.created_at, u.email, u.full_name, u.avatar_url, m.role
FROM group_members gm
JOIN groups g ON g.id = gm.group_id
JOIN users u ON u.id = gm.user_id
JOIN workspace_memberships m
  ON m.workspace_id = g.workspace_id AND m.user_id = gm.user_id AND m.removed_at IS NULL
WHERE gm.group_id = @group_id
ORDER BY lower(u.full_name), u.email;

-- name: ListGroupVaults :many
SELECT gv.vault_id, gv.created_at, v.name, v.color
FROM group_vaults gv
JOIN vaults v ON v.id = gv.vault_id AND v.deleted_at IS NULL
WHERE gv.group_id = @group_id
ORDER BY lower(v.name), v.id;

-- name: LockGroupMembers :many
-- Holds everyone in the group there: someone being removed from the workspace
-- waits, or is gone from here already.
SELECT user_id FROM group_members
WHERE group_id = @group_id
ORDER BY user_id
FOR UPDATE;

-- name: AddGroupMember :execrows
INSERT INTO group_members (group_id, user_id, added_by)
VALUES (@group_id, @user_id, @added_by)
ON CONFLICT DO NOTHING;

-- name: RemoveGroupMember :execrows
DELETE FROM group_members WHERE group_id = @group_id AND user_id = @user_id;

-- name: ClearGroup :exec
WITH vaults AS (DELETE FROM group_vaults gv WHERE gv.group_id = @group_id)
DELETE FROM group_members gm WHERE gm.group_id = @group_id;

-- name: AddGroupVault :execrows
INSERT INTO group_vaults (group_id, vault_id, added_by)
VALUES (@group_id, @vault_id, @added_by)
ON CONFLICT DO NOTHING;

-- name: RemoveGroupVault :execrows
DELETE FROM group_vaults WHERE group_id = @group_id AND vault_id = @vault_id;

-- name: CreateGroupGrants :execrows
-- The grants the group gives and doesn't yet: to everyone in it or to one, for
-- all its vaults or one. Vaults in the trash too, for when they're restored.
INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by, group_id)
SELECT g.workspace_id, gv.vault_id, gm.user_id, @granted_by, g.id
FROM groups g
JOIN group_vaults gv ON gv.group_id = g.id
JOIN group_members gm ON gm.group_id = g.id
WHERE g.id = @group_id
  AND (sqlc.narg(user_id)::uuid IS NULL OR gm.user_id = sqlc.narg(user_id)::uuid)
  AND (sqlc.narg(vault_id)::uuid IS NULL OR gv.vault_id = sqlc.narg(vault_id)::uuid)
ON CONFLICT DO NOTHING;

-- name: RevokeGroupGrants :execrows
UPDATE vault_memberships
SET revoked_at = greatest(now(), created_at)
WHERE group_id = @group_id
  AND revoked_at IS NULL
  AND (sqlc.narg(user_id)::uuid IS NULL OR user_id = sqlc.narg(user_id)::uuid)
  AND (sqlc.narg(vault_id)::uuid IS NULL OR vault_id = sqlc.narg(vault_id)::uuid);

-- name: LockGroupMembershipsForUser :many
-- Before the person's grants: adding a vault to one of these groups gives them
-- one, so it has to have finished, or wait.
SELECT gm.group_id
FROM group_members gm
JOIN groups g ON g.id = gm.group_id
WHERE g.workspace_id = @workspace_id AND gm.user_id = @user_id
ORDER BY gm.group_id
FOR UPDATE OF gm;

-- name: LeaveGroups :exec
DELETE FROM group_members gm
USING groups g
WHERE g.id = gm.group_id AND g.workspace_id = @workspace_id AND gm.user_id = @user_id;
