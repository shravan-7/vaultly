package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type passkeyStore struct {
	pool *database.Pool
}

// NewPasskeyStore returns a service.PasskeyStore backed by postgres/sqlc
// (Slice 12.2).
func NewPasskeyStore(pool *database.Pool) service.PasskeyStore {
	return &passkeyStore{pool: pool}
}

func (s *passkeyStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *passkeyStore) List(ctx context.Context, userID uuid.UUID) ([]service.Passkey, error) {
	rows, err := s.queries(ctx).ListPasskeys(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]service.Passkey, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.Passkey{
			ID: r.ID.Bytes, Name: r.Name, CredentialID: r.CredentialID, PublicKey: r.PublicKey, AAGUID: r.Aaguid,
			Transports: r.Transports, SignCount: uint32(r.SignCount), //nolint:gosec // stored from a uint32
			BackupEligible: r.BackupEligible, BackedUp: r.BackedUp, NeedsPassword: r.NeedsPassword, CreatedAt: r.CreatedAt.Time, LastUsedAt: optTime(r.LastUsedAt),
		}
	}
	return out, nil
}

func (s *passkeyStore) Create(ctx context.Context, userID uuid.UUID, p *service.Passkey) (uuid.UUID, error) {
	q := s.queries(ctx)
	id, err := q.CreatePasskey(ctx, sqlc.CreatePasskeyParams{
		UserID: toPgUUID(userID), Name: p.Name, CredentialID: p.CredentialID, PublicKey: p.PublicKey, Aaguid: p.AAGUID,
		Transports: p.Transports, SignCount: int64(p.SignCount), BackupEligible: p.BackupEligible, BackedUp: p.BackedUp,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, service.ErrPasskeyExists
	}
	if err != nil {
		return uuid.Nil, err
	}
	_, err = q.SyncPasskeysEnabled(ctx, toPgUUID(userID))
	return id.Bytes, err
}

func (s *passkeyStore) Used(ctx context.Context, id uuid.UUID, signCount uint32, backedUp bool) error {
	return s.queries(ctx).UsePasskey(ctx, sqlc.UsePasskeyParams{ID: toPgUUID(id), SignCount: int64(signCount), BackedUp: backedUp})
}

func (s *passkeyStore) Release(ctx context.Context, id uuid.UUID) error {
	return s.queries(ctx).ReleasePasskey(ctx, toPgUUID(id))
}

func (s *passkeyStore) Rename(ctx context.Context, userID, id uuid.UUID, name string) (bool, error) {
	n, err := s.queries(ctx).RenamePasskey(ctx, sqlc.RenamePasskeyParams{ID: toPgUUID(id), UserID: toPgUUID(userID), Name: name})
	return n > 0, err
}

func (s *passkeyStore) Delete(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	q := s.queries(ctx)
	n, err := q.DeletePasskey(ctx, sqlc.DeletePasskeyParams{ID: toPgUUID(id), UserID: toPgUUID(userID)})
	if err != nil || n == 0 {
		return false, err
	}
	_, err = q.SyncPasskeysEnabled(ctx, toPgUUID(userID))
	return true, err
}
