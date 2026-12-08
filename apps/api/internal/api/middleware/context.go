package middleware

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// Sentinel errors for UserIDFromContext. These are programming errors — the auth
// middleware must run first to inject the user ID — so they are package-level
// sentinels (comparable via errors.Is) rather than ad-hoc errors.New calls. They
// moved here from auth.go when the gin-flavored GetUserID was removed, so the
// canonical home is next to the accessor that returns them.
var (
	errUserIDNotInContext = errors.New("user ID not found in context")
	errInvalidUserIDType  = errors.New("invalid user ID type in context")
)

// userIDKey is the context.Context key for the authenticated user's ID. The auth
// middleware injects it via WithUserID; handlers read it via UserIDFromContext.
// It replaces the previous gin.Context map value (c.Set/c.Get) so the principal
// travels through a plain context.Context with no framework coupling.
//
// It is intentionally a distinct, unexported struct type rather than reusing the
// pre-existing ctxKey string: the string key was only ever a lookup key into
// Gin's request map, whereas this is a real context.WithValue key. The two
// coexist only until the Gin auth middleware is removed (ADR-023 Phase 2).
type userIDKey struct{}

// WithUserID returns a copy of ctx carrying the given user ID. The auth
// middleware calls this to inject the authenticated principal after validating
// the access token.
func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey{}, id)
}

// UserIDFromContext returns the user ID the auth middleware injected. It returns
// errUserIDNotInContext when the middleware did not run (a programming error on
// a route meant to be behind RequireAuth) and errInvalidUserIDType if the stored
// value is corrupt. The sentinels are shared with the legacy gin-flavored
// GetUserID so existing errors.Is callers keep matching during the migration.
func UserIDFromContext(ctx context.Context) (uuid.UUID, error) {
	v := ctx.Value(userIDKey{})
	if v == nil {
		return uuid.Nil, errUserIDNotInContext
	}
	id, ok := v.(uuid.UUID)
	if !ok {
		return uuid.Nil, errInvalidUserIDType
	}
	return id, nil
}

// refreshTokenIDKey carries the access token's rti claim: the refresh token
// it was issued with, which names its session (ADR-051).
type refreshTokenIDKey struct{}

// WithRefreshTokenID returns a copy of ctx carrying the access token's
// refresh token id.
func WithRefreshTokenID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, refreshTokenIDKey{}, id)
}

// RefreshTokenIDFromContext returns the access token's refresh token id,
// or nil if it had none.
func RefreshTokenIDFromContext(ctx context.Context) *uuid.UUID {
	id, ok := ctx.Value(refreshTokenIDKey{}).(uuid.UUID)
	if !ok {
		return nil
	}
	return &id
}
