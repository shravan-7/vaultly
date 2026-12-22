//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// Slice 12.2: the rules around passkeys that only show when broken.

// changePasswordDuring runs call while a password change holds the account's
// lock, commits the change once call waits for it, and returns its answer.
func (a *testApp) changePasswordDuring(t *testing.T, userID string, call func() response) response {
	t.Helper()
	tx, err := a.pool.Begin(t.Context())
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(t.Context()) }() // a no-op once committed
	_, err = tx.Exec(t.Context(), `UPDATE users SET password_hash = password_hash || 'x' WHERE id = $1`, userID)
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), `UPDATE user_passkeys SET needs_password = true WHERE user_id = $1`, userID)
	require.NoError(t, err)
	done := make(chan response, 1)
	go func() { done <- call() }()
	require.Eventually(t, func() bool {
		var waiting int
		err := a.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE%'`).Scan(&waiting)
		return err == nil && waiting > 0
	}, 10*time.Second, 10*time.Millisecond, "the request waits for the change")
	require.NoError(t, tx.Commit(t.Context()))
	return <-done
}

// What a request read before a password change doesn't survive it, however
// close they come.
func TestPasskeys_PasswordChangesMeanwhile(t *testing.T) {
	t.Run("adding a passkey", func(t *testing.T) {
		p := app.newPlainPerson(t)
		app.reverify(t, p.token)
		d := newPasskeyDevice(t)
		prompt := app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil)
		answer := map[string]any{"token": prompt.Token, "credential": d.create(t, prompt)}
		res := app.changePasswordDuring(t, p.id, func() response {
			return app.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/finish", answer)
		})
		assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
		assert.Nil(t, res.refreshCookie())
		assert.Equal(t, http.StatusBadRequest, app.passkeySignIn(t, d).statusCode, "it wasn't kept")
	})
	t.Run("a second step by code", func(t *testing.T) {
		p := app.newPlainPerson(t)
		_, codes := app.addPasskey(t, &p, passwordProof())
		mfa := app.passwordStep(t, p.email)
		res := app.changePasswordDuring(t, p.id, func() response { return app.secondStep(t, mfa, codes[0]) })
		assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
		var left int
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM user_backup_codes WHERE user_id = $1`, p.id).Scan(&left))
		assert.Equal(t, len(codes), left, "the code isn't spent")
	})
	t.Run("a second step by passkey", func(t *testing.T) {
		p := app.newPlainPerson(t)
		d, _ := app.addPasskey(t, &p, passwordProof())
		mfa := app.passwordStep(t, p.email)
		prompt := app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": mfa})
		answer := map[string]any{"mfaToken": mfa, "token": prompt.Token, "credential": d.get(t, prompt)}
		res := app.changePasswordDuring(t, p.id, func() response {
			return app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/verify", answer)
		})
		assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
		requireErrorCode(t, app.passkeySignIn(t, d).body, "passkey_needs_password")
	})
}

// A sign-in begun with the old password can't have a code emailed (that would
// use up the owner's), nor ask for a passkey.
func TestPasskeys_StaleChallengeAsksForNothing(t *testing.T) {
	p := app.newPlainPerson(t)
	app.enableEmailCodes(t, &p)
	stale := map[string]string{"mfaToken": app.staleChallenge(t, p.email)}
	app.cooldown.Clear()
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, "", http.MethodPost, "/auth/2fa/email/send", stale).statusCode)
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/begin", stale).statusCode)
	fresh := map[string]string{"mfaToken": app.passwordStep(t, p.email)}
	assert.Equal(t, http.StatusAccepted, app.authed(t, "", http.MethodPost, "/auth/2fa/email/send", fresh).statusCode, "the owner isn't made to wait")
}

// A prompt is answered once and for what it asked, also by a passkey that
// keeps no counter.
func TestPasskeys_PromptsAreOneUse(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	d.noCount, d.count = true, 0
	_, err := app.pool.Exec(t.Context(), `UPDATE user_passkeys SET sign_count = 0 WHERE user_id = $1`, p.id)
	require.NoError(t, err)
	prompt := app.passkeyPrompt(t, "", "/auth/passkeys/signin/begin", nil)
	answer := map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)}
	require.Equal(t, http.StatusOK, app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish", answer).statusCode)
	assert.Equal(t, http.StatusBadRequest, app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish", answer).statusCode, "a replay")

	// The second step doesn't need the PIN; confirming does, so one mustn't
	// pass for the other.
	d.noUV = true
	step := app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": app.passwordStep(t, p.email)})
	res := app.authed(t, p.token, http.MethodPost, "/auth/passkeys/confirm/finish", map[string]any{"token": step.Token, "credential": d.get(t, step)})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
}

// Registering needs the re-verification at the end too, a PIN or biometric,
// and room for one more.
func TestPasskeys_RegistrationRefuses(t *testing.T) {
	p := app.newPlainPerson(t)
	finish := func(token string, prompt *passkeyPrompt, d *passkeyDevice) response {
		return app.authed(t, token, http.MethodPost, "/auth/passkeys/register/finish",
			map[string]any{"token": prompt.Token, "credential": d.create(t, prompt)})
	}
	app.reverify(t, p.token)
	other, _ := app.login(t, p.email, testPassword)
	requireErrorCode(t, finish(other, app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil), newPasskeyDevice(t)).body, "reverification_required")

	noUV := newPasskeyDevice(t)
	noUV.noUV = true
	res := finish(p.token, app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil), noUV)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	fill := func(n int) {
		t.Helper()
		_, err := app.pool.Exec(t.Context(), `INSERT INTO user_passkeys (user_id, name, credential_id, public_key, aaguid, backup_eligible, backed_up)
			SELECT $1, 'x', gen_random_uuid()::text::bytea, 'x', 'x', false, false FROM generate_series(1, $2)`, p.id, n)
		require.NoError(t, err)
	}
	fill(19)
	prompt := app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil)
	fill(1)
	assert.Equal(t, http.StatusConflict, finish(p.token, prompt, newPasskeyDevice(t)).statusCode, "the 21st, begun before the 20th")
	assert.Equal(t, http.StatusConflict, app.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/begin", nil).statusCode)
}

// Beside another factor, an owner's only passkey can go, and email codes can
// go beside a passkey; the backup codes stay both times.
func TestPasskeys_OtherFactorsCount(t *testing.T) {
	p := app.newPlainPerson(t)
	app.createWorkspace(t, p.token, "Mine")
	app.enableEmailCodes(t, &p)
	confirm := func() {
		t.Helper()
		code := app.emailCodeFor(t, p.id, p.email, func() response {
			return app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/code", nil)
		})
		app.reverifyWithCode(t, p.token, code)
	}
	backupCodes := func() (n int) {
		t.Helper()
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM user_backup_codes WHERE user_id = $1`, p.id).Scan(&n))
		return n
	}
	add := func() *passkeyDevice {
		t.Helper()
		d := newPasskeyDevice(t)
		prompt := app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil)
		res := app.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/finish", map[string]any{"token": prompt.Token, "credential": d.create(t, prompt)})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		app.adoptSession(t, &p, res)
		return d
	}
	confirm()
	before := backupCodes()
	require.Positive(t, before)
	add()
	confirm()
	res := app.authed(t, p.token, http.MethodDelete, "/auth/passkeys/"+app.passkeys(t, p.token)[0].ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.adoptSession(t, &p, res)
	assert.Equal(t, before, backupCodes())

	confirm()
	d := add()
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/disable", map[string]string{"password": testPassword, "code": app.passkeyCode(t, &p, d)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, before, backupCodes())
}

