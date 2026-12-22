//go:build integration

package integration

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// Slice 12.2: passkeys, against a software authenticator that does what a
// browser and a phone do together.

var b64 = base64.RawURLEncoding

// Authenticator data flags (WebAuthn §6.1).
const (
	flagUP = 0x01 // someone was there
	flagUV = 0x04 // they passed a PIN or biometric
	flagAT = 0x40 // it carries a new credential
)

// passkeyDevice is an authenticator with one passkey.
type passkeyDevice struct {
	key        *ecdsa.PrivateKey
	id         []byte
	userHandle []byte
	count      uint32
	origin     string
	noUV       bool // the PIN or biometric is skipped
	noCount    bool // it keeps no use counter, as synced passkeys don't
}

func newPasskeyDevice(t *testing.T) *passkeyDevice {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &passkeyDevice{key: key, id: id, origin: testWebURL}
}

type passkeyPrompt struct {
	Token   string `json:"token"`
	Options struct {
		Challenge string `json:"challenge"`
		RPID      string `json:"rpId"`
		RP        struct {
			ID string `json:"id"`
		} `json:"rp"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		UserVerification       string                `json:"userVerification"`
		AllowCredentials       []struct{ ID string } `json:"allowCredentials"`
		ExcludeCredentials     []struct{ ID string } `json:"excludeCredentials"`
		AuthenticatorSelection struct {
			ResidentKey      string `json:"residentKey"`
			UserVerification string `json:"userVerification"`
		} `json:"authenticatorSelection"`
	} `json:"options"`
}

func (d *passkeyDevice) clientData(t *testing.T, kind, challenge string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": d.origin, "crossOrigin": false})
	require.NoError(t, err)
	return raw
}

func (d *passkeyDevice) authData(rpID string, flags byte) []byte {
	if !d.noUV {
		flags |= flagUV
	}
	hash := sha256.Sum256([]byte(rpID))
	out := append(hash[:], flags|flagUP)
	return binary.BigEndian.AppendUint32(out, d.count)
}

func (d *passkeyDevice) credential(response map[string]any) map[string]any {
	return map[string]any{
		"id": b64.EncodeToString(d.id), "rawId": b64.EncodeToString(d.id), "type": "public-key",
		"clientExtensionResults": map[string]any{}, "response": response,
	}
}

// create answers a registration prompt.
func (d *passkeyDevice) create(t *testing.T, p *passkeyPrompt) map[string]any {
	t.Helper()
	var err error
	d.userHandle, err = b64.DecodeString(p.Options.User.ID)
	require.NoError(t, err)
	pub, err := d.key.PublicKey.Bytes() // 0x04, X, Y
	require.NoError(t, err)
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: pub[1:33], -3: pub[33:]})
	require.NoError(t, err)
	auth := d.authData(p.Options.RP.ID, flagAT)
	auth = append(auth, make([]byte, 16)...)                      // no AAGUID
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(d.id))) //nolint:gosec // 32
	auth = append(append(auth, d.id...), cose...)
	att, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	require.NoError(t, err)
	return d.credential(map[string]any{
		"clientDataJSON": b64.EncodeToString(d.clientData(t, "webauthn.create", p.Options.Challenge)), "attestationObject": b64.EncodeToString(att),
		"transports": []string{"internal"},
	})
}

// get answers a prompt to use the passkey.
func (d *passkeyDevice) get(t *testing.T, p *passkeyPrompt) map[string]any {
	t.Helper()
	if !d.noCount {
		d.count++
	}
	client, auth := d.clientData(t, "webauthn.get", p.Options.Challenge), d.authData(p.Options.RPID, 0)
	clientHash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, auth...), clientHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, d.key, digest[:])
	require.NoError(t, err)
	return d.credential(map[string]any{
		"clientDataJSON": b64.EncodeToString(client), "authenticatorData": b64.EncodeToString(auth),
		"signature": b64.EncodeToString(sig), "userHandle": b64.EncodeToString(d.userHandle),
	})
}

func (a *testApp) passkeyPrompt(t *testing.T, token, path string, body any) *passkeyPrompt {
	t.Helper()
	res := a.authed(t, token, http.MethodPost, path, body)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var p passkeyPrompt
	decodeData(t, res.body, &p)
	require.NotEmpty(t, p.Token)
	return &p
}

// addPasskey re-verifies p with proof and registers a passkey, updating
// p's token (every session ends).
func (a *testApp) addPasskey(t *testing.T, p *person, proof map[string]string) (d *passkeyDevice, codes []string) {
	t.Helper()
	res := a.authed(t, p.token, http.MethodPost, "/auth/reverify", proof)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	d = newPasskeyDevice(t)
	prompt := a.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil)
	res = a.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/finish",
		map[string]any{"token": prompt.Token, "credential": d.create(t, prompt), "name": " My laptop "})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	return d, a.adoptSession(t, p, res)
}

func (a *testApp) adoptSession(t *testing.T, p *person, res response) []string {
	t.Helper()
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	require.NotNil(t, changed.Session)
	p.token = changed.Session.AccessToken
	return changed.BackupCodes
}

func (a *testApp) passkeySignIn(t *testing.T, d *passkeyDevice) response {
	t.Helper()
	prompt := a.passkeyPrompt(t, "", "/auth/passkeys/signin/begin", nil)
	return a.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish", map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)})
}

func (a *testApp) passkeys(t *testing.T, token string) []dto.PasskeyResponse {
	t.Helper()
	res := a.authed(t, token, http.MethodGet, "/auth/passkeys", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.PasskeyListResponse
	decodeData(t, res.body, &out)
	assert.True(t, out.Available)
	return out.Passkeys
}

// passkeyCode confirms it's p with the passkey.
func (a *testApp) passkeyCode(t *testing.T, p *person, d *passkeyDevice) string {
	t.Helper()
	prompt := a.passkeyPrompt(t, p.token, "/auth/passkeys/confirm/begin", nil)
	res := a.authed(t, p.token, http.MethodPost, "/auth/passkeys/confirm/finish", map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.PasskeyConfirmedResponse
	decodeData(t, res.body, &out)
	return out.Code
}

func passwordProof() map[string]string { return map[string]string{"password": testPassword} }

// Adding a passkey needs a recent re-verification; it brings backup codes,
// ends the other sessions, emails the owner, and then signs in by itself.
func TestPasskeys_AddAndSignIn(t *testing.T) {
	p := app.newPlainPerson(t)
	old := p.token
	res := app.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/begin", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "reverification_required")

	d, codes := app.addPasskey(t, &p, passwordProof())
	assert.Len(t, codes, service.BackupCodeCount)
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, old, http.MethodGet, "/users/me", nil).statusCode, "every other session ended")
	_, told := app.mail.Last(service.AccountEmailPasskeyAdded, p.email)
	assert.True(t, told)
	keys := app.passkeys(t, p.token)
	require.Len(t, keys, 1)
	assert.Equal(t, "My laptop", keys[0].Name)
	assert.Nil(t, keys[0].LastUsedAt)

	res = app.passkeySignIn(t, d)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotNil(t, res.refreshCookie())
	var session dto.LoginResponse
	decodeData(t, res.body, &session)
	assert.Equal(t, p.email, session.User.Email)
	assert.True(t, session.User.TwoFactorEnabled)
	assert.NotNil(t, app.passkeys(t, p.token)[0].LastUsedAt)

	// The same authenticator isn't offered twice, nor taken.
	res = app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": app.passkeyCode(t, &p, d)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	prompt := app.passkeyPrompt(t, p.token, "/auth/passkeys/register/begin", nil)
	assert.Len(t, prompt.Options.ExcludeCredentials, 1)
	assert.Equal(t, "required", prompt.Options.AuthenticatorSelection.ResidentKey)
	res = app.authed(t, p.token, http.MethodPost, "/auth/passkeys/register/finish", map[string]any{"token": prompt.Token, "credential": d.create(t, prompt)})
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
}

// What a passkey sign-in refuses.
func TestPasskeys_SignInRefuses(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	refused := func(why string, res response) {
		t.Helper()
		assert.Equal(t, http.StatusBadRequest, res.statusCode, "%s: %s", why, res.body)
		assert.Nil(t, res.refreshCookie(), why)
	}

	other := *d
	other.origin = "http://web.test.evil.example"
	refused("another site", app.passkeySignIn(t, &other))
	other = *d
	other.noUV = true
	refused("no PIN or biometric", app.passkeySignIn(t, &other))
	stranger := newPasskeyDevice(t)
	stranger.userHandle = d.userHandle
	refused("an unknown passkey", app.passkeySignIn(t, stranger))
	stranger.id = d.id
	refused("another key under a known id", app.passkeySignIn(t, stranger))
	stranger.userHandle = make([]byte, 16)
	refused("nobody's handle", app.passkeySignIn(t, stranger))
	stranger.userHandle = []byte("x")
	refused("a malformed handle", app.passkeySignIn(t, stranger))

	// One answer to a prompt.
	prompt := app.passkeyPrompt(t, "", "/auth/passkeys/signin/begin", nil)
	answer := map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)}
	require.Equal(t, http.StatusOK, app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish", answer).statusCode)
	refused("a replay", app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish", answer))
	// An answer to another prompt.
	prompt.Token = app.passkeyPrompt(t, "", "/auth/passkeys/signin/begin", nil).Token
	refused("another prompt's answer", app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish",
		map[string]any{"token": prompt.Token, "credential": d.get(t, prompt)}))
	// A prompt for something else.
	confirm := app.passkeyPrompt(t, p.token, "/auth/passkeys/confirm/begin", nil)
	refused("a confirmation's prompt", app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish",
		map[string]any{"token": confirm.Token, "credential": d.get(t, confirm)}))
	refused("rubbish", app.authed(t, "", http.MethodPost, "/auth/passkeys/signin/finish",
		map[string]any{"token": app.passkeyPrompt(t, "", "/auth/passkeys/signin/begin", nil).Token, "credential": map[string]any{"id": 1}}))

	// A copy of the authenticator, behind the real one's counter.
	copied := *d
	copied.count = 0
	refused("a use counter that went back", app.passkeySignIn(t, &copied))
	require.Equal(t, http.StatusOK, app.passkeySignIn(t, d).statusCode, "the real one still works")
}

// A locked password doesn't lock the passkey out, and using it clears the
// lock; a disabled account stays out.
func TestPasskeys_LockoutAndDisabled(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	wrong := map[string]string{"email": p.email, "password": "wrong-password-1"}
	for range 10 {
		app.do(t, http.MethodPost, "/api/v1/auth/login", wrong)
	}
	right := map[string]string{"email": p.email, "password": testPassword}
	requireErrorCode(t, app.do(t, http.MethodPost, "/api/v1/auth/login", right).body, "account_locked")
	require.Equal(t, http.StatusOK, app.passkeySignIn(t, d).statusCode)
	app.passwordStep(t, p.email)

	_, err := app.pool.Exec(t.Context(), `UPDATE users SET disabled_at = now() WHERE id = $1`, p.id)
	require.NoError(t, err)
	res := app.passkeySignIn(t, d)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "account_disabled")
	assert.Nil(t, res.refreshCookie())
}

// With a passkey the password alone doesn't sign in: a passkey completes it
// (no PIN needed), or a backup code, and only the account's own passkey.
func TestPasskeys_SecondStep(t *testing.T) {
	p, q := app.newPlainPerson(t), app.newPlainPerson(t)
	d, codes := app.addPasskey(t, &p, passwordProof())
	theirs, _ := app.addPasskey(t, &q, passwordProof())

	step := func(d *passkeyDevice, mfa string) response {
		t.Helper()
		prompt := app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": mfa})
		require.Len(t, prompt.Options.AllowCredentials, 1)
		return app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/verify",
			map[string]any{"mfaToken": mfa, "token": prompt.Token, "credential": d.get(t, prompt)})
	}
	mfa := app.passwordStep(t, p.email)
	assert.Equal(t, http.StatusBadRequest, step(theirs, mfa).statusCode, "someone else's passkey")
	d.noUV = true
	res := step(d, mfa)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotNil(t, res.refreshCookie())
	assert.Equal(t, http.StatusUnauthorized, app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/begin", map[string]string{"mfaToken": mfa}).statusCode,
		"a challenge works once")

	require.Equal(t, http.StatusOK, app.secondStep(t, app.passwordStep(t, p.email), codes[0]).statusCode, "a backup code")

	// Five wrong answers end the challenge.
	mfa = app.passwordStep(t, p.email)
	for range 5 {
		app.clearLoginFailures(t, p.email) // the account's own lockout comes sooner
		assert.Equal(t, http.StatusBadRequest, step(theirs, mfa).statusCode)
	}
	app.clearLoginFailures(t, p.email)
	res = app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/verify", map[string]any{"mfaToken": mfa, "token": "x", "credential": map[string]any{}})
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
}

// Someone with the old password may have added a passkey. After a reset it
// doesn't sign in alone until it has followed the new password (ADR-082).
func TestPasskeys_PasswordChangeHoldsThem(t *testing.T) {
	p := app.newPlainPerson(t)
	d, codes := app.addPasskey(t, &p, passwordProof())
	stepWith := func(mfa string, prompt *passkeyPrompt) response {
		return app.authed(t, "", http.MethodPost, "/auth/2fa/passkey/verify",
			map[string]any{"mfaToken": mfa, "token": prompt.Token, "credential": d.get(t, prompt)})
	}
	held := func(why string) {
		t.Helper()
		res := app.passkeySignIn(t, d)
		assert.Equal(t, http.StatusForbidden, res.statusCode, "%s: %s", why, res.body)
		assert.Contains(t, string(res.body), "passkey_needs_password", why)
		assert.Nil(t, res.refreshCookie(), why)
	}
	id := googleIdentity(p.email)
	app.reverifyWithCode(t, p.token, codes[1])
	require.Contains(t, app.linkGoogle(t, p.token, id), "linked")
	// A sign-in the old password began, and its passkey prompt.
	old := app.passwordStep(t, p.email)
	oldPrompt := app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": old})

	app.resetPasswordDirectly(t, p.email)
	held("after a reset")
	res := stepWith(old, oldPrompt)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "a challenge from before the reset: %s", res.body)
	assert.Equal(t, http.StatusUnauthorized, app.secondStep(t, app.staleChallenge(t, p.email), codes[0]).statusCode, "nor with a code")

	res = app.secondStep(t, app.passwordStep(t, p.email), codes[0])
	require.Equal(t, http.StatusOK, res.statusCode, "the code wasn't spent: %s", res.body)
	held("after another second step")

	// Google first: the passkey passes as the second step, but the new
	// password hasn't been typed, so it stays held.
	b := &browser{}
	location := app.googleCallback(t, b, app.startGoogle(t, b), id)
	google := app.complete(t, b, handoff(t, location).Get("code"))
	var ch dto.MFAChallengeResponse
	decodeData(t, google.body, &ch)
	require.True(t, ch.MFARequired, string(google.body))
	viaGoogle := stepWith(ch.MFAToken, app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": ch.MFAToken}))
	require.Equal(t, http.StatusOK, viaGoogle.statusCode, string(viaGoogle.body))
	held("after Google")

	mfa := app.passwordStep(t, p.email)
	res = stepWith(mfa, app.passkeyPrompt(t, "", "/auth/2fa/passkey/begin", map[string]string{"mfaToken": mfa}))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	require.Equal(t, http.StatusOK, app.passkeySignIn(t, d).statusCode, "released by the new password")
}

func (a *testApp) reverifyWithCode(t *testing.T, token, code string) {
	t.Helper()
	res := a.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"code": code})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// staleChallenge is a sign-in begun before the password was reset.
func (a *testApp) staleChallenge(t *testing.T, email string) string {
	t.Helper()
	mfa := a.passwordStep(t, email)
	a.resetPasswordDirectly(t, email)
	return mfa
}

// The code a confirmation gives works once, for its own account, to confirm
// a change; not to sign in.
func TestPasskeys_Confirm(t *testing.T) {
	p, q := app.newPlainPerson(t), app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	other, _ := app.addPasskey(t, &q, passwordProof())
	reverify := func(token, code string) int {
		return app.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"code": code}).statusCode
	}
	code := app.passkeyCode(t, &p, d)
	assert.Equal(t, http.StatusBadRequest, reverify(q.token, code), "another account's")
	assert.Equal(t, http.StatusBadRequest, app.secondStep(t, app.passwordStep(t, p.email), code).statusCode, "signing in")
	assert.Equal(t, http.StatusOK, reverify(p.token, code))
	assert.Equal(t, http.StatusBadRequest, reverify(p.token, code), "twice")

	// It needs the PIN or biometric.
	other.noUV = true
	prompt := app.passkeyPrompt(t, q.token, "/auth/passkeys/confirm/begin", nil)
	res := app.authed(t, q.token, http.MethodPost, "/auth/passkeys/confirm/finish", map[string]any{"token": prompt.Token, "credential": other.get(t, prompt)})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	// With the password, it makes new backup codes.
	res = app.authed(t, p.token, http.MethodPost, "/auth/2fa/backup-codes", map[string]string{"password": testPassword, "code": app.passkeyCode(t, &p, d)})
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// A passkey is the second factor owners and admins must have, and their
// last one can't go; anyone else's can, with the backup codes.
func TestPasskeys_MandatoryTwoFactorAndRemove(t *testing.T) {
	p := app.newPlainPerson(t)
	ws := app.createWorkspace(t, p.token, "Mine").ID
	vaults := func() int {
		return app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(p.token), withWorkspace(ws)).statusCode
	}
	assert.Equal(t, http.StatusForbidden, vaults())
	d, _ := app.addPasskey(t, &p, passwordProof())
	assert.Equal(t, http.StatusOK, vaults(), "a passkey counts")

	remove := func(p *person, d *passkeyDevice, id string) response {
		res := app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": app.passkeyCode(t, p, d)})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		return app.authed(t, p.token, http.MethodDelete, "/auth/passkeys/"+id, nil)
	}
	id := app.passkeys(t, p.token)[0].ID
	res := app.authed(t, p.token, http.MethodDelete, "/auth/passkeys/"+id, nil)
	requireErrorCode(t, res.body, "reverification_required")
	res = remove(&p, d, id)
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	assert.Len(t, app.passkeys(t, p.token), 1, "still there")

	// With a second one, the first can go.
	d2, codes := app.addPasskey(t, &p, map[string]string{"code": app.passkeyCode(t, &p, d)})
	assert.Empty(t, codes, "the backup codes stay as they were")
	res = remove(&p, d2, id)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.adoptSession(t, &p, res)
	assert.Equal(t, http.StatusBadRequest, app.passkeySignIn(t, d).statusCode, "a removed passkey")
	_, told := app.mail.Last(service.AccountEmailPasskeyRemoved, p.email)
	assert.True(t, told)

	// Someone else's isn't there to rename or remove.
	q := app.newPlainPerson(t)
	dq, _ := app.addPasskey(t, &q, passwordProof())
	mine := app.passkeys(t, p.token)[0].ID
	assert.Equal(t, http.StatusNotFound, app.authed(t, q.token, http.MethodPatch, "/auth/passkeys/"+mine, map[string]string{"name": "Mine now"}).statusCode)
	assert.Equal(t, http.StatusNotFound, remove(&q, dq, mine).statusCode)
	theirs := app.passkeys(t, q.token)[0].ID
	assert.Equal(t, http.StatusNoContent, app.authed(t, q.token, http.MethodPatch, "/auth/passkeys/"+theirs, map[string]string{"name": "Phone"}).statusCode)
	assert.Equal(t, http.StatusBadRequest, app.authed(t, q.token, http.MethodPatch, "/auth/passkeys/"+theirs, map[string]string{"name": "  "}).statusCode)
	assert.Equal(t, "Phone", app.passkeys(t, q.token)[0].Name)

	// Not an owner: the last one goes, two-factor with it.
	res = remove(&q, dq, theirs)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.adoptSession(t, &q, res)
	var enabled bool
	var codesLeft int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT passkeys_enabled, (SELECT count(*) FROM user_backup_codes WHERE user_id = users.id) FROM users WHERE id = $1`, q.id).Scan(&enabled, &codesLeft))
	assert.False(t, enabled)
	assert.Zero(t, codesLeft)
	token, _ := app.login(t, q.email, testPassword)
	assert.NotEmpty(t, token, "the password alone signs in again")
}

