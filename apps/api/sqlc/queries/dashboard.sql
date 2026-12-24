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
-- a day is a day where they are. audit_logs_use_idx answers it alone, and needs
-- its condition here as it is there. Opened is every way a value is shown, as in
-- ListKnownSecrets.
SELECT width_bucket(created_at, @bounds::timestamptz[])::int AS bucket,
       (count(*) FILTER (WHERE action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.versions_compared')))::int AS opened,
       (count(*) FILTER (WHERE action IN ('secret.created', 'secret.updated', 'secret.version_restored')))::int AS changed,
       (count(*) FILTER (WHERE action = 'share_link.created'))::int AS shared
FROM audit_logs
WHERE workspace_id = @workspace_id
  AND created_at >= @since AND created_at < @until
  AND (action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                 'secret.updated', 'secret.version_restored', 'share_link.created')
       OR (action = 'secret.versions_compared' AND metadata->>'revealed' = 'true'))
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

-- name: ListBusyDays :many
-- Days in the last week on which someone opened far more secrets than they
-- usually do (ADR-095): at least 10, and 4 times their average on the other
-- days they opened any. Someone who did on fewer than 3 has no usual; for them
-- it's 25. The bounds are midnights, the last one after today.
WITH daily AS (
    SELECT a.actor_id, width_bucket(a.created_at, @bounds::timestamptz[])::int AS day,
           count(DISTINCT a.resource_id) AS n
    FROM audit_logs a
    WHERE a.workspace_id = @workspace_id
      AND a.created_at >= @since AND a.created_at < @until
      AND (a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created')
           OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true'))
      AND a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.versions_compared')
      AND a.actor_id IS NOT NULL
    GROUP BY 1, 2
), compared AS (
    SELECT d.actor_id, d.day, d.n,
           count(*) OVER w - 1 AS other_days,
           (sum(d.n) OVER w - d.n) / NULLIF(count(*) OVER w - 1, 0) AS usual
    FROM daily d
    WINDOW w AS (PARTITION BY d.actor_id)
)
SELECT c.actor_id, COALESCE(NULLIF(u.full_name, ''), u.email) AS name, c.day, c.n::int AS opened,
       (CASE WHEN c.other_days >= 3 THEN GREATEST(round(c.usual), 1) ELSE 0 END)::int AS usual
FROM compared c
JOIN users u ON u.id = c.actor_id
WHERE c.day > cardinality(@bounds::timestamptz[]) - 8
  AND CASE WHEN c.other_days >= 3 THEN c.n >= 10 AND c.n >= 4 * c.usual ELSE c.n >= 25 END
ORDER BY c.n DESC, c.day DESC, c.actor_id
LIMIT 3;

-- name: ListRecentExports :many
-- Vaults exported in the last 30 days, latest first, one row each. It's the
-- first when the log has no other in 90 days and goes back that far.
SELECT x.vault_id, x.vault_name, x.actor_id, x.name, x.at::timestamptz AS at,
       (NOT EXISTS (
           SELECT 1 FROM audit_logs o
           WHERE o.workspace_id = @workspace_id AND o.action = 'vault.exported' AND o.resource_id = x.vault_id
             AND o.created_at < x.at AND o.created_at > x.at - interval '90 days')
        AND EXISTS (
           SELECT 1 FROM audit_logs f
           WHERE f.workspace_id = @workspace_id AND f.created_at <= x.at - interval '90 days'))::bool AS is_first
FROM (
    SELECT DISTINCT ON (a.resource_id) a.resource_id AS vault_id, COALESCE(a.resource_label, '')::text AS vault_name,
           a.actor_id, COALESCE(NULLIF(u.full_name, ''), a.actor_email, '')::text AS name, a.created_at AS at
    FROM audit_logs a
    LEFT JOIN users u ON u.id = a.actor_id
    WHERE a.workspace_id = @workspace_id
      AND a.action = 'vault.exported'
      AND a.created_at > now() - interval '30 days'
    ORDER BY a.resource_id, a.created_at DESC
) x
ORDER BY x.at DESC, x.vault_id
LIMIT 3;

-- name: ListFirstOpens :many
-- Service accounts that opened secrets in the last week they never had before
-- (ADR-095). An account or a secret younger than that is new to everyone.
WITH firsts AS (
    SELECT sa.user_id, a.resource_id, min(a.created_at) AS at
    FROM service_accounts sa
    JOIN audit_logs a ON a.workspace_id = sa.workspace_id AND a.actor_id = sa.user_id
        AND a.created_at > now() - interval '7 days'
        AND (a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied')
             OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true'))
    WHERE sa.workspace_id = @workspace_id
      AND sa.deleted_at IS NULL
      AND sa.created_at < now() - interval '7 days'
      AND NOT EXISTS (
          SELECT 1 FROM audit_logs b
          WHERE b.workspace_id = a.workspace_id AND b.resource_type = 'secret' AND b.resource_id = a.resource_id
            AND b.actor_id = a.actor_id
            AND (b.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied')
             OR (b.action = 'secret.versions_compared' AND b.metadata->>'revealed' = 'true'))
            AND b.created_at <= now() - interval '7 days')
    GROUP BY sa.user_id, a.resource_id
)
SELECT f.user_id AS actor_id, u.full_name AS name, count(*)::int AS opened,
       (array_agg(s.label ORDER BY f.at DESC, s.id))[1]::text AS label, max(f.at)::timestamptz AS at
FROM firsts f
JOIN users u ON u.id = f.user_id
JOIN secrets s ON s.id = f.resource_id AND s.deleted_at IS NULL AND s.created_at < now() - interval '7 days'
GROUP BY f.user_id, u.full_name
ORDER BY max(f.at) DESC, f.user_id
LIMIT 3;

-- name: ListUnusedSecrets :many
-- Secrets nobody opened or changed in 90 days, the oldest first. None if the
-- log doesn't go back that far: then it can't tell.
WITH used AS MATERIALIZED (
    SELECT DISTINCT a.resource_id
    FROM audit_logs a
    WHERE a.workspace_id = @workspace_id
      AND a.created_at > now() - interval '90 days'
      AND (a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created')
           OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true'))
      AND a.resource_id IS NOT NULL
)
SELECT s.id, s.vault_id, v.name AS vault_name, s.label, s.created_at, count(*) OVER () AS total
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE s.workspace_id = @workspace_id
  AND s.deleted_at IS NULL
  AND s.created_at <= now() - interval '90 days'
  AND NOT EXISTS (SELECT 1 FROM used WHERE used.resource_id = s.id)
  AND EXISTS (SELECT 1 FROM audit_logs f
              WHERE f.workspace_id = @workspace_id AND f.created_at <= now() - interval '90 days')
ORDER BY s.created_at, s.id
LIMIT @page_limit;

-- name: ListMostOpened :many
-- What was opened most in the last 30 days, of what's still there.
SELECT s.id, s.vault_id, v.name AS vault_name, s.label, o.n AS opened
FROM (
    SELECT a.resource_id, count(*)::int AS n
    FROM audit_logs a
    WHERE a.workspace_id = @workspace_id
      AND a.created_at > now() - interval '30 days'
      AND (a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created')
           OR (a.action = 'secret.versions_compared' AND a.metadata->>'revealed' = 'true'))
      AND a.action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.versions_compared')
    GROUP BY a.resource_id
) o
JOIN secrets s ON s.id = o.resource_id AND s.workspace_id = @workspace_id AND s.deleted_at IS NULL
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
ORDER BY o.n DESC, s.id
LIMIT @page_limit;

-- name: ListVaultReach :many
-- How many can open each vault, the most first: whoever runs the workspace,
-- and everyone with a live grant of their own or through a group.
WITH openers AS (
    SELECT v.id AS vault_id, m.user_id
    FROM vaults v
    JOIN workspace_memberships m ON m.workspace_id = v.workspace_id
        AND m.removed_at IS NULL AND m.role IN ('owner', 'admin')
    WHERE v.workspace_id = @workspace_id AND v.deleted_at IS NULL
    UNION
    SELECT g.vault_id, g.user_id
    FROM vault_memberships g
    JOIN workspace_memberships m ON m.workspace_id = g.workspace_id AND m.user_id = g.user_id
        AND m.removed_at IS NULL
    WHERE g.workspace_id = @workspace_id
      AND g.revoked_at IS NULL
      AND (g.expires_at IS NULL OR g.expires_at > now())
), counted AS (
    SELECT o.vault_id, count(*) FILTER (WHERE u.kind = 'person') AS people,
           count(*) FILTER (WHERE u.kind = 'service') AS services
    FROM openers o JOIN users u ON u.id = o.user_id
    GROUP BY o.vault_id
)
SELECT v.id, v.name, c.people::int AS people, c.services::int AS services,
       (SELECT count(*) FROM secrets s WHERE s.vault_id = v.id AND s.deleted_at IS NULL)::int AS secrets,
       count(*) OVER () AS total
FROM counted c
JOIN vaults v ON v.id = c.vault_id AND v.deleted_at IS NULL
ORDER BY c.people + c.services DESC, lower(v.name), v.id
LIMIT @page_limit;
