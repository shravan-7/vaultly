-- Webhooks and their deliveries (Slice 10.2, ADR-074).

-- name: LockWebhookCount :exec
-- Serialises adding webhooks in a workspace, so the cap holds.
SELECT pg_advisory_xact_lock(hashtextextended('webhooks:' || sqlc.arg(workspace_id)::uuid::text, 0));

-- name: CountWebhooks :one
SELECT count(*) FROM webhooks WHERE workspace_id = $1 AND deleted_at IS NULL;

-- name: CreateWebhook :exec
INSERT INTO webhooks (id, workspace_id, name, host, config_enc, events, created_by)
VALUES (@id, @workspace_id, @name, @host, @config_enc, @events, @created_by);

-- name: ListWebhooks :many
-- A workspace's webhooks, by name, with how the newest delivery went.
SELECT w.id, w.workspace_id, w.name, w.host, w.config_enc, w.events, w.enabled, w.disabled_reason,
       w.failing_since, w.created_at, COALESCE(u.full_name, '')::text AS created_by_name,
       COALESCE(d.status, '')::text AS last_status, d.created_at AS last_created_at
FROM webhooks w
LEFT JOIN users u ON u.id = w.created_by
LEFT JOIN LATERAL (
    SELECT status, created_at FROM webhook_deliveries
    WHERE webhook_id = w.id
    ORDER BY created_at DESC, id DESC
    LIMIT 1
) d ON true
WHERE w.workspace_id = @workspace_id
  AND w.deleted_at IS NULL
  AND (sqlc.narg(id)::uuid IS NULL OR w.id = sqlc.narg(id)::uuid)
ORDER BY lower(w.name), w.id;

-- name: LockWebhook :one
-- NO KEY UPDATE: an audit entry queueing a delivery takes a key share on
-- the row, and must neither wait for this nor deadlock with it.
SELECT id FROM webhooks
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: UpdateWebhook :exec
UPDATE webhooks SET name = @name, host = @host, config_enc = @config_enc, events = @events, updated_at = now()
WHERE id = @id;

-- name: SetWebhookEnabled :execrows
-- Turning it on or off starts afresh. Zero rows: it already was.
UPDATE webhooks
SET enabled = @enabled, disabled_reason = sqlc.narg(disabled_reason), failing_since = NULL, updated_at = now()
WHERE id = @id AND deleted_at IS NULL AND enabled <> @enabled;

-- name: SoftDeleteWebhook :exec
UPDATE webhooks SET enabled = false, deleted_at = now(), updated_at = now() WHERE id = $1;

-- name: FailPendingWebhookDeliveries :exec
UPDATE webhook_deliveries SET status = 'failed', error = @error
WHERE webhook_id = @webhook_id AND status = 'pending';

-- name: CreateTestWebhookDelivery :one
INSERT INTO webhook_deliveries (webhook_id, event) VALUES (@webhook_id, @event) RETURNING *;

-- name: ListWebhookDeliveries :many
SELECT * FROM webhook_deliveries
WHERE webhook_id = @webhook_id
ORDER BY created_at DESC, id DESC
LIMIT @page_size;

-- name: GetWebhookDelivery :one
SELECT * FROM webhook_deliveries WHERE webhook_id = @webhook_id AND id = @id;

-- name: RetryWebhookDelivery :execrows
-- Send a finished delivery again, from its first attempt.
UPDATE webhook_deliveries
SET status = 'pending', attempts = 0, next_attempt_at = now(), error = NULL,
    response_status = NULL, response_body = NULL, duration_ms = NULL
WHERE webhook_id = @webhook_id AND id = @id AND status <> 'pending';

-- name: ClaimWebhookDeliveries :many
-- Take due deliveries, at most a few per webhook so a slow or dead one
-- can't hold up the rest. A claim counts as an attempt and is a lease: if
-- the worker dies, the delivery is due again when it runs out. Safe with
-- any number of workers.
WITH due AS (
    SELECT d.id
    FROM webhooks w
    CROSS JOIN LATERAL (
        SELECT wd.id FROM webhook_deliveries wd
        WHERE wd.webhook_id = w.id AND wd.status = 'pending' AND wd.next_attempt_at <= now()
        ORDER BY wd.next_attempt_at
        LIMIT sqlc.arg(per_webhook)::int
        FOR UPDATE SKIP LOCKED
    ) d
    ORDER BY random()
    LIMIT sqlc.arg(batch_size)::int
), claimed AS (
    UPDATE webhook_deliveries wd
    SET attempts = wd.attempts + 1, last_attempt_at = now(),
        next_attempt_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8)
    FROM due
    WHERE wd.id = due.id
    RETURNING wd.id, wd.webhook_id, wd.audit_log_id, wd.event, wd.attempts, wd.created_at
)
SELECT c.id, c.webhook_id, c.audit_log_id, c.event, c.attempts, c.created_at,
       w.workspace_id, w.name AS webhook_name, w.config_enc,
       (w.enabled AND w.deleted_at IS NULL)::bool AS live,
       ws.name AS workspace_name,
       a.actor_id, a.actor_email, a.resource_type, a.resource_id, a.resource_label,
       a.ip_address, a.metadata, a.created_at AS occurred_at
FROM claimed c
JOIN webhooks w ON w.id = c.webhook_id
JOIN workspaces ws ON ws.id = w.workspace_id
LEFT JOIN audit_logs a ON a.id = c.audit_log_id;

-- name: FinishWebhookAttempt :execrows
-- Record an attempt's outcome, unless the lease ran out and another worker
-- has taken it since.
UPDATE webhook_deliveries
SET status = @status, next_attempt_at = @next_attempt_at, response_status = sqlc.narg(response_status),
    response_body = sqlc.narg(response_body), error = sqlc.narg(error), duration_ms = @duration_ms
WHERE id = @id AND attempts = @attempts AND status = 'pending';

-- name: ClearWebhookFailing :exec
UPDATE webhooks SET failing_since = NULL WHERE id = $1 AND failing_since IS NOT NULL;

-- name: MarkWebhookFailing :one
UPDATE webhooks SET failing_since = COALESCE(failing_since, now()) WHERE id = $1 RETURNING failing_since;

-- name: PurgeWebhookDeliveries :execrows
DELETE FROM webhook_deliveries WHERE created_at < @before AND status <> 'pending';

-- name: PurgeDeletedWebhooks :execrows
DELETE FROM webhooks WHERE deleted_at < @before;

-- name: CountStaleWebhookConfigs :one
-- Key rotation, as in key_rotation.sql.
SELECT count(*) FROM webhooks WHERE NOT starts_with(config_enc, sqlc.arg(active_prefix)::text);

-- name: ListStaleWebhookConfigs :many
SELECT id, config_enc FROM webhooks
WHERE NOT starts_with(config_enc, sqlc.arg(active_prefix)::text) AND id > sqlc.arg(after_id)::uuid
ORDER BY id
LIMIT sqlc.arg(batch_size)::int;

-- name: ReencryptWebhookConfig :execrows
UPDATE webhooks SET config_enc = sqlc.arg(new_enc)::text
WHERE id = sqlc.arg(id)::uuid AND config_enc = sqlc.arg(old_enc)::text;
