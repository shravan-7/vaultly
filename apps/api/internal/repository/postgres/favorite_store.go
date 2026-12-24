package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type favoriteStore struct {
	pool *database.Pool
}

// NewFavoriteStore returns a service.FavoriteStore backed by postgres.
func NewFavoriteStore(pool *database.Pool) service.FavoriteStore {
	return &favoriteStore{pool: pool}
}

func (s *favoriteStore) Add(ctx context.Context, workspaceID, userID, secretID uuid.UUID) error {
	r, err := sqlc.New(s.pool).AddSecretFavorite(ctx, sqlc.AddSecretFavoriteParams{
		SecretID: toPgUUID(secretID), WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
		MaxFavorites: service.FavoriteLimit,
	})
	switch {
	case err != nil:
		return err
	case !r.Found:
		return service.ErrSecretNotFound
	case !r.Kept:
		return service.ErrFavoriteLimit
	}
	return nil
}

func (s *favoriteStore) Remove(ctx context.Context, workspaceID, userID, secretID uuid.UUID) error {
	return sqlc.New(s.pool).RemoveSecretFavorite(ctx, sqlc.RemoveSecretFavoriteParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID), SecretID: toPgUUID(secretID),
	})
}

func (s *favoriteStore) Favorites(ctx context.Context, workspaceID, userID uuid.UUID) ([]service.SecretAtHand, error) {
	rows, err := sqlc.New(s.pool).ListFavoriteSecrets(ctx, sqlc.ListFavoriteSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SecretAtHand, len(rows))
	for i := range rows {
		out[i] = toSecretAtHand(&rows[i])
	}
	return out, nil
}

func (s *favoriteStore) Recent(ctx context.Context, workspaceID, userID uuid.UUID, limit int) ([]service.SecretAtHand, error) {
	rows, err := sqlc.New(s.pool).ListRecentSecrets(ctx, sqlc.ListRecentSecretsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID), PageLimit: int32(limit), //nolint:gosec // a small constant
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SecretAtHand, len(rows))
	for i := range rows {
		r := sqlc.ListFavoriteSecretsRow(rows[i])
		out[i] = toSecretAtHand(&r)
	}
	return out, nil
}

func toSecretAtHand(r *sqlc.ListFavoriteSecretsRow) service.SecretAtHand {
	return service.SecretAtHand{
		ID: uuid.UUID(r.ID.Bytes), VaultID: uuid.UUID(r.VaultID.Bytes), VaultName: r.VaultName,
		Type: service.SecretType(r.Type), Label: r.Label,
	}
}
