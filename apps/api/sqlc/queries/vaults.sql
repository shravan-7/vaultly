-- Vault queries (Slice 1.3). Every query is scoped by workspace_id
-- (SECURITY.md §8, layer 1): a vault id from another workspace matches
-- nothing.

-- name: CreateVault :one
INSERT INTO vaults (workspace_id, name, description, color, created_by)
VALUES (@workspace_id, @name, @description, @color, @created_by)
RETURNING *;

-- name: ListVaultsByWorkspace :many
-- One page of live vaults, optionally filtered by a case-insensitive substring
-- of the name or description. total_count is the whole filtered set's size,
-- for pagination meta. Every vault is listed; can_open and the user's grant
-- expiry say what they may do with it. What a vault holds is read only when
-- they can open it, so neither the counts nor the order give a locked one
-- away (ADR-044, ADR-096). With a sort asked for, their pins come first.
--
-- The page is chosen first and described after: counting the secrets of every
-- vault for each request took ten times as long on 500 vaults. Only a sort by
-- what they hold reads them all, in one pass.
WITH held AS (
    SELECT s.vault_id, max(s.updated_at) AS changed_at,
           count(*) FILTER (WHERE s.expires_at <= now() + interval '7 days') AS expiring
    FROM secrets s
    WHERE @sort::text IN ('changed', 'expiring') AND s.workspace_id = @workspace_id AND s.status <> 'trashed'
    GROUP BY s.vault_id
), page AS (
    SELECT v.id, a.can_open, pin.pinned,
           count(*) OVER () AS total_count,
           row_number() OVER (
               ORDER BY (@sort::text <> '' AND pin.pinned) DESC,
                        CASE WHEN @sort::text = 'created' THEN v.created_at
                             WHEN @sort::text = 'changed' AND a.can_open THEN h.changed_at END DESC NULLS LAST,
                        CASE WHEN @sort::text = 'expiring' AND a.can_open THEN COALESCE(h.expiring, 0) ELSE 0 END DESC,
                        lower(v.name), v.id) AS place
    FROM vaults v
    CROSS JOIN LATERAL (SELECT can_open_vault(v.id, @user_id)::bool AS can_open) a
    CROSS JOIN LATERAL (
        SELECT (a.can_open AND EXISTS (
            SELECT 1 FROM vault_pins vp WHERE vp.user_id = @user_id AND vp.vault_id = v.id))::bool AS pinned
    ) pin
    LEFT JOIN held h ON h.vault_id = v.id
    WHERE v.workspace_id = @workspace_id
      AND v.deleted_at IS NULL
      AND (@search::text = ''
           OR v.name ILIKE '%' || @search::text || '%'
           OR v.description ILIKE '%' || @search::text || '%')
    ORDER BY place
    LIMIT @page_limit OFFSET @page_offset
)
SELECT v.*,
       here.secret_count,
       p.can_open,
       -- When the last of them ends; NULL when one doesn't.
       (SELECT CASE WHEN bool_and(g.expires_at IS NOT NULL) THEN max(g.expires_at) END FROM vault_memberships g
        WHERE g.vault_id = v.id AND g.user_id = @user_id AND g.revoked_at IS NULL
          AND (g.expires_at IS NULL OR g.expires_at > now()))::timestamptz AS access_expires_at,
       -- Whoever runs the workspace, and everyone with a live grant of their
       -- own or through a group. Each once: UNION drops the repeats.
       (SELECT count(*) FROM (
            SELECT m.user_id FROM workspace_memberships m
            WHERE m.workspace_id = v.workspace_id AND m.removed_at IS NULL AND m.role IN ('owner', 'admin')
            UNION
            SELECT g.user_id FROM vault_memberships g
            JOIN workspace_memberships m ON m.workspace_id = g.workspace_id AND m.user_id = g.user_id
                AND m.removed_at IS NULL
            WHERE g.vault_id = v.id AND g.revoked_at IS NULL
              AND (g.expires_at IS NULL OR g.expires_at > now())
        ) o JOIN users u ON u.id = o.user_id AND u.kind = 'person')::int AS people_count,
       here.expiring_count,
       here.changed_at,
       p.pinned,
       p.total_count
