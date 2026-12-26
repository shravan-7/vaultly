-- Secret queries (Slice 1.4). Every query is scoped by vault_id AND
-- workspace_id (SECURITY.md §8, layer 1). fields_enc is selected only by the
-- queries that need it; list and metadata reads never touch ciphertext.

-- name: CreateSecret :one
INSERT INTO secrets (id, vault_id, workspace_id, type, label, description, tags,
                     environment_tag, current_version_id, expires_at, created_by,
                     expiry_warned_at, origin_id, rotate_every_days, rotated_at)
VALUES (@id, @vault_id, @workspace_id, @type, @label, @description, @tags::text[],
        @environment_tag, @current_version_id, sqlc.narg(expires_at), @created_by,
        -- An expiry set less than 7 days away is warned of at once: whoever set
        -- it knows, and nobody is emailed straight away (Slice 5.3).
        CASE WHEN sqlc.narg(expires_at)::timestamptz < now() + interval '7 days' THEN now() END,
        sqlc.narg(origin_id), sqlc.narg(rotate_every_days),
        COALESCE(sqlc.narg(rotated_at)::timestamptz, now()))
RETURNING *;

-- name: CreateSecretVersion :one
INSERT INTO secret_versions (id, secret_id, workspace_id, version_number, fields_enc, created_by,
                             restored_from_version_id, values_since)
VALUES (@id, @secret_id, @workspace_id, @version_number, @fields_enc, @created_by,
        sqlc.narg(restored_from_version_id), COALESCE(sqlc.narg(values_since)::timestamptz, now()))
RETURNING *;

-- name: CreateSecrets :batchexec
-- CreateSecret for many, sent together.
INSERT INTO secrets (id, vault_id, workspace_id, type, label, description, tags,
                     environment_tag, current_version_id, expires_at, created_by,
                     expiry_warned_at, origin_id, rotate_every_days, rotated_at)
VALUES (@id, @vault_id, @workspace_id, @type, @label, @description, @tags::text[],
        @environment_tag, @current_version_id, sqlc.narg(expires_at), @created_by,
        -- An expiry set less than 7 days away is warned of at once: whoever set
        -- it knows, and nobody is emailed straight away (Slice 5.3).
        CASE WHEN sqlc.narg(expires_at)::timestamptz < now() + interval '7 days' THEN now() END,
        sqlc.narg(origin_id), sqlc.narg(rotate_every_days),
        COALESCE(sqlc.narg(rotated_at)::timestamptz, now()));

-- name: CreateSecretVersions :batchexec
INSERT INTO secret_versions (id, secret_id, workspace_id, version_number, fields_enc, created_by,
                             restored_from_version_id, values_since)
VALUES (@id, @secret_id, @workspace_id, @version_number, @fields_enc, @created_by,
        sqlc.narg(restored_from_version_id), COALESCE(sqlc.narg(values_since)::timestamptz, now()));

-- name: ListSecretVersionValues :many
-- Every version's ciphertext, oldest first: to tell which values are new.
SELECT v.*
FROM secret_versions v
JOIN secrets s ON s.id = v.secret_id
WHERE v.secret_id = @secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
ORDER BY v.version_number;

-- name: ListSecrets :many
-- One page of a vault's secrets, most recently updated first (best search
-- match first when searching). Without a status filter, trashed secrets are
-- left out. Several values of a filter are ORed, filters are ANDed. The
-- cursor (after_*) pages by key, page_offset by position (the legacy page
-- parameter).
SELECT s.*, cv.version_number AS current_version_number, r.rank AS search_rank,
       count(*) OVER () AS total_count
