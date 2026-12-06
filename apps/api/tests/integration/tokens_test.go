//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// TestPasswordReset_FullFlow drives the entire password-reset round-trip over
// HTTP — request (capturing the emailed token), confirm, then verify the
// password actually changed, the owner was told, and the single-use token
// cannot be replayed.
func TestPasswordReset_FullFlow(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	app.login(t, email, testPassword) // prove the starting password works

	resetToken := app.requestResetToken(t, email)

	since := app.mailCount()
	res := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token":    resetToken,
		"password": newPassword,
	})
	require.Equalf(t, http.StatusOK, res.statusCode, "password-reset confirm: %s", res.body)

	// The owner is told (Slice 2.2), and the notice carries no token.
	notices := app.mail.Sent()[since:]
	require.Len(t, notices, 1)
	require.Equal(t, service.AccountEmailPasswordChanged, notices[0].Kind)
	require.Equal(t, email, notices[0].To)
	require.Empty(t, notices[0].Token)

	// The old password no longer authenticates.
	res = app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": testPassword,
	})
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "old password should fail: %s", res.body)

	// The new password does — proving the persisted hash actually changed.
	app.login(t, email, newPassword)

	// The reset token is single-use: a second confirm with it is rejected.
	res = app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token":    resetToken,
		"password": newPassword,
	})
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "reset token must be single-use: %s", res.body)
}

// TestEmailVerification_FullFlow drives the email-verification round-trip:
// register (unverified) → request → verify → confirm the email is now verified
// both on the wire and in the database, and that the token is single-use.
func TestEmailVerification_FullFlow(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	accessToken, _ := app.login(t, email, testPassword)

	// Before verification, /users/me reports unverified.
	res := app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(accessToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "/users/me (pre-verify): %s", res.body)
	var pre dto.UserResponse
	decodeData(t, res.body, &pre)
	require.False(t, pre.EmailVerified, "a new user must start unverified")

	verifyToken := app.requestVerifyToken(t, email)

	res = app.do(t, http.MethodPost, "/api/v1/auth/verify-email", map[string]string{"token": verifyToken})
	require.Equalf(t, http.StatusOK, res.statusCode, "verify-email: %s", res.body)

	// /users/me now reports verified.
	res = app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(accessToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "/users/me (post-verify): %s", res.body)
	var post dto.UserResponse
	decodeData(t, res.body, &post)
	assert.True(t, post.EmailVerified, "email must be verified after the flow")

	// The database column flipped too — not just the derived response field.
	row, err := app.db.GetUserByEmail(t.Context(), email)
	require.NoError(t, err)
	assert.True(t, row.EmailVerifiedAt.Valid, "email_verified_at must be set in the database")

	// The verification token is single-use: a second verify is rejected.
	res = app.do(t, http.MethodPost, "/api/v1/auth/verify-email", map[string]string{"token": verifyToken})
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "verify token must be single-use: %s", res.body)
}
