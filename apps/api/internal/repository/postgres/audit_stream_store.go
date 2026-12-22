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

// AuditStreamStore is the audit stream's queue and the audit log's
// retention (Slice 10.4, ADR-076).
type AuditStreamStore struct {
	pool *database.Pool
}

// NewAuditStreamStore returns a store on pool.
func NewAuditStreamStore(pool *database.Pool) *AuditStreamStore {
	return &AuditStreamStore{pool: pool}
}

func (s *AuditStreamStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// SetStreaming turns queueing on or off, and returns whether that changed it.
func (s *AuditStreamStore) SetStreaming(ctx context.Context, on bool) (bool, error) {
	return s.queries(ctx).SetAuditStream(ctx, on)
}

// WaitingSince is when the oldest entry still queued was made.
func (s *AuditStreamStore) WaitingSince(ctx context.Context) (time.Time, error) {
	at, err := s.queries(ctx).AuditStreamBacklog(ctx)
	return at.Time, err
}

// TryLock takes the stream for this transaction, if no other worker has it.
func (s *AuditStreamStore) TryLock(ctx context.Context) (bool, error) {
	return s.queries(ctx).TryLockAuditStream(ctx)
}

// Next returns the oldest queued entries.
func (s *AuditStreamStore) Next(ctx context.Context, limit int) ([]service.QueuedAuditEntry, error) {
	rows, err := s.queries(ctx).ListAuditStream(ctx, clampInt32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]service.QueuedAuditEntry, len(rows))
	for i := range rows {
		r := &rows[i]
		e := service.AuditEntry{
			ID: uuid.UUID(r.EntryID.Bytes), ActorID: fromOptUUID(r.ActorID), ActorEmail: r.Actor, Action: r.Action,
			ResourceType: r.ResourceType, ResourceID: fromOptUUID(r.ResourceID), ResourceLabel: r.ResourceLabel,
			UserAgent: r.UserAgent, Metadata: r.Metadata, CreatedAt: r.CreatedAt.Time,
		}
		if r.IpAddress != nil {
			e.IPAddress = r.IpAddress.String()
		}
		out[i] = service.QueuedAuditEntry{
			QueueID: r.QueueID, Instance: r.Instance, WorkspaceID: fromOptUUID(r.WorkspaceID), Workspace: r.WorkspaceName, Entry: e,
		}
	}
	return out, nil
}

// Sent forgets entries the collector has.
func (s *AuditStreamStore) Sent(ctx context.Context, queueIDs []int64) error {
	return s.queries(ctx).DeleteAuditStreamed(ctx, queueIDs)
}

// PurgeAuditLogs calls the owner's purge_audit_logs function.
func (s *AuditStreamStore) PurgeAuditLogs(ctx context.Context, olderThan time.Duration, batch int) (int, error) {
	n, err := s.queries(ctx).PurgeAuditLogs(ctx, sqlc.PurgeAuditLogsParams{
		OlderThan: pgtype.Interval{Microseconds: olderThan.Microseconds(), Valid: true}, BatchSize: clampInt32(batch),
	})
	return int(n), err
}
