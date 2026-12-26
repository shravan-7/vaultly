-- Share link queries (Slice 1.8).

-- name: CreateShareLink :one
INSERT INTO share_links (workspace_id, secret_id, secret_version_id, token_hash, password_hash,
                         max_views, expires_at, created_by, notify_on_view, recipient)
VALUES (@workspace_id, @secret_id, @secret_version_id, @token_hash, sqlc.narg(password_hash),
        sqlc.narg(max_views), @expires_at, @created_by, @notify_on_view, @recipient)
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
       w.name AS workspace_name, u.full_name AS sharer_name,
       (s.deleted_at IS NULL AND v.deleted_at IS NULL AND w.deleted_at IS NULL
        AND s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
        AND can_open_vault(s.vault_id, l.created_by))::bool AS secret_live
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
JOIN vaults v ON v.id = s.vault_id
JOIN workspaces w ON w.id = l.workspace_id
JOIN users u ON u.id = l.created_by
WHERE l.token_hash = @token_hash;

-- name: RecordShareLinkFailedUnlock :one
-- Counts one wrong password against the link's lifetime cap, atomically. No
-- row means the cap was already reached: the link takes no more guesses.
UPDATE share_links
SET failed_unlocks = failed_unlocks + 1
WHERE id = @id
  AND failed_unlocks < @lifetime_max::int
RETURNING failed_unlocks;

-- name: ConsumeShareLinkView :one
-- Atomically spends one view of a usable link and returns the new count and
-- when the view happened (also the history row's time).
-- No row means the link isn't usable (revoked, expired, exhausted or locked, or its
-- secret stopped being servable since the lookup), so concurrent viewers can
-- never exceed max_views. Trashing a secret revokes its links in one
-- statement, which this row lock serialises against.
UPDATE share_links AS l
SET view_count = l.view_count + 1,
    last_viewed_at = clock_timestamp()
FROM secrets s
JOIN vaults v ON v.id = s.vault_id
JOIN workspaces w ON w.id = s.workspace_id
WHERE l.id = @id
  AND s.id = l.secret_id
  AND l.revoked_at IS NULL
  AND l.expires_at > now()
  AND (l.max_views IS NULL OR l.view_count < l.max_views)
  AND l.failed_unlocks < @unlock_cap::int
  AND s.deleted_at IS NULL AND v.deleted_at IS NULL AND w.deleted_at IS NULL
  AND s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
  AND can_open_vault(s.vault_id, l.created_by)
RETURNING l.view_count, l.last_viewed_at;

-- name: ListShareLinks :many
-- A workspace's links, newest first, optionally for one secret or one
-- creator (a member sees only their own, ADR-042), and only into vaults the
-- viewer can open (ADR-044). With status, only links in that state; the
-- CASE is the one definition of a link's state (ShareLink.State follows
-- it): revoked, else expired (past its expiry, its secret expired, or its
-- creator lost access), else exhausted, else locked (too many wrong
-- passwords over its life, ADR-055), else active.
WITH pairs AS MATERIALIZED (
    -- Each creator and vault once: someone may have made a thousand links into
    -- one. Materialized, or Postgres checks access before it drops the repeats.
    SELECT DISTINCT ps.vault_id, pl.created_by
    FROM share_links pl
    JOIN secrets ps ON ps.id = pl.secret_id
    WHERE pl.workspace_id = @workspace_id
      AND (sqlc.narg(secret_id)::uuid IS NULL OR pl.secret_id = sqlc.narg(secret_id)::uuid)
      AND (sqlc.narg(created_by)::uuid IS NULL OR pl.created_by = sqlc.narg(created_by)::uuid)
), makers AS MATERIALIZED (
    -- Those who can still open the vault. Looked up with IN, which hashes
    -- them: a join compared every link with every pair.
    SELECT p.vault_id, p.created_by
    FROM pairs p
    WHERE can_open_vault(p.vault_id, p.created_by)
)
SELECT l.id, l.workspace_id, l.secret_id, l.secret_version_id, l.max_views, l.view_count,
       l.expires_at, l.revoked_at, l.created_by, l.created_at, l.last_viewed_at, l.notify_on_view, l.failed_unlocks, l.recipient,
       (l.password_hash IS NOT NULL)::bool AS password_protected,
       s.label AS secret_label, s.vault_id, sv.version_number,
       st.secret_live, st.state, u.full_name AS creator_name, u.email AS creator_email,
       count(*) OVER () AS total_count
