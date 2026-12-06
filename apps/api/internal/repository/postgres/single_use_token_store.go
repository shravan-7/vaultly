package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// errUnknownSingleUseKind is returned when a caller passes a SingleUseKind the
// store has no table/query for. It is a programming error (an unhandled enum
// case); the offending kind is attached as context via %w wrapping.
var errUnknownSingleUseKind = errors.New("unknown single-use token kind")

type singleUseTokenStore struct {
	pool *database.Pool
}

// NewSingleUseTokenStore creates a SingleUseTokenStore backed by postgres/sqlc.
// One store serves all single-use opaque-token kinds; the kind selects the
// underlying table/query.
func NewSingleUseTokenStore(pool *database.Pool) service.SingleUseTokenStore {
	return &singleUseTokenStore{pool: pool}
}

// queries returns the sqlc Queries to run against: a transaction-bound Queries
// when the context carries one (i.e. inside RunInTx), otherwise the pool-bound
// Queries. This lets UserService.ResetPassword mark the reset token used and
// revoke its siblings as writes in the same transaction that updates the
// password, without the store interface knowing transactions exist — the same
// resolver refreshTokenStore uses.
func (s *singleUseTokenStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// toOpaque maps a stored single-use token row to the unified domain type.
func toOpaque(id, userID pgtype.UUID, hash string, expiresAt pgtype.Timestamptz) service.OpaqueToken {
	return service.OpaqueToken{
		ID:        uuid.UUID(id.Bytes),
		UserID:    uuid.UUID(userID.Bytes),
		TokenHash: hash,
		ExpiresAt: expiresAt.Time,
	}
}

func (s *singleUseTokenStore) Create(ctx context.Context, kind service.SingleUseKind, userID uuid.UUID, tokenHash string, expiresAt time.Time) (service.OpaqueToken, error) {
	pgUserID := toPgUUID(userID)
	pgExpires := pgtype.Timestamptz{Time: expiresAt, Valid: true}

	switch kind {
	case service.KindPasswordReset:
		row, err := s.queries(ctx).CreatePasswordResetToken(ctx, sqlc.CreatePasswordResetTokenParams{
			UserID:    pgUserID,
			TokenHash: tokenHash,
			ExpiresAt: pgExpires,
		})
		if err != nil {
			return service.OpaqueToken{}, err
		}
		return toOpaque(row.ID, row.UserID, row.TokenHash, row.ExpiresAt), nil
	case service.KindEmailVerification:
		row, err := s.queries(ctx).CreateEmailVerificationToken(ctx, sqlc.CreateEmailVerificationTokenParams{
			UserID:    pgUserID,
			TokenHash: tokenHash,
			ExpiresAt: pgExpires,
		})
		if err != nil {
			return service.OpaqueToken{}, err
		}
		return toOpaque(row.ID, row.UserID, row.TokenHash, row.ExpiresAt), nil
	default:
		return service.OpaqueToken{}, fmt.Errorf("%w: %s", errUnknownSingleUseKind, kind)
	}
}

func (s *singleUseTokenStore) GetActiveByHash(ctx context.Context, kind service.SingleUseKind, tokenHash string) (service.OpaqueToken, error) {
	switch kind {
	case service.KindPasswordReset:
		row, err := s.queries(ctx).GetPasswordResetTokenByHash(ctx, tokenHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.OpaqueToken{}, service.ErrUserNotFound
			}
			return service.OpaqueToken{}, err
		}
		return toOpaque(row.ID, row.UserID, row.TokenHash, row.ExpiresAt), nil
	case service.KindEmailVerification:
		row, err := s.queries(ctx).GetEmailVerificationTokenByHash(ctx, tokenHash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.OpaqueToken{}, service.ErrUserNotFound
			}
			return service.OpaqueToken{}, err
		}
		return toOpaque(row.ID, row.UserID, row.TokenHash, row.ExpiresAt), nil
	default:
		return service.OpaqueToken{}, fmt.Errorf("%w: %s", errUnknownSingleUseKind, kind)
	}
}

func (s *singleUseTokenStore) MarkUsed(ctx context.Context, kind service.SingleUseKind, id uuid.UUID) error {
	pgID := toPgUUID(id)

	switch kind {
	case service.KindPasswordReset:
		_, err := s.queries(ctx).MarkPasswordResetTokenUsed(ctx, pgID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ErrUserNotFound
			}
			return err
		}
		return nil
	case service.KindEmailVerification:
		_, err := s.queries(ctx).MarkEmailVerificationTokenUsed(ctx, pgID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ErrUserNotFound
			}
			return err
		}
		return nil
	default:
		return fmt.Errorf("%w: %s", errUnknownSingleUseKind, kind)
	}
}

func (s *singleUseTokenStore) RevokeAllForUser(ctx context.Context, kind service.SingleUseKind, userID uuid.UUID) error {
	switch kind {
	case service.KindPasswordReset:
		return s.queries(ctx).RevokeAllUserPasswordResetTokens(ctx, toPgUUID(userID))
	case service.KindEmailVerification:
		return s.queries(ctx).RevokeAllUserEmailVerificationTokens(ctx, toPgUUID(userID))
	default:
		return fmt.Errorf("%w: %s", errUnknownSingleUseKind, kind)
	}
}
