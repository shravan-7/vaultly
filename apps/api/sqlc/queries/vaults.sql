-- Vault queries (Slice 1.3). Every query is scoped by workspace_id
-- (SECURITY.md §8, layer 1): a vault id from another workspace matches
-- nothing.

-- name: CreateVault :one
INSERT INTO vaults (workspace_id, name, description, color, created_by)
VALUES (@workspace_id, @name, @description, @color, @created_by)
RETURNING *;

-- name: ListVaultsByWorkspace :many
-- One page of live vaults, alphabetical, optionally filtered by a
-- case-insensitive substring of the name or description. total_count is the
-- whole filtered set's size, for pagination meta.
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       count(*) OVER () AS total_count
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND (@search::text = ''
       OR v.name ILIKE '%' || @search::text || '%'
       OR v.description ILIKE '%' || @search::text || '%')
ORDER BY lower(v.name), v.id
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
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count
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
