-- The dashboard's counts (Slice 7.5). The share-link and access-request
-- counts reuse those pages' own listings; these are the rest.

-- name: GetDashboardCounts :one
-- Live vaults (every one is listed, ADR-044); the secrets in the vaults the
-- user can open, as the vault list counts them; and the secrets expiring
-- within 7 days, as the expiring card lists them.
SELECT
    (SELECT count(*) FROM vaults v
     WHERE v.workspace_id = @workspace_id AND v.deleted_at IS NULL)::int AS vaults,
    (SELECT count(*) FROM secrets s
     JOIN vaults v ON v.id = s.vault_id
     WHERE v.workspace_id = @workspace_id
       AND v.deleted_at IS NULL
       AND s.status <> 'trashed'
       AND can_open_vault(v.id, @user_id))::int AS secrets,
    (SELECT count(*) FROM secrets s
     JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
     WHERE s.workspace_id = @workspace_id
       AND s.status = 'active'
       AND s.deleted_at IS NULL
       AND s.expires_at > now()
       AND s.expires_at <= now() + interval '7 days'
       AND can_open_vault(s.vault_id, @user_id))::int AS expiring_soon;
