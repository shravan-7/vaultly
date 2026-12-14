//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// userLimitedServer starts a server over the real stack whose authenticated
// endpoints allow userLimit requests per minute per user, counted in the real
// Redis under a fresh scope.
func userLimitedServer(t *testing.T, userLimit int) *testApp {
	t.Helper()
	srv := httptest.NewServer(app.buildRouter("user-it-"+uuid.NewString(), 100_000, userLimit))
	t.Cleanup(srv.Close)
	scoped := *app
	scoped.server = srv
	return &scoped
}

// Authenticated endpoints are limited per user, the same for everyone (ADR-028,
// PRD §17): past it, 429 rate_limit_exceeded; another user is unaffected.
func TestUserRateLimit_PerUserBudgetOnAuthenticatedEndpoints(t *testing.T) {
	app.resetTables(t)
	limited := userLimitedServer(t, 2)

	alice, bob := uniqueEmail(), uniqueEmail()
	app.register(t, alice)
	app.register(t, bob)
	aliceToken, _ := app.login(t, alice, testPassword)
	bobToken, _ := app.login(t, bob, testPassword)

	for i := 1; i <= 2; i++ {
		res := limited.getMe(t, aliceToken)
		require.Equalf(t, http.StatusOK, res.statusCode, "request %d: %s", i, res.body)
		assert.Equal(t, "2", res.header.Get(middleware.HeaderRateLimitLimit))
	}

	res := limited.getMe(t, aliceToken)
	require.Equalf(t, http.StatusTooManyRequests, res.statusCode, "third request: %s", res.body)
	requireErrorCode(t, res.body, "rate_limit_exceeded")

	res = limited.getMe(t, bobToken)
	assert.Equalf(t, http.StatusOK, res.statusCode, "another user has their own budget: %s", res.body)
}

// An unauthenticated request is rejected by RequireAuth before the per-user
// limiter runs, so it never spends anyone's budget.
func TestUserRateLimit_UnauthenticatedRequestsDoNotCount(t *testing.T) {
	limited := userLimitedServer(t, 1)
	for range 3 {
		res := limited.getMe(t, "")
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "no bearer: %s", res.body)
		assert.Empty(t, res.header.Get(middleware.HeaderRateLimitLimit))
	}
}
