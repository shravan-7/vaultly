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

func (s *dashboardStore) Due(ctx context.Context, workspaceID, userID uuid.UUID, mineFirst bool, limit int) (due []service.DueSecret, total int, err error) {
	rows, err := sqlc.New(s.pool).ListDueSecrets(ctx, sqlc.ListDueSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(userID), MineFirst: mineFirst,
		PageLimit: int32(min(limit, 100)), //nolint:gosec // capped here
	})
	if err != nil {
		return nil, 0, err
	}
	due = make([]service.DueSecret, len(rows))
	for i := range rows {
		r := &rows[i]
		due[i] = service.DueSecret{
			ID: uuid.UUID(r.ID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes), VaultName: r.VaultName,
			Type: service.SecretType(r.Type), Label: r.Label,
			ExpiresAt: optTime(r.ExpiresAt), RotationDueAt: optTime(r.RotationDueAt), Mine: r.Mine,
		}
		total = int(r.Total)
	}
	return due, total, nil
}

func (s *dashboardStore) Upkeep(ctx context.Context, workspaceID, userID uuid.UUID) (service.SecretUpkeep, error) {
	r, err := sqlc.New(s.pool).GetSecretUpkeep(ctx, sqlc.GetSecretUpkeepParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(userID),
	})
	if err != nil {
		return service.SecretUpkeep{}, err
	}
	return service.SecretUpkeep{
		Reminded: int(r.Reminded), Overdue: int(r.Overdue), Credentials: int(r.Credentials), Planned: int(r.Planned),
	}, nil
}

func (s *dashboardStore) LastHealthCheck(ctx context.Context, workspaceID, userID uuid.UUID) (*time.Time, error) {
	at, err := sqlc.New(s.pool).GetLastHealthCheck(ctx, sqlc.GetLastHealthCheckParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(userID),
	})
	return optTime(at), err
}

func (s *dashboardStore) Departures(ctx context.Context, workspaceID uuid.UUID, limit int) ([]service.Departure, error) {
	rows, err := sqlc.New(s.pool).ListRecentDepartures(ctx, sqlc.ListRecentDeparturesParams{
		WorkspaceID: toPgUUID(workspaceID), PageLimit: int32(min(limit, 100)), //nolint:gosec // capped here
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.Departure, len(rows))
	for i := range rows {
		out[i] = service.Departure{
			UserID: uuid.UUID(rows[i].ID.Bytes), Email: rows[i].Email, FullName: rows[i].FullName, LeftAt: rows[i].LeftAt.Time,
		}
	}
	return out, nil
}

func (s *dashboardStore) Activity(ctx context.Context, workspaceID uuid.UUID, bounds []time.Time) ([]service.ActivityCount, error) {
	at := make([]pgtype.Timestamptz, len(bounds))
	for i, b := range bounds {
		at[i] = pgtype.Timestamptz{Time: b, Valid: true}
	}
	rows, err := sqlc.New(s.pool).CountActivity(ctx, sqlc.CountActivityParams{
		Bounds: at, WorkspaceID: toPgUUID(workspaceID), Since: at[0], Until: at[len(at)-1],
	})
	if err != nil {
		return nil, err
	}
	// Only the buckets with something in them come back.
	out := make([]service.ActivityCount, len(bounds)-1)
	for _, r := range rows {
		out[r.Bucket-1] = service.ActivityCount{Opened: int(r.Opened), Changed: int(r.Changed), Shared: int(r.Shared)}
	}
	return out, nil
}

func (s *dashboardStore) Upcoming(ctx context.Context, workspaceID, userID uuid.UUID, everyone bool, perKind int) (service.Upcoming, error) {
	rows, err := sqlc.New(s.pool).ListUpcoming(ctx, sqlc.ListUpcomingParams{
		WorkspaceID: toPgUUID(workspaceID), ViewerID: toPgUUID(userID), AllAccess: everyone,
		PerKind: int32(min(perKind, 100)), //nolint:gosec // capped here
	})
	if err != nil {
		return service.Upcoming{}, err
	}
	out := service.Upcoming{Events: make([]service.UpcomingEvent, len(rows)), Totals: map[service.UpcomingKind]int{}}
	for i := range rows {
		r := &rows[i]
		kind := service.UpcomingKind(r.Kind)
		out.Events[i] = service.UpcomingEvent{
			Kind: kind, At: r.At.Time, VaultID: uuid.UUID(r.VaultID.Bytes), VaultName: r.VaultName,
			SubjectID: uuid.UUID(r.SubjectID.Bytes), Label: r.Label,
		}
		out.Totals[kind] = int(r.Total)
	}
	return out, nil
}