// Everywhere that says whether an account has a second factor.
func TestPasskeys_ShownAsASecondFactor(t *testing.T) {
	e := newAdminEnv(t)
	p := app.newPlainPerson(t)
	ws := app.createWorkspace(t, p.token, "Mine").ID
	app.addPasskey(t, &p, passwordProof())

	var status struct{ PasskeysEnabled, TOTPEnabled bool }
	decodeData(t, app.authed(t, p.token, http.MethodGet, "/auth/2fa", nil).body, &status)
	assert.True(t, status.PasskeysEnabled)
	assert.False(t, status.TOTPEnabled)

	var ch struct{ Methods []string }
	decodeData(t, app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": p.email, "password": testPassword}).body, &ch)
	assert.Equal(t, []string{"passkey"}, ch.Methods)

	members := app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws+"/members", nil, withBearer(p.token))
	assert.Contains(t, string(members.body), `"twoFactorEnabled":true`)

	var list struct {
		Users []struct {
			Email           string
			PasskeysEnabled bool
		}
	}
	decodeData(t, e.call(t, &e.admin, http.MethodGet, "/users").body, &list)
	found := false
	for _, u := range list.Users {
		if u.Email == p.email {
			found = true
			assert.True(t, u.PasskeysEnabled)
		} else {
			assert.False(t, u.PasskeysEnabled, u.Email)
		}
	}
	assert.True(t, found)

	providers := app.do(t, http.MethodGet, "/api/v1/auth/oauth/providers", nil)
	assert.Contains(t, string(providers.body), `"passkeys":true`)
}

