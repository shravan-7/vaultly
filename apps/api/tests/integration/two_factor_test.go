//go:build integration

package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// Two-factor authentication (Slice 4.2, ADR-049).

// totpCode is the authenticator's code for secret at now+offset.
func totpCode(t *testing.T, secret string, offset time.Duration) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now().Add(offset))
	require.NoError(t, err)
	return code
}

func (a *testApp) authed(t *testing.T, token, method, path string, body any) response {
	t.Helper()
	return a.do(t, method, "/api/v1"+path, body, withBearer(token))
}

// enableTOTP sets up and confirms TOTP for p, returning the secret, the
// backup codes and p's fresh access token (turning it on ends every
// session).
func (a *testApp) enableTOTP(t *testing.T, p *person) (secret string, codes []string) {
	t.Helper()
	res := a.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/setup", map[string]string{"password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var setup dto.TOTPSetupResponse
	decodeData(t, res.body, &setup)
	res = a.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/enable", map[string]string{"code": totpCode(t, setup.Secret, 0)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	require.NotNil(t, changed.Session)
	p.token = changed.Session.AccessToken
	return setup.Secret, changed.BackupCodes
}

// passwordStep signs in with the password and returns the challenge.
func (a *testApp) passwordStep(t *testing.T, email string) string {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var ch dto.MFAChallengeResponse
	decodeData(t, res.body, &ch)
	require.True(t, ch.MFARequired)
	require.NotEmpty(t, ch.MFAToken)
	assert.Nil(t, res.refreshCookie(), "no session before the second step")
	return ch.MFAToken
}

// clearLoginFailures resets the account's sign-in lockout count (ADR-027).
func (a *testApp) clearLoginFailures(t *testing.T, email string) {
	t.Helper()
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	require.NoError(t, a.redis.Del(t.Context(), "loginfail:"+hex.EncodeToString(sum[:])).Err())
}

func (a *testApp) secondStep(t *testing.T, token, code string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"mfaToken": token, "code": code})
}

