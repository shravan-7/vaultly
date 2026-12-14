-- Master key rotation (Slice 6.4, ADR-058). Run by the owner role through
-- `migrate rotate-keys`. "Stale" means sealed with a key other than the
-- active one: the value doesn't start with the active key's prefix. Base64
-- has no ':', so a legacy value (key 1, no prefix) never matches one.

-- name: CountStaleSecretVersions :one
SELECT count(*) FROM secret_versions WHERE NOT starts_with(fields_enc, sqlc.arg(active_prefix)::text);

-- name: ListStaleSecretVersions :many
SELECT id, secret_id, fields_enc FROM secret_versions
WHERE NOT starts_with(fields_enc, sqlc.arg(active_prefix)::text) AND id > sqlc.arg(after_id)::uuid
ORDER BY id
LIMIT sqlc.arg(batch_size)::int;

-- name: EnableReencrypt :exec
-- Opens the version trigger's re-encryption door for this transaction only;
-- the trigger also requires the owner's privileges (000033).
SELECT set_config('vaultly.reencrypt', 'on', true);

-- name: ReencryptSecretVersion :execrows
-- Compare-and-swap: a row that changed since it was read is left alone.
UPDATE secret_versions SET fields_enc = sqlc.arg(new_enc)::text
WHERE id = sqlc.arg(id)::uuid AND fields_enc = sqlc.arg(old_enc)::text;

-- name: CountStaleTOTPSecrets :one
SELECT count(*) FROM users
WHERE (totp_secret_enc IS NOT NULL AND NOT starts_with(totp_secret_enc, sqlc.arg(active_prefix)::text))
   OR (totp_pending_secret_enc IS NOT NULL AND NOT starts_with(totp_pending_secret_enc, sqlc.arg(active_prefix)::text));

-- name: ListStaleTOTPSecrets :many
SELECT id, totp_secret_enc, totp_pending_secret_enc FROM users
WHERE ((totp_secret_enc IS NOT NULL AND NOT starts_with(totp_secret_enc, sqlc.arg(active_prefix)::text))
    OR (totp_pending_secret_enc IS NOT NULL AND NOT starts_with(totp_pending_secret_enc, sqlc.arg(active_prefix)::text)))
  AND id > sqlc.arg(after_id)::uuid
ORDER BY id
LIMIT sqlc.arg(batch_size)::int;

-- name: ReencryptTOTPSecrets :execrows
-- Compare-and-swap on both columns: a concurrent enrolment wins, and the
-- next run picks the row up again.
UPDATE users
SET totp_secret_enc = sqlc.narg(new_secret), totp_pending_secret_enc = sqlc.narg(new_pending)
WHERE id = sqlc.arg(id)::uuid
  AND totp_secret_enc IS NOT DISTINCT FROM sqlc.narg(old_secret)::text
  AND totp_pending_secret_enc IS NOT DISTINCT FROM sqlc.narg(old_pending)::text;
