//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestUsersMe_ExpiredAccessToken_Unauthorized asserts the auth middleware
// rejects an access token whose exp is in the past — without waiting out the
// 15-minute TTL. The token is minted with the server's own keypair and issuer
// (app.expiredAccessToken, AccessTTL: -1m) so only exp is wrong; validation
// fails on the exp claim and the 401 surfaces as the "unauthorized" code the
// middleware uses for rejected tokens — distinct from "invalid_auth", which is
// reserved for credential / refresh failures (ADR-016).
func TestUsersMe_ExpiredAccessToken_Unauthorized(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	user := app.register(t, email)

	userID, err := uuid.Parse(user.ID)
	require.NoError(t, err)
	expired := app.expiredAccessToken(t, userID)

	res := app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(expired))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "expired access token: %s", res.body)
	requireErrorCode(t, res.body, "unauthorized")
}

// TestRefresh_ExpiredRefreshToken_Unauthorized asserts an expired refresh token
// is rejected without waiting out the 24-hour TTL. expireRefreshToken flips the
// stored row's expires_at into the past; the refresh service's expiry check
// fires and the 401 surfaces as "invalid_auth" — the canonical code for refresh
// failures. Crucially this is NOT the mass-revocation path, which is reserved
// for a revoked (proven-theft) token; an merely-expired token must not punish
// the user's other sessions.
func TestRefresh_ExpiredRefreshToken_Unauthorized(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, refresh := app.login(t, email, testPassword)

	app.expireRefreshToken(t, refresh)

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "expired refresh token: %s", res.body)
	requireErrorCode(t, res.body, "invalid_auth")
}