// With a passkey, an owner's authenticator may be turned off, and the
// backup codes stay.
func TestPasskeys_BesideTheAuthenticator(t *testing.T) {
	p := app.newPlainPerson(t)
	app.createWorkspace(t, p.token, "Mine")
	_, codes := app.enableTOTP(t, &p)
	d, more := app.addPasskey(t, &p, map[string]string{"code": codes[0]})
	assert.Empty(t, more)
	res := app.authed(t, p.token, http.MethodPost, "/auth/2fa/totp/disable", map[string]string{"password": testPassword, "code": app.passkeyCode(t, &p, d)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.adoptSession(t, &p, res)
	assert.Equal(t, http.StatusOK, app.secondStep(t, app.passwordStep(t, p.email), codes[1]).statusCode)
}

// Single sign-on, where required, refuses a passkey like a password; a
// deleted account's passkeys are gone.
func TestPasskeys_SSORequiredAndDeletion(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	res := app.authed(t, p.token, http.MethodPost, "/auth/reverify", map[string]string{"code": app.passkeyCode(t, &p, d)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	loc := app.linkOIDC(t, p.token, oidcIdentity(p.email))
	require.NotContains(t, loc, "oauth_error")
	app.requireSSO(t)
	res = app.passkeySignIn(t, d)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "sso_required")

	require.NoError(t, postgres.NewAccountStore(&database.Pool{Pool: app.pool}).Erase(t.Context(), uuid.MustParse(p.id)))
	var left int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM user_passkeys WHERE user_id = $1`, p.id).Scan(&left))
	assert.Zero(t, left)
	assert.Equal(t, http.StatusBadRequest, app.passkeySignIn(t, d).statusCode)
}

// The operator's reset takes passkeys too: they'd still sign in.
func TestPasskeys_Reset(t *testing.T) {
	p := app.newPlainPerson(t)
	d, _ := app.addPasskey(t, &p, passwordProof())
	var out strings.Builder
	require.NoError(t, operator.ResetTwoFactor(t.Context(), app.twoFactorReset(), p.email, true, strings.NewReader(""), &out))
	assert.Contains(t, out.String(), "passkeys")
	assert.Equal(t, http.StatusBadRequest, app.passkeySignIn(t, d).statusCode)
	token, _ := app.login(t, p.email, testPassword)
	assert.NotEmpty(t, token)
}

// A site reached by IP address has no passkeys: browsers refuse it.
func TestPasskeys_Unavailable(t *testing.T) {
	for _, u := range []string{"http://10.0.0.5:3000", "http://[::1]:3000"} {
		svc, err := service.NewPasskeyService(&service.PasskeyDeps{WebURL: u})
		require.NoError(t, err)
		assert.False(t, svc.Available(), u)
		_, err = svc.BeginSignIn(t.Context())
		assert.ErrorIs(t, err, service.ErrPasskeysUnavailable)
	}
}
