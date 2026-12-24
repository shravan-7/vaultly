-- Vault queries (Slice 1.3). Every query is scoped by workspace_id
-- (SECURITY.md §8, layer 1): a vault id from another workspace matches
-- nothing.

-- name: CreateVault :one
INSERT INTO vaults (workspace_id, name, description, color, created_by)
VALUES (@workspace_id, @name, @description, @color, @created_by)
RETURNING *;

-- name: ListVaultsByWorkspace :many
-- One page of live vaults, alphabetical or newest first, optionally filtered by a
-- case-insensitive substring of the name or description. total_count is the
-- whole filtered set's size, for pagination meta. Every vault is listed;
-- can_open and the user's grant expiry say what they may do with it, and the
-- service hides a locked vault's secret count (ADR-044).
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       can_open_vault(v.id, @user_id)::bool AS can_open,
       -- When the last of them ends; NULL when one doesn't.
       (SELECT CASE WHEN bool_and(g.expires_at IS NOT NULL) THEN max(g.expires_at) END FROM vault_memberships g
        WHERE g.vault_id = v.id AND g.user_id = @user_id AND g.revoked_at IS NULL
          AND (g.expires_at IS NULL OR g.expires_at > now()))::timestamptz AS access_expires_at,
       count(*) OVER () AS total_count
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND (@search::text = ''
       OR v.name ILIKE '%' || @search::text || '%'
       OR v.description ILIKE '%' || @search::text || '%')
ORDER BY CASE WHEN @newest_first::bool THEN v.created_at END DESC, lower(v.name), v.id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountVaultsByWorkspace :one
-- The filtered total when the requested page is past the end (the window
-- count above has no row to ride on then).
SELECT count(*)::int
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND (@search::text = ''
       OR v.name ILIKE '%' || @search::text || '%'
       OR v.description ILIKE '%' || @search::text || '%');

-- name: GetVaultByID :one
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       can_open_vault(v.id, @user_id)::bool AS can_open,
       -- When the last of them ends; NULL when one doesn't.
       (SELECT CASE WHEN bool_and(g.expires_at IS NOT NULL) THEN max(g.expires_at) END FROM vault_memberships g
        WHERE g.vault_id = v.id AND g.user_id = @user_id AND g.revoked_at IS NULL
          AND (g.expires_at IS NULL OR g.expires_at > now()))::timestamptz AS access_expires_at
FROM vaults v
WHERE v.id = @id
  AND v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL;

-- name: UpdateVault :one
-- Partial update: a NULL argument keeps the current value.
UPDATE vaults
SET name        = COALESCE(sqlc.narg(name), name),
    description = COALESCE(sqlc.narg(description), description),
    color       = COALESCE(sqlc.narg(color), color),
    updated_at  = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteVault :execrows
UPDATE vaults
SET deleted_at = now(),
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL;

-- name: ListDeletedVaults :many
-- The vaults in the workspace's trash, last deleted first (ADR-085).
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       count(*) OVER () AS total_count
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NOT NULL
ORDER BY v.deleted_at DESC, v.id
LIMIT @page_limit OFFSET @page_offset;

-- name: RestoreVault :execrows
UPDATE vaults
SET deleted_at = NULL,
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NOT NULL;
