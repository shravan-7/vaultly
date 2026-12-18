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

func (s *accessTokenStore) IsRevoked(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (bool, error) {
	var rti pgtype.UUID
	if refreshTokenID != nil {
		rti = toPgUUID(*refreshTokenID)
	}
	return s.queries(ctx).IsAccessTokenRevoked(ctx, sqlc.IsAccessTokenRevokedParams{
		Jti:            toPgUUID(jti),
		UserID:         toPgUUID(userID),
		IssuedAt:       toPgTime(issuedAt),
		RefreshTokenID: rti,
	})
}
