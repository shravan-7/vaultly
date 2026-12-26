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
// Check is the per-request check the auth middleware runs on every
// signature-valid token.
type AccessTokenService struct {
	store AccessTokenRevocationStore
	now   func() time.Time
	log   *zap.Logger
	live  LivePublisher
}

// NewAccessTokenService creates an AccessTokenService over store. log receives
// a warning when the best-effort denylist purge fails.
func NewAccessTokenService(store AccessTokenRevocationStore, log *zap.Logger) *AccessTokenService {
	return &AccessTokenService{store: store, now: time.Now, log: log}
}

// WithLive ends the user's live streams when a token is revoked (Slice
// 10.5). Those of their other sessions come straight back.
func (s *AccessTokenService) WithLive(p LivePublisher) *AccessTokenService {
	s.live = p
	return s
}

func endStreams(ctx context.Context, p LivePublisher, userID uuid.UUID) {
	publishAfterCommit(ctx, p, &LiveEvent{Users: []uuid.UUID{userID}, Close: true})
}

// Revoke denylists one access token until its own expiry. After that the
// signature check rejects it anyway, so the entry is purgeable; the worker's
// scheduled token purge removes it (ADR-029). Revoking the same token twice is
// a no-op.
func (s *AccessTokenService) Revoke(ctx context.Context, jti, userID uuid.UUID, expiresAt time.Time) error {
	if err := s.store.RevokeAccessToken(ctx, jti, userID, expiresAt); err != nil {
		return err
	}
	endStreams(ctx, s.live, userID)
	return nil
}

// RevokeAllForUser revokes every access token already issued to userID by
// moving the user's cutoff to now. Called inside the password-reset
// transaction (ADR-019) so the cutoff commits or rolls back with the password
// change; the store enlists through the context-propagated tx.
func (s *AccessTokenService) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	if err := s.store.RevokeAllForUser(ctx, userID, s.now()); err != nil {
		return err
	}
	endStreams(ctx, s.live, userID)
	return nil
}

// Check reports whether an otherwise valid access token has been revoked,
// either by jti or by the user's cutoff, and whose it is.
//
// JWT iat has second precision, so a token issued in the same wall-clock second
// as a cutoff cannot be ordered against it and is treated as revoked (fail
// closed). In practice that only affects a token minted within one second
// after a password reset; the client's refresh path recovers.
func (s *AccessTokenService) Check(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (TokenCheck, error) {
	return s.store.Check(ctx, jti, userID, issuedAt, refreshTokenID)
}
