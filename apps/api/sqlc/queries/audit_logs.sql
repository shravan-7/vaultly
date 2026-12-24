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

-- name: ListKnownSecrets :many
-- Every secret whose value one person has had (ADR-087): opened, written, or
-- shared, or in a vault they exported. known_at is the last time. It has
-- changed when every secret value in it was first used after that. Someone
-- can also mark it done. A trashed vault can come back, so its secrets stay.
WITH opened AS (
    SELECT a.resource_id AS secret_id, max(a.created_at) AS at
    FROM audit_logs a
    WHERE a.workspace_id = @workspace_id
      AND a.actor_id = @actor_id
      AND a.resource_type = 'secret'
      AND (a.action IN ('secret.viewed', 'secret.version_viewed')
           OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true'))
    GROUP BY a.resource_id
), wrote AS (
    SELECT sv.secret_id, max(sv.created_at) AS at
    FROM secret_versions sv
    WHERE sv.workspace_id = @workspace_id
      AND sv.created_by = @actor_id
      AND sv.restored_from_version_id IS NULL
    GROUP BY sv.secret_id
), shared AS (
    -- A link opens the version it was made from.
    SELECT (l.metadata->>'secretId')::uuid AS secret_id, max(l.created_at) AS at
    FROM audit_logs l
    WHERE l.workspace_id = @workspace_id
      AND l.actor_id = @actor_id
      AND l.action = 'share_link.created'
    GROUP BY 1
), exported AS (
    -- The file is built some time after it's asked for, with what's there then.
    SELECT x.resource_id AS vault_id, max(COALESCE(b.created_at, x.created_at)) AS at
    FROM audit_logs x
    LEFT JOIN audit_logs b ON b.workspace_id = x.workspace_id
        AND b.action = 'vault.export_built'
        AND b.resource_id = x.resource_id
        AND b.metadata->>'exportId' = x.metadata->>'exportId'
    WHERE x.workspace_id = @workspace_id
      AND x.actor_id = @actor_id
      AND x.action = 'vault.exported'
    GROUP BY x.resource_id
), done AS (
    SELECT d.resource_id AS secret_id, max(d.created_at) AS at
    FROM audit_logs d
    WHERE d.workspace_id = @workspace_id
      AND d.action = 'secret.marked_changed'
      AND (d.metadata->>'personId')::uuid = @actor_id
    GROUP BY d.resource_id
), known AS (
    SELECT s.id, s.vault_id, v.name AS vault_name, s.label, s.type, s.deleted_at, v.deleted_at AS vault_deleted_at, s.current_version_id, s.created_at,
           greatest(o.at, w.at, sh.at, CASE WHEN s.created_at <= e.at THEN e.at END)::timestamptz AS known_at
    FROM secrets s
    JOIN vaults v ON v.id = s.vault_id
    LEFT JOIN opened o ON o.secret_id = s.id
    LEFT JOIN wrote w ON w.secret_id = s.id
    LEFT JOIN shared sh ON sh.secret_id = s.id
    LEFT JOIN exported e ON e.vault_id = s.vault_id
    WHERE s.workspace_id = @workspace_id
      AND (o.at IS NOT NULL OR w.at IS NOT NULL OR sh.at IS NOT NULL OR s.created_at <= e.at)
), judged AS (
    SELECT k.*,
           (COALESCE(cv.values_since, k.created_at) > k.known_at)::bool AS changed,
           (d.at IS NOT NULL AND d.at > k.known_at)::bool AS marked_done
    FROM known k
    JOIN secret_versions cv ON cv.id = k.current_version_id
    LEFT JOIN done d ON d.secret_id = k.id
)
SELECT id, vault_id, vault_name, label, type, (deleted_at IS NOT NULL)::bool AS trashed,
       (vault_deleted_at IS NOT NULL)::bool AS vault_trashed, known_at, changed, marked_done,
       count(*) OVER () AS total,
       (count(*) FILTER (WHERE NOT changed AND NOT marked_done) OVER ())::bigint AS to_change
FROM judged
WHERE (sqlc.narg(only_secret)::uuid IS NULL OR id = sqlc.narg(only_secret)::uuid)
ORDER BY (changed OR marked_done), known_at DESC, id
LIMIT @page_limit OFFSET @page_offset;
