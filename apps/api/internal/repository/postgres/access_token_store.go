package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// accessTokenStore is the postgres adapter for service.AccessTokenRevocationStore
// (ADR-024): the revoked_access_tokens denylist plus the users.
// access_tokens_revoked_at cutoff column.
type accessTokenStore struct {
	pool *database.Pool
}

// NewAccessTokenStore creates an AccessTokenRevocationStore backed by
// postgres/sqlc.
func NewAccessTokenStore(pool *database.Pool) service.AccessTokenRevocationStore {
	return &accessTokenStore{pool: pool}
}

// queries resolves a tx-bound Queries inside RunInTx, else the pool. This lets
// RevokeAllForUser enlist in the password-reset transaction (ADR-019) so the
// cutoff commits or rolls back with the password change.
func (s *accessTokenStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toPgTime(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func (s *accessTokenStore) RevokeAccessToken(ctx context.Context, jti, userID uuid.UUID, expiresAt time.Time) error {
	return s.queries(ctx).RevokeAccessToken(ctx, sqlc.RevokeAccessTokenParams{
		Jti:       toPgUUID(jti),
		UserID:    toPgUUID(userID),
		ExpiresAt: toPgTime(expiresAt),
	})
}

func (s *accessTokenStore) RevokeAllForUser(ctx context.Context, userID uuid.UUID, revokedAt time.Time) error {
	return s.queries(ctx).SetUserAccessTokensRevokedAt(ctx, sqlc.SetUserAccessTokensRevokedAtParams{
		RevokedAt: toPgTime(revokedAt),
		UserID:    toPgUUID(userID),
	})
}

func (s *accessTokenStore) Check(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (service.TokenCheck, error) {
	r, err := s.queries(ctx).CheckAccessToken(ctx, sqlc.CheckAccessTokenParams{
		Jti:            toPgUUID(jti),
		UserID:         toPgUUID(userID),
		IssuedAt:       toPgTime(issuedAt),
		RefreshTokenID: optUUID(refreshTokenID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.TokenCheck{Revoked: true}, nil
	}
	if err != nil {
		return service.TokenCheck{}, err
	}
	check := service.TokenCheck{Revoked: r.Revoked}
	if !r.User.DeletedAt.Valid {
		check.User = toUser(&r.User)
	}
	return check, nil
}
