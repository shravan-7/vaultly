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

-- name: ShareLockLiveVaultGrants :many
-- Holds the person's live grants (their own, and through groups) steady while a share link into its vault is created, so
-- a concurrent revoke waits and then revokes the new link too.
SELECT id
FROM vault_memberships
WHERE vault_id = @vault_id
  AND user_id = @user_id
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > now())
FOR SHARE;

-- name: LockUnrevokedVaultGrant :one
-- The person's own unrevoked grant for the vault (live or past its expiry),
-- locked for a grant or revoke. Not one through a group: the group ends that.
SELECT *
FROM vault_memberships
WHERE vault_id = @vault_id
  AND user_id = @user_id
  AND group_id IS NULL
  AND revoked_at IS NULL
FOR UPDATE;

-- name: CreateVaultGrant :one
INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by, expires_at, access_request_id)
VALUES (@workspace_id, @vault_id, @user_id, @granted_by, sqlc.narg(expires_at), sqlc.narg(access_request_id))
RETURNING *;

-- name: RevokeVaultGrant :execrows
-- The end is never before the start: this transaction may have begun before the
-- one that made the row, and waited for it.
UPDATE vault_memberships
SET revoked_at = greatest(now(), created_at)
WHERE id = @id
  AND revoked_at IS NULL;

-- name: RevokeVaultGrantsForUser :execrows
-- Every unrevoked grant a person holds in a workspace, when they stop being
-- a member (Slice 2.6).
UPDATE vault_memberships
SET revoked_at = greatest(now(), created_at)
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND revoked_at IS NULL;

-- name: ListLiveVaultGrants :many
-- Who holds a live grant for a vault, with who granted it, soonest expiry
-- last (permanent grants first), then by name.
SELECT g.id, g.user_id, g.granted_by, g.expires_at, g.created_at,
       u.email, u.full_name, u.avatar_url, m.role,
       (CASE WHEN gb.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(gb.email, '') END)::text AS granted_by_email,
       g.group_id, gr.name AS group_name
FROM vault_memberships g
LEFT JOIN groups gr ON gr.id = g.group_id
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

-- name: SetVaultGrantExpiry :one
-- Extends or shortens a live grant (Slice 3.3). The warning is re-armed, so
-- the new end is warned of too.
UPDATE vault_memberships
SET expires_at = sqlc.narg(expires_at),
    warned_at = NULL
WHERE id = @id
  AND revoked_at IS NULL
RETURNING *;

-- name: LockDueVaultGrants :many
-- The expiry job (Slice 3.3): a batch of unrevoked grants past their expiry,
-- locked. SKIP LOCKED lets two workers split the work, never share a grant,
-- and steps around a grant an admin is changing right now (the next run
-- sees the outcome). notify is false when the vault or workspace is gone:
-- the grant still ends, but there is nothing to tell anyone about. Nor is
-- there when another grant (through a group) still opens the vault.
SELECT g.id, g.workspace_id, g.vault_id, g.user_id, g.granted_by, g.expires_at,
       g.access_request_id, g.created_at,
       v.name AS vault_name, w.name AS workspace_name, u.email,
       (v.deleted_at IS NULL AND w.deleted_at IS NULL AND NOT EXISTS (
          SELECT 1 FROM vault_memberships o
          WHERE o.vault_id = g.vault_id AND o.user_id = g.user_id AND o.id <> g.id
            AND o.revoked_at IS NULL AND (o.expires_at IS NULL OR o.expires_at > now())))::bool AS notify
FROM vault_memberships g
JOIN vaults v ON v.id = g.vault_id
JOIN workspaces w ON w.id = g.workspace_id
JOIN users u ON u.id = g.user_id
WHERE g.revoked_at IS NULL
  AND g.expires_at <= now()
ORDER BY g.expires_at, g.id
LIMIT @batch_size
FOR UPDATE OF g SKIP LOCKED;

