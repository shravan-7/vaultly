package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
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

// toStoredRefreshToken maps a generated sqlc.RefreshToken row into the domain
// service.StoredRefreshToken. It is the only place that knows the sqlc/pgtype
// field shapes exist (ADR-021); everything above the store seam receives the
// clean domain type. A NULL revoked_at becomes a nil *time.Time (active).
func toStoredRefreshToken(t *sqlc.RefreshToken) service.StoredRefreshToken {
	var revokedAt *time.Time
	if t.RevokedAt.Valid {
		at := t.RevokedAt.Time
		revokedAt = &at
	}
	return service.StoredRefreshToken{
		ID:        uuid.UUID(t.ID.Bytes),
		UserID:    uuid.UUID(t.UserID.Bytes),
		ExpiresAt: t.ExpiresAt.Time,
		RevokedAt: revokedAt,
		RotatedAt: optTime(t.RotatedAt),
		FamilyID:  uuid.UUID(t.FamilyID.Bytes),
		// Signed out by its owner (Slice 7.3).
		SignedOutAt: optTime(t.SignedOutAt),
	}
}

func (s *refreshTokenStore) LockUserForSession(ctx context.Context, userID uuid.UUID) (service.SessionBasis, error) {
	u, err := s.queries(ctx).LockUserForSession(ctx, toPgUUID(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.SessionBasis{}, service.ErrUserNotFound
	}
	if err != nil {
		return service.SessionBasis{}, err
	}
	return service.SessionBasis{PasswordHash: u.PasswordHash, SessionsEndedAt: u.AccessTokensRevokedAt.Time}, nil
}

func (s *refreshTokenStore) CreateRefreshToken(ctx context.Context, userID, familyID uuid.UUID, tokenHash string, expiresAt time.Time, ipAddress *netip.Addr, userAgent string) (service.StoredRefreshToken, error) {
	t, err := s.queries(ctx).CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
		IpAddress: ipAddress,
		UserAgent: pgtype.Text{String: userAgent, Valid: userAgent != ""},
		FamilyID:  toPgUUID(familyID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.StoredRefreshToken{}, service.ErrAccountDisabled // the insert's only condition
	}
	if err != nil {
		return service.StoredRefreshToken{}, err
	}
	return toStoredRefreshToken(&t), nil
}

// GetRefreshTokenByID returns the raw row, or ErrUserNotFound.
func (s *refreshTokenStore) GetRefreshTokenByID(ctx context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	t, err := s.queries(ctx).GetRefreshTokenByID(ctx, toPgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.StoredRefreshToken{}, service.ErrUserNotFound
		}
		return service.StoredRefreshToken{}, err
	}
	return toStoredRefreshToken(&t), nil
}

// GetRefreshTokenByHash returns the raw row including revoked/expired tokens;
// see service.RefreshTokenStore for why this must not filter.
func (s *refreshTokenStore) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (service.StoredRefreshToken, error) {
	t, err := s.queries(ctx).GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.StoredRefreshToken{}, service.ErrUserNotFound
		}
		return service.StoredRefreshToken{}, err
	}
	return toStoredRefreshToken(&t), nil
}

func (s *refreshTokenStore) RevokeRefreshToken(ctx context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	t, err := s.queries(ctx).RevokeRefreshToken(ctx, toPgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.StoredRefreshToken{}, service.ErrUserNotFound
		}
		return service.StoredRefreshToken{}, err
	}
	return toStoredRefreshToken(&t), nil
}

func (s *refreshTokenStore) RotateOutRefreshToken(ctx context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	t, err := s.queries(ctx).RotateOutRefreshToken(ctx, toPgUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.StoredRefreshToken{}, service.ErrUserNotFound
		}
		return service.StoredRefreshToken{}, err
	}
	return toStoredRefreshToken(&t), nil
}

func (s *refreshTokenStore) RevokeAllUserRefreshTokens(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).RevokeAllUserRefreshTokens(ctx, toPgUUID(userID))
}
