package service

// This file defines the narrow storage ports each domain service depends on,
// and the domain types those ports exchange.
//
// Previously a single 17-method UserRepository spanned four entities (users,
// refresh tokens, password-reset tokens, email-verification tokens), forcing
// every consumer — and the in-memory fake — to depend on the whole surface.
// The ports below split that surface along entity lines so each service
// depends only on the facet it uses, and so the refresh-token rotation policy
// (a security invariant) can live behind one deep module (RefreshTokenService)
// instead of being smeared across store + service + handler.
//
// The ports and the domain types they return (User, StoredRefreshToken,
// OpaqueToken) speak only simple value types (uuid, time, string, bool,
// netip.Addr). The generated sqlc/pgtype types never cross this seam: the
// postgres adapter owns
// the sqlc ↔ domain mapping (ADR-021), and the in-memory mock is the second
// adapter. Per the deepening vocabulary these are internal seams (DEEPENING
// Category 2, local-substitutable). They live in the service package because
// they are the consumers' internal contracts, not a public API.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

// User is the domain representation of a user record, exposing only the fields
// the service and handler layers use. It replaces the leaked sqlc.User (14
// fields, pgtype-typed) with a minimal, stdlib-typed value; the postgres
// userStore owns the sqlc.User → User mapping. See ADR-021.
type User struct {
	ID            uuid.UUID
	Email         string
	PasswordHash  string
	FullName      string
	EmailVerified bool // derived from the sqlc email_verified_at column's nullability
	// TOTPEnabled: signing in needs a second step (Slice 4.2).
	TOTPEnabled bool
	// EmailOTPEnabled: a code by email works as the second step (4.3).
	EmailOTPEnabled bool
	// PasskeysEnabled: the account has a passkey (12.2).
	PasskeysEnabled bool
	// NotifyNewSignIn: email the owner when a browser the account hasn't
	// used before signs in (Slice 7.3).
	NotifyNewSignIn bool
	// IsInstanceAdmin: manages accounts in the admin area (Slice 9.3,
	// ADR-071). It grants nothing inside any workspace.
	IsInstanceAdmin bool
	// Disabled: an instance admin disabled the account; it can't sign in
	// and every token it holds is refused.
	Disabled bool
	// SessionsEndedAt is when all their sessions were last ended; zero if
	// they never were.
	SessionsEndedAt time.Time
	CreatedAt       time.Time
}

// SessionBasis is what a sign-in relied on, and must still hold when its
// session is made.
type SessionBasis struct {
	PasswordHash    string // empty without a password
	SessionsEndedAt time.Time
}

// mark tells one basis from the next, for a sign-in with steps in between to
// keep. It's a hash of the stored password hash, whose salt is random, so it
// says nothing about the password.
func (b SessionBasis) mark() string {
	var ended int64
	if !b.SessionsEndedAt.IsZero() {
		ended = b.SessionsEndedAt.UnixMicro()
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "vaultly/sign-in-mark:%d:%s", ended, b.PasswordHash))
	return hex.EncodeToString(sum[:])
}

func (u *User) sessionBasis() SessionBasis {
	return SessionBasis{PasswordHash: u.PasswordHash, SessionsEndedAt: u.SessionsEndedAt}
}

// same compares instants, whatever location each was read with.
func (b SessionBasis) same(o SessionBasis) bool {
	return b.PasswordHash == o.PasswordHash && b.SessionsEndedAt.Equal(o.SessionsEndedAt)
}

// TwoFactorEnabled reports whether signing in needs a second step.
func (u *User) TwoFactorEnabled() bool {
	return u.TOTPEnabled || u.EmailOTPEnabled || u.PasskeysEnabled
}

// HasPassword reports whether the account has a password. One created by
// signing up with Google has none until its owner sets one (Slice 4.6).
func (u *User) HasPassword() bool { return u.PasswordHash != "" }

// UserStore is the persistence port for user records.
type UserStore interface {
	// CreateUser creates a new user with the given email, password hash, and full name.
	CreateUser(ctx context.Context, email, passwordHash, fullName string) (User, error)

	// GetUserByEmail returns the active user with the given email, or ErrUserNotFound.
	GetUserByEmail(ctx context.Context, email string) (User, error)

	// GetUserByID returns the user with the given ID, or ErrUserNotFound.
	GetUserByID(ctx context.Context, userID uuid.UUID) (User, error)

	// UpdateUserPassword sets the user's password hash, and keeps their
	// passkeys from signing in alone until each is used after the new password
	// (ADR-082). Call it in a transaction.
	UpdateUserPassword(ctx context.Context, userID uuid.UUID, passwordHash string) (User, error)

	// VerifyUserEmail marks the user's email as verified.
	VerifyUserEmail(ctx context.Context, userID uuid.UUID) (User, error)
}

