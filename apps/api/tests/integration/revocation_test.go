//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// getMe calls the protected GET /users/me with the given access token.
func (a *testApp) getMe(t *testing.T, accessToken string) response {
	t.Helper()
	return a.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(accessToken))
}

// TestLogout_RevokesAccessTokenImmediately is the core #45 guarantee: after
// logout, the access token that was presented stops working at once, even
// though its signature and exp are still valid. Before ADR-024 it kept working
// for up to its 15-minute TTL.
func TestLogout_RevokesAccessTokenImmediately(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	access, _ := app.login(t, email, testPassword)

	res := app.getMe(t, access)
	require.Equalf(t, http.StatusOK, res.statusCode, "precondition: token works before logout: %s", res.body)

	res = app.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(access))
	require.Equalf(t, http.StatusOK, res.statusCode, "logout: %s", res.body)

	res = app.getMe(t, access)
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "a logged-out access token must be rejected: %s", res.body)
	requireErrorCode(t, res.body, "unauthorized")

	// Logout is idempotent: repeating it with the same (now revoked) token is
	// still a success, not an error.
	res = app.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(access))
	assert.Equalf(t, http.StatusOK, res.statusCode, "repeat logout: %s", res.body)
}

// Logout revokes only its own token: the same user's session on another
// device keeps working.
func TestLogout_DoesNotRevokeOtherSessions(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	deviceA, _ := app.login(t, email, testPassword)
	deviceB, _ := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(deviceA))
	require.Equalf(t, http.StatusOK, res.statusCode, "logout A: %s", res.body)

	res = app.getMe(t, deviceA)
	assert.Equalf(t, http.StatusUnauthorized, res.statusCode, "A is logged out: %s", res.body)
	res = app.getMe(t, deviceB)
	assert.Equalf(t, http.StatusOK, res.statusCode, "B must be unaffected by A's logout: %s", res.body)
}

// A password change revokes every access token issued before it, on every
// device, inside the same transaction as the password update (ADR-019 + ADR-024).
func TestPasswordReset_RevokesOutstandingAccessTokens(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	deviceA, _ := app.login(t, email, testPassword)
	deviceB, _ := app.login(t, email, testPassword)

	resetToken := app.requestResetToken(t, email)
	res := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token":    resetToken,
		"password": newPassword,
	})
	require.Equalf(t, http.StatusOK, res.statusCode, "password-reset confirm: %s", res.body)

	for name, token := range map[string]string{"device A": deviceA, "device B": deviceB} {
		res = app.getMe(t, token)
		assert.Equalf(t, http.StatusUnauthorized, res.statusCode,
			"%s: a pre-reset access token must be rejected: %s", name, res.body)
	}
}

// "Sign out everywhere" (ADR-025): one call ends every session the user has on
// every device. Both devices' access tokens stop working immediately, both
// refresh tokens stop rotating, and the caller's cookie is cleared.
func TestLogoutAll_EndsEverySessionOnEveryDevice(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	accessA, refreshA := app.login(t, email, testPassword)
	accessB, refreshB := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/logout-all", nil, withBearer(accessA))
	require.Equalf(t, http.StatusOK, res.statusCode, "logout-all: %s", res.body)
	if c := res.refreshCookie(); assert.NotNil(t, c, "logout-all must clear the refresh cookie") {
		assert.Negative(t, c.MaxAge)
	}

	for name, access := range map[string]string{"device A": accessA, "device B": accessB} {
		res = app.getMe(t, access)
		assert.Equalf(t, http.StatusUnauthorized, res.statusCode, "%s access token: %s", name, res.body)
	}
	for name, refresh := range map[string]string{"device A": refreshA, "device B": refreshB} {
		res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
		assert.Equalf(t, http.StatusUnauthorized, res.statusCode, "%s refresh token: %s", name, res.body)
	}
}

// logout-all sits behind the auth middleware: no (or a revoked) bearer, no call.
func TestLogoutAll_RequiresAuth(t *testing.T) {
	res := app.do(t, http.MethodPost, "/api/v1/auth/logout-all", nil)
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "logout-all without bearer: %s", res.body)
	requireErrorCode(t, res.body, "unauthorized")
}

// Replay detection ends the user's access tokens, not only their refresh
// tokens (ADR-025). A thief holding a stolen refresh token and its access
// token loses both the moment the replay is seen. The access token from the
// legitimate rotation goes too, so the real user signs in again.
func TestRefreshReplay_AlsoRevokesAccessTokens(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	stolenAccess, original := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusOK, res.statusCode, "rotate: %s", res.body)
	var rotated dto.RefreshTokenResponse
	decodeData(t, res.body, &rotated)

	res = app.getMe(t, stolenAccess)
	require.Equalf(t, http.StatusOK, res.statusCode, "precondition: access token live before replay: %s", res.body)

	app.pastReuseGrace(t, original)
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original)) // replay
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "replay: %s", res.body)

	for name, access := range map[string]string{"pre-replay token": stolenAccess, "rotated token": rotated.AccessToken} {
		res = app.getMe(t, access)
		assert.Equalf(t, http.StatusUnauthorized, res.statusCode, "%s must be revoked by replay: %s", name, res.body)
	}
}
