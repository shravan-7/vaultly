package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// AccessTokenService owns access-token revocation (ADR-024, #45). Access tokens
// are stateless RS256 JWTs, so without it a token stays valid until its exp
// (15 minutes by default) even after logout or a password change.
//
// Two mechanisms sit behind it:
//
//   - Revoke denylists a single token by its jti (logout ends this session only).
//   - RevokeAllForUser sets a per-user cutoff: every token issued at or before
//     it is rejected (a password change ends every session).
//
// IsRevoked is the per-request check the auth middleware runs on every
// signature-valid token.
type AccessTokenService struct {
	store AccessTokenRevocationStore
	now   func() time.Time
	log   *zap.Logger
}

// NewAccessTokenService creates an AccessTokenService over store. log receives
// a warning when the best-effort denylist purge fails.
func NewAccessTokenService(store AccessTokenRevocationStore, log *zap.Logger) *AccessTokenService {
	return &AccessTokenService{store: store, now: time.Now, log: log}
}

// Revoke denylists one access token until its own expiry. After that the
// signature check rejects it anyway, so the entry is purgeable. Revoking the
// same token twice is a no-op.
//
// Each revoke also purges expired entries. That keeps the denylist bounded to
// roughly one access-token TTL of logouts without a background job (the worker
// is not wired yet). The purge is best-effort: a failure is logged and does not
// undo or fail the revocation, which has already been committed.
func (s *AccessTokenService) Revoke(ctx context.Context, jti, userID uuid.UUID, expiresAt time.Time) error {
	if err := s.store.RevokeAccessToken(ctx, jti, userID, expiresAt); err != nil {
		return err
	}
	if err := s.store.PurgeExpired(ctx); err != nil {
		s.log.Warn("access-token denylist purge failed", zap.Error(err))
	}
	return nil
}

// RevokeAllForUser revokes every access token already issued to userID by
// moving the user's cutoff to now. Called inside the password-reset
// transaction (ADR-019) so the cutoff commits or rolls back with the password
// change; the store enlists through the context-propagated tx.
func (s *AccessTokenService) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	return s.store.RevokeAllForUser(ctx, userID, s.now())
}

// IsRevoked reports whether an otherwise valid access token has been revoked,
// either by jti or by the user's cutoff.
//
// JWT iat has second precision, so a token issued in the same wall-clock second
// as a cutoff cannot be ordered against it and is treated as revoked (fail
// closed). In practice that only affects a token minted within one second
// after a password reset; the client's refresh path recovers.
func (s *AccessTokenService) IsRevoked(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time) (bool, error) {
	return s.store.IsRevoked(ctx, jti, userID, issuedAt)
}