// Setting up asks for the password and isn't on until a code confirms it;
// then sign-in takes a code, a code works once, and so does a backup code.
func TestTwoFactor_SetupAndSignIn(t *testing.T) {
	p := app.newPlainPerson(t)
	oldToken := p.token

	res := app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/setup", map[string]string{"password": "wrong-password-1"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/setup", map[string]string{"password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var setup dto.TOTPSetupResponse
	decodeData(t, res.body, &setup)
	assert.True(t, strings.HasPrefix(setup.URI, "otpauth://totp/Vaultly:"), setup.URI)
	assert.Contains(t, setup.URI, "secret="+setup.Secret)

	// Not on yet: sign-in still issues a session straight away.
	token, _ := app.login(t, p.email, testPassword)
	assert.NotEmpty(t, token)
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/enable", map[string]string{"code": "000000"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	code := totpCode(t, setup.Secret, 0)
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/enable", map[string]string{"code": code})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	require.Len(t, changed.BackupCodes, service.BackupCodeCount)
	require.NotNil(t, changed.Session)
	assert.NotNil(t, res.refreshCookie(), "this client gets a fresh session")
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, oldToken, http.MethodGet, "/users/me", nil).statusCode,
		"every other session ended")
	notice, ok := app.mail.Last(service.AccountEmailTwoFactorEnabled, p.email)
	require.True(t, ok, "the account is told")
	assert.Empty(t, notice.Token)

	var stored string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT totp_secret_enc FROM users WHERE id = $1`, p.id).Scan(&stored))
	assert.NotContains(t, stored, setup.Secret, "the secret is encrypted at rest")

	// The password alone no longer signs in.
	challenge := app.passwordStep(t, p.email)
	res = app.secondStep(t, challenge, code)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the code that turned it on can't be replayed")
	res = app.secondStep(t, challenge, totpCode(t, setup.Secret, 30*time.Second))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var session dto.LoginResponse
	decodeData(t, res.body, &session)
	assert.NotEmpty(t, session.AccessToken)
	assert.NotNil(t, res.refreshCookie())
	res = app.secondStep(t, challenge, totpCode(t, setup.Secret, 30*time.Second))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "a challenge works once")

	// A backup code works once, with any case or dashes.
	backup := changed.BackupCodes[0]
	res = app.secondStep(t, app.passwordStep(t, p.email), strings.ToUpper(strings.ReplaceAll(backup, "-", "")))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.secondStep(t, app.passwordStep(t, p.email), backup)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "a backup code works once")

	res = app.authed(t, session.AccessToken, http.MethodGet, "/auth/2fa", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var status dto.TwoFactorStatusResponse
	decodeData(t, res.body, &status)
	assert.True(t, status.TOTPEnabled)
	assert.Equal(t, service.BackupCodeCount-1, status.BackupCodesLeft)
}

// A challenge takes a handful of codes, then is spent; an unknown one is
// refused.
func TestTwoFactor_ChallengeLimits(t *testing.T) {
	p := app.newPlainPerson(t)
	secret, _ := app.enableTOTP(t, &p)
	challenge := app.passwordStep(t, p.email)
	for i := range service.MFAChallengeAttempts {
		// The account lockout counts these too and would trip first; clear
		// it to test the challenge's own cap.
		app.clearLoginFailures(t, p.email)
		res := app.secondStep(t, challenge, "000000")
		require.Equal(t, http.StatusBadRequest, res.statusCode, "attempt %d: %s", i+1, res.body)
	}
	app.clearLoginFailures(t, p.email)
	res := app.secondStep(t, challenge, totpCode(t, secret, 30*time.Second))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "out of attempts, even with the right code")
	res = app.secondStep(t, "not-a-challenge", totpCode(t, secret, 30*time.Second))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
}

// Regenerating replaces the backup codes; turning it off needs the
// password and a code, ends the sessions, and sign-in is one step again.
func TestTwoFactor_RegenerateAndDisable(t *testing.T) {
	p := app.newPlainPerson(t)
	secret, first := app.enableTOTP(t, &p)

	res := app.authed(t, p.token, http.MethodPost, "/auth/2fa/backup-codes",
		map[string]string{"password": testPassword, "code": "000000"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/backup-codes",
		map[string]string{"password": testPassword, "code": first[0]})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var regen dto.TwoFactorChangedResponse
	decodeData(t, res.body, &regen)
	require.Len(t, regen.BackupCodes, service.BackupCodeCount)
	res = app.secondStep(t, app.passwordStep(t, p.email), first[1])
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the old codes stopped working")

	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/disable",
		map[string]string{"password": "wrong-password-1", "code": totpCode(t, secret, 30*time.Second)})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/disable",
		map[string]string{"password": testPassword, "code": totpCode(t, secret, 30*time.Second)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var off dto.TwoFactorChangedResponse
	decodeData(t, res.body, &off)
	require.NotNil(t, off.Session)
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, p.token, http.MethodGet, "/users/me", nil).statusCode)
	_, ok := app.mail.Last(service.AccountEmailTwoFactorDisabled, p.email)
	assert.True(t, ok)

	token, _ := app.login(t, p.email, testPassword)
	assert.NotEmpty(t, token, "one step again")
	var codes int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM user_backup_codes WHERE user_id = $1`, p.id).Scan(&codes))
	assert.Zero(t, codes)
}

// Wrong codes lock the account like wrong passwords, even across fresh
// challenges: a correct password doesn't clear the count while the second
// step is still owed.
func TestTwoFactor_WrongCodesLockTheAccount(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableTOTP(t, &p)
	locked := false
	for range testLoginMaxAttempts * 2 {
		res := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": p.email, "password": testPassword})
		if res.statusCode == http.StatusUnauthorized {
			requireErrorCode(t, res.body, "account_locked")
			locked = true
			break
		}
		var ch dto.MFAChallengeResponse
		decodeData(t, res.body, &ch)
		res = app.secondStep(t, ch.MFAToken, "000000")
		if res.statusCode == http.StatusUnauthorized {
			requireErrorCode(t, res.body, "account_locked")
			locked = true
			break
		}
	}
	require.True(t, locked, "repeated sign-ins with wrong codes lock the account")
	// Locked means locked: the password doesn't get through either.
	res := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": p.email, "password": testPassword})
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
}

// Turning it off, or making new codes, counts each wrong password-and-code
// attempt too.
func TestTwoFactor_WrongCodesWhenTurningOffAreLimited(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableTOTP(t, &p)
	var last response
	for range testLoginMaxAttempts + 1 {
		last = app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/disable",
			map[string]string{"password": testPassword, "code": "000000"})
		if last.statusCode == http.StatusTooManyRequests {
			break
		}
		require.Equal(t, http.StatusBadRequest, last.statusCode, string(last.body))
	}
	assert.Equal(t, http.StatusTooManyRequests, last.statusCode, "locked after repeated wrong codes: %s", last.body)
}