FROM secrets s
LEFT JOIN secret_versions cv ON cv.id = s.current_version_id
CROSS JOIN LATERAL (
    -- Label matches rank above description matches above tag matches.
    SELECT CASE
               WHEN @search::text = '' OR @sort::text <> '' THEN 0
               WHEN s.label ILIKE '%' || @search::text || '%' THEN 3
               WHEN s.description ILIKE '%' || @search::text || '%' THEN 2
               ELSE 1
           END AS rank
) r
WHERE s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
  AND (cardinality(@types::text[]) = 0 OR s.type::text = ANY(@types::text[]))
  AND (cardinality(@environments::text[]) = 0 OR s.environment_tag::text = ANY(@environments::text[]))
  -- The status filter uses the effective status: an active secret past its
  -- expiry counts as expired even before the daily job flips it.
  AND ((cardinality(@statuses::text[]) = 0 AND s.status <> 'trashed')
       OR (CASE WHEN s.status = 'active' AND s.expires_at <= now()
                THEN 'expired'::secret_status ELSE s.status END)::text = ANY(@statuses::text[]))
  -- expiring: active and expiring within 7 days (Slice 5.3).
  AND (NOT @expiring_only::bool
       OR (s.status = 'active' AND s.expires_at > now() AND s.expires_at <= now() + interval '7 days'))
  -- Tags: every given tag, or (tag_any) at least one.
  AND (cardinality(@tags::text[]) = 0
       OR (CASE WHEN @tag_any::bool THEN s.tags && @tags::text[] ELSE s.tags @> @tags::text[] END))
  -- Search: a substring of the label, description or any tag. Indexed by the
  -- trigram indexes of migration 000029 for 3 or more characters.
  AND (@search::text = ''
       OR s.label ILIKE '%' || @search::text || '%'
       OR s.description ILIKE '%' || @search::text || '%'
       OR secret_tags_text(s.tags) ILIKE '%' || @search::text || '%')
  -- Keyset paging on the sort: by name (label, id), by expiry (the ones that
  -- never do last, id), else (rank DESC, updated_at DESC, id), with rank 0
  -- throughout when there is no search or a sort was asked for.
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR CASE @sort::text
              WHEN 'name' THEN (lower(s.label), s.id) > (lower(@after_label::text), sqlc.narg(after_id)::uuid)
              WHEN 'expiry' THEN (COALESCE(s.expires_at, 'infinity'), s.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
              ELSE r.rank < sqlc.narg(after_rank)::int
                   OR (r.rank = sqlc.narg(after_rank)::int
                       AND (s.updated_at < sqlc.narg(after_at)::timestamptz
                            OR (s.updated_at = sqlc.narg(after_at)::timestamptz AND s.id > sqlc.narg(after_id)::uuid)))
          END)
ORDER BY r.rank DESC,
         CASE WHEN @sort::text = 'name' THEN lower(s.label) END,
         CASE WHEN @sort::text = 'expiry' THEN COALESCE(s.expires_at, 'infinity') END,
         CASE WHEN @sort::text NOT IN ('name', 'expiry') THEN s.updated_at END DESC,
         s.id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountSecrets :one
-- ListSecrets' filtered total, for a page past the end.
SELECT count(*)::int
FROM secrets s
WHERE s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
  AND (cardinality(@types::text[]) = 0 OR s.type::text = ANY(@types::text[]))
  AND (cardinality(@environments::text[]) = 0 OR s.environment_tag::text = ANY(@environments::text[]))
  -- The status filter uses the effective status: an active secret past its
  -- expiry counts as expired even before the daily job flips it.
  AND ((cardinality(@statuses::text[]) = 0 AND s.status <> 'trashed')
       OR (CASE WHEN s.status = 'active' AND s.expires_at <= now()
                THEN 'expired'::secret_status ELSE s.status END)::text = ANY(@statuses::text[]))
  -- expiring: active and expiring within 7 days (Slice 5.3).
  AND (NOT @expiring_only::bool
       OR (s.status = 'active' AND s.expires_at > now() AND s.expires_at <= now() + interval '7 days'))
  -- Tags: every given tag, or (tag_any) at least one.
  AND (cardinality(@tags::text[]) = 0
       OR (CASE WHEN @tag_any::bool THEN s.tags && @tags::text[] ELSE s.tags @> @tags::text[] END))
  -- Search: a substring of the label, description or any tag. Indexed by the
  -- trigram indexes of migration 000029 for 3 or more characters.
  AND (@search::text = ''
       OR s.label ILIKE '%' || @search::text || '%'
       OR s.description ILIKE '%' || @search::text || '%'
       OR secret_tags_text(s.tags) ILIKE '%' || @search::text || '%')
;

