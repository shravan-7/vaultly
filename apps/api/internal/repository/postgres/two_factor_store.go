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

type twoFactorStore struct {
	pool *database.Pool
}

// NewTwoFactorStore returns a service.TwoFactorStore backed by postgres/sqlc
// (Slice 4.2).
func NewTwoFactorStore(pool *database.Pool) service.TwoFactorStore {
	return &twoFactorStore{pool: pool}
}

func (s *twoFactorStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *twoFactorStore) Lock(ctx context.Context, userID uuid.UUID) (service.TwoFactorState, error) {
	r, err := s.queries(ctx).LockTwoFactor(ctx, toPgUUID(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return service.TwoFactorState{}, service.ErrUserNotFound
	}
	if err != nil {
		return service.TwoFactorState{}, err
	}
	out := service.TwoFactorState{
		UserID: userID, Email: r.Email, TOTPEnabled: r.TotpEnabled,
		TOTPSecretEnc: r.TotpSecretEnc.String, TOTPPendingEnc: r.TotpPendingSecretEnc.String,
	}
	out.EmailOTPEnabled = r.EmailOtpEnabled
	out.PasskeysEnabled = r.PasskeysEnabled
	out.PasswordHash = r.PasswordHash.String
	out.SessionsEndedAt = r.AccessTokensRevokedAt.Time
	out.EmailLockedUntil = optTime(r.EmailOtpLockedUntil)
	if r.TotpLastStep.Valid {
		step := r.TotpLastStep.Int64
		out.TOTPLastStep = &step
	}
	return out, nil
}

func (s *twoFactorStore) SetPending(ctx context.Context, userID uuid.UUID, secretEnc string) error {
	return s.queries(ctx).SetPendingTOTPSecret(ctx, sqlc.SetPendingTOTPSecretParams{
		ID: toPgUUID(userID), SecretEnc: pgtype.Text{String: secretEnc, Valid: true},
	})
}

func (s *twoFactorStore) Enable(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	n, err := s.queries(ctx).EnableTOTP(ctx, sqlc.EnableTOTPParams{
		ID: toPgUUID(userID), Step: pgtype.Int8{Int64: step, Valid: true},
	})
	return n > 0, err
}

func (s *twoFactorStore) Disable(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).DisableTOTP(ctx, toPgUUID(userID))
}

func (s *twoFactorStore) SpendStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	n, err := s.queries(ctx).SpendTOTPStep(ctx, sqlc.SpendTOTPStepParams{
		ID: toPgUUID(userID), Step: pgtype.Int8{Int64: step, Valid: true},
	})
	return n > 0, err
}

func (s *twoFactorStore) ReplaceBackupCodes(ctx context.Context, userID uuid.UUID, hashes []string) error {
	q := s.queries(ctx)
	if err := q.DeleteBackupCodes(ctx, toPgUUID(userID)); err != nil {
		return err
	}
	for _, h := range hashes {
		if err := q.CreateBackupCode(ctx, sqlc.CreateBackupCodeParams{UserID: toPgUUID(userID), CodeHash: h}); err != nil {
			return err
		}
	}
	return nil
}

func (s *twoFactorStore) DeleteBackupCodes(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).DeleteBackupCodes(ctx, toPgUUID(userID))
}

func (s *twoFactorStore) CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).CountBackupCodes(ctx, toPgUUID(userID))
	return int(n), err
}

func (s *twoFactorStore) SpendBackupCode(ctx context.Context, userID uuid.UUID, hash string) (bool, error) {
	n, err := s.queries(ctx).SpendBackupCode(ctx, sqlc.SpendBackupCodeParams{UserID: toPgUUID(userID), CodeHash: hash})
	return n > 0, err
}

func (s *twoFactorStore) SetEmailOTP(ctx context.Context, userID uuid.UUID, enabled bool) error {
	return s.queries(ctx).SetEmailOTPEnabled(ctx, sqlc.SetEmailOTPEnabledParams{ID: toPgUUID(userID), Enabled: enabled})
}

func (s *twoFactorStore) RecordEmailCodeFailure(ctx context.Context, userID uuid.UUID, maxFailures int, lockout time.Duration) (*time.Time, error) {
	until, err := s.queries(ctx).RecordEmailCodeFailure(ctx, sqlc.RecordEmailCodeFailureParams{
		ID: toPgUUID(userID), MaxFailures: int32(maxFailures), //nolint:gosec // a small constant
		LockoutMinutes: int32(lockout / time.Minute), //nolint:gosec // a small constant
	})
	if err != nil {
		return nil, err
	}
	return optTime(until), nil
}

func (s *twoFactorStore) ClearEmailCodeFailures(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).ClearEmailCodeFailures(ctx, toPgUUID(userID))
}
