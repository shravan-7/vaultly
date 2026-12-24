package service

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

// Trash purge (Slice 6.5, ADR-059): secrets in the trash longer than the
// retention are deleted for good, with their versions and share links. The
// audit log keeps their history and records the purge. Deleted vaults, and
// those of deleted workspaces, go the same way with all they hold (ADR-085).

// MinTrashRetention is the shortest retention the purge accepts; the
// database function refuses less too.
const MinTrashRetention = 24 * time.Hour

// trashPurgeBatch is how many secrets one call deletes, each call in its own
// transaction.
const trashPurgeBatch = 200

// vaultPurgeBatch is the same for vaults, each of which may hold thousands of
// secrets.
const vaultPurgeBatch = 10

// ErrTrashRetentionTooShort means a retention under a day.
var ErrTrashRetentionTooShort = errors.New("trash retention must be at least 1 day")

// TrashPurgeStore deletes up to batch secrets trashed longer ago than
// olderThan and returns how many it deleted.
type TrashPurgeStore interface {
	PurgeTrashedSecrets(ctx context.Context, olderThan time.Duration, batch int) (int, error)
	// PurgeDeletedVaults does so for up to batch vaults deleted longer ago
	// than olderThan, or whose workspace was.
	PurgeDeletedVaults(ctx context.Context, olderThan time.Duration, batch int) (int, error)
}

// TrashPurgeService runs the nightly trash purge.
type TrashPurgeService struct {
	store     TrashPurgeStore
	retention time.Duration
	log       *zap.Logger
}

// NewTrashPurgeService returns a purge keeping trashed secrets for retention.
func NewTrashPurgeService(store TrashPurgeStore, retention time.Duration, log *zap.Logger) (*TrashPurgeService, error) {
	if retention < MinTrashRetention {
		return nil, ErrTrashRetentionTooShort
	}
	return &TrashPurgeService{store: store, retention: retention, log: log}, nil
}

// PurgeTrashedSecrets deletes, batch by batch, every secret trashed and every
// vault deleted longer ago than the retention. A failure keeps what earlier
// batches deleted, and one kind failing doesn't stop the other.
func (s *TrashPurgeService) PurgeTrashedSecrets(ctx context.Context) error {
	return errors.Join(
		s.purge(ctx, "secrets", trashPurgeBatch, s.store.PurgeTrashedSecrets),
		s.purge(ctx, "vaults", vaultPurgeBatch, s.store.PurgeDeletedVaults),
	)
}

func (s *TrashPurgeService) purge(ctx context.Context, what string, batch int, next func(context.Context, time.Duration, int) (int, error)) error {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := next(ctx, s.retention, batch)
		total += n
		if err != nil {
			s.log.Error("trash purge failed", zap.Int(what+"_purged", total), zap.Error(err))
			return err
		}
		if n < batch {
			break
		}
	}
	s.log.Info("purged trashed "+what, zap.Int(what, total), zap.Duration("retention", s.retention))
	return nil
}
