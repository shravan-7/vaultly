-- name: PurgeTrashedSecrets :one
-- Deletes up to batch_size secrets trashed longer ago than older_than,
-- through the owner's function (migration 000034, ADR-059).
SELECT purge_trashed_secrets(sqlc.arg(older_than)::interval, sqlc.arg(batch_size)::int)::int AS purged;
