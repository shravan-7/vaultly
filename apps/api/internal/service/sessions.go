package service

import (
	"context"

	"github.com/google/uuid"
)

// SessionEnder ends every session a user has. RefreshTokenService depends on
// this port (not on *SessionRevoker) for its replay-detection branch; the
// concrete *SessionRevoker satisfies it.
type SessionEnder interface {
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
}

// SessionRevoker is the single "end all of this user's sessions" primitive
// (ADR-025). It revokes every refresh token (so nothing can mint new access
// tokens) and sets the access-token cutoff (so every access token already
// issued stops working, ADR-024), atomically.
//
// Every flow that must sign a user out everywhere goes through it, so none can
// do half the job (revoking refresh tokens but leaving 15 minutes of live
// access tokens, as replay detection used to):
//
//   - password reset (inside its ADR-019 transaction),
//   - refresh-token replay detection (possible theft),
//   - POST /auth/logout-all ("sign out everywhere"),
//   - future: workspace member removal, 2FA disable, admin "revoke sessions".
type SessionRevoker struct {
	refresh RefreshTokenStore
	access  *AccessTokenService
	tx      Transactor
}

// NewSessionRevoker creates a SessionRevoker over the refresh-token store, the
// access-token revocation service, and tx.
func NewSessionRevoker(refresh RefreshTokenStore, access *AccessTokenService, tx Transactor) *SessionRevoker {
	return &SessionRevoker{refresh: refresh, access: access, tx: tx}
}

// RevokeAllForUser ends every session userID has, in one transaction. When
// ctx already carries a transaction (e.g. the password-reset cascade), the
// writes join it instead of committing on their own, so they commit or roll
// back with the caller's other writes.
func (r *SessionRevoker) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	return r.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := r.access.RevokeAllForUser(ctx, userID); err != nil {
			return err
		}
		return r.refresh.RevokeAllUserRefreshTokens(ctx, userID)
	})
}
