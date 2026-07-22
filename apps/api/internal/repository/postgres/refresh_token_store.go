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
	pool *database.Pool
}

// NewRefreshTokenStore creates a RefreshTokenStore backed by postgres/sqlc.
func NewRefreshTokenStore(pool *database.Pool) service.RefreshTokenStore {
	return &refreshTokenStore{pool: pool}
}

// queries returns the sqlc Queries to run against: a transaction-bound Queries
// when the context carries one (i.e. inside RunInTx), otherwise the pool-bound
// Queries. This lets RefreshTokenService.Rotate revoke the old token and issue
// its replacement in the same transaction without the store interface knowing
// transactions exist.
func (s *refreshTokenStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *refreshTokenStore) CreateRefreshToken(ctx context.Context, arg *sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	return s.queries(ctx).CreateRefreshToken(ctx, *arg)
}

// GetRefreshTokenByHash returns the raw row including revoked/expired tokens;
// see service.RefreshTokenStore for why this must not filter.
func (s *refreshTokenStore) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error) {
	token, err := s.queries(ctx).GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

func (s *refreshTokenStore) RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	token, err := s.queries(ctx).RevokeRefreshToken(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

func (s *refreshTokenStore) RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error {
	return s.queries(ctx).RevokeAllUserRefreshTokens(ctx, userID)
}
