package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type refreshTokenStore struct {
	q *sqlc.Queries
}

// NewRefreshTokenStore creates a RefreshTokenStore backed by postgres/sqlc.
func NewRefreshTokenStore(pool *database.Pool) service.RefreshTokenStore {
	return &refreshTokenStore{q: sqlc.New(pool)}
}

func (s *refreshTokenStore) CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	return s.q.CreateRefreshToken(ctx, arg)
}

// GetRefreshTokenByHash returns the raw row including revoked/expired tokens;
// see service.RefreshTokenStore for why this must not filter.
func (s *refreshTokenStore) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error) {
	token, err := s.q.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

func (s *refreshTokenStore) RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	token, err := s.q.RevokeRefreshToken(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

func (s *refreshTokenStore) RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error {
	return s.q.RevokeAllUserRefreshTokens(ctx, userID)
}