FROM share_links l
JOIN users u ON u.id = l.created_by
JOIN secrets s ON s.id = l.secret_id
JOIN vaults v ON v.id = s.vault_id
JOIN secret_versions sv ON sv.id = l.secret_version_id
CROSS JOIN LATERAL (
    SELECT x.secret_live,
           CASE
               WHEN l.revoked_at IS NOT NULL THEN 'revoked'
               WHEN l.expires_at <= now() OR NOT x.secret_live THEN 'expired'
               WHEN l.max_views IS NOT NULL AND l.view_count >= l.max_views THEN 'exhausted'
               WHEN l.failed_unlocks >= @unlock_cap::int THEN 'locked'
               ELSE 'active'
           END AS state
    FROM (SELECT (s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
                  AND (s.vault_id, l.created_by) IN (SELECT mk.vault_id, mk.created_by FROM makers mk))::bool AS secret_live) x
) st
WHERE l.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND s.deleted_at IS NULL
  -- The viewer's access is decided once per vault (Slice 11.4).
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @viewer_id)))
  AND (sqlc.narg(secret_id)::uuid IS NULL OR l.secret_id = sqlc.narg(secret_id)::uuid)
  AND (sqlc.narg(created_by)::uuid IS NULL OR l.created_by = sqlc.narg(created_by)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR st.state = sqlc.narg(status)::text)
  -- A substring of the secret's name, of who made the link, or of who it's for.
  AND (@search::text = '' OR s.label ILIKE '%' || @search::text || '%'
       OR u.full_name ILIKE '%' || @search::text || '%' OR u.email ILIKE '%' || @search::text || '%'
       OR l.recipient ILIKE '%' || @search::text || '%')
ORDER BY l.created_at DESC, l.id
LIMIT @page_limit OFFSET @page_offset;

-- name: GetVisibleShareLink :one
-- One link under the list's visibility rule: in this workspace, in a vault
-- the viewer can open (ADR-044). The caller still applies "a member sees
-- only their own" (ADR-042).
SELECT l.id, l.workspace_id, l.secret_id, l.secret_version_id, l.max_views, l.view_count,
       l.expires_at, l.revoked_at, l.created_by, l.created_at, l.last_viewed_at, l.notify_on_view, l.failed_unlocks, l.recipient,
       (l.password_hash IS NOT NULL)::bool AS password_protected,
       s.label AS secret_label, s.vault_id, sv.version_number,
       (s.status <> 'expired' AND (s.expires_at IS NULL OR s.expires_at > now())
        AND can_open_vault(s.vault_id, l.created_by))::bool AS secret_live
FROM share_links l
JOIN secrets s ON s.id = l.secret_id
JOIN vaults v ON v.id = s.vault_id
JOIN secret_versions sv ON sv.id = l.secret_version_id
WHERE l.id = @id
  AND l.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND s.deleted_at IS NULL
  AND can_open_vault(v.id, @viewer_id);

-- name: RecordShareLinkView :exec
-- The history row for a view just spent, with the time ConsumeShareLinkView
-- returned. Run in the same transaction.
INSERT INTO share_link_views (share_link_id, viewed_at, ip_address, user_agent)
VALUES (@share_link_id, @viewed_at, sqlc.narg(ip_address)::inet, sqlc.narg(user_agent));

-- name: PruneShareLinkViews :execrows
-- Keeps a link's newest keep_newest history rows. Links without a view
-- limit can be opened any number of times; view_count and the audit log
-- still count every view.
DELETE FROM share_link_views v
WHERE v.share_link_id = @share_link_id
  AND v.id NOT IN (
      SELECT k.id FROM share_link_views k
      WHERE k.share_link_id = @share_link_id
      ORDER BY k.viewed_at DESC, k.id DESC
      LIMIT @keep_newest::int
  );

-- name: ListShareLinkViews :many
-- A link's views, newest first; the cursor is the last row of the previous
-- page.
SELECT id, share_link_id, viewed_at, COALESCE(host(ip_address), '')::text AS ip_address, user_agent
FROM share_link_views
WHERE share_link_id = @share_link_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL
       OR (viewed_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY viewed_at DESC, id DESC
LIMIT @page_limit;

-- name: ClaimShareLinkOpenedNotice :one
-- Claims the right to email the creator that their link was opened: at most
-- one claim per link every 5 minutes, atomically, so two views at the same
-- moment can't both send. No row when notifications are off or one was
-- sent recently.
WITH claimed AS (
    UPDATE share_links
    SET last_notified_at = now()
    WHERE share_links.id = @id
      AND share_links.notify_on_view
      AND (share_links.last_notified_at IS NULL OR share_links.last_notified_at < now() - interval '5 minutes')
    RETURNING share_links.id, share_links.created_by, share_links.secret_id
)
SELECT u.email AS creator_email, s.label AS secret_label
FROM claimed c
JOIN users u ON u.id = c.created_by
JOIN secrets s ON s.id = c.secret_id;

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

-- name: RevokeContainerShareLinks :execrows
-- Every unrevoked link into a vault, or (vault_id NULL) into the whole
-- workspace: when it's deleted, so restoring it brings none back, and when it's
-- restored, for one deleted before that (ADR-085).
UPDATE share_links AS l
SET revoked_at = now()
FROM secrets s
WHERE s.id = l.secret_id
  AND l.workspace_id = @workspace_id
  AND (sqlc.narg(vault_id)::uuid IS NULL OR s.vault_id = sqlc.narg(vault_id)::uuid)
  AND l.revoked_at IS NULL;
