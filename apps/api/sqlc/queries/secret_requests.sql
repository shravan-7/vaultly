-- Links to send a secret with (ADR-092).

-- name: CreateSecretRequest :one
INSERT INTO secret_requests (workspace_id, vault_id, type, label, message, token_hash, created_by, expires_at)
VALUES (@workspace_id, @vault_id, @type, @label, @message, @token_hash, @created_by, @expires_at)
RETURNING *;

-- name: GetSecretRequestByToken :one
-- usable: it can still be answered. Whoever asked must still be able to put a
-- secret in the vault themselves.
SELECT sqlc.embed(r), v.name AS vault_name, w.name AS workspace_name, u.full_name AS asker_name, u.email AS asker_email,
       (r.withdrawn_at IS NULL AND r.answered_at IS NULL AND r.expires_at > now()
        AND v.deleted_at IS NULL AND w.deleted_at IS NULL
        AND EXISTS (SELECT 1 FROM workspace_memberships m
                    WHERE m.workspace_id = r.workspace_id AND m.user_id = r.created_by
                      AND m.removed_at IS NULL AND m.role IN ('owner', 'admin', 'member'))
        AND can_open_vault(r.vault_id, r.created_by))::bool AS usable
FROM secret_requests r
JOIN vaults v ON v.id = r.vault_id
JOIN workspaces w ON w.id = r.workspace_id
JOIN users u ON u.id = r.created_by
WHERE r.token_hash = @token_hash;

-- name: AnswerSecretRequest :execrows
-- Once: whoever comes second finds it answered.
UPDATE secret_requests
SET answered_at = now()
WHERE id = @id AND answered_at IS NULL AND withdrawn_at IS NULL AND expires_at > now();

-- name: ListOpenSecretRequests :many
SELECT sqlc.embed(r), v.name AS vault_name, u.full_name AS asker_name, count(*) OVER () AS total
FROM secret_requests r
JOIN vaults v ON v.id = r.vault_id AND v.deleted_at IS NULL
JOIN users u ON u.id = r.created_by
WHERE r.workspace_id = @workspace_id
  AND r.withdrawn_at IS NULL AND r.answered_at IS NULL AND r.expires_at > now()
  AND (sqlc.narg(created_by)::uuid IS NULL OR r.created_by = sqlc.narg(created_by)::uuid)
  AND can_open_vault(r.vault_id, @viewer_id)
ORDER BY r.created_at DESC, r.id
LIMIT @page_limit OFFSET @page_offset;

-- name: WithdrawSecretRequest :one
UPDATE secret_requests
SET withdrawn_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND withdrawn_at IS NULL AND answered_at IS NULL
  AND (sqlc.narg(created_by)::uuid IS NULL OR created_by = sqlc.narg(created_by)::uuid)
RETURNING *;

-- name: PurgeEndedSecretRequests :execrows
DELETE FROM secret_requests
WHERE expires_at < @ended_before OR withdrawn_at < @ended_before OR answered_at < @ended_before;
