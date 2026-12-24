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

	// ErrRefreshTokenSuperseded is returned when a token revoked less than
	// RefreshReuseGrace ago is presented again. That is what two browser tabs
	// refreshing with the same cookie at once look like, so it isn't treated
	// as theft: nothing is revoked, nothing is issued, and the client retries
	// with the cookie the winning request set (ADR-037).
	ErrRefreshTokenSuperseded = errors.New("refresh token was just rotated")
	// ErrSignInSuperseded: every session of the user's was ended while they
	// were signing in, so the sign-in doesn't count.
	ErrSignInSuperseded = errors.New("sessions were ended during sign-in")

	// ErrSessionUnknown: the access token names no session of its user.
	ErrSessionUnknown = errors.New("session not found")
)

// RefreshReuseGrace is how long after a refresh token is revoked a reuse
// counts as a concurrent refresh rather than theft (ADR-037).
const RefreshReuseGrace = 10 * time.Second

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
	store      RefreshTokenStore
	tx         Transactor
	sessions   SessionEnder
	successors RefreshSuccessorStore // optional; nil disables re-issue
	now        func() time.Time
}

// NewRefreshTokenService creates a RefreshTokenService over the given store,
// running multi-write operations (rotation) through tx so they are atomic.
// sessions ends all of a user's sessions when replay is detected (ADR-025).
// successors (optional) lets a reuse inside the grace window get the same
// successor back (ADR-037 §5).
func NewRefreshTokenService(store RefreshTokenStore, tx Transactor, sessions SessionEnder, successors RefreshSuccessorStore) *RefreshTokenService {
	return &RefreshTokenService{store: store, tx: tx, sessions: sessions, successors: successors, now: time.Now}
}

// Issue starts a session for a user who has just proved who they are, and
// returns its refresh token. user is as they were when they did: if all
// their sessions have been ended since (a new password, two-factor turned on,
// the account deleted), this one isn't made (ErrSignInSuperseded).
//
// ipAddress is the requesting client's address (as resolved by the
// realip middleware, which honors X-Forwarded-For only from trusted proxies). It is
// parsed to a netip.Addr and stored for audit; a malformed or empty value is
// stored as NULL rather than failing the request — the IP is for audit, not
// auth.
func (s *RefreshTokenService) Issue(ctx context.Context, user *User, ttl time.Duration, ipAddress, userAgent string) (*RefreshTokenData, error) {
	var token *RefreshTokenData
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		current, err := s.store.LockUserForSession(ctx, user.ID)
		if errors.Is(err, ErrUserNotFound) {
			return ErrSignInSuperseded
		}
		if err != nil {
			return err
		}
		if !current.same(user.sessionBasis()) {
			return ErrSignInSuperseded
		}
		token, err = s.issue(ctx, user.ID, uuid.New(), ttl, ipAddress, userAgent)
		return err
	})
	if err != nil {
		return nil, err
	}
	return token, nil
}

// issue stores a new refresh token in the session familyID: a new family
// for a sign-in, the same one on rotation (ADR-051).
func (s *RefreshTokenService) issue(ctx context.Context, userID, familyID uuid.UUID, ttl time.Duration, ipAddress, userAgent string) (*RefreshTokenData, error) {
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	created, err := s.store.CreateRefreshToken(ctx, userID, familyID, token.Hash, token.ExpiresAt, parseIP(ipAddress), userAgent)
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
//   - a token rotated out less than RefreshReuseGrace ago is a concurrent
//     refresh (another tab won the race) → ErrRefreshTokenSuperseded, nothing
//     changes. Tokens revoked any other way (sign-out, sign-out-everywhere,
//     password reset, theft response) get no grace;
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
	// A session its owner signed out (Slice 7.3), or that ended with all the
	// others, is over, and its browser will try once more on its next page
	// load: that's not theft, and treating it as theft would end the sessions
	// the owner kept or has made since.
	if stored.SignedOutAt != nil {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}
	if stored.RevokedAt != nil {
		return s.reused(ctx, &stored, plainToken, tokenHash)
	}

	if stored.ExpiresAt.Before(s.now()) {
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
		var rotateErr error
		newToken, rotateErr = s.replace(ctx, &stored, ttl, ipAddress, userAgent)
		return rotateErr
	})
	if err != nil {
		return uuid.Nil, nil, err
	}
	s.rememberSuccessor(ctx, plainToken, tokenHash, newToken)
	return userID, newToken, nil
}

