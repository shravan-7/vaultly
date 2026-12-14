package service

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

// Trash purge (Slice 6.5, ADR-059): secrets in the trash longer than the
// retention are deleted for good, with their versions and share links. The
// audit log keeps their history and records the purge.

// MinTrashRetention is the shortest retention the purge accepts; the
// database function refuses less too.
const MinTrashRetention = 24 * time.Hour

// trashPurgeBatch is how many secrets one call deletes, each call in its own
// transaction.
const trashPurgeBatch = 200

// ErrTrashRetentionTooShort means a retention under a day.
var ErrTrashRetentionTooShort = errors.New("trash retention must be at least 1 day")

// TrashPurgeStore deletes up to batch secrets trashed longer ago than
// olderThan and returns how many it deleted.
type TrashPurgeStore interface {
	PurgeTrashedSecrets(ctx context.Context, olderThan time.Duration, batch int) (int, error)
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

// PurgeTrashedSecrets deletes, batch by batch, every secret trashed longer
// than the retention. A failure keeps what earlier batches deleted.
func (s *TrashPurgeService) PurgeTrashedSecrets(ctx context.Context) error {
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := s.store.PurgeTrashedSecrets(ctx, s.retention, trashPurgeBatch)
		total += n
		if err != nil {
			s.log.Error("trash purge failed", zap.Int("secrets_purged", total), zap.Error(err))
			return err
		}
		if n < trashPurgeBatch {
			break
		}
	}
	s.log.Info("purged trashed secrets", zap.Int("secrets", total), zap.Duration("retention", s.retention))
	return nil
}
