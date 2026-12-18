package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// dashboardStore is the postgres adapter for service.DashboardStore
// (Slice 7.5).
type dashboardStore struct {
	pool *database.Pool
}

// NewDashboardStore creates a DashboardStore backed by postgres.
func NewDashboardStore(pool *database.Pool) service.DashboardStore {
	return &dashboardStore{pool: pool}
}

func (s *dashboardStore) Counts(ctx context.Context, workspaceID, userID uuid.UUID) (service.DashboardCounts, error) {
	row, err := sqlc.New(s.pool).GetDashboardCounts(ctx, sqlc.GetDashboardCountsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if err != nil {
		return service.DashboardCounts{}, err
	}
	return service.DashboardCounts{
		Vaults: int(row.Vaults), Secrets: int(row.Secrets), ExpiringSoon: int(row.ExpiringSoon),
	}, nil
}
