package postgres

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// twoFactorResetStore is the postgres adapter for
// service.TwoFactorResetStore (Slice 7.4). It writes the instance audit
// log: an instance admin's act through the owner's function, which any
// pool may call (Slice 9.3); the operator's, with no actor id, by INSERT,
// which only the database owner may, so the operator's commands build it
// on the owner's pool.
type twoFactorResetStore struct {
	pool *database.Pool
}

// NewTwoFactorResetStore creates a TwoFactorResetStore backed by postgres.
func NewTwoFactorResetStore(pool *database.Pool) service.TwoFactorResetStore {
	return &twoFactorResetStore{pool: pool}
}

func (s *twoFactorResetStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *twoFactorResetStore) ResetTwoFactor(ctx context.Context, userID uuid.UUID) error {
	q := s.queries(ctx)
	n, err := q.ResetUserTwoFactor(ctx, toPgUUID(userID))
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrNoSecondFactor
	}
	if err := q.DeleteUserPasskeys(ctx, toPgUUID(userID)); err != nil {
		return err
	}
	return q.DeleteUserBackupCodes(ctx, toPgUUID(userID))
}

func (s *twoFactorResetStore) CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).CountBackupCodes(ctx, toPgUUID(userID))
	return int(n), err
}

func (s *twoFactorResetStore) RecordInstance(ctx context.Context, e *service.InstanceAuditEvent) error {
	meta := e.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	var actorID, target pgtype.UUID
	if e.TargetUserID != nil {
		target = toPgUUID(*e.TargetUserID)
	}
	if e.ActorID != nil {
		return s.queries(ctx).RecordInstanceAdminAction(ctx, sqlc.RecordInstanceAdminActionParams{
			Actor: toPgUUID(*e.ActorID), Act: e.Action, Target: target, Meta: metaJSON,
		})
	}
	return s.queries(ctx).InsertInstanceAuditLog(ctx, sqlc.InsertInstanceAuditLogParams{
		ActorLabel: e.ActorLabel, ActorID: actorID, Action: e.Action, TargetUserID: target,
		TargetEmail: pgtype.Text{String: e.TargetEmail, Valid: e.TargetEmail != ""}, Metadata: metaJSON,
	})
}
