package service

// This file defines the narrow storage ports each domain service depends on.
//
// Previously a single 17-method UserRepository spanned four entities (users,
// refresh tokens, password-reset tokens, email-verification tokens), forcing
// every consumer — and the in-memory fake — to depend on the whole surface.
// The ports below split that surface along entity lines so each service
// depends only on the facet it uses, and so the refresh-token rotation policy
// (a security invariant) can live behind one deep module (RefreshTokenService)
// instead of being smeared across store + service + handler.
//
// Per the deepening vocabulary these are internal seams (DEEPENING Category 2,
// local-substitutable): postgres is the production adapter, the in-memory mock
// is the test adapter. They live in the service package because they are the
// consumers' internal contracts, not a public API.

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
)

// UserStore is the persistence port for user records.
type UserStore interface {
	// CreateUser creates a new user with the given email, password hash, and full name.
	CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error)

	// GetUserByEmail returns the active user with the given email, or ErrUserNotFound.
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)

	// GetUserByID returns the user with the given ID, or ErrUserNotFound.
	GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error)

	// UpdateUserPassword sets the user's password hash.
	UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error)

	// VerifyUserEmail marks the user's email as verified.
	VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error)
}

// RefreshTokenStore is the persistence port for refresh tokens.
//
// GetRefreshTokenByHash returns the RAW row matching a hash — including
// revoked and expired tokens. The active/revoked/expired judgement is policy
// owned by RefreshTokenService.Rotate, which must SEE revoked rows to detect
// replay (a reused token triggers mass-revocation per SECURITY.md). It returns
// ErrUserNotFound only when no row matches the hash at all.
type RefreshTokenStore interface {
	CreateRefreshToken(ctx context.Context, arg *sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error)
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error)
	RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error
}

// SingleUseKind identifies a single-use opaque-token flow. Password-reset and
// email-verification share one store because their rows are structurally
// identical (single-use, UsedAt, same create/get/mark-used lifecycle);
// magic-link and org-invite tokens will join this store as additional kinds.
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

	// RevokeAllForUser invalidates all pending tokens of this kind for a user.
	// Email-verification has no revoke-all flow today; for that kind this is a
	// no-op (no current caller revokes verification tokens in bulk).
	RevokeAllForUser(ctx context.Context, kind SingleUseKind, userID uuid.UUID) error
}
