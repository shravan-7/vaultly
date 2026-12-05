//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// rateLimitedServer starts a server over the real stack whose auth endpoints
// allow limit requests per minute per IP, counted in the real Redis under a
// fresh scope so tests never share a budget.
func rateLimitedServer(t *testing.T, limit int) *testApp {
	t.Helper()
	srv := httptest.NewServer(app.buildRouter("auth-it-"+uuid.NewString(), limit, 100_000))
	t.Cleanup(srv.Close)
	scoped := *app
	scoped.server = srv
	return &scoped
}

// The auth endpoints share one per-IP budget counted in Redis (ADR-026): past
// it, requests get 429 rate_limit_exceeded with Retry-After and never reach the
// handler, and every response carries the X-RateLimit-* headers.
func TestAuthRateLimit_LoginOverBudget_Returns429(t *testing.T) {
	limited := rateLimitedServer(t, 3)
	body := map[string]string{"email": uniqueEmail(), "password": "wrong-password-123"}

	for i := 1; i <= 3; i++ {
		res := limited.do(t, http.MethodPost, "/api/v1/auth/login", body)
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "attempt %d reaches the handler: %s", i, res.body)
		assert.Equal(t, "3", res.header.Get(middleware.HeaderRateLimitLimit))
		assert.Equal(t, strconv.Itoa(3-i), res.header.Get(middleware.HeaderRateLimitRemaining))
		assert.NotEmpty(t, res.header.Get(middleware.HeaderRateLimitReset))
	}

	res := limited.do(t, http.MethodPost, "/api/v1/auth/login", body)
	require.Equalf(t, http.StatusTooManyRequests, res.statusCode, "4th attempt: %s", res.body)
	requireErrorCode(t, res.body, "rate_limit_exceeded")
	assert.NotEmpty(t, res.header.Get("Retry-After"))
}

// One budget covers every unauthenticated auth endpoint, so an attacker can't
// spread guesses across login, register, and password reset.
func TestAuthRateLimit_IsSharedAcrossAuthEndpoints(t *testing.T) {
	limited := rateLimitedServer(t, 2)

	res := limited.do(t, http.MethodPost, "/api/v1/auth/password-reset/request", map[string]string{"email": uniqueEmail()})
	require.Equalf(t, http.StatusOK, res.statusCode, "reset request: %s", res.body)
	res = limited.do(t, http.MethodPost, "/api/v1/auth/email-verification/request", map[string]string{"email": uniqueEmail()})
	require.Equalf(t, http.StatusOK, res.statusCode, "verification request: %s", res.body)

	res = limited.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": uniqueEmail(), "password": "whatever-123456"})
	assert.Equalf(t, http.StatusTooManyRequests, res.statusCode, "third auth call shares the exhausted budget: %s", res.body)
}

// Session maintenance is not rate limited: the web client refreshes on every
// page load, and a refresh needs a 256-bit token, so there's nothing to guess.
func TestAuthRateLimit_DoesNotLimitRefresh(t *testing.T) {
	app.resetTables(t)
	limited := rateLimitedServer(t, 1)
	email := uniqueEmail()
	app.register(t, email) // on the suite server: doesn't spend the tight budget
	_, refresh := app.login(t, email, testPassword)

	for i := range 3 {
		res := limited.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
		require.Equalf(t, http.StatusOK, res.statusCode, "refresh %d: %s", i, res.body)
		assert.Empty(t, res.header.Get(middleware.HeaderRateLimitLimit), "refresh is outside the limited group")
		refresh = res.refreshCookie().Value
	}
}
