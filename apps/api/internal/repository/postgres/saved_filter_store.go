package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type savedFilterStore struct {
	pool *database.Pool
}

// NewSavedFilterStore returns a service.SavedFilterStore backed by postgres.
func NewSavedFilterStore(pool *database.Pool) service.SavedFilterStore {
	return &savedFilterStore{pool: pool}
}

func (s *savedFilterStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toSavedFilter(r *sqlc.SavedFilter) service.SavedFilter {
	return service.SavedFilter{
		ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), UserID: uuid.UUID(r.UserID.Bytes),
		VaultID: fromOptUUID(r.VaultID), Name: r.Name, Filters: json.RawMessage(r.Filters),
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
	}
}

func (s *savedFilterStore) Lock(ctx context.Context, workspaceID, userID uuid.UUID) error {
	return s.queries(ctx).LockSavedFilters(ctx, sqlc.LockSavedFiltersParams{
		WorkspaceID: workspaceID.String(), UserID: userID.String(),
	})
}

func (s *savedFilterStore) Count(ctx context.Context, workspaceID, userID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).CountSavedFilters(ctx, sqlc.CountSavedFiltersParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	return int(n), err
}

func (s *savedFilterStore) List(ctx context.Context, workspaceID, userID uuid.UUID, vaultID *uuid.UUID) ([]service.SavedFilter, error) {
	rows, err := s.queries(ctx).ListSavedFilters(ctx, sqlc.ListSavedFiltersParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID), VaultID: optUUID(vaultID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SavedFilter, len(rows))
	for i := range rows {
		out[i] = toSavedFilter(&rows[i])
	}
	return out, nil
}

func (s *savedFilterStore) Create(ctx context.Context, f *service.SavedFilter) (service.SavedFilter, error) {
	r, err := s.queries(ctx).CreateSavedFilter(ctx, sqlc.CreateSavedFilterParams{
		WorkspaceID: toPgUUID(f.WorkspaceID), UserID: toPgUUID(f.UserID), VaultID: optUUID(f.VaultID),
		Name: f.Name, Filters: f.Filters,
	})
	if err != nil {
		if _, dup := uniqueViolation(err); dup {
			return service.SavedFilter{}, service.ErrSavedFilterExists
		}
		return service.SavedFilter{}, err
	}
	return toSavedFilter(&r), nil
}

func (s *savedFilterStore) Update(ctx context.Context, workspaceID, userID, id uuid.UUID, name *string, filters json.RawMessage) (service.SavedFilter, error) {
	params := sqlc.UpdateSavedFilterParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID), Filters: filters,
	}
	if name != nil {
		params.Name = pgtype.Text{String: *name, Valid: true}
	}
	r, err := s.queries(ctx).UpdateSavedFilter(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SavedFilter{}, service.ErrSavedFilterNotFound
		}
		if _, dup := uniqueViolation(err); dup {
			return service.SavedFilter{}, service.ErrSavedFilterExists
		}
		return service.SavedFilter{}, err
	}
	return toSavedFilter(&r), nil
}

func (s *savedFilterStore) Delete(ctx context.Context, workspaceID, userID, id uuid.UUID) error {
	n, err := s.queries(ctx).DeleteSavedFilter(ctx, sqlc.DeleteSavedFilterParams{
		ID: toPgUUID(id), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrSavedFilterNotFound
	}
	return nil
}

func (s *savedFilterStore) DeleteAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error) {
	q := s.queries(ctx)
	if _, err := q.DeleteUserSecretFavorites(ctx, sqlc.DeleteUserSecretFavoritesParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	}); err != nil {
		return 0, err
	}
	if err := q.DeleteUserVaultPins(ctx, sqlc.DeleteUserVaultPinsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	}); err != nil {
		return 0, err
	}
	n, err := q.DeleteUserSavedFilters(ctx, sqlc.DeleteUserSavedFiltersParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	return int(n), err
}