-- name: SearchWorkspaceSecrets :many
-- Secrets across every vault the viewer can open (Slice 5.4), with the same
-- filters, ranking and cursor as ListSecrets. Scoping follows
-- ListWorkspaceTags: can_open_vault, vaults not deleted, secrets not trashed
-- unless a status filter asks for them. Access is decided once per vault, not
-- once per matching secret: ten times faster on 20,000 secrets (Slice 11.4).
SELECT s.*, cv.version_number AS current_version_number, r.rank AS search_rank,
       v.name AS vault_name
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
LEFT JOIN secret_versions cv ON cv.id = s.current_version_id
CROSS JOIN LATERAL (
    -- Label matches rank above description matches above tag matches.
    SELECT CASE
               WHEN @search::text = '' OR @sort::text <> '' THEN 0
               WHEN s.label ILIKE '%' || @search::text || '%' THEN 3
               WHEN s.description ILIKE '%' || @search::text || '%' THEN 2
               ELSE 1
           END AS rank
) r
WHERE s.workspace_id = @workspace_id
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND (cardinality(@vault_ids::uuid[]) = 0 OR o.id = ANY(@vault_ids::uuid[]))
        AND can_open_vault(o.id, @viewer_id)))
  AND (NOT @favorites_only::bool
       OR EXISTS (SELECT 1 FROM secret_favorites f WHERE f.user_id = @viewer_id AND f.secret_id = s.id))
  AND (cardinality(@types::text[]) = 0 OR s.type::text = ANY(@types::text[]))
  AND (cardinality(@environments::text[]) = 0 OR s.environment_tag::text = ANY(@environments::text[]))
  -- The status filter uses the effective status: an active secret past its
  -- expiry counts as expired even before the daily job flips it.
  AND ((cardinality(@statuses::text[]) = 0 AND s.status <> 'trashed')
       OR (CASE WHEN s.status = 'active' AND s.expires_at <= now()
                THEN 'expired'::secret_status ELSE s.status END)::text = ANY(@statuses::text[]))
  -- expiring: active and expiring within that many days (Slice 5.3).
  AND (NOT @expiring_only::bool
       OR (s.status = 'active' AND s.expires_at > now() AND s.expires_at <= now() + make_interval(days => @expiring_days::int)))
  -- Tags: every given tag, or (tag_any) at least one.
  AND (cardinality(@tags::text[]) = 0
       OR (CASE WHEN @tag_any::bool THEN s.tags && @tags::text[] ELSE s.tags @> @tags::text[] END))
  -- Search: a substring of the label, description or any tag. Indexed by the
  -- trigram indexes of migration 000029 for 3 or more characters.
  AND (@search::text = ''
       OR s.label ILIKE '%' || @search::text || '%'
       OR s.description ILIKE '%' || @search::text || '%'
       OR secret_tags_text(s.tags) ILIKE '%' || @search::text || '%')
  -- Keyset paging on the sort: by name (label, id), by expiry (the ones that
  -- never do last, id), else (rank DESC, updated_at DESC, id), with rank 0
  -- throughout when there is no search or a sort was asked for.
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR CASE @sort::text
              WHEN 'name' THEN (lower(s.label), s.id) > (lower(@after_label::text), sqlc.narg(after_id)::uuid)
              WHEN 'expiry' THEN (COALESCE(s.expires_at, 'infinity'), s.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
              ELSE r.rank < sqlc.narg(after_rank)::int
                   OR (r.rank = sqlc.narg(after_rank)::int
                       AND (s.updated_at < sqlc.narg(after_at)::timestamptz
                            OR (s.updated_at = sqlc.narg(after_at)::timestamptz AND s.id > sqlc.narg(after_id)::uuid)))
          END)
ORDER BY r.rank DESC,
         CASE WHEN @sort::text = 'name' THEN lower(s.label) END,
         CASE WHEN @sort::text = 'expiry' THEN COALESCE(s.expires_at, 'infinity') END,
         CASE WHEN @sort::text NOT IN ('name', 'expiry') THEN s.updated_at END DESC,
         s.id
LIMIT @page_limit;

-- name: GetSecret :one
-- Includes trashed secrets, so the trash can be viewed and restored.
SELECT sqlc.embed(s), cv.version_number AS current_version_number
FROM secrets s
LEFT JOIN secret_versions cv ON cv.id = s.current_version_id
WHERE s.id = @id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id;

-- name: GetSecretWithVersion :one
-- A secret and its current version, from the same moment.
SELECT sqlc.embed(s), sqlc.embed(v)
FROM secrets s
JOIN secret_versions v ON v.id = s.current_version_id
WHERE s.id = @id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id;

-- name: GetCurrentSecretVersion :one
SELECT v.*
FROM secret_versions v
JOIN secrets s ON s.current_version_id = v.id
WHERE s.id = @secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id;

-- name: LockSecretForUpdate :one
-- Locks a live (untrashed) secret's row for an edit. Concurrent edits
-- serialize here, so version numbers never collide. Deliberately no join: a
-- transaction that waited on this lock re-checks only the locked row, and a
-- joined version row would still be the pre-wait one, so the re-check would
-- drop the secret. The current version is read by the next statement.
SELECT id, type, current_version_id
FROM secrets
WHERE id = @id
  AND vault_id = @vault_id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL
