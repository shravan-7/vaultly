-- Saved filter queries (Slice 5.5). Every query is scoped by workspace and
-- owner: a filter is private to the person who made it.

-- name: LockSavedFilters :exec
-- Serialises a person's writes in a workspace, so the limit holds when two
-- creates race. Released at commit.
SELECT pg_advisory_xact_lock(hashtextextended(@workspace_id::text || ':' || @user_id::text, 0));

-- name: CountSavedFilters :one
SELECT count(*)::int FROM saved_filters
WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: ListSavedFilters :many
-- One place's filters: a vault's, or (vault_id NULL) workspace search's.
SELECT * FROM saved_filters
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND vault_id IS NOT DISTINCT FROM sqlc.narg(vault_id)::uuid
ORDER BY lower(name), id;

-- name: GetSavedFilter :one
SELECT * FROM saved_filters
WHERE id = @id AND workspace_id = @workspace_id AND user_id = @user_id;

-- name: CreateSavedFilter :one
INSERT INTO saved_filters (workspace_id, user_id, vault_id, name, filters)
VALUES (@workspace_id, @user_id, sqlc.narg(vault_id), @name, @filters)
RETURNING *;

-- name: UpdateSavedFilter :one
UPDATE saved_filters
SET name       = COALESCE(sqlc.narg(name), name),
    filters    = COALESCE(sqlc.narg(filters)::jsonb, filters),
    updated_at = now()
WHERE id = @id AND workspace_id = @workspace_id AND user_id = @user_id
RETURNING *;

-- name: DeleteSavedFilter :execrows
DELETE FROM saved_filters
WHERE id = @id AND workspace_id = @workspace_id AND user_id = @user_id;

-- name: DeleteUserSavedFilters :execrows
-- A person leaving or removed from a workspace takes their filters with them.
DELETE FROM saved_filters
WHERE workspace_id = @workspace_id AND user_id = @user_id;
