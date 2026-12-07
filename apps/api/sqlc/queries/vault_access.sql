-- Vault access grants (Slice 3.1, ADR-044). Whether someone can open a vault
-- is the can_open_vault() function (migration 000020): live owner or admin,
-- or a live grant. A grant is live while unrevoked and unexpired.

-- name: GetVaultAccess :one
-- Whether a live vault exists in the workspace (no row: 404) and whether
-- the user can open it.
SELECT can_open_vault(v.id, @user_id)::bool AS can_open
FROM vaults v
WHERE v.id = @vault_id
  AND v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL;

-- name: ShareLockLiveVaultGrant :one
-- Holds a live grant steady while a share link into its vault is created, so
-- a concurrent revoke waits and then revokes the new link too.
SELECT id
FROM vault_memberships
WHERE vault_id = @vault_id
  AND user_id = @user_id
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > now())
FOR SHARE;

-- name: LockUnrevokedVaultGrant :one
-- The person's unrevoked grant for the vault (live or past its expiry),
-- locked for a grant or revoke.
SELECT *
FROM vault_memberships
WHERE vault_id = @vault_id
  AND user_id = @user_id
  AND revoked_at IS NULL
FOR UPDATE;

-- name: CreateVaultGrant :one
INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by, expires_at, access_request_id)
VALUES (@workspace_id, @vault_id, @user_id, @granted_by, sqlc.narg(expires_at), sqlc.narg(access_request_id))
RETURNING *;

-- name: RevokeVaultGrant :execrows
UPDATE vault_memberships
SET revoked_at = now()
WHERE id = @id
  AND revoked_at IS NULL;

-- name: RevokeVaultGrantsForUser :execrows
-- Every unrevoked grant a person holds in a workspace, when they stop being
-- a member (Slice 2.6).
UPDATE vault_memberships
SET revoked_at = now()
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND revoked_at IS NULL;

-- name: ListLiveVaultGrants :many
-- Who holds a live grant for a vault, with who granted it, soonest expiry
-- last (permanent grants first), then by name.
SELECT g.id, g.user_id, g.granted_by, g.expires_at, g.created_at,
       u.email, u.full_name, u.avatar_url, m.role,
       COALESCE(gb.email, '')::text AS granted_by_email
FROM vault_memberships g
JOIN users u ON u.id = g.user_id
JOIN workspace_memberships m
  ON m.workspace_id = g.workspace_id
 AND m.user_id = g.user_id
 AND m.removed_at IS NULL
LEFT JOIN users gb ON gb.id = g.granted_by
WHERE g.vault_id = @vault_id
  AND g.workspace_id = @workspace_id
  AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > now())
ORDER BY g.expires_at NULLS FIRST, lower(u.full_name), u.email;

-- name: ListFullAccessMembers :many
-- The workspace's live owner and admins, who open every vault: the owner
-- first, then by name.
SELECT m.user_id, m.role, m.joined_at, u.email, u.full_name, u.avatar_url
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND m.role IN ('owner', 'admin')
ORDER BY (m.role = 'owner') DESC, lower(u.full_name), u.email;
