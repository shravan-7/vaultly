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
       AND s.vault_id = ANY(ARRAY(
             SELECT o.id FROM vaults o
             WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
               AND can_open_vault(o.id, @user_id))))::int AS secrets,
    (SELECT count(*) FROM secrets s
     JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
     WHERE s.workspace_id = @workspace_id
       AND s.status = 'active'
       AND s.deleted_at IS NULL
       AND s.expires_at > now()
       AND s.expires_at <= now() + interval '7 days'
       AND s.vault_id = ANY(ARRAY(
             SELECT o.id FROM vaults o
             WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
               AND can_open_vault(o.id, @user_id))))::int AS expiring_soon;

-- name: ListDueSecrets :many
-- Secrets the viewer can open that need doing something about (ADR-093): they
-- expire within 7 days, have expired, or are overdue to change. The nearest to
-- today first; with mine_first, those the viewer made come before the others.
SELECT s.id, s.vault_id, v.name AS vault_name, s.type, s.label, s.expires_at,
       (s.rotated_at + make_interval(days => s.rotate_every_days))::timestamptz AS rotation_due_at,
       (s.created_by = @viewer_id)::bool AS mine, count(*) OVER () AS total
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE s.workspace_id = @workspace_id
  AND s.deleted_at IS NULL
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @viewer_id)))
  AND (s.expires_at <= now() + interval '7 days'
       OR s.rotated_at + make_interval(days => s.rotate_every_days) <= now())
ORDER BY (@mine_first::bool AND s.created_by = @viewer_id) DESC,
         LEAST(abs(extract(epoch FROM s.expires_at - now())),
               CASE WHEN s.rotated_at + make_interval(days => s.rotate_every_days) <= now()
                    THEN extract(epoch FROM now() - s.rotated_at - make_interval(days => s.rotate_every_days)) END),
         s.id
LIMIT @page_limit;

-- name: GetSecretUpkeep :one
-- How well the secrets the viewer can open are looked after, from their
-- metadata alone (ADR-093). A note isn't a credential, so it needs no plan.
SELECT count(*) FILTER (WHERE s.rotate_every_days IS NOT NULL)::int AS reminded,
       count(*) FILTER (WHERE s.rotated_at + make_interval(days => s.rotate_every_days) <= now())::int AS overdue,
       count(*) FILTER (WHERE s.type <> 'secure_note')::int AS credentials,
       count(*) FILTER (WHERE s.type <> 'secure_note'
                          AND (s.rotate_every_days IS NOT NULL OR s.expires_at IS NOT NULL))::int AS planned
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE s.workspace_id = @workspace_id
  AND s.deleted_at IS NULL
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @viewer_id)));

-- name: GetLastHealthCheck :one
-- When someone last had the values checked (ADR-089); null if never.
SELECT max(created_at)::timestamptz AS checked_at
FROM audit_logs
WHERE workspace_id = @workspace_id
  AND action = 'secret.health_checked'
  AND actor_id = @viewer_id;

-- name: ListRecentDepartures :many
-- People who left in the last 90 days and haven't come back, latest first.
SELECT u.id, u.email, u.full_name, max(m.removed_at)::timestamptz AS left_at
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at > now() - interval '90 days'
  AND NOT EXISTS (
      SELECT 1 FROM workspace_memberships back
      WHERE back.workspace_id = m.workspace_id AND back.user_id = m.user_id AND back.removed_at IS NULL)
GROUP BY u.id
ORDER BY left_at DESC, u.id
LIMIT @page_limit;

-- name: CountActivity :many
-- How often secrets were opened, changed and shared between each bound and the
-- next (ADR-094); bucket 1 starts at the first. The caller sets the bounds, so
-- a day is a day where they are. audit_logs_activity_idx answers it alone, and
-- needs this list of actions as it is there.
SELECT width_bucket(created_at, @bounds::timestamptz[])::int AS bucket,
       (count(*) FILTER (WHERE action IN ('secret.viewed', 'secret.version_viewed')))::int AS opened,
       (count(*) FILTER (WHERE action IN ('secret.created', 'secret.updated', 'secret.version_restored')))::int AS changed,
       (count(*) FILTER (WHERE action = 'share_link.created'))::int AS shared
FROM audit_logs
WHERE workspace_id = @workspace_id
  AND created_at >= @since AND created_at < @until
  AND action IN ('secret.viewed', 'secret.version_viewed', 'secret.created',
                 'secret.updated', 'secret.version_restored', 'share_link.created')
GROUP BY 1;

-- name: ListUpcoming :many
-- What the next days bring in the vaults the viewer can open (ADR-094):
-- secrets that expire or should change, and access that ends, the first few of
-- each kind. Access ends when the last of someone's grants to a vault does;
-- everyone's is listed with all_access, and otherwise only the viewer's.
WITH open_vaults AS MATERIALIZED (
    SELECT v.id, v.name FROM vaults v
    WHERE v.workspace_id = @workspace_id AND v.deleted_at IS NULL
      AND can_open_vault(v.id, @viewer_id)
), live AS (
    SELECT s.id, s.vault_id, s.label, s.expires_at,
           s.rotated_at + make_interval(days => s.rotate_every_days) AS change_at
    FROM secrets s
    WHERE s.workspace_id = @workspace_id AND s.deleted_at IS NULL
      AND s.vault_id = ANY(ARRAY(SELECT id FROM open_vaults))
), ending AS (
    SELECT g.vault_id, g.user_id, max(g.expires_at) AS at
    FROM vault_memberships g
    JOIN workspace_memberships m ON m.workspace_id = g.workspace_id AND m.user_id = g.user_id
        AND m.removed_at IS NULL AND m.role NOT IN ('owner', 'admin')
    WHERE g.workspace_id = @workspace_id
      AND g.revoked_at IS NULL
      AND (g.expires_at IS NULL OR g.expires_at > now())
      AND (@all_access::bool OR g.user_id = @viewer_id)
    GROUP BY g.vault_id, g.user_id
    HAVING bool_and(g.expires_at IS NOT NULL)
), events AS (
    SELECT 'expires'::text AS kind, l.expires_at AS at, l.vault_id, l.id AS subject_id, l.label
    FROM live l
    UNION ALL
    SELECT 'change', l.change_at, l.vault_id, l.id, l.label
    FROM live l
    UNION ALL
    SELECT 'access_ends', e.at, e.vault_id, e.user_id, COALESCE(NULLIF(u.full_name, ''), u.email)
    FROM ending e JOIN users u ON u.id = e.user_id
), ranked AS (
    SELECT e.*, row_number() OVER (PARTITION BY e.kind ORDER BY e.at, e.subject_id, e.vault_id) AS n,
           count(*) OVER (PARTITION BY e.kind) AS total
    FROM events e
    WHERE e.at > now() AND e.at <= now() + interval '30 days'
)
SELECT r.kind, r.at::timestamptz AS at, r.vault_id, v.name AS vault_name, r.subject_id, r.label, r.total
FROM ranked r
JOIN open_vaults v ON v.id = r.vault_id
WHERE r.n <= @per_kind::int
ORDER BY r.at, r.kind, r.subject_id, r.vault_id;