FROM page p
JOIN vaults v ON v.id = p.id
CROSS JOIN LATERAL (
    SELECT count(*)::int AS secret_count,
           -- Expired, or expiring within 7 days.
           (count(*) FILTER (WHERE s.expires_at <= now() + interval '7 days'))::int AS expiring_count,
           max(s.updated_at)::timestamptz AS changed_at
    FROM secrets s
    WHERE p.can_open AND s.vault_id = v.id AND s.status <> 'trashed'
) here
ORDER BY p.place;

-- name: CountVaultsByWorkspace :one
-- The filtered total when the requested page is past the end (the window
-- count above has no row to ride on then).
SELECT count(*)::int
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND (@search::text = ''
       OR v.name ILIKE '%' || @search::text || '%'
       OR v.description ILIKE '%' || @search::text || '%');

-- name: GetVaultByID :one
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       can_open_vault(v.id, @user_id)::bool AS can_open,
       -- When the last of them ends; NULL when one doesn't.
       (SELECT CASE WHEN bool_and(g.expires_at IS NOT NULL) THEN max(g.expires_at) END FROM vault_memberships g
        WHERE g.vault_id = v.id AND g.user_id = @user_id AND g.revoked_at IS NULL
          AND (g.expires_at IS NULL OR g.expires_at > now()))::timestamptz AS access_expires_at
FROM vaults v
WHERE v.id = @id
  AND v.workspace_id = @workspace_id
  AND v.deleted_at IS NULL;

-- name: UpdateVault :one
-- Partial update: a NULL argument keeps the current value.
UPDATE vaults
SET name        = COALESCE(sqlc.narg(name), name),
    description = COALESCE(sqlc.narg(description), description),
    color       = COALESCE(sqlc.narg(color), color),
    updated_at  = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteVault :execrows
UPDATE vaults
SET deleted_at = now(),
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL;

-- name: ListDeletedVaults :many
-- The vaults in the workspace's trash, last deleted first (ADR-085).
SELECT v.*,
       (SELECT count(*) FROM secrets s
        WHERE s.vault_id = v.id AND s.status <> 'trashed')::int AS secret_count,
       count(*) OVER () AS total_count
FROM vaults v
WHERE v.workspace_id = @workspace_id
  AND v.deleted_at IS NOT NULL
ORDER BY v.deleted_at DESC, v.id
LIMIT @page_limit OFFSET @page_offset;

-- name: RestoreVault :execrows
UPDATE vaults
SET deleted_at = NULL,
    updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND deleted_at IS NOT NULL;

-- Pinned vaults (ADR-096): private to the person, and only what they can open.

-- name: AddVaultPin :one
WITH target AS (
    SELECT v.id
    FROM vaults v
    WHERE v.id = @vault_id
      AND v.workspace_id = @workspace_id
      AND v.deleted_at IS NULL
      AND can_open_vault(v.id, @user_id)
), added AS (
    INSERT INTO vault_pins (workspace_id, user_id, vault_id)
    SELECT @workspace_id, @user_id, target.id
    FROM target
    WHERE (SELECT count(*) FROM vault_pins c
           WHERE c.workspace_id = @workspace_id AND c.user_id = @user_id) < @max_pins::int
    ON CONFLICT DO NOTHING
    RETURNING vault_id
)
SELECT EXISTS (SELECT 1 FROM target)::bool AS found,
       (EXISTS (SELECT 1 FROM added)
        OR EXISTS (SELECT 1 FROM vault_pins p
                   WHERE p.user_id = @user_id AND p.vault_id = @vault_id))::bool AS kept;

-- name: RemoveVaultPin :exec
DELETE FROM vault_pins
WHERE workspace_id = @workspace_id AND user_id = @user_id AND vault_id = @vault_id;

-- name: DeleteUserVaultPins :exec
DELETE FROM vault_pins
WHERE workspace_id = @workspace_id AND user_id = @user_id;
