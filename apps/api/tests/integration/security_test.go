//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRefresh_Replay_TriggersMassRevocation is the SECURITY.md reuse invariant
// the unit tests cannot prove (they defer it to a real database): submitting an
// already-rotated (revoked) refresh token signals theft, so EVERY refresh token
// for that user — including ones that were never touched — must be revoked. The
// "B" token below is never rotated, yet the replay of "A" must kill it.
func TestRefresh_Replay_TriggersMassRevocation(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, refreshA := app.login(t, email, testPassword)
	_, refreshB := app.login(t, email, testPassword) // a second live token

	// Rotate A — it is now revoked and replaced by a fresh token.
	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshA))
	require.Equalf(t, http.StatusOK, res.statusCode, "rotate A: %s", res.body)

	// Replay A — a reused (revoked) token signals theft → mass-revocation.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshA))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "replay A should be rejected: %s", res.body)

	// Mass-revocation killed B even though B was never rotated: this is the
	// sharp assertion that only a real, shared database can prove.
	assert.True(t, app.refreshRow(t, refreshB).RevokedAt.Valid,
		"replay must mass-revoke ALL of the user's refresh tokens, including unused ones")

	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshB))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "B must be dead after mass-revocation: %s", res.body)
}

// TestPasswordReset_InvalidatesSessions proves the transactional reset cascade
// (ADR-019) runs end-to-end through HTTP: confirming a reset revokes every
// active session. A session refresh token issued before the reset must be
// revoked in the database and refused on the next refresh.
func TestPasswordReset_InvalidatesSessions(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, refreshSession := app.login(t, email, testPassword)

	resetToken := app.requestResetToken(t, email)

	res := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token":    resetToken,
		"password": newPassword,
	})
	require.Equalf(t, http.StatusOK, res.statusCode, "password-reset confirm: %s", res.body)

	assert.True(t, app.refreshRow(t, refreshSession).RevokedAt.Valid,
		"password reset must revoke all active sessions")

	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshSession))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode,
		"the pre-reset session must no longer refresh: %s", res.body)
}
