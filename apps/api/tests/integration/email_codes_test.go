//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// Email codes as a second factor (Slice 4.3, ADR-050).

// lastCode is the newest two-factor code emailed to email.
func (a *testApp) lastCode(t *testing.T, email string) string {
	t.Helper()
	m, ok := a.mail.Last(service.AccountEmailTwoFactorCode, email)
	require.True(t, ok, "a code was emailed to %s", email)
	require.Len(t, m.Code, 6)
	return m.Code
}

// enableEmailCodes turns email codes on for p; p.token is refreshed.
func (a *testApp) enableEmailCodes(t *testing.T, p *person) {
	t.Helper()
	a.cooldown.Clear()
	res := a.authed(t, p.token, http.MethodPost, "/auth/2fa/email/setup", map[string]string{"password": testPassword})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	res = a.authed(t, p.token, http.MethodPost, "/auth/2fa/email/enable", map[string]string{"code": a.lastCode(t, p.email)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	require.NotNil(t, changed.Session)
	p.token = changed.Session.AccessToken
}

// emailChallenge signs in with the password and has a code emailed.
func (a *testApp) emailChallenge(t *testing.T, email string) (token, code string) {
	t.Helper()
	token = a.passwordStep(t, email)
	a.cooldown.Clear()
	res := a.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": token})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	return token, a.lastCode(t, email)
}

// Turning email codes on is confirmed by an emailed code; then sign-in
// takes a code sent on request, each code works once, and the challenge
// says which methods the account has.
func TestEmailCodes_EnableAndSignIn(t *testing.T) {
	p := app.newPlainPerson(t)
	res := app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/setup", map[string]string{"password": "wrong-password-1"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	app.cooldown.Clear()
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/setup", map[string]string{"password": testPassword})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/enable", map[string]string{"code": "000000"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "not the code sent")
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/enable", map[string]string{"code": app.lastCode(t, p.email)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	assert.Len(t, changed.BackupCodes, service.BackupCodeCount, "the first second factor brings backup codes")
	require.NotNil(t, changed.Session)

	res = app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": p.email, "password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var ch dto.MFAChallengeResponse
	decodeData(t, res.body, &ch)
	assert.Equal(t, []string{"email"}, ch.Methods)

	token, code := app.emailChallenge(t, p.email)
	assert.Equal(t, http.StatusBadRequest, app.secondStep(t, token, "000000").statusCode)
	res = app.secondStep(t, token, code)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var session dto.LoginResponse
	decodeData(t, res.body, &session)

	token = app.passwordStep(t, p.email)
	assert.Equal(t, http.StatusBadRequest, app.secondStep(t, token, code).statusCode, "a code works once")

	res = app.authed(t, session.AccessToken, http.MethodGet, "/auth/2fa", nil)
	var status dto.TwoFactorStatusResponse
	decodeData(t, res.body, &status)
	assert.True(t, status.EmailEnabled)
	assert.False(t, status.TOTPEnabled)
}

// A new code replaces the last; codes expire; sends are paced.
func TestEmailCodes_ReplacementExpiryAndPacing(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableEmailCodes(t, &p)

	token, first := app.emailChallenge(t, p.email)
	res := app.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": token})
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode, "one a minute: %s", res.body)
	app.cooldown.Clear()
	res = app.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": token})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	second := app.lastCode(t, p.email)
	if first != second {
		assert.Equal(t, http.StatusBadRequest, app.secondStep(t, token, first).statusCode, "replaced")
	}
	// Expire the newest code.
	require.NoError(t, app.redis.PExpire(t.Context(), "mfa:emailcode:signin:"+p.id, time.Millisecond).Err())
	time.Sleep(5 * time.Millisecond)
	app.clearLoginFailures(t, p.email)
	assert.Equal(t, http.StatusBadRequest, app.secondStep(t, token, second).statusCode, "expired")

	// The hourly budget: five sends (two used above), then no more.
	app.clearLoginFailures(t, p.email)
	token = app.passwordStep(t, p.email)
	var last response
	for range service.EmailCodeSendsPerHour {
		app.cooldown.Clear()
		last = app.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": token})
		if last.statusCode == http.StatusTooManyRequests {
			break
		}
	}
	assert.Equal(t, http.StatusTooManyRequests, last.statusCode, string(last.body))
}

// Five wrong email codes lock email codes for 15 minutes; then even the
// right one is refused, with a clear message.
func TestEmailCodes_Lockout(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableEmailCodes(t, &p)
	var last response
	for range service.EmailCodeMaxFailures {
		// The sign-in lockout counts these too and would trip first; clear
		// it to test email codes' own lock.
		app.clearLoginFailures(t, p.email)
		token := app.passwordStep(t, p.email)
		last = app.secondStep(t, token, "000000")
	}
	assert.Equal(t, http.StatusTooManyRequests, last.statusCode, string(last.body))
	assert.Contains(t, string(last.body), "Too many wrong codes. Try again in 15 minutes.")

	app.clearLoginFailures(t, p.email)
	token, code := app.emailChallenge(t, p.email)
	res := app.secondStep(t, token, code)
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode, "locked: %s", res.body)
}

// Turning email codes off takes the password and a code (here an emailed
// confirmation code); the backup codes go only with the last factor.
func TestEmailCodes_DisableAlongsideTOTP(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableEmailCodes(t, &p)
	secret, extra := app.enableTOTP(t, &p)
	assert.Empty(t, extra, "the existing backup codes stay")

	res := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": p.email, "password": testPassword})
	var ch dto.MFAChallengeResponse
	decodeData(t, res.body, &ch)
	assert.Equal(t, []string{"totp", "email"}, ch.Methods)
	res = app.secondStep(t, ch.MFAToken, totpCode(t, secret, 30*time.Second))
	require.Equal(t, http.StatusOK, res.statusCode, "either method works: %s", res.body)

	app.cooldown.Clear()
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/code", nil)
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/disable",
		map[string]string{"password": testPassword, "code": app.lastCode(t, p.email)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var off dto.TwoFactorChangedResponse
	decodeData(t, res.body, &off)
	require.NotNil(t, off.Session)

	var codes int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM user_backup_codes WHERE user_id = $1`, p.id).Scan(&codes))
	assert.Equal(t, service.BackupCodeCount, codes, "TOTP is still on, so the backup codes stay")
	res = app.authed(t, off.Session.AccessToken, http.MethodGet, "/auth/2fa", nil)
	var status dto.TwoFactorStatusResponse
	decodeData(t, res.body, &status)
	assert.False(t, status.EmailEnabled)
	assert.True(t, status.TOTPEnabled)
}