// replace revokes stored and issues its successor, in the caller's transaction.
func (s *RefreshTokenService) replace(ctx context.Context, stored *StoredRefreshToken, ttl time.Duration, ipAddress, userAgent string) (*RefreshTokenData, error) {
	// Before the token's own row, as in SessionRevoker: in one order, neither
	// can deadlock the other.
	if _, err := s.store.LockUserForSession(ctx, stored.UserID); err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrInvalidRefreshToken // the account was deleted
		}
		return nil, err
	}
	if _, err := s.store.RotateOutRefreshToken(ctx, stored.ID); err != nil {
		// Not live any more: another refresh rotated it since it was read, or
		// its owner signed the session out (Slice 7.3). The client retries,
		// and the retry gets the successor (ADR-037) or a plain refusal.
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrRefreshTokenSuperseded
		}
		return nil, err
	}
	return s.issue(ctx, stored.UserID, stored.FamilyID, ttl, ipAddress, userAgent)
}

// reused handles a revoked token presented again. Within the grace window
// after its rotation it's a concurrent refresh, not a replay: the same
// successor is handed back when it was kept and is still live (an aborted
// response, or a second tab), otherwise the client is asked to retry, and
// nothing is revoked. Outside the window it signals theft, and every session
// the user has ends.
func (s *RefreshTokenService) reused(ctx context.Context, stored *StoredRefreshToken, plainToken, tokenHash string) (uuid.UUID, *RefreshTokenData, error) {
	if stored.RotatedAt != nil && s.now().Sub(*stored.RotatedAt) < RefreshReuseGrace {
		if next := s.reissue(ctx, plainToken, tokenHash); next != nil {
			return stored.UserID, next, nil
		}
		return uuid.Nil, nil, ErrRefreshTokenSuperseded
	}
	if revokeErr := s.sessions.RevokeAllForUser(ctx, stored.UserID); revokeErr != nil {
		return uuid.Nil, nil, fmt.Errorf("%w: failed to revoke all tokens: %w", ErrRefreshTokenReused, revokeErr)
	}
	return uuid.Nil, nil, ErrRefreshTokenReused
}

// rememberSuccessor keeps the new token, sealed under the old one, for the
// grace window. Best effort: without it, a reuse in the window gets
// ErrRefreshTokenSuperseded and the client retries.
func (s *RefreshTokenService) rememberSuccessor(ctx context.Context, oldPlain, oldHash string, next *RefreshTokenData) {
	if s.successors == nil {
		return
	}
	sealed, err := sealSuccessor(oldPlain, oldHash, next)
	if err != nil {
		return
	}
	_ = s.successors.Put(ctx, oldHash, sealed, RefreshReuseGrace) //nolint:errcheck // best effort: without it the client retries (409)
}

// reissue returns the old token's successor if it was kept and is still
// live (not signed out, rotated or expired since), else nil. It is handed
// back once: the entry is taken, so a second reuse in the window gets the
// retry (409), and a thief who isn't first gets nothing usable.
func (s *RefreshTokenService) reissue(ctx context.Context, oldPlain, oldHash string) *RefreshTokenData {
	if s.successors == nil {
		return nil
	}
	sealed, err := s.successors.Take(ctx, oldHash)
	if err != nil || sealed == "" {
		return nil
	}
	next, err := openSuccessor(oldPlain, oldHash, sealed)
	if err != nil {
		return nil
	}
	nextHash, err := opaquetoken.Hash(next.Token)
	if err != nil {
		return nil
	}
	current, err := s.store.GetRefreshTokenByHash(ctx, nextHash)
	if err != nil || current.RevokedAt != nil || !current.ExpiresAt.After(s.now()) {
		return nil
	}
	return next
}

// SessionFamily returns the session (family) of the refresh token an access
// token was issued with, if that token is userID's (ADR-051). Revoked
// tokens still name their session: an access token outlives a rotation.
func (s *RefreshTokenService) SessionFamily(ctx context.Context, userID, refreshTokenID uuid.UUID) (uuid.UUID, error) {
	t, err := s.store.GetRefreshTokenByID(ctx, refreshTokenID)
	if errors.Is(err, ErrUserNotFound) || (err == nil && t.UserID != userID) {
		return uuid.Nil, ErrSessionUnknown
	}
	if err != nil {
		return uuid.Nil, err
	}
	return t.FamilyID, nil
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
