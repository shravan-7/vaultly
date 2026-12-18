package service

import (
	"context"

	"go.uber.org/zap"
)

// PurgeCounts reports how many expired rows a token purge removed per table.
type PurgeCounts struct {
	RefreshTokens       int64
	RevokedAccessTokens int64
	PasswordResets      int64
	EmailVerifications  int64
	EmailChanges        int64
}

// TokenCleanupStore is the persistence port for the scheduled token purge
// (ADR-029): delete every row that can never be used again because it has
// expired. The postgres adapter is postgres.NewTokenCleanupStore.
type TokenCleanupStore interface {
	PurgeExpiredTokens(ctx context.Context) (PurgeCounts, error)
}

// TokenCleanupService runs the scheduled purge of expired auth tokens (refresh
// tokens, the access-token denylist, password-reset and email-verification
// tokens). The worker calls it from the maintenance job; nothing on the
// request path does.
type TokenCleanupService struct {
	store TokenCleanupStore
	log   *zap.Logger
}

// NewTokenCleanupService creates a TokenCleanupService over store.
func NewTokenCleanupService(store TokenCleanupStore, log *zap.Logger) *TokenCleanupService {
	return &TokenCleanupService{store: store, log: log}
}

// PurgeExpiredTokens deletes every expired token row and logs the counts.
func (s *TokenCleanupService) PurgeExpiredTokens(ctx context.Context) error {
	counts, err := s.store.PurgeExpiredTokens(ctx)
	if err != nil {
		return err
	}
	s.log.Info("purged expired auth tokens",
		zap.Int64("refresh_tokens", counts.RefreshTokens),
		zap.Int64("revoked_access_tokens", counts.RevokedAccessTokens),
		zap.Int64("password_resets", counts.PasswordResets),
		zap.Int64("email_verifications", counts.EmailVerifications),
		zap.Int64("email_changes", counts.EmailChanges),
	)
	return nil
}