FOR UPDATE;

-- name: GetSecretVersionByID :one
SELECT *
FROM secret_versions
WHERE id = @id
  AND workspace_id = @workspace_id;

-- name: ListSecretVersions :many
-- A secret's history, newest first, with each creator's email. Scoped
-- through the secret, so a version is only reachable via its own vault.
-- With label_q, only versions whose label contains it (case-insensitive);
-- created_from / created_to bound the date (Slice 5.6). restored_from_number
-- is the number of the version a restore copied.
SELECT v.id, v.secret_id, v.version_number, v.version_label, v.created_by, v.created_at,
       v.restored_from_version_id, src.version_number AS restored_from_number,
       (CASE WHEN u.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(u.email, '') END)::text AS created_by_email
FROM secret_versions v
JOIN secrets s ON s.id = v.secret_id
LEFT JOIN users u ON u.id = v.created_by
LEFT JOIN secret_versions src ON src.id = v.restored_from_version_id
WHERE v.secret_id = @secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
  AND (@label_q::text = '' OR v.version_label ILIKE '%' || @label_q::text || '%')
  AND (sqlc.narg(created_from)::timestamptz IS NULL OR v.created_at >= sqlc.narg(created_from)::timestamptz)
  AND (sqlc.narg(created_to)::timestamptz IS NULL OR v.created_at <= sqlc.narg(created_to)::timestamptz)
ORDER BY v.version_number DESC;

-- name: GetSecretVersion :one
SELECT v.*, src.version_number AS restored_from_number,
       (CASE WHEN u.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(u.email, '') END)::text AS created_by_email
FROM secret_versions v
JOIN secrets s ON s.id = v.secret_id
LEFT JOIN users u ON u.id = v.created_by
LEFT JOIN secret_versions src ON src.id = v.restored_from_version_id
WHERE v.id = @id
  AND v.secret_id = @secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id;

-- name: SetSecretVersionLabel :execrows
-- The label is a version's only mutable attribute; its values never change.
UPDATE secret_versions v
SET version_label = sqlc.narg(version_label)
FROM secrets s
WHERE v.id = @id
  AND v.secret_id = @secret_id
  AND s.id = v.secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id;

