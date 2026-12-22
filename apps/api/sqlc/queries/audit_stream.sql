-- Audit streaming and retention (Slice 10.4, ADR-076).

-- name: SetAuditStream :one
-- Whether that changed anything.
SELECT set_audit_stream(sqlc.arg(turn_on)::boolean)::boolean AS changed;

-- name: AuditStreamBacklog :one
-- When the oldest entry still to be sent was made; now without one.
SELECT COALESCE((
    SELECT COALESCE(a.created_at, i.created_at)
    FROM audit_stream_queue q
    LEFT JOIN audit_logs a ON a.id = q.audit_log_id
    LEFT JOIN instance_audit_logs i ON i.id = q.instance_log_id
    ORDER BY q.id
    LIMIT 1
), now())::timestamptz AS oldest;

-- name: TryLockAuditStream :one
-- One worker streams at a time, so entries leave in order. Held until the
-- transaction ends.
SELECT pg_try_advisory_xact_lock(hashtextextended('vaultly:audit-stream', 0));

-- name: ListAuditStream :many
-- The next entries to send, oldest first: a workspace's (from audit_logs)
-- or the instance's.
SELECT q.id AS queue_id, (q.instance_log_id IS NOT NULL)::bool AS instance,
       COALESCE(a.id, i.id)::uuid AS entry_id,
       a.workspace_id, COALESCE(w.name, '')::text AS workspace_name,
       COALESCE(a.actor_id, i.actor_id) AS actor_id,
       COALESCE(a.actor_email, i.actor_label, '')::text AS actor,
       COALESCE(a.action, i.action)::text AS action,
       COALESCE(a.resource_type, 'user')::text AS resource_type,
       COALESCE(a.resource_id, i.target_user_id) AS resource_id,
       COALESCE(a.resource_label, i.target_email, '')::text AS resource_label,
       a.ip_address, COALESCE(a.user_agent, '')::text AS user_agent,
       COALESCE(a.metadata, i.metadata)::jsonb AS metadata,
       COALESCE(a.created_at, i.created_at)::timestamptz AS created_at
FROM audit_stream_queue q
LEFT JOIN audit_logs a ON a.id = q.audit_log_id
LEFT JOIN workspaces w ON w.id = a.workspace_id
LEFT JOIN instance_audit_logs i ON i.id = q.instance_log_id
ORDER BY q.id
LIMIT @batch_size;

-- name: DeleteAuditStreamed :exec
DELETE FROM audit_stream_queue WHERE id = ANY (@ids::bigint[]);

-- name: PurgeAuditLogs :one
SELECT purge_audit_logs(sqlc.arg(older_than)::interval, sqlc.arg(batch_size)::int)::int AS purged;