// An account made with Google has no password to confirm with: a passkey's
// code alone makes its new backup codes. One with a password still needs it.
func TestPasskeys_BackupCodesWithoutAPassword(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	renew := func(code string) response {
		return app.authed(t, p.token, http.MethodPost, "/auth/2fa/backup-codes", map[string]string{"code": code})
	}
	res := renew(app.passkeyCode(t, &p, d))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the password is missing: %s", res.body)

	_, err := app.pool.Exec(t.Context(), `UPDATE users SET password_hash = NULL WHERE id = $1`, p.id)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, renew("pk_nonsense").statusCode)
	res = renew(app.passkeyCode(t, &p, d))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// Where single sign-on is required, a held passkey isn't told to use the
// password, which would be refused too.
func TestPasskeys_HeldUnderRequiredSSO(t *testing.T) {
	p := app.newPlainPerson(t)
	d, codes := app.addPasskey(t, &p, passwordProof())
	app.reverifyWithCode(t, p.token, codes[0])
	require.NotContains(t, app.linkOIDC(t, p.token, oidcIdentity(p.email)), "oauth_error")
	app.resetPasswordDirectly(t, p.email)
	requireErrorCode(t, app.passkeySignIn(t, d).body, "passkey_needs_password")
	app.requireSSO(t)
	requireErrorCode(t, app.passkeySignIn(t, d).body, "sso_required")
}

// A held passkey can't confirm it's you: whoever has it and a stolen session
// could add another that isn't held.
func TestPasskeys_HeldDoesntConfirm(t *testing.T) {
	p := app.newPlainPerson(t)
	d, codes := app.addPasskey(t, &p, passwordProof())
	app.resetPasswordDirectly(t, p.email)
	res := app.secondStep(t, app.passwordStep(t, p.email), codes[0])
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var in dto.LoginResponse
	decodeData(t, res.body, &in)
	p.token = in.AccessToken
	confirm := func() response {
		prompt := app.passkeyPrompt(t, p.token, "/auth/passkeys/confirm/begin", nil)
		return app.authed(t, p.token, http.MethodPost, "/auth/passkeys/confirm/finish",
			map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)})
	}
	res = confirm()
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "passkey_needs_password")

	mfa := app.passwordStep(t, p.email)
	prompt := app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": mfa})
	res = app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/verify",
		map[string]any{"mfaToken": mfa, "token": prompt.Token, "credential": d.get(t, prompt)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, http.StatusOK, confirm().statusCode, "after the new password it confirms again")
}
