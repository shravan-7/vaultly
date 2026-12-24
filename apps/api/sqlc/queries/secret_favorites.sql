-- Favorites and what someone opened last (ADR-091): only secrets in vaults
-- they can open now, and not in the trash.

-- name: AddSecretFavorite :one
WITH target AS (
    SELECT s.id
    FROM secrets s
    JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
    WHERE s.id = @secret_id
      AND s.workspace_id = @workspace_id
      AND s.status <> 'trashed'
      AND can_open_vault(s.vault_id, @user_id)
), added AS (
    INSERT INTO secret_favorites (workspace_id, user_id, secret_id)
    SELECT @workspace_id, @user_id, target.id
    FROM target
    WHERE (SELECT count(*) FROM secret_favorites c
           WHERE c.workspace_id = @workspace_id AND c.user_id = @user_id) < @max_favorites::int
    ON CONFLICT DO NOTHING
    RETURNING secret_id
)
SELECT EXISTS (SELECT 1 FROM target)::bool AS found,
       (EXISTS (SELECT 1 FROM added)
        OR EXISTS (SELECT 1 FROM secret_favorites f
                   WHERE f.user_id = @user_id AND f.secret_id = @secret_id))::bool AS kept;

-- name: RemoveSecretFavorite :exec
DELETE FROM secret_favorites
WHERE workspace_id = @workspace_id AND user_id = @user_id AND secret_id = @secret_id;

-- name: DeleteUserSecretFavorites :execrows
DELETE FROM secret_favorites
WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: ListFavoriteSecrets :many
SELECT s.id, s.vault_id, s.type, s.label, v.name AS vault_name
FROM secret_favorites f
JOIN secrets s ON s.id = f.secret_id AND s.status <> 'trashed'
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE f.workspace_id = @workspace_id
  AND f.user_id = @user_id
  AND can_open_vault(s.vault_id, @user_id)
ORDER BY lower(s.label), s.id;

-- name: ListRecentSecrets :many
-- Among their last 200 openings, each secret once, the latest first.
WITH opened AS (
    SELECT a.resource_id, a.created_at
    FROM audit_logs a
    WHERE a.workspace_id = @workspace_id
      AND a.actor_id = @user_id
      AND a.action = 'secret.viewed'
    ORDER BY a.created_at DESC
    LIMIT 200
), latest AS (
    SELECT resource_id, max(created_at)::timestamptz AS opened_at
    FROM opened
    GROUP BY resource_id
)
SELECT s.id, s.vault_id, s.type, s.label, v.name AS vault_name
FROM latest l
JOIN secrets s ON s.id = l.resource_id AND s.workspace_id = @workspace_id AND s.status <> 'trashed'
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE can_open_vault(s.vault_id, @user_id)
ORDER BY l.opened_at DESC, s.id
LIMIT @page_limit;