// StoredRefreshToken is the domain representation of a stored refresh-token row
// as the rotation/replay policy sees it. The plaintext token is never stored;
// TokenHash, IpAddress, UserAgent, and CreatedAt are not consumed above the
// store and are dropped. RevokedAt is nil for an active token. The postgres
// refreshTokenStore owns the sqlc.RefreshToken → StoredRefreshToken mapping.
// See ADR-021.
type StoredRefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time // nil = active (not revoked)
	// RotatedAt is set when the token was revoked by rotation (not by a
	// sign-out); it opens the reuse grace window (ADR-037).
	RotatedAt *time.Time
	// FamilyID is the session the token belongs to: every token rotated
	// from one sign-in shares it (ADR-051).
	FamilyID uuid.UUID
	// SignedOutAt is set when the owner signed the session out (Slice
	// 7.3), or it ended with all the others.
	SignedOutAt *time.Time
}

// RefreshTokenStore is the persistence port for refresh tokens.
//
// GetRefreshTokenByHash returns the RAW row matching a hash — including
// revoked and expired tokens. The active/revoked/expired judgement is policy
// owned by RefreshTokenService.Rotate, which must SEE revoked rows to detect
// replay (a reused token triggers mass-revocation per SECURITY.md). It returns
// ErrUserNotFound only when no row matches the hash at all.
type RefreshTokenStore interface {
	// LockUserForSession holds off whatever ends all of the user's sessions
	// until the transaction is over, and returns what a sign-in relies on
	// as it is now. ErrUserNotFound: no such account, or it's deleted.
	LockUserForSession(ctx context.Context, userID uuid.UUID) (SessionBasis, error)
	CreateRefreshToken(ctx context.Context, userID, familyID uuid.UUID, tokenHash string, expiresAt time.Time, ipAddress *netip.Addr, userAgent string) (StoredRefreshToken, error)
	// GetRefreshTokenByID returns the raw row, or ErrUserNotFound.
	GetRefreshTokenByID(ctx context.Context, id uuid.UUID) (StoredRefreshToken, error)
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (StoredRefreshToken, error)
	RevokeRefreshToken(ctx context.Context, id uuid.UUID) (StoredRefreshToken, error)
	// RotateOutRefreshToken revokes a token because it was rotated, marking
	// it as such (RotatedAt).
	RotateOutRefreshToken(ctx context.Context, id uuid.UUID) (StoredRefreshToken, error)
	// RevokeAllUserRefreshTokens revokes every live token and clears the
	// reuse grace of rotated ones.
	RevokeAllUserRefreshTokens(ctx context.Context, userID uuid.UUID) error
}

// AccessTokenRevocationStore is the persistence port for access-token
// revocation (ADR-024). It speaks only in jti / user id / instants; the JWT
// itself never crosses this seam. Policy (when to revoke, how to treat a
// same-second iat) lives in AccessTokenService.
type AccessTokenRevocationStore interface {
	// RevokeAccessToken denylists one access token by jti until expiresAt (the
	// token's own exp). Idempotent.
	RevokeAccessToken(ctx context.Context, jti, userID uuid.UUID, expiresAt time.Time) error

	// RevokeAllForUser sets the user's cutoff: every access token issued at or
	// before revokedAt is rejected. The cutoff never moves backwards.
	RevokeAllForUser(ctx context.Context, userID uuid.UUID, revokedAt time.Time) error

	// Check reports whether the token (jti, issued to userID at issuedAt) is
	// denylisted or issued at or before the user's cutoff, or whether the
	// session it belongs to (refreshTokenID, its rti; nil: none) was signed
	// out (Slice 7.3). The answer carries the user, read with it.
	Check(ctx context.Context, jti, userID uuid.UUID, issuedAt time.Time, refreshTokenID *uuid.UUID) (TokenCheck, error)
}

// TokenCheck is what checking an access token found.
type TokenCheck struct {
	Revoked bool
	// User is whose token it is; without an ID if the account was deleted.
	User User
}

// SingleUseKind identifies a single-use opaque-token flow. Password-reset and
// email-verification share one store because their rows are structurally
// identical (single-use, UsedAt, same create/get/mark-used lifecycle).
type SingleUseKind string

const (
	KindPasswordReset     SingleUseKind = "password_reset"
	KindEmailVerification SingleUseKind = "email_verification"
)

// OpaqueToken is the store-level representation of a single-use token, unified
// across the password-reset and email-verification tables (which share the
// same shape). The plaintext secret is never stored or returned — only the
// fields the caller needs to consume the token.
type OpaqueToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}

// SingleUseTokenStore is the persistence port for single-use opaque tokens,
// parametrised by kind.
type SingleUseTokenStore interface {
	// Create stores a new token hash for the given kind.
	Create(ctx context.Context, kind SingleUseKind, userID uuid.UUID, tokenHash string, expiresAt time.Time) (OpaqueToken, error)

	// GetActiveByHash returns a still-valid (unused, unexpired) token by hash,
	// or ErrUserNotFound. Used, expired, and missing tokens are all "not found"
	// to avoid a token-state oracle.
	GetActiveByHash(ctx context.Context, kind SingleUseKind, tokenHash string) (OpaqueToken, error)

	// MarkUsed marks a token consumed by ID.
	MarkUsed(ctx context.Context, kind SingleUseKind, id uuid.UUID) error

	// RevokeAllForUser invalidates all pending tokens of this kind for a user:
	// after a password reset, and before a fresh reset or verification link
	// is issued, so only the newest link works (ADR-040).
	RevokeAllForUser(ctx context.Context, kind SingleUseKind, userID uuid.UUID) error
}
