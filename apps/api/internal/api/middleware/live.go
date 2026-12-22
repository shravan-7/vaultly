package middleware

import (
	"context"
	"net/http"
	"time"
)

type (
	startedAtKey   struct{}
	tokenExpiryKey struct{}
	recheckKey     struct{}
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

// WithRecheck returns ctx carrying a check, besides those already on it,
// whether what let the request through still holds.
func WithRecheck(ctx context.Context, holds func(context.Context) (bool, error)) context.Context {
	before, ok := ctx.Value(recheckKey{}).(func(context.Context) (bool, error))
	if !ok {
		return context.WithValue(ctx, recheckKey{}, holds)
	}
	return context.WithValue(ctx, recheckKey{}, func(ctx context.Context) (bool, error) {
		if still, err := before(ctx); !still || err != nil {
			return false, err
		}
		return holds(ctx)
	})
}

// StillAllowed makes those checks again: a stream outlives the request's
// own. The token hasn't been revoked, and the caller has the same role in
// the workspace.
func StillAllowed(ctx context.Context) (bool, error) {
	holds, ok := ctx.Value(recheckKey{}).(func(context.Context) (bool, error))
	if !ok {
		return true, nil
	}
	return holds(ctx)
}
