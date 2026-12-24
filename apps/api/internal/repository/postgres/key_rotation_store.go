package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type keyRotationStore struct {
	pool *database.Pool
}

// NewKeyRotationStore returns a service.KeyRotationStore backed by postgres
// (Slice 6.4). Its writes succeed only for the owner role (migration
// 000033); the app role is refused.
func NewKeyRotationStore(pool *database.Pool) service.KeyRotationStore {
	return &keyRotationStore{pool: pool}
}

func (s *keyRotationStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *keyRotationStore) CountStaleVersions(ctx context.Context, activePrefix string) (int64, error) {
	return s.queries(ctx).CountStaleSecretVersions(ctx, activePrefix)
}

func (s *keyRotationStore) ListStaleVersions(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]service.SealedVersion, error) {
	rows, err := s.queries(ctx).ListStaleSecretVersions(ctx, sqlc.ListStaleSecretVersionsParams{
		ActivePrefix: activePrefix, AfterID: toPgUUID(after), BatchSize: clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SealedVersion, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.SealedVersion{ID: uuid.UUID(r.ID.Bytes), SecretID: uuid.UUID(r.SecretID.Bytes), FieldsEnc: r.FieldsEnc}
	}
	return out, nil
}

func (s *keyRotationStore) EnableReencrypt(ctx context.Context) error {
	return s.queries(ctx).EnableReencrypt(ctx)
}

func (s *keyRotationStore) ReencryptVersion(ctx context.Context, id uuid.UUID, oldEnc, newEnc string) (bool, error) {
	n, err := s.queries(ctx).ReencryptSecretVersion(ctx, sqlc.ReencryptSecretVersionParams{
		ID: toPgUUID(id), OldEnc: oldEnc, NewEnc: newEnc,
	})
	return n == 1, err
}

func (s *keyRotationStore) CountStaleTOTP(ctx context.Context, activePrefix string) (int64, error) {
	return s.queries(ctx).CountStaleTOTPSecrets(ctx, activePrefix)
}

func (s *keyRotationStore) ListStaleTOTP(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]service.SealedTOTP, error) {
	rows, err := s.queries(ctx).ListStaleTOTPSecrets(ctx, sqlc.ListStaleTOTPSecretsParams{
		ActivePrefix: activePrefix, AfterID: toPgUUID(after), BatchSize: clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SealedTOTP, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.SealedTOTP{UserID: uuid.UUID(r.ID.Bytes), Secret: textPtr(r.TotpSecretEnc), Pending: textPtr(r.TotpPendingSecretEnc)}
	}
	return out, nil
}

func (s *keyRotationStore) ReencryptTOTP(ctx context.Context, old, updated service.SealedTOTP) (bool, error) {
	n, err := s.queries(ctx).ReencryptTOTPSecrets(ctx, sqlc.ReencryptTOTPSecretsParams{
		ID:        toPgUUID(old.UserID),
		OldSecret: optText(old.Secret), OldPending: optText(old.Pending),
		NewSecret: optText(updated.Secret), NewPending: optText(updated.Pending),
	})
	return n == 1, err
}

func (s *keyRotationStore) CountStaleWebhooks(ctx context.Context, activePrefix string) (int64, error) {
	return s.queries(ctx).CountStaleWebhookConfigs(ctx, activePrefix)
}

func (s *keyRotationStore) ListStaleWebhooks(ctx context.Context, activePrefix string, after uuid.UUID, limit int) ([]service.SealedWebhook, error) {
	rows, err := s.queries(ctx).ListStaleWebhookConfigs(ctx, sqlc.ListStaleWebhookConfigsParams{
		ActivePrefix: activePrefix, AfterID: toPgUUID(after), BatchSize: clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.SealedWebhook, len(rows))
	for i := range rows {
		out[i] = service.SealedWebhook{ID: uuid.UUID(rows[i].ID.Bytes), ConfigEnc: rows[i].ConfigEnc}
	}
	return out, nil
}

func (s *keyRotationStore) ReencryptWebhook(ctx context.Context, id uuid.UUID, oldEnc, newEnc string) (bool, error) {
	n, err := s.queries(ctx).ReencryptWebhookConfig(ctx, sqlc.ReencryptWebhookConfigParams{ID: toPgUUID(id), OldEnc: oldEnc, NewEnc: newEnc})
	return n == 1, err
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// clampInt32 bounds a number (a batch or page size, an offset) to the query's
// int32 parameter.
func clampInt32(n int) int32 {
	if n > 1<<30 {
		return 1 << 30
	}
	return int32(n) //nolint:gosec // bounded above
}
