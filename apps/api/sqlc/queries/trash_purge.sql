-- name: PurgeTrashedSecrets :one
-- Deletes up to batch_size secrets trashed longer ago than older_than,
-- through the owner's function (migration 000034, ADR-059).
SELECT purge_trashed_secrets(sqlc.arg(older_than)::interval, sqlc.arg(batch_size)::int)::int AS purged;

-- name: PurgeDeletedVaults :one
-- Deletes up to batch_size vaults deleted longer ago than older_than, or in a
-- workspace that was, with all they hold, through the owner's function
-- (migration 000056, ADR-085).
SELECT purge_deleted_vaults(sqlc.arg(older_than)::interval, sqlc.arg(batch_size)::int)::int AS purged;

-- name: DeleteFromTrash :one
-- Deletes the named secrets and vaults for good, those a day in the trash, and
-- counts them, through the owner's function (migration 000068, ADR-098).
SELECT delete_from_trash(@workspace_id::uuid, @secret_ids::uuid[], @vault_ids::uuid[], @by_user::uuid, sqlc.narg(from_ip)::inet, sqlc.narg(with_agent)::text)::int AS deleted;
