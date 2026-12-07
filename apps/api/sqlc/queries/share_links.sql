-- Share link queries (Slice 1.8).

-- name: CreateShareLink :one
INSERT INTO share_links (workspace_id, secret_id, secret_version_id, token_hash, password_hash,
                         max_views, expires_at, created_by)
VALUES (@workspace_id, @secret_id, @secret_version_id, @token_hash, sqlc.narg(password_hash),
        sqlc.narg(max_views), @expires_at, @created_by)
RETURNING *;

-- name: LockUsableShareLinksByCreator :many
-- The still-usable links one person created in a workspace (or, with
-- vault_id, in one vault), locked so they can be revoked when that person is
-- removed or leaves (Slice 2.6, ADR-042) or loses access to the vault
-- (Slice 3.1, ADR-044). With lost_access_only, only links into vaults the
-- creator can no longer open (a role change earlier in the transaction).
SELECT l.id, l.secret_id, l.view_count, s.vault_id, s.label AS secret_label
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
WHERE l.workspace_id = @workspace_id
  AND l.created_by = @created_by
  AND (sqlc.narg(vault_id)::uuid IS NULL OR s.vault_id = sqlc.narg(vault_id)::uuid)
  AND (NOT @lost_access_only::bool OR NOT can_open_vault(s.vault_id, l.created_by))
  AND l.revoked_at IS NULL
  AND l.expires_at > now()
  AND (l.max_views IS NULL OR l.view_count < l.max_views)
ORDER BY l.created_at, l.id
FOR UPDATE OF l;

-- name: GetShareLinkByTokenHash :one
-- Public lookup. Also reports whether the shared secret can still be served:
-- a trashed or expired secret, deleted vault or deleted workspace ends its
-- links (an expired secret can't be shared either, ADR-036), and so does
-- its creator losing access to the vault, including a grant expiring
-- (ADR-044): a link never serves more than its creator could open.
SELECT l.*, s.type AS secret_type, s.label AS secret_label, s.vault_id,
       (s.deleted_at IS NULL AND v.deleted_at IS NULL AND w.deleted_at IS NULL
        AND s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
        AND can_open_vault(s.vault_id, l.created_by))::bool AS secret_live
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
JOIN vaults v ON v.id = s.vault_id
JOIN workspaces w ON w.id = l.workspace_id
WHERE l.token_hash = @token_hash;

-- name: ConsumeShareLinkView :one
-- Atomically spends one view of a usable link and returns the new count.
-- No row means the link isn't usable (revoked, expired or exhausted, or its
-- secret stopped being servable since the lookup), so concurrent viewers can
-- never exceed max_views. Trashing a secret revokes its links in one
-- statement, which this row lock serialises against.
UPDATE share_links AS l
SET view_count = l.view_count + 1
FROM secrets s
JOIN vaults v ON v.id = s.vault_id
JOIN workspaces w ON w.id = s.workspace_id
WHERE l.id = @id
  AND s.id = l.secret_id
  AND l.revoked_at IS NULL
  AND l.expires_at > now()
  AND (l.max_views IS NULL OR l.view_count < l.max_views)
  AND s.deleted_at IS NULL AND v.deleted_at IS NULL AND w.deleted_at IS NULL
  AND s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
  AND can_open_vault(s.vault_id, l.created_by)
RETURNING l.view_count;

-- name: ListShareLinks :many
-- A workspace's links, newest first, optionally for one secret or one
-- creator (a member sees only their own, ADR-042), and only into vaults the
-- viewer can open (ADR-044). With active_only, only links that can still be
-- viewed.
SELECT l.id, l.workspace_id, l.secret_id, l.secret_version_id, l.max_views, l.view_count,
       l.expires_at, l.revoked_at, l.created_by, l.created_at,
       (l.password_hash IS NOT NULL)::bool AS password_protected,
       s.label AS secret_label, s.vault_id, sv.version_number,
       (s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
        AND can_open_vault(s.vault_id, l.created_by))::bool AS secret_live,
       count(*) OVER () AS total_count
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
JOIN vaults v ON v.id = s.vault_id
JOIN secret_versions sv ON sv.id = l.secret_version_id
WHERE l.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND s.deleted_at IS NULL
  AND can_open_vault(v.id, @viewer_id)
  AND (sqlc.narg(secret_id)::uuid IS NULL OR l.secret_id = sqlc.narg(secret_id)::uuid)
  AND (sqlc.narg(created_by)::uuid IS NULL OR l.created_by = sqlc.narg(created_by)::uuid)
  AND (NOT @active_only::bool
       OR (l.revoked_at IS NULL AND l.expires_at > now()
           AND (l.max_views IS NULL OR l.view_count < l.max_views)
           AND s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
           AND can_open_vault(s.vault_id, l.created_by)))
ORDER BY l.created_at DESC, l.id
LIMIT @page_limit OFFSET @page_offset;

-- name: GetShareLink :one
SELECT l.*, s.label AS secret_label, s.vault_id
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
WHERE l.id = @id
  AND l.workspace_id = @workspace_id;

-- name: RevokeShareLink :execrows
UPDATE share_links
SET revoked_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND revoked_at IS NULL;

-- name: PurgeEndedShareLinks :execrows
-- Links that ended (expired, or revoked) before the cutoff. Their tokens
-- can't be redeemed any more; the audit log keeps their history (ADR-036).
DELETE FROM share_links
WHERE expires_at < @ended_before
   OR revoked_at < @ended_before;
