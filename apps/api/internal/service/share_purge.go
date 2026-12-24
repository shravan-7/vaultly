package service

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// ShareLinkEndedRetention is how long a link that ended (expired or revoked)
// stays listed for its owner before the nightly purge removes it. Its whole
// history stays in the audit log, for as long as that is kept (ADR-076).
const ShareLinkEndedRetention = 30 * 24 * time.Hour

// ShareLinkPurgeStore deletes share links and secret requests (ADR-092) that
// ended before a cutoff.
type ShareLinkPurgeStore interface {
	PurgeEndedShareLinks(ctx context.Context, endedBefore time.Time) (int64, error)
}

// ShareLinkPurgeService runs the nightly purge of long-dead share links
// (ADR-036). A link's token can't be redeemed once it ended, so the row only
// serves the owner's "all links" list until then.
type ShareLinkPurgeService struct {
	store ShareLinkPurgeStore
	log   *zap.Logger
	now   func() time.Time
}

// NewShareLinkPurgeService returns a ShareLinkPurgeService.
func NewShareLinkPurgeService(store ShareLinkPurgeStore, log *zap.Logger) *ShareLinkPurgeService {
	return &ShareLinkPurgeService{store: store, log: log, now: time.Now}
}

// PurgeEndedShareLinks deletes links that expired or were revoked, and secret
// requests that ended, more than ShareLinkEndedRetention ago. Idempotent.
func (s *ShareLinkPurgeService) PurgeEndedShareLinks(ctx context.Context) error {
	n, err := s.store.PurgeEndedShareLinks(ctx, s.now().Add(-ShareLinkEndedRetention))
	if err != nil {
		return err
	}
	s.log.Info("purged ended share links", zap.Int64("share_links", n))
	return nil
}
