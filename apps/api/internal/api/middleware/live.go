package middleware

import (
	"context"
	"net/http"
	"time"
)

type (
	startedAtKey   struct{}
	tokenExpiryKey struct{}
	tokenCheckKey  struct{}
)

// NoteStart puts the time on the context, before any check: a live stream
// (Slice 10.5) refuses to open if the caller's access changed since.
func NoteStart(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), startedAtKey{}, time.Now())))
	})
}

// StartedAt is the time NoteStart put on the context. Zero without it, which
// is before any change.
func StartedAt(ctx context.Context) time.Time {
	t, _ := ctx.Value(startedAtKey{}).(time.Time) //nolint:errcheck // zero is the fallback
	return t
}

// WithTokenExpiry returns ctx carrying when the caller's access token
// expires.
func WithTokenExpiry(ctx context.Context, at time.Time) context.Context {
	return context.WithValue(ctx, tokenExpiryKey{}, at)
}

// TokenExpiryFromContext is when the caller's access token expires.
func TokenExpiryFromContext(ctx context.Context) (time.Time, bool) {
	t, ok := ctx.Value(tokenExpiryKey{}).(time.Time)
	return t, ok
}

// WithTokenCheck returns ctx carrying a check whether the caller's access
// token has been revoked since.
func WithTokenCheck(ctx context.Context, revoked func(context.Context) (bool, error)) context.Context {
	return context.WithValue(ctx, tokenCheckKey{}, revoked)
}

// TokenRevoked checks again whether the caller's access token has been
// revoked: a stream outlives the request's own check.
func TokenRevoked(ctx context.Context) (bool, error) {
	revoked, ok := ctx.Value(tokenCheckKey{}).(func(context.Context) (bool, error))
	if !ok {
		return false, nil
	}
	return revoked(ctx)
}
