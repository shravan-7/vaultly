-- Vault exports (Slice 6.6, ADR-060).

-- name: CreateVaultExport :one
INSERT INTO vault_exports (workspace_id, vault_id, requested_by, format)
VALUES (@workspace_id, @vault_id, @requested_by, @format)
RETURNING *;

-- name: GetVaultExport :one
SELECT * FROM vault_exports WHERE id = @id;

-- name: ListVaultExports :many
-- The requester's unexpired exports of one vault, newest first.
SELECT * FROM vault_exports
WHERE workspace_id = @workspace_id AND vault_id = @vault_id AND requested_by = @requested_by
  AND expires_at > now()
ORDER BY created_at DESC
LIMIT 20;

-- name: MarkVaultExportReady :execrows
UPDATE vault_exports
SET status = 'ready', storage_key = @storage_key, file_name = @file_name,
    size_bytes = @size_bytes, secret_count = @secret_count, ready_at = now()
WHERE id = @id AND status = 'pending';

-- name: MarkVaultExportFailed :execrows
UPDATE vault_exports SET status = 'failed' WHERE id = @id AND status = 'pending';

-- name: RevertVaultExportReady :execrows
-- A ready export whose emails couldn't be queued: failed, so the person can
-- ask again (the file is deleted; its password was never delivered).
UPDATE vault_exports SET status = 'failed', storage_key = NULL, ready_at = NULL
WHERE id = @id AND status = 'ready';

-- name: FailStalePendingExports :exec
-- A pending export whose build was lost (Redis flushed, a crash) would block
-- new ones for 7 days: after 30 minutes it counts as failed.
UPDATE vault_exports SET status = 'failed'
WHERE vault_id = @vault_id AND requested_by = @requested_by AND status = 'pending'
  AND created_at < now() - interval '30 minutes';

-- name: ListExpiredVaultExports :many
SELECT id, format FROM vault_exports WHERE expires_at <= now() ORDER BY expires_at LIMIT @batch_size;

-- name: DeleteVaultExport :exec
DELETE FROM vault_exports WHERE id = @id;

-- name: VaultExportContext :one
-- What the worker's emails name: the requester, the vault and workspace.
SELECT u.email AS requester_email, v.name AS vault_name, w.name AS workspace_name
FROM vault_exports e
-- A requester who deleted their account (Slice 7.2) has no address to
-- write to: the export reads as gone.
JOIN users u ON u.id = e.requested_by AND u.deleted_at IS NULL
JOIN vaults v ON v.id = e.vault_id
JOIN workspaces w ON w.id = e.workspace_id
WHERE e.id = @id;

-- name: ListExportableSecrets :many
-- Every secret of the vault that isn't in the trash, with its current
-- version's ciphertext, in label order.
SELECT s.id, s.type::text AS type, s.label, s.description, s.tags, s.environment_tag::text AS environment_tag,
       s.status::text AS status, s.expires_at, v.id AS version_id, v.version_number, v.fields_enc
FROM secrets s
JOIN secret_versions v ON v.id = s.current_version_id
WHERE s.workspace_id = @workspace_id AND s.vault_id = @vault_id AND s.deleted_at IS NULL
ORDER BY lower(s.label), s.id;
