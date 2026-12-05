package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
)

var (
	// ErrInvalidRefreshToken is returned when a refresh token is invalid or expired.
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")

	// ErrRefreshTokenReused is returned when a revoked refresh token is reused
	// (potential theft). Per SECURITY.md, this also triggers mass-revocation of
	// all the user's refresh tokens.
	ErrRefreshTokenReused = errors.New("refresh token was revoked - possible theft")
)

// RefreshTokenData contains the data needed to return a refresh token.
type RefreshTokenData struct {
	ID        uuid.UUID
	Token     string
	ExpiresAt time.Time
}

// RefreshTokenService owns the refresh-token lifecycle: issuance, rotation
// (with replay detection), and revocation.
//
// It is the deep module that holds the SECURITY.md reuse invariant behind one
// interface. A reused (already-revoked) token signals possible theft: every
// session the user has is ended (all refresh tokens revoked and every issued
// access token cut off, via SessionEnder) and ErrRefreshTokenReused is returned.
// Previously this invariant was dead code — the store's lookup filtered out
// revoked tokens before the service could see them — so replay was only
// "prevented" weakly (a reused token looked like any invalid token). The
// narrow RefreshTokenStore port now returns the raw row, and the policy about
// what is active/revoked/expired lives here, in one tested place.
type RefreshTokenService struct {
	store    RefreshTokenStore
	tx       Transactor
	sessions SessionEnder
}

// NewRefreshTokenService creates a RefreshTokenService over the given store,
// running multi-write operations (rotation) through tx so they are atomic.
// sessions ends all of a user's sessions when replay is detected (ADR-025).
func NewRefreshTokenService(store RefreshTokenStore, tx Transactor, sessions SessionEnder) *RefreshTokenService {
	return &RefreshTokenService{store: store, tx: tx, sessions: sessions}
}

// Issue generates and stores a new refresh token for a user.
//
// ipAddress is the requesting client's address (as resolved by Gin's
// ClientIP, which honors X-Forwarded-For only from trusted proxies). It is
// parsed to a netip.Addr and stored for audit; a malformed or empty value is
// stored as NULL rather than failing the request — the IP is for audit, not
// auth.
func (s *RefreshTokenService) Issue(ctx context.Context, userID uuid.UUID, ttl time.Duration, ipAddress, userAgent string) (*RefreshTokenData, error) {
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	created, err := s.store.CreateRefreshToken(ctx, userID, token.Hash, token.ExpiresAt, parseIP(ipAddress), userAgent)
	if err != nil {
		return nil, err
	}

	return &RefreshTokenData{
		ID:        created.ID,
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	}, nil
}

// Rotate validates a refresh token by its plain value and issues a new one,
// implementing token rotation with replay detection (SECURITY.md):
//   - a malformed (non-hex) token is treated as invalid, not a server error;
//   - an unknown token is invalid;
//   - an already-revoked token signals theft → every session the user has is
//     ended (refresh tokens + issued access tokens) and ErrRefreshTokenReused
//     is returned;
//   - an expired token is invalid;
//   - a valid token is revoked and replaced with a fresh one.
func (s *RefreshTokenService) Rotate(ctx context.Context, plainToken string, ttl time.Duration, ipAddress, userAgent string) (uuid.UUID, *RefreshTokenData, error) {
	// Hash the plain token for lookup. A malformed token is treated as invalid,
	// not a server error — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	stored, err := s.store.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return uuid.Nil, nil, ErrInvalidRefreshToken
		}
		return uuid.Nil, nil, err
	}

	userID := stored.UserID

	// Replay detection: a revoked token submitted again indicates possible
	// theft. End every session this user has (SECURITY.md §rotation): revoking
	// only the refresh tokens would leave a stolen access token live for up to
	// its TTL (ADR-025).
	if stored.RevokedAt != nil {
		if revokeErr := s.sessions.RevokeAllForUser(ctx, userID); revokeErr != nil {
			return uuid.Nil, nil, fmt.Errorf("%w: failed to revoke all tokens: %w", ErrRefreshTokenReused, revokeErr)
		}
		return uuid.Nil, nil, ErrRefreshTokenReused
	}

	if stored.ExpiresAt.Before(time.Now()) {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	// Rotation: revoke the old token and issue its replacement within one
	// transaction (SECURITY.md §3.2 step 3 — "within the same transaction").
	// A failure between the two writes rolls back, so a crash or issue-error
	// never leaves the user with a revoked token and no replacement. The read
	// above and the replay/expired branches stay outside the tx: they make no
	// writes, and the replay path delegates to SessionRevoker, which runs its
	// own transaction.
	var newToken *RefreshTokenData
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if _, revokeErr := s.store.RevokeRefreshToken(ctx, stored.ID); revokeErr != nil {
			return revokeErr
		}
		issued, issueErr := s.Issue(ctx, userID, ttl, ipAddress, userAgent)
		if issueErr != nil {
			return issueErr
		}
		newToken = issued
		return nil
	})
	if err != nil {
		return uuid.Nil, nil, err
	}
	return userID, newToken, nil
}

// Revoke revokes a specific refresh token by ID.
func (s *RefreshTokenService) Revoke(ctx context.Context, tokenID uuid.UUID) error {
	_, err := s.store.RevokeRefreshToken(ctx, tokenID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidRefreshToken
		}
		return err
	}
	return nil
}

// parseIP parses a client IP string into a netip.Addr for storage. An empty or
// malformed value returns nil — the refresh-token row records no address rather
// than failing the request, since the IP is an audit field, not an auth check.
// netip (not net) is used because sqlc generates the column as *netip.Addr.
func parseIP(ip string) *netip.Addr {
	if ip == "" {
		return nil
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return nil
	}
	return &addr
}