-- name: ClaimVaultGrantWarnings :many
-- The expiry job's warning (Slice 3.3): live grants ending within the hour,
-- not yet warned of, are marked warned and returned, so each is warned of
-- once. A grant that never ran longer than an hour isn't warned of: it was
-- short on purpose. Only live members of live vaults and workspaces.
WITH due AS (
    SELECT g.id
    FROM vault_memberships g
    JOIN vaults v ON v.id = g.vault_id AND v.deleted_at IS NULL
    JOIN workspaces w ON w.id = g.workspace_id AND w.deleted_at IS NULL
    JOIN workspace_memberships m
      ON m.workspace_id = g.workspace_id
     AND m.user_id = g.user_id
     AND m.removed_at IS NULL
    WHERE g.revoked_at IS NULL
      AND g.warned_at IS NULL
      AND g.expires_at > now()
      AND g.expires_at <= now() + interval '1 hour'
      AND g.expires_at - g.created_at > interval '1 hour'
      -- Unless another grant, through a group, goes on after it.
      AND NOT EXISTS (
          SELECT 1 FROM vault_memberships o
          WHERE o.vault_id = g.vault_id AND o.user_id = g.user_id AND o.id <> g.id
            AND o.revoked_at IS NULL AND (o.expires_at IS NULL OR o.expires_at > g.expires_at))
    ORDER BY g.expires_at, g.id
    LIMIT @batch_size
    FOR UPDATE OF g SKIP LOCKED
)
UPDATE vault_memberships g
SET warned_at = now()
FROM due, vaults v, workspaces w, users u
WHERE g.id = due.id
  AND v.id = g.vault_id
  AND w.id = g.workspace_id
  AND u.id = g.user_id
RETURNING g.id, g.workspace_id, g.vault_id, g.user_id, g.granted_by, g.expires_at,
          g.access_request_id, g.created_at,
          v.name AS vault_name, w.name AS workspace_name, u.email;

-- name: LockVaultGrantsForUser :many
-- Every unrevoked grant a person holds in a workspace, locked before their
-- share links are touched (removal, leaving, a role change), so those paths
-- take grants before links, like the expiry job (ADR-046 §3).
SELECT id
FROM vault_memberships
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND revoked_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: ListWorkspaceVaultGrants :many
-- The access overview (Slice 3.4): live grants of live members to live
-- vaults, by vault then person, or the other way around with by_person. Optional filters: one vault, one person,
-- and grants ending before expiring_before.
SELECT g.id, g.vault_id, v.name AS vault_name, g.user_id, u.email, u.full_name, u.avatar_url, m.role,
       g.granted_by, (CASE WHEN gb.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(gb.email, '') END)::text AS granted_by_email, g.created_at, g.expires_at,
       g.access_request_id, g.group_id, gr.name AS group_name
FROM vault_memberships g
LEFT JOIN groups gr ON gr.id = g.group_id
JOIN vaults v ON v.id = g.vault_id AND v.deleted_at IS NULL
JOIN users u ON u.id = g.user_id
JOIN workspace_memberships m
  ON m.workspace_id = g.workspace_id
 AND m.user_id = g.user_id
 AND m.removed_at IS NULL
LEFT JOIN users gb ON gb.id = g.granted_by
WHERE g.workspace_id = @workspace_id
  AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > now())
  AND (sqlc.narg(vault_id)::uuid IS NULL OR g.vault_id = sqlc.narg(vault_id)::uuid)
  AND (sqlc.narg(user_id)::uuid IS NULL OR g.user_id = sqlc.narg(user_id)::uuid)
  AND (sqlc.narg(expiring_before)::timestamptz IS NULL
       OR (g.expires_at IS NOT NULL AND g.expires_at <= sqlc.narg(expiring_before)::timestamptz))
ORDER BY CASE WHEN @by_person::bool THEN lower(COALESCE(NULLIF(u.full_name, ''), u.email)) ELSE lower(v.name) END,
         CASE WHEN @by_person::bool THEN u.id ELSE v.id END,
         lower(v.name), v.id, lower(u.full_name), u.email, g.id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountWorkspaceVaultGrants :one
-- The overview's total under the same filters.
SELECT count(*)::int
FROM vault_memberships g
JOIN vaults v ON v.id = g.vault_id AND v.deleted_at IS NULL
JOIN workspace_memberships m
  ON m.workspace_id = g.workspace_id
 AND m.user_id = g.user_id
 AND m.removed_at IS NULL
WHERE g.workspace_id = @workspace_id
  AND g.revoked_at IS NULL
  AND (g.expires_at IS NULL OR g.expires_at > now())
  AND (sqlc.narg(vault_id)::uuid IS NULL OR g.vault_id = sqlc.narg(vault_id)::uuid)
  AND (sqlc.narg(user_id)::uuid IS NULL OR g.user_id = sqlc.narg(user_id)::uuid)
  AND (sqlc.narg(expiring_before)::timestamptz IS NULL
       OR (g.expires_at IS NOT NULL AND g.expires_at <= sqlc.narg(expiring_before)::timestamptz));