-- name: UpdateSecret :exec
-- Partial update: a NULL argument keeps the current value. expires_at is
-- replaced (possibly with NULL, clearing it) only when set_expires_at is true.
UPDATE secrets
SET label              = COALESCE(sqlc.narg(label), label),
    description        = COALESCE(sqlc.narg(description), description),
    tags               = COALESCE(sqlc.narg(tags)::text[], tags),
    environment_tag    = COALESCE(sqlc.narg(environment_tag)::environment_tag, environment_tag),
    current_version_id = COALESCE(sqlc.narg(current_version_id), current_version_id),
    expires_at         = CASE WHEN @set_expires_at::bool THEN sqlc.narg(expires_at) ELSE expires_at END,
    -- A new or cleared expiry date gets its own warning (ADR-046's pattern),
    -- unless it is already less than 7 days away: then whoever set it knows.
    expiry_warned_at   = CASE WHEN @set_expires_at::bool
                                   AND expires_at IS DISTINCT FROM sqlc.narg(expires_at)::timestamptz
                              THEN CASE WHEN sqlc.narg(expires_at)::timestamptz < now() + interval '7 days'
                                        THEN now() END
                              ELSE expiry_warned_at END,
    -- A new or cleared expiry re-opens an expired secret; Slice 1.6's job
    -- re-expires it when its date passes.
    status             = CASE WHEN @set_expires_at::bool AND status = 'expired'
                                   AND (sqlc.narg(expires_at) IS NULL OR sqlc.narg(expires_at) > now())
                              THEN 'active'::secret_status ELSE status END,
    rotate_every_days  = CASE WHEN @set_rotate_every::bool THEN sqlc.narg(rotate_every_days) ELSE rotate_every_days END,
    rotated_at         = CASE WHEN @rotated::bool THEN now() ELSE rotated_at END,
    -- New values, or another interval, get their own reminder.
    rotation_warned_at = CASE WHEN @rotated::bool
                                   OR (@set_rotate_every::bool
                                       AND rotate_every_days IS DISTINCT FROM sqlc.narg(rotate_every_days)::int)
                              THEN NULL ELSE rotation_warned_at END,
    updated_at         = now()
WHERE id = @id
  AND vault_id = @vault_id
  AND workspace_id = @workspace_id
  AND deleted_at IS NULL;

-- name: TrashSecret :one
-- Into the trash. Its share links are revoked in the same statement, so they
-- stay dead if the secret is restored (ADR-036). trashed is 0 when there was
-- no such untrashed secret.
WITH trashed AS (
    UPDATE secrets AS sec
    SET status = 'trashed', deleted_at = now(), updated_at = now()
    WHERE sec.id = @id
      AND sec.vault_id = @vault_id
      AND sec.workspace_id = @workspace_id
      AND sec.deleted_at IS NULL
    RETURNING sec.id AS secret_id
), revoked AS (
    UPDATE share_links AS l
    SET revoked_at = now()
    WHERE l.secret_id IN (SELECT t.secret_id FROM trashed AS t)
      AND l.revoked_at IS NULL
    RETURNING l.id
)
SELECT (SELECT count(*) FROM trashed)::bigint AS trashed,
       (SELECT count(*) FROM revoked)::bigint AS revoked_links;

-- name: MoveSecret :one
-- Into another vault of the workspace (tenancy_fixed refuses any other). Its
-- share links are revoked: they were made for those who could open the first
-- vault. moved is 0 when there was no such untrashed secret.
WITH moved AS (
    UPDATE secrets AS sec
    SET vault_id = @to_vault_id, updated_at = now()
    WHERE sec.id = @id
      AND sec.vault_id = @vault_id
      AND sec.workspace_id = @workspace_id
      AND sec.deleted_at IS NULL
    RETURNING sec.id AS secret_id
), revoked AS (
    UPDATE share_links AS l
    SET revoked_at = now()
    WHERE l.secret_id IN (SELECT m.secret_id FROM moved AS m)
      AND l.revoked_at IS NULL
    RETURNING l.id
)
SELECT (SELECT count(*) FROM moved)::bigint AS moved,
       (SELECT count(*) FROM revoked)::bigint AS revoked_links;

-- name: GetSecretVault :one
-- Which vault a secret is in now, for a link from before it was moved.
SELECT vault_id FROM secrets WHERE id = @id AND workspace_id = @workspace_id;

-- name: RestoreSecret :execrows
-- Out of the trash: active, or expired if its date passed meanwhile.
UPDATE secrets
SET status = CASE WHEN expires_at IS NOT NULL AND expires_at <= now()
                  THEN 'expired'::secret_status ELSE 'active'::secret_status END,
    deleted_at = NULL,
    updated_at = now()
WHERE id = @id
  AND vault_id = @vault_id
  AND workspace_id = @workspace_id
  AND deleted_at IS NOT NULL;

-- name: ExpireDueSecrets :many
-- The daily expiry job (Slice 1.6): active secrets whose expiry has passed
-- become 'expired', the longest due first. updated_at is left alone: nobody
-- edited them. Returns them so the job can record a system event for each
-- (ADR-035).
WITH due AS MATERIALIZED (
    SELECT d.id FROM secrets d
    WHERE d.status = 'active'
      AND d.expires_at IS NOT NULL
      AND d.expires_at <= now()
    ORDER BY d.expires_at
    LIMIT @batch
    FOR UPDATE
)
UPDATE secrets s
SET status = 'expired'
FROM due
WHERE s.id = due.id
RETURNING s.id, s.workspace_id, s.vault_id, s.label, s.expires_at;

-- name: ListWorkspaceTags :many
-- Every tag in use in a workspace (live vaults the user can open, untrashed
-- secrets) with how many secrets carry it, most used first: the tag
-- autocomplete.
SELECT t.tag::text AS tag, count(*)::int AS secret_count
FROM secrets s
JOIN vaults v ON v.id = s.vault_id
CROSS JOIN LATERAL unnest(s.tags) AS t(tag)
WHERE s.workspace_id = @workspace_id
  AND s.status <> 'trashed'
  AND v.deleted_at IS NULL
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @user_id)))
GROUP BY t.tag
ORDER BY count(*) DESC, t.tag
LIMIT 200;

