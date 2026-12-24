-- Workspace memberships (Slice 2.3, ADR-041). Live memberships have
-- removed_at IS NULL; rows are never deleted.

-- name: AddWorkspaceMembership :one
-- Only into a live workspace, holding it (FOR SHARE) until the transaction
-- ends: deleting the owner's account locks it FOR UPDATE, so nobody joins
-- between that deletion's "nobody else is here" check and its delete
-- (Slice 7.2). No row: the workspace is gone.
INSERT INTO workspace_memberships (workspace_id, user_id, role, invited_by)
SELECT w.id, @user_id, @role, sqlc.narg(invited_by)
FROM workspaces w
WHERE w.id = @workspace_id
  AND w.deleted_at IS NULL
FOR SHARE OF w
RETURNING *;

-- name: GetLiveWorkspaceMembership :one
SELECT *
FROM workspace_memberships
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND removed_at IS NULL;

-- name: ListWorkspaceMembers :many
-- The people, owner first, then by when they joined. Service accounts have
-- their own list (Slice 8.1).
SELECT m.user_id, m.role, m.joined_at, u.email, u.full_name, u.avatar_url,
       (u.totp_enabled OR u.email_otp_enabled OR u.passkeys_enabled) AS two_factor_enabled, u.kind
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND u.kind = 'person'
  AND (sqlc.narg(role)::workspace_role IS NULL OR m.role = sqlc.narg(role)::workspace_role)
ORDER BY (m.role = 'owner') DESC, m.joined_at, m.user_id
LIMIT @page_limit OFFSET @page_offset;

-- name: DescribeWorkspaceMembers :many
-- When each of these people last did something in the workspace, by its audit
-- log, and the groups they're in. For those who manage members: what someone
-- does in their other workspaces isn't in it.
SELECT p.user_id::uuid AS user_id,
       (SELECT max(a.created_at) FROM audit_logs a
        WHERE a.workspace_id = @workspace_id AND a.actor_id = p.user_id)::timestamptz AS last_active_at,
       ARRAY(SELECT g.name FROM group_members gm
             JOIN groups g ON g.id = gm.group_id
             WHERE gm.user_id = p.user_id AND g.workspace_id = @workspace_id AND g.deleted_at IS NULL
             ORDER BY lower(g.name))::text[] AS group_names
FROM unnest(@user_ids::uuid[]) AS p(user_id);

-- name: CountWorkspaceMembers :one
SELECT count(*)::int
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND u.kind = 'person'
  AND (sqlc.narg(role)::workspace_role IS NULL OR m.role = sqlc.narg(role)::workspace_role);

-- name: LockLiveWorkspaceMember :one
-- A live membership with its person's details, locked until the transaction
-- ends, so role changes, removals and transfers (Slices 2.6, 2.7) decide on
-- roles nobody else is changing at the same time.
SELECT m.user_id, m.role, m.joined_at, u.email, u.full_name, u.avatar_url,
       (u.totp_enabled OR u.email_otp_enabled OR u.passkeys_enabled) AS two_factor_enabled, u.kind
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.user_id = @user_id
  AND m.removed_at IS NULL
FOR UPDATE OF m;

-- name: ShareLockLiveWorkspaceMembership :one
-- Holds a live membership in place (a share lock) for the rest of the
-- transaction: removing it waits until then. Creating a share link takes it,
-- so a link is never made by someone whose removal has committed, and one
-- made just before a removal is seen, and revoked, by it (Slice 2.6).
SELECT id
FROM workspace_memberships
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND removed_at IS NULL
FOR SHARE;

-- name: SetWorkspaceMembershipRole :execrows
UPDATE workspace_memberships
SET role = @role
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND removed_at IS NULL;

-- name: RemoveWorkspaceMembership :execrows
-- Ends a live membership. The row stays; rejoining is a new row.
UPDATE workspace_memberships
SET removed_at = greatest(now(), joined_at)
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND removed_at IS NULL;

-- name: HoldsManagerRole :one
-- Whether the user is an owner or admin of any live workspace: they must
-- keep a second factor (Slice 4.5, ADR-052).
SELECT EXISTS (
    SELECT 1
    FROM workspace_memberships m
    JOIN workspaces w ON w.id = m.workspace_id
    WHERE m.user_id = @user_id
      AND m.removed_at IS NULL
      AND w.deleted_at IS NULL
      AND m.role IN ('owner', 'admin')
)::bool;
