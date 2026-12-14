package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// asUser sends one request from ip as the authenticated userID (RequireAuth
// would have set it).
func asUser(h http.Handler, userID uuid.UUID, ip string) *httptest.ResponseRecorder {
	ctx := middleware.WithClientIP(middleware.WithUserID(context.Background(), userID), ip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/users/me", nil))
	return w
}

func userLimitedHandler(store middleware.RateLimitStore, limit int) http.Handler {
	return middleware.UserRateLimit(store, "user", limit, time.Minute, zap.NewNop())(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }),
	)
}

// The authenticated limit is per user, whatever IP the requests come from
// (PRD §17).
func TestUserRateLimit_IsPerUser(t *testing.T) {
	store := newMemoryRateStore()
	h := userLimitedHandler(store, 2)
	alice, bob := uuid.New(), uuid.New()

	require.Equal(t, http.StatusOK, asUser(h, alice, "203.0.113.1").Code)
	w := asUser(h, alice, "198.51.100.2") // a different IP, same user
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "2", w.Header().Get(middleware.HeaderRateLimitLimit))
	assert.Equal(t, "0", w.Header().Get(middleware.HeaderRateLimitRemaining))
	assert.Equal(t, http.StatusTooManyRequests, asUser(h, alice, "192.0.2.3").Code,
		"the budget follows the user across IPs")
	assert.Equal(t, http.StatusOK, asUser(h, bob, "203.0.113.1").Code, "another user has their own budget")
	assert.Equal(t, "user:"+alice.String(), store.keys[0])
}

// Without an authenticated user on the context (mounted outside RequireAuth
// by mistake) the limiter falls back to the client IP instead of letting
// everyone share one bucket, and the limit still applies.
func TestUserRateLimit_NoUser_FallsBackToClientIP(t *testing.T) {
	store := newMemoryRateStore()
	h := userLimitedHandler(store, 1)

	anon := func() int {
		ctx := middleware.WithClientIP(context.Background(), "203.0.113.7")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/x", nil))
		return w.Code
	}
	assert.Equal(t, http.StatusOK, anon())
	assert.Equal(t, http.StatusTooManyRequests, anon())
	assert.Equal(t, "user:ip:203.0.113.7", store.keys[0])
}