-- name: ClaimSecretExpiryWarnings :many
-- The expiry job's warning (Slice 5.3): live secrets expiring within 7 days
-- and not yet warned of are marked warned and returned, so each is warned of
-- once per expiry date, even if two workers run at once (SKIP LOCKED).
-- Trashed secrets, and those in deleted vaults or workspaces, are left alone.
WITH due AS (
    SELECT s.id
    FROM secrets s
    JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
    JOIN workspaces w ON w.id = s.workspace_id AND w.deleted_at IS NULL
    WHERE s.status = 'active'
      AND s.deleted_at IS NULL
      AND s.expiry_warned_at IS NULL
      AND s.expires_at > now()
      AND s.expires_at <= now() + interval '7 days'
    ORDER BY s.expires_at, s.id
    LIMIT @batch_size
    FOR UPDATE OF s SKIP LOCKED
)
UPDATE secrets s
SET expiry_warned_at = now()
FROM due, vaults v, workspaces w
WHERE s.id = due.id
  AND v.id = s.vault_id
  AND w.id = s.workspace_id
RETURNING s.id, s.workspace_id, s.vault_id, s.created_by, s.expires_at, s.label,
          v.name AS vault_name, w.name AS workspace_name;

-- name: ClaimSecretRotationReminders :many
-- Live secrets whose values are older than they should be (ADR-089), marked
-- reminded of and returned: once until the values or the interval change.
WITH due AS (
    SELECT s.id
    FROM secrets s
    JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
    JOIN workspaces w ON w.id = s.workspace_id AND w.deleted_at IS NULL
    WHERE s.deleted_at IS NULL
      AND s.rotation_warned_at IS NULL
      AND s.rotate_every_days IS NOT NULL
      AND s.rotated_at + make_interval(days => s.rotate_every_days) <= now()
    ORDER BY s.rotated_at, s.id
    LIMIT @batch_size
    FOR UPDATE OF s SKIP LOCKED
)
UPDATE secrets s
SET rotation_warned_at = now()
FROM due, vaults v, workspaces w
WHERE s.id = due.id
  AND v.id = s.vault_id
  AND w.id = s.workspace_id
RETURNING s.id, s.workspace_id, s.vault_id, s.created_by, s.label,
          (s.rotated_at + make_interval(days => s.rotate_every_days))::timestamptz AS due_at,
          v.name AS vault_name, w.name AS workspace_name;

-- name: ListSecretIDsForHealth :many
-- Live secrets in the vaults the viewer can open, longest unchanged first
-- (ADR-089), and how many there are.
SELECT s.id, count(*) OVER () AS total_count
FROM secrets s
WHERE s.workspace_id = @workspace_id
  AND s.deleted_at IS NULL
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @viewer_id)))
ORDER BY s.rotated_at, s.id
LIMIT @page_limit;

-- name: ListSecretsForHealth :many
-- Those of ids that are still live, with their current values' ciphertext,
-- in the same order.
SELECT s.*, cv.version_number AS current_version_number, cv.id AS version_id, cv.fields_enc,
       v.name AS vault_name
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
JOIN secret_versions cv ON cv.id = s.current_version_id
WHERE s.workspace_id = @workspace_id
  AND s.deleted_at IS NULL
  AND s.id = ANY(@ids::uuid[])
ORDER BY s.rotated_at, s.id;

-- name: ListSecretExpiryRecipients :many
-- Who is told that a secret expires: the workspace's current owners and
-- admins, and the secret's creator if they are still a member who can open
-- the vault. Resolved when the warning is claimed.
SELECT u.id, u.email
FROM workspace_memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = @workspace_id
  AND m.removed_at IS NULL
  AND (m.role IN ('owner', 'admin')
       OR (m.user_id = @created_by AND can_open_vault(@vault_id, m.user_id)))
ORDER BY u.email;

-- name: ListExpiringSecrets :many
-- The next secrets to expire in a workspace, in the vaults the viewer can
-- open (the dashboard's card, Slice 5.3).
SELECT s.id, s.vault_id, s.type, s.label, s.expires_at, v.name AS vault_name
FROM secrets s
JOIN vaults v ON v.id = s.vault_id AND v.deleted_at IS NULL
WHERE s.workspace_id = @workspace_id
  AND s.status = 'active'
  AND s.deleted_at IS NULL
  AND s.expires_at > now()
  AND s.expires_at <= now() + interval '7 days'
  AND s.vault_id = ANY(ARRAY(
      SELECT o.id FROM vaults o
      WHERE o.workspace_id = @workspace_id AND o.deleted_at IS NULL
        AND can_open_vault(o.id, @viewer_id)))
ORDER BY s.expires_at, s.id
LIMIT @page_limit;
