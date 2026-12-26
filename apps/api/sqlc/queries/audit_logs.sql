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
  -- (secrets, share links, access requests). audit_logs_about_vault_idx has
  -- this expression, and audit_logs_about_person_idx the next.
  AND (sqlc.narg(vault_id)::uuid IS NULL
       OR CASE WHEN resource_type = 'vault' THEN resource_id::text ELSE metadata->>'vaultId' END = sqlc.narg(vault_id)::uuid::text)
  -- An event about a person: their membership, or a grant or request naming
  -- them as userId.
  AND (sqlc.narg(subject_id)::uuid IS NULL
       OR CASE WHEN resource_type = 'member' THEN resource_id::text ELSE metadata->>'userId' END = sqlc.narg(subject_id)::uuid::text)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR created_at >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR created_at < sqlc.narg(to_time)::timestamptz)
  AND (sqlc.narg(cursor_time)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(cursor_time)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;

-- name: ListAuditActors :many
-- Who appears in a workspace's log, for the actor filter, each with their
-- newest entry's email. It steps from one person to the next in
-- audit_logs_actor_time_idx: DISTINCT would read every entry.
WITH RECURSIVE actors AS (
    (SELECT a.actor_id, a.actor_email
     FROM audit_logs a
     WHERE a.workspace_id = @workspace_id AND a.actor_id IS NOT NULL
     ORDER BY a.actor_id, a.created_at DESC
     LIMIT 1)
    UNION ALL
    SELECT n.actor_id, n.actor_email
    FROM actors p
    CROSS JOIN LATERAL (
        SELECT l.actor_id, l.actor_email
        FROM audit_logs l
        WHERE l.workspace_id = @workspace_id AND l.actor_id > p.actor_id
        ORDER BY l.actor_id, l.created_at DESC
        LIMIT 1
    ) n
)
SELECT actor_id, actor_email FROM actors;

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
      AND (a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied')
           OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true')
           -- What they wrote too: the versions go when a secret is purged, and
           -- its copies stay.
           OR a.action = 'secret.created'
           OR (a.action = 'secret.updated' AND a.metadata->>'valuesChanged' = 'true'))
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
), exports AS (
    -- The file is built some time after it's asked for, with what's there then.
    SELECT x.resource_id AS vault_id, x.created_at AS asked_at, COALESCE(b.created_at, x.created_at) AS built_at
    FROM audit_logs x
    LEFT JOIN audit_logs b ON b.workspace_id = x.workspace_id
        AND b.action = 'vault.export_built'
        AND b.resource_id = x.resource_id
        AND b.metadata->>'exportId' = x.metadata->>'exportId'
    WHERE x.workspace_id = @workspace_id
      AND x.actor_id = @actor_id
      AND x.action = 'vault.exported'
), exported AS (
    -- What was in the vault then: a secret moved since was where its first
    -- move after that took it from.
    SELECT xs.id AS secret_id, max(e.built_at) AS at
    FROM exports e
    CROSS JOIN LATERAL (VALUES (e.asked_at), (e.built_at)) AS w(at)
    JOIN secrets xs ON xs.workspace_id = @workspace_id AND xs.created_at <= w.at
    WHERE e.vault_id = COALESCE((
        SELECT (mv.metadata->>'fromVaultId')::uuid
        FROM audit_logs mv
        WHERE mv.workspace_id = @workspace_id
          AND mv.resource_type = 'secret'
          AND mv.resource_id = xs.id
          AND mv.action = 'secret.moved'
          AND mv.created_at > w.at
        ORDER BY mv.created_at
        LIMIT 1), xs.vault_id)
    GROUP BY xs.id
), exported_purged AS (
    -- One deleted for good since may have left copies. Anything on record of
    -- it in that vault counts: it may have been there.
    SELECT ev.resource_id AS secret_id, max(e.built_at) AS at
    FROM exports e
    JOIN audit_logs ev ON ev.workspace_id = @workspace_id
        AND ev.resource_type = 'secret'
        AND (ev.metadata->>'vaultId' = e.vault_id::text OR ev.metadata->>'fromVaultId' = e.vault_id::text)
    WHERE NOT EXISTS (SELECT 1 FROM secrets gone WHERE gone.id = ev.resource_id)
    GROUP BY ev.resource_id
), wrote_copied AS (
    -- Who wrote a value that was then copied, should its version be purged.
    SELECT cp.resource_id AS secret_id, max(cp.created_at) AS at
    FROM audit_logs cp
    WHERE cp.workspace_id = @workspace_id
      AND cp.action = 'secret.copied'
      AND (cp.metadata->>'valueBy')::uuid = @actor_id
    GROUP BY cp.resource_id
), had AS (
    SELECT secret_id, at FROM opened
    UNION ALL SELECT secret_id, at FROM wrote
    UNION ALL SELECT secret_id, at FROM shared
    UNION ALL SELECT secret_id, at FROM exported
    UNION ALL SELECT secret_id, at FROM exported_purged
    UNION ALL SELECT secret_id, at FROM wrote_copied
), origins AS (
    -- A copy starts with its original's value (ADR-088).
    SELECT COALESCE(hs.origin_id, CASE WHEN hs.id IS NULL THEN (
               SELECT (cr.metadata->>'originId')::uuid
               FROM audit_logs cr
               WHERE cr.workspace_id = @workspace_id
                 AND cr.resource_type = 'secret'
                 AND cr.resource_id = had.secret_id
                 AND cr.action = 'secret.created'
               LIMIT 1) END, had.secret_id)::uuid AS origin_id, max(had.at) AS at
    FROM had
    LEFT JOIN secrets hs ON hs.id = had.secret_id
    GROUP BY 1
), done AS (
    SELECT d.resource_id AS secret_id, max(d.created_at) AS at
    FROM audit_logs d
    WHERE d.workspace_id = @workspace_id
      AND d.action = 'secret.marked_changed'
      AND (d.metadata->>'personId')::uuid = @actor_id
    GROUP BY d.resource_id
), known AS (
    SELECT s.id, s.vault_id, v.name AS vault_name, s.label, s.type, s.deleted_at, v.deleted_at AS vault_deleted_at, s.current_version_id, s.created_at,
           org.at::timestamptz AS known_at
    FROM origins org
    JOIN secrets s ON s.workspace_id = @workspace_id AND COALESCE(s.origin_id, s.id) = org.origin_id
    JOIN vaults v ON v.id = s.vault_id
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
