package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type trashPurgeStore struct {
	pool *database.Pool
}

// NewTrashPurgeStore returns a service.TrashPurgeStore that calls the
// owner's purge_trashed_secrets function (Slice 6.5, ADR-059).
func NewTrashPurgeStore(pool *database.Pool) service.TrashPurgeStore {
	return &trashPurgeStore{pool: pool}
}

func (s *trashPurgeStore) PurgeTrashedSecrets(ctx context.Context, olderThan time.Duration, batch int) (int, error) {
	n, err := sqlc.New(s.pool).PurgeTrashedSecrets(ctx, sqlc.PurgeTrashedSecretsParams{
		OlderThan: pgtype.Interval{Microseconds: olderThan.Microseconds(), Valid: true},
		BatchSize: clampInt32(batch),
	})
	return int(n), err
}

// NewTrashDeleteStore returns a service.TrashDeleteStore that calls the
// owner's delete_from_trash function (ADR-098).
func NewTrashDeleteStore(pool *database.Pool) service.TrashDeleteStore {
	return &trashPurgeStore{pool: pool}
}

func (s *trashPurgeStore) DeleteFromTrash(ctx context.Context, workspaceID, userID uuid.UUID, secretIDs, vaultIDs []uuid.UUID) (int, error) {
	info := service.RequestInfoFrom(ctx)
	q := sqlc.New(s.pool)
	if tx, ok := txFromContext(ctx); ok {
		q = sqlc.New(tx)
	}
	n, err := q.DeleteFromTrash(ctx, sqlc.DeleteFromTrashParams{
		WorkspaceID: toPgUUID(workspaceID), ByUser: toPgUUID(userID),
		SecretIds: toPgUUIDs(secretIDs), VaultIds: toPgUUIDs(vaultIDs),
		FromIp: requestIP(info), WithAgent: optNonEmpty(info.UserAgent),
	})
	return int(n), err
}

func (s *trashPurgeStore) PurgeDeletedVaults(ctx context.Context, olderThan time.Duration, batch int) (int, error) {
	n, err := sqlc.New(s.pool).PurgeDeletedVaults(ctx, sqlc.PurgeDeletedVaultsParams{
		OlderThan: pgtype.Interval{Microseconds: olderThan.Microseconds(), Valid: true},
		BatchSize: clampInt32(batch),
	})
	return int(n), err
}
