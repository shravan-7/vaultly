-- Workspace memberships (Slice 2.3, ADR-041). Live memberships have
-- removed_at IS NULL; rows are never deleted.

-- name: AddWorkspaceMembership :one
INSERT INTO workspace_memberships (workspace_id, user_id, role, invited_by)
VALUES (@workspace_id, @user_id, @role, sqlc.narg(invited_by))
RETURNING *;

-- name: GetLiveWorkspaceMembership :one
SELECT *
FROM workspace_memberships
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND removed_at IS NULL;

-- name: ListWorkspaceMembers :many
-- The owner first, then by when they joined.
SELECT m.user_id, m.role, m.joined_at, u.email, u.full_name, u.avatar_url
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND (sqlc.narg(role)::workspace_role IS NULL OR m.role = sqlc.narg(role)::workspace_role)
ORDER BY (m.role = 'owner') DESC, m.joined_at, m.user_id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountWorkspaceMembers :one
SELECT count(*)::int
FROM workspace_memberships m
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND (sqlc.narg(role)::workspace_role IS NULL OR m.role = sqlc.narg(role)::workspace_role);
