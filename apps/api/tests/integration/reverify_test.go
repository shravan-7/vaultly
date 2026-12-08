//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// Re-verification for sensitive actions (Slice 4.4, ADR-051).

// reverify confirms it's the account's owner on the session token belongs
// to: with the password, or for a person with a second factor, with an
// emailed code.
func (a *testApp) reverify(t *testing.T, token string) {
	t.Helper()
	res := a.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	if res.statusCode == http.StatusBadRequest && strings.Contains(string(res.body), `"field":"code"`) {
		var me dto.UserResponse
		decodeData(t, a.authed(t, token, http.MethodGet, "/users/me", nil).body, &me)
		code := a.emailCodeFor(t, me.ID, me.Email, func() response {
			return a.authed(t, token, http.MethodPost, "/auth/2fa/email/code", nil)
		})
		res = a.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"code": code})
	}
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// expireReverification ends every re-verification mark of userID's
// sessions, as if the window had passed.
func (a *testApp) expireReverification(t *testing.T, userID string) {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), `SELECT DISTINCT family_id::text FROM refresh_tokens WHERE user_id = $1`, userID)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var family string
		require.NoError(t, rows.Scan(&family))
		require.NoError(t, a.redis.Del(t.Context(), "reverify:"+family).Err())
	}
	require.NoError(t, rows.Err())
}

// The sensitive actions answer 403 reverification_required until the
// session re-verifies; then they work, for ten minutes.
func TestReverify_GateAndWindow(t *testing.T) {
	p := app.newPerson(t)
	ws := app.createWorkspace(t, p.token, "Doomed").ID
	gated := func() []response {
		return []response{
			app.do(t, http.MethodGet, "/api/v1/audit-logs/export", nil, withBearer(p.token), withWorkspace(ws)),
			app.do(t, http.MethodGet, "/api/v1/vault-access/export", nil, withBearer(p.token), withWorkspace(ws)),
		}
	}
	for _, res := range gated() {
		assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
		requireErrorCode(t, res.body, "reverification_required")
	}
	res := app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws, nil, withBearer(p.token))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "reverification_required")

	// The owner has a second factor (Slice 4.5), so it takes a code.
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "a code, not the password: %s", res.body)
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": "123456"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	code := app.emailCodeFor(t, p.id, p.email, func() response {
		return app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/code", nil)
	})
	before := time.Now()
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": code})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.ReverifyResponse
	decodeData(t, res.body, &out)
	assert.WithinDuration(t, before.Add(10*time.Minute), out.VerifiedUntil, 5*time.Second)
	for _, res := range gated() {
		assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}

	// The window passes.
	app.expireReverification(t, p.id)
	for _, res := range gated() {
		assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	}
	app.reverify(t, p.token)
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws, nil, withBearer(p.token))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// Re-verifying counts for that session only, and lasts across its token
// refreshes.
func TestReverify_SessionScoped(t *testing.T) {
	p := app.newPerson(t)
	ws := app.createWorkspace(t, p.token, "Acme").ID
	export := func(token string) int {
		return app.do(t, http.MethodGet, "/api/v1/audit-logs/export", nil, withBearer(token), withWorkspace(ws)).statusCode
	}
	laptop, laptopRefresh := app.login(t, p.email, testPassword)
	phone, _ := app.login(t, p.email, testPassword)
	app.reverify(t, laptop)
	assert.Equal(t, http.StatusOK, export(laptop))
	assert.Equal(t, http.StatusForbidden, export(phone), "another session")
	assert.Equal(t, http.StatusForbidden, export(p.token), "another session")

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(laptopRefresh))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var refreshed dto.LoginResponse
	decodeData(t, res.body, &refreshed)
	assert.Equal(t, http.StatusOK, export(refreshed.AccessToken), "the same session, after a refresh")
}

// With two-factor on, re-verifying takes a code (from the app, or a backup
// code), not the password.
func TestReverify_TwoFactorAccountsUseACode(t *testing.T) {
	p := app.newPlainPerson(t)
	secret, backup := app.enableTOTP(t, &p)
	ws := app.createWorkspace(t, p.token, "Acme").ID

	res := app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "Enter a code from your authenticator app")
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": "000000"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": totpCode(t, secret, 30*time.Second)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodGet, "/api/v1/audit-logs/export", nil, withBearer(p.token), withWorkspace(ws))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	app.expireReverification(t, p.id)
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": backup[0]})
	require.Equal(t, http.StatusOK, res.statusCode, "a backup code works too: %s", res.body)
}

// Without a second factor, re-verifying takes the password. (Such a person
// owns no workspace, Slice 4.5; the gate is the same everywhere.)
func TestReverify_PasswordWithoutASecondFactor(t *testing.T) {
	p := app.newPlainPerson(t)
	res := app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"password": "wrong-password-1"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": "123456"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the password, not a code: %s", res.body)
	assert.Contains(t, string(res.body), `"field":"password"`)
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}
