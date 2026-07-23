package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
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
// refresh token for that user is revoked and ErrRefreshTokenReused is returned.
// Previously this invariant was dead code — the store's lookup filtered out
// revoked tokens before the service could see them — so replay was only
// "prevented" weakly (a reused token looked like any invalid token). The
// narrow RefreshTokenStore port now returns the raw row, and the policy about
// what is active/revoked/expired lives here, in one tested place.
type RefreshTokenService struct {
	store RefreshTokenStore
	tx    Transactor
}

// NewRefreshTokenService creates a RefreshTokenService over the given store,
// running multi-write operations (rotation) through tx so they are atomic.
func NewRefreshTokenService(store RefreshTokenStore, tx Transactor) *RefreshTokenService {
	return &RefreshTokenService{store: store, tx: tx}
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

	created, err := s.store.CreateRefreshToken(ctx, &sqlc.CreateRefreshTokenParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		TokenHash: token.Hash,
		ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true},
		IpAddress: parseIP(ipAddress),
		UserAgent: pgtype.Text{String: userAgent, Valid: userAgent != ""},
	})
	if err != nil {
		return nil, err
	}

	return &RefreshTokenData{
		ID:        uuid.UUID(created.ID.Bytes),
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	}, nil
}

// Rotate validates a refresh token by its plain value and issues a new one,
// implementing token rotation with replay detection (SECURITY.md):
//   - a malformed (non-hex) token is treated as invalid, not a server error;
//   - an unknown token is invalid;
//   - an already-revoked token signals theft → all the user's refresh tokens
//     are revoked and ErrRefreshTokenReused is returned;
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

	userID := uuid.UUID(stored.UserID.Bytes)

	// Replay detection: a revoked token submitted again indicates possible
	// theft — revoke every refresh token for this user (SECURITY.md §rotation).
	if stored.RevokedAt.Valid {
		if revokeErr := s.RevokeAllForUser(ctx, userID); revokeErr != nil {
			return uuid.Nil, nil, fmt.Errorf("%w: failed to revoke all tokens: %w", ErrRefreshTokenReused, revokeErr)
		}
		return uuid.Nil, nil, ErrRefreshTokenReused
	}

	if stored.ExpiresAt.Time.Before(time.Now()) {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	// Rotation: revoke the old token and issue its replacement within one
	// transaction (SECURITY.md §3.2 step 3 — "within the same transaction").
	// A failure between the two writes rolls back, so a crash or issue-error
	// never leaves the user with a revoked token and no replacement. The read
	// above and the replay/expired branches stay outside the tx: they make no
	// writes, and the replay path's RevokeAllForUser is a single write that is
	// atomic on its own.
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
	_, err := s.store.RevokeRefreshToken(ctx, pgtype.UUID{Bytes: tokenID, Valid: true})
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidRefreshToken
		}
		return err
	}
	return nil
}

// RevokeAllForUser revokes all active refresh tokens for a user. Used by the
// password-reset cascade (a reset invalidates all sessions) and by replay
// detection.
func (s *RefreshTokenService) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	return s.store.RevokeAllUserRefreshTokens(ctx, pgtype.UUID{Bytes: userID, Valid: true})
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
