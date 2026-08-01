//go:build integration

package integration

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
)

// TestHealthz asserts the liveness probe stays dependency-free: it returns 200
// with the ok status without touching the datastore.
func TestHealthz(t *testing.T) {
	res := app.do(t, http.MethodGet, "/healthz", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	var out struct {
		Status string `json:"status"`
	}
	decodeData(t, res.body, &out)
	assert.Equal(t, "ok", out.Status)
}

// TestReadyz asserts the readiness probe pings the migrated testcontainer and
// reports ready — proving the wired pool can reach the database.
func TestReadyz(t *testing.T) {
	res := app.do(t, http.MethodGet, "/readyz", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	var out struct {
		Status string `json:"status"`
	}
	decodeData(t, res.body, &out)
	assert.Equal(t, "ready", out.Status)
}

// TestRegister_CreatesUser drives the real register endpoint and checks the
// 201 body: a user with the submitted email/name and emailVerified=false (the
// column is null until the verification flow runs).
func TestRegister_CreatesUser(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	user := app.register(t, email)

	assert.NotEmpty(t, user.ID)
	assert.Equal(t, email, user.Email)
	assert.Equal(t, testFullName, user.FullName)
	assert.False(t, user.EmailVerified, "a freshly registered user must be unverified")
}

// TestRegister_DuplicateEmail_Conflict asserts the unique-email constraint
// surfaces as the canonical 409 conflict rather than a 500.
func TestRegister_DuplicateEmail_Conflict(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email) // seed

	res := app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    email,
		"password": testPassword,
		"fullName": testFullName,
	})
	require.Equalf(t, http.StatusConflict, res.statusCode, "duplicate register: %s", res.body)
	requireErrorCode(t, res.body, "conflict")
}

// TestLogin_WrongPassword_Unauthorized asserts invalid credentials map to 401
// (invalid_auth), not a leaky "user not found".
func TestLogin_WrongPassword_Unauthorized(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	res := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": "wrong-password",
	})
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "wrong password: %s", res.body)
	requireErrorCode(t, res.body, "invalid_auth")
}

// TestLogin_Success_ReturnsTokenAndCookie asserts the happy path: an access
// token in the body and the HttpOnly refresh token set via Set-Cookie.
func TestLogin_Success_ReturnsTokenAndCookie(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	accessToken, refreshToken := app.login(t, email, testPassword)

	assert.NotEmpty(t, accessToken, "login must return an access token")
	assert.Len(t, refreshToken, 64, "refresh token is 32 bytes hex-encoded")
}

// TestUsersMe_WithBearer_ReturnsUser asserts the protected route honors a valid
// access token issued by the real login flow.
func TestUsersMe_WithBearer_ReturnsUser(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	accessToken, _ := app.login(t, email, testPassword)

	res := app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(accessToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "/users/me: %s", res.body)
	var user dto.UserResponse
	decodeData(t, res.body, &user)
	assert.Equal(t, email, user.Email)
}

// TestUsersMe_RequiresBearer asserts the auth middleware rejects a missing or
// malformed bearer with 401 — no handler is reached.
func TestUsersMe_RequiresBearer(t *testing.T) {
	t.Run("missing bearer", func(t *testing.T) {
		res := app.do(t, http.MethodGet, "/api/v1/users/me", nil)
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "no bearer: %s", res.body)
		requireErrorCode(t, res.body, "unauthorized")
	})
	t.Run("garbage bearer", func(t *testing.T) {
		res := app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer("not-a-real-token"))
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "garbage bearer: %s", res.body)
		requireErrorCode(t, res.body, "unauthorized")
	})
}

// TestRefresh_MissingOrUnknownCookie_Unauthorized covers the two cookie branches
// the rotation happy path never hits: no cookie at all (the handler rejects
// before the service is reached) and a well-formed cookie whose token was never
// issued (the service hashes it, finds no row, returns ErrInvalidRefreshToken).
// Both must surface as 401 invalid_auth — never a 500, and never mass-revocation
// (that path is reserved for a *revoked* token, i.e. proven theft).
func TestRefresh_MissingOrUnknownCookie_Unauthorized(t *testing.T) {
	app.resetTables(t)

	t.Run("missing cookie", func(t *testing.T) {
		res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil)
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "missing cookie: %s", res.body)
		requireErrorCode(t, res.body, "invalid_auth")
	})

	t.Run("unknown cookie", func(t *testing.T) {
		// A syntactically valid 64-hex-char token that no row hashes to. Using a
		// random value (not a constant) keeps it from coincidentally matching a
		// real hash; 32 bytes hex-encoded is the shape the service expects.
		unknown := make([]byte, 32)
		_, err := rand.Read(unknown)
		require.NoError(t, err)
		cookieVal := hex.EncodeToString(unknown)

		res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(cookieVal))
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "unknown cookie: %s", res.body)
		requireErrorCode(t, res.body, "invalid_auth")
	})
}

// TestRefresh_RotatesTokenAndRevokesOld asserts the rotation contract: a
// successful refresh returns a new access token, rotates the refresh cookie,
// and revokes the consumed (old) refresh token in the database — so it cannot
// be reused.
func TestRefresh_RotatesTokenAndRevokesOld(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	accessBefore, refreshBefore := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshBefore))
	require.Equalf(t, http.StatusOK, res.statusCode, "refresh: %s", res.body)
	var out dto.RefreshTokenResponse
	decodeData(t, res.body, &out)
	assert.NotEmpty(t, out.AccessToken, "refresh must return a new access token")
	assert.NotEqual(t, accessBefore, out.AccessToken, "access token must change on refresh")

	var rotated string
	if c := res.cookie(cookie.RefreshCookieName); c != nil {
		rotated = c.Value
	}
	require.NotEmpty(t, rotated, "refresh must rotate the refresh cookie")
	assert.NotEqual(t, refreshBefore, rotated, "the refresh token value must change on rotation")

	// The consumed token is revoked in the database.
	assert.True(t, app.refreshRow(t, refreshBefore).RevokedAt.Valid,
		"the old refresh token must be revoked after a successful rotation")
}

// TestLogout_RevokesRefreshAndClearsCookie asserts logout revokes the refresh
// token bound to the access token (DB), clears the cookie, and ends the session
// — a subsequent refresh with that token fails.
func TestLogout_RevokesRefreshAndClearsCookie(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	accessToken, refreshToken := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/logout", nil,
		withBearer(accessToken), withRefreshCookie(refreshToken))
	require.Equalf(t, http.StatusOK, res.statusCode, "logout: %s", res.body)

	cleared := false
	if c := res.cookie(cookie.RefreshCookieName); c != nil && c.MaxAge < 0 {
		cleared = true
	}
	assert.True(t, cleared, "logout must clear the refresh cookie")

	assert.True(t, app.refreshRow(t, refreshToken).RevokedAt.Valid,
		"logout must revoke the refresh token in the database")

	// The revoked refresh token can no longer mint new tokens.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshToken))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "refresh after logout: %s", res.body)
}
