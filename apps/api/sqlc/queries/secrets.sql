-- Secret queries (Slice 1.4). Every query is scoped by vault_id AND
-- workspace_id (SECURITY.md §8, layer 1). fields_enc is selected only by the
-- queries that need it; list and metadata reads never touch ciphertext.

-- name: CreateSecret :one
INSERT INTO secrets (id, vault_id, workspace_id, type, label, description, tags,
                     environment_tag, current_version_id, expires_at, created_by)
VALUES (@id, @vault_id, @workspace_id, @type, @label, @description, @tags::text[],
        @environment_tag, @current_version_id, sqlc.narg(expires_at), @created_by)
RETURNING *;

-- name: CreateSecretVersion :one
INSERT INTO secret_versions (id, secret_id, workspace_id, version_number, fields_enc, created_by)
VALUES (@id, @secret_id, @workspace_id, @version_number, @fields_enc, @created_by)
RETURNING *;

-- name: ListSecrets :many
-- One page of a vault's secrets, most recently updated first. Without a
-- status filter, trashed secrets are left out. tags matches secrets carrying
-- every given tag; search is a case-insensitive substring of the label,
-- description or any tag.
SELECT s.*, cv.version_number AS current_version_number, count(*) OVER () AS total_count
FROM secrets s
LEFT JOIN secret_versions cv ON cv.id = s.current_version_id
WHERE s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
  AND (sqlc.narg(type)::secret_type IS NULL OR s.type = sqlc.narg(type)::secret_type)
  AND (sqlc.narg(environment_tag)::environment_tag IS NULL
       OR s.environment_tag = sqlc.narg(environment_tag)::environment_tag)
  -- The status filter uses the effective status: an active secret past its
  -- expiry counts as expired even before the daily job flips it.
  AND ((sqlc.narg(status)::secret_status IS NULL AND s.status <> 'trashed')
       OR (CASE WHEN s.status = 'active' AND s.expires_at <= now()
                THEN 'expired'::secret_status ELSE s.status END) = sqlc.narg(status)::secret_status)
  AND (cardinality(@tags::text[]) = 0 OR s.tags @> @tags::text[])
  AND (@search::text = ''
       OR s.label ILIKE '%' || @search::text || '%'
       OR s.description ILIKE '%' || @search::text || '%'
       OR EXISTS (SELECT 1 FROM unnest(s.tags) AS t(tag) WHERE t.tag ILIKE '%' || @search::text || '%'))
ORDER BY s.updated_at DESC, s.id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountSecrets :one
-- ListSecrets' filtered total, for a page past the end.
SELECT count(*)::int
FROM secrets s
WHERE s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
  AND (sqlc.narg(type)::secret_type IS NULL OR s.type = sqlc.narg(type)::secret_type)
  AND (sqlc.narg(environment_tag)::environment_tag IS NULL
       OR s.environment_tag = sqlc.narg(environment_tag)::environment_tag)
  -- The status filter uses the effective status: an active secret past its
  -- expiry counts as expired even before the daily job flips it.
  AND ((sqlc.narg(status)::secret_status IS NULL AND s.status <> 'trashed')
       OR (CASE WHEN s.status = 'active' AND s.expires_at <= now()
                THEN 'expired'::secret_status ELSE s.status END) = sqlc.narg(status)::secret_status)
  AND (cardinality(@tags::text[]) = 0 OR s.tags @> @tags::text[])
  AND (@search::text = ''
       OR s.label ILIKE '%' || @search::text || '%'
       OR s.description ILIKE '%' || @search::text || '%'
       OR EXISTS (SELECT 1 FROM unnest(s.tags) AS t(tag) WHERE t.tag ILIKE '%' || @search::text || '%'));

-- name: GetSecret :one
-- Includes trashed secrets, so the trash can be viewed and restored.
SELECT s.*, cv.version_number AS current_version_number
FROM secrets s
LEFT JOIN secret_versions cv ON cv.id = s.current_version_id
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
SELECT v.id, v.secret_id, v.version_number, v.version_label, v.created_by, v.created_at,
       COALESCE(u.email, '')::text AS created_by_email
FROM secret_versions v
JOIN secrets s ON s.id = v.secret_id
LEFT JOIN users u ON u.id = v.created_by
WHERE v.secret_id = @secret_id
  AND s.vault_id = @vault_id
  AND s.workspace_id = @workspace_id
ORDER BY v.version_number DESC;

-- name: GetSecretVersion :one
SELECT v.*, COALESCE(u.email, '')::text AS created_by_email
FROM secret_versions v
JOIN secrets s ON s.id = v.secret_id
LEFT JOIN users u ON u.id = v.created_by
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
    -- A new or cleared expiry re-opens an expired secret; Slice 1.6's job
    -- re-expires it when its date passes.
    status             = CASE WHEN @set_expires_at::bool AND status = 'expired'
                                   AND (sqlc.narg(expires_at) IS NULL OR sqlc.narg(expires_at) > now())
                              THEN 'active'::secret_status ELSE status END,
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
-- become 'expired'. updated_at is left alone: nobody edited them. Returns
-- them so the job can record a system event for each (ADR-035).
UPDATE secrets
SET status = 'expired'
WHERE status = 'active'
  AND expires_at IS NOT NULL
  AND expires_at <= now()
RETURNING id, workspace_id, vault_id, label, expires_at;

-- name: ListWorkspaceTags :many
-- Every tag in use in a workspace (live vaults, untrashed secrets) with how
-- many secrets carry it, most used first: the tag autocomplete.
SELECT t.tag::text AS tag, count(*)::int AS secret_count
FROM secrets s
JOIN vaults v ON v.id = s.vault_id
CROSS JOIN LATERAL unnest(s.tags) AS t(tag)
WHERE s.workspace_id = @workspace_id
  AND s.status <> 'trashed'
  AND v.deleted_at IS NULL
GROUP BY t.tag
ORDER BY count(*) DESC, t.tag
LIMIT 200;

-- name: ListLegacySealedVersions :many
-- Versions still sealed with the secret-only binding (no "v2:" prefix,
-- ADR-038), a batch at a time, for the reseal command.
SELECT id, secret_id, fields_enc
FROM secret_versions
WHERE fields_enc NOT LIKE 'v2:%'
ORDER BY id
LIMIT @page_limit;

-- name: CountLegacySealedVersions :one
SELECT count(*) FROM secret_versions WHERE fields_enc NOT LIKE 'v2:%';

-- name: ReplaceSecretVersionCiphertext :execrows
-- Re-seals one version in place. Conditional on the old blob, so concurrent
-- or repeated runs never overwrite each other. The values don't change; only
-- the binding does.
UPDATE secret_versions
SET fields_enc = @new_enc
WHERE id = @id
  AND fields_enc = @old_enc;
