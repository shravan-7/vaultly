package service

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// EffectiveStatus is a secret's status as of now: an active secret whose
// expiry has passed reads as expired, even before the daily job persists it
// (ADR-034). Trashed and already-expired secrets are unchanged.
func EffectiveStatus(status string, expiresAt *time.Time, now time.Time) string {
	if status == SecretStatusActive && expiresAt != nil && !expiresAt.After(now) {
		return SecretStatusExpired
	}
	return status
}

// SecretExpiryStore persists expiry: it marks every active secret past its
// expires_at as expired and reports how many.
type SecretExpiryStore interface {
	ExpireDue(ctx context.Context) (int64, error)
}

// SecretExpiryService runs the daily expiry check (Slice 1.6). Expired
// secrets stay readable; only their status changes.
type SecretExpiryService struct {
	store SecretExpiryStore
	log   *zap.Logger
}

// NewSecretExpiryService returns a SecretExpiryService.
func NewSecretExpiryService(store SecretExpiryStore, log *zap.Logger) *SecretExpiryService {
	return &SecretExpiryService{store: store, log: log}
}

// ExpireDueSecrets flips every due secret to expired. It is idempotent: a
// second run finds nothing to do.
func (s *SecretExpiryService) ExpireDueSecrets(ctx context.Context) error {
	n, err := s.store.ExpireDue(ctx)
	if err != nil {
		return err
	}
	s.log.Info("secret expiry check", zap.Int64("expired", n))
	return nil
}
