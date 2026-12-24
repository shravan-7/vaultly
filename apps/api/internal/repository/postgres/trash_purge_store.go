package postgres

import (
	"context"
	"time"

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

func (s *trashPurgeStore) PurgeDeletedVaults(ctx context.Context, olderThan time.Duration, batch int) (int, error) {
	n, err := sqlc.New(s.pool).PurgeDeletedVaults(ctx, sqlc.PurgeDeletedVaultsParams{
		OlderThan: pgtype.Interval{Microseconds: olderThan.Microseconds(), Valid: true},
		BatchSize: clampInt32(batch),
	})
	return int(n), err
}
