-- Audit log queries (Slice 1.7). Insert and read only: there is no update or
-- delete query, and the table's triggers refuse them anyway (ADR-035).

-- name: InsertAuditLog :exec
-- actor_email is snapshotted from users at insert time, so the record
-- survives a later rename or deletion. With no actor it is actor_label
-- (e.g. "share link recipient"), or "system". A service account has no
-- real address (Slice 8.1): its name is kept, marked as one.
INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type,
                        resource_id, resource_label, ip_address, user_agent, metadata)
VALUES (@workspace_id, sqlc.narg(actor_id),
        CASE WHEN sqlc.narg(actor_id)::uuid IS NULL THEN COALESCE(sqlc.narg(actor_label)::text, 'system')
             ELSE (SELECT CASE WHEN u.kind = 'service' THEN u.full_name || ' (service account)' ELSE u.email::text END
                   FROM users u WHERE u.id = sqlc.narg(actor_id)::uuid) END,
        @action, @resource_type, sqlc.narg(resource_id), sqlc.narg(resource_label),
        sqlc.narg(ip_address)::inet, sqlc.narg(user_agent), @metadata);

-- name: ListAuditLogs :many
-- One page, newest first. The cursor is the (created_at, id) of the last row
-- of the previous page (keyset pagination: no OFFSET, stable under inserts).
SELECT id, workspace_id, actor_id, actor_email, action, resource_type, resource_id,
       resource_label, COALESCE(host(ip_address), '')::text AS ip_address, user_agent, metadata, created_at
FROM audit_logs
WHERE workspace_id = @workspace_id
  AND (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(resource_id)::uuid IS NULL OR resource_id = sqlc.narg(resource_id)::uuid)
  -- 'vault_access' is the grant events (vault.access_*), recorded on the
  -- vault (Slice 3.4).
  AND (sqlc.narg(resource_type)::text IS NULL OR resource_type = sqlc.narg(resource_type)::text
       OR (sqlc.narg(resource_type)::text = 'vault_access' AND action LIKE 'vault.access\_%'))
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action)::text)
  -- An event about a vault: the vault itself, or one naming it in metadata
  -- (secrets, share links, access requests).
  AND (sqlc.narg(vault_id)::uuid IS NULL
       OR (resource_type = 'vault' AND resource_id = sqlc.narg(vault_id)::uuid)
       OR metadata->>'vaultId' = sqlc.narg(vault_id)::text)
  -- An event about a person: their membership, or a grant or request naming
  -- them as userId.
  AND (sqlc.narg(subject_id)::uuid IS NULL
       OR (resource_type = 'member' AND resource_id = sqlc.narg(subject_id)::uuid)
       OR metadata->>'userId' = sqlc.narg(subject_id)::text)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR created_at >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR created_at < sqlc.narg(to_time)::timestamptz)
  AND (sqlc.narg(cursor_time)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;

-- name: ListAuditActors :many
-- Who appears in a workspace's log, for the actor filter.
SELECT DISTINCT ON (actor_id) actor_id, actor_email
FROM audit_logs
WHERE workspace_id = @workspace_id
  AND actor_id IS NOT NULL
ORDER BY actor_id, created_at DESC;
