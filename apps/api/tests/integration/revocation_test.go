//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
