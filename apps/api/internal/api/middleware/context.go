package middleware

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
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
// It is a distinct, unexported type so no other package's key can collide.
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
// value is corrupt.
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

// userKey carries the user the token check read, so the gates after it needn't
// read them again.
type userKey struct{}

func withUser(ctx context.Context, u *service.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// currentUser is the request's user: the one the token check read, or, when
// it read none (a service token, a deleted account), looked up.
func currentUser(ctx context.Context, users UserLookup, userID uuid.UUID) (service.User, error) {
	if u, ok := ctx.Value(userKey{}).(*service.User); ok && u.ID == userID && userID != uuid.Nil {
		return *u, nil
	}
	return users.GetUserByID(ctx, userID)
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
