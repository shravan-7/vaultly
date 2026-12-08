//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/testutil/fakeoidc"
)

// Sign in with Google (Slice 4.6, ADR-053), against the fake provider.

// browser is one browser's side of a Google sign-in: the binding cookie the
// API set when a flow started.
type browser struct {
	binding string
}

// withBinding sends the browser's binding cookie.
func withBinding(b *browser) requestOpt {
	return func(r *http.Request) {
		if b.binding != "" {
			r.AddCookie(&http.Cookie{Name: cookie.OAuthBindingCookieName, Value: b.binding}) //nolint:gosec // test-only cookie over loopback
		}
	}
}

// navigate follows one step of a browser navigation to the API (a path, or
// a URL on the registered callback host) and returns where it redirects.
func (a *testApp) navigate(t *testing.T, b *browser, target string) string {
	t.Helper()
	path := strings.TrimPrefix(target, "http://api.test")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.server.URL+path, http.NoBody)
	require.NoError(t, err)
	withBinding(b)(req)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusFound, resp.StatusCode, "GET %s", path)
	for _, c := range resp.Cookies() {
		if c.Name == cookie.OAuthBindingCookieName {
			assert.True(t, c.HttpOnly, "the binding cookie is HttpOnly")
			assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
			b.binding = c.Value
		}
	}
	return resp.Header.Get("Location")
}

// startGoogle starts a sign-in and returns the provider's authorization URL.
func (a *testApp) startGoogle(t *testing.T, b *browser) string {
	t.Helper()
	authURL := a.navigate(t, b, "/api/v1/auth/oauth/google")
	require.True(t, strings.HasPrefix(authURL, a.googleSrv.URL+"/authorize?"), "redirects to the provider: %s", authURL)
	return authURL
}

// googleCallback approves id at the provider and returns where the
// callback sends the browser.
func (a *testApp) googleCallback(t *testing.T, b *browser, authURL string, id fakeoidc.Identity) string {
	t.Helper()
	callback, err := a.google.Approve(authURL, id)
	require.NoError(t, err)
	return a.navigate(t, b, callback)
}

// handoff reads the hand-off code from where a successful sign-in lands.
func handoff(t *testing.T, location string) url.Values {
	t.Helper()
	prefix := testWebURL + "/oauth/google#"
	require.True(t, strings.HasPrefix(location, prefix), "lands on the completion page: %s", location)
	fragment, err := url.ParseQuery(strings.TrimPrefix(location, prefix))
	require.NoError(t, err)
	require.NotEmpty(t, fragment.Get("code"))
	return fragment
}

// complete redeems a hand-off code.
func (a *testApp) complete(t *testing.T, b *browser, code string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/auth/oauth/complete", map[string]string{"code": code}, withBinding(b))
}

// signInWithGoogle runs the whole sign-in for id and returns the session.
func (a *testApp) signInWithGoogle(t *testing.T, id fakeoidc.Identity) (session dto.LoginResponse, refreshToken string) {
	t.Helper()
	b := &browser{}
	location := a.googleCallback(t, b, a.startGoogle(t, b), id)
	res := a.complete(t, b, handoff(t, location).Get("code"))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.LoginResponse
	decodeData(t, res.body, &out)
	require.NotEmpty(t, out.AccessToken)
	c := res.refreshCookie()
	require.NotNil(t, c, "signing in sets the refresh cookie")
	return out, c.Value
}

// requireOAuthError checks the browser landed on page with the error code
// (from a Google flow).
func requireOAuthError(t *testing.T, location, page, code string) {
	t.Helper()
	requireProviderError(t, location, page, code, "google")
}

// requireProviderError checks the browser landed on page with the error
// code and the provider.
func requireProviderError(t *testing.T, location, page, code, provider string) {
	t.Helper()
	assert.Equal(t, testWebURL+page+"?oauth_error="+code+"&provider="+provider, location)
}

func googleIdentity(email string) fakeoidc.Identity {
	return fakeoidc.Identity{Email: email, Name: "Google User", EmailVerified: true}
}

// A new verified Google email signs up: a verified account with no
// password. The same identity then signs back in to it.
func TestGoogle_SignUpThenSignIn(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()

	b := &browser{}
	authURL := app.startGoogle(t, b)
	q, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, "S256", q.Query().Get("code_challenge_method"), "PKCE")
	assert.NotEmpty(t, q.Query().Get("nonce"))
	assert.Equal(t, testGoogleRedirectURL, q.Query().Get("redirect_uri"))

	fragment := handoff(t, app.googleCallback(t, b, authURL, googleIdentity(email)))
	res := app.complete(t, b, fragment.Get("code"))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var first dto.LoginResponse
	decodeData(t, res.body, &first)
	assert.Equal(t, email, first.User.Email)
	assert.Equal(t, "Google User", first.User.FullName)
	assert.True(t, first.User.EmailVerified, "Google vouched for the email")
	assert.False(t, first.User.HasPassword)

	me := app.authed(t, first.AccessToken, http.MethodGet, "/users/me", nil)
	require.Equal(t, http.StatusOK, me.statusCode)

	again, _ := app.signInWithGoogle(t, googleIdentity(email))
	assert.Equal(t, first.User.ID, again.User.ID, "the linked identity signs back in")

	methods := app.authed(t, again.AccessToken, http.MethodGet, "/auth/oauth/accounts", nil)
	require.Equal(t, http.StatusOK, methods.statusCode, string(methods.body))
	var listed dto.SignInMethodsResponse
	decodeData(t, methods.body, &listed)
	assert.False(t, listed.HasPassword)
	require.Len(t, listed.Accounts, 1)
	assert.Equal(t, "google", listed.Accounts[0].Provider)
	assert.Equal(t, email, listed.Accounts[0].Email)

	// A password sign-in for it fails like a wrong password.
	login := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
	assert.Equal(t, http.StatusUnauthorized, login.statusCode)
}

// The next path rides along in the fragment, and only a same-site path.
func TestGoogle_NextPath(t *testing.T) {
	app.resetTables(t)
	b := &browser{}
	authURL := app.navigate(t, b, "/api/v1/auth/oauth/google?next="+url.QueryEscape("/invite?token=abc"))
	fragment := handoff(t, app.googleCallback(t, b, authURL, googleIdentity(uniqueEmail())))
	assert.Equal(t, "/invite?token=abc", fragment.Get("next"))

	b = &browser{}
	authURL = app.navigate(t, b, "/api/v1/auth/oauth/google?next="+url.QueryEscape("//evil.example/x"))
	fragment = handoff(t, app.googleCallback(t, b, authURL, googleIdentity(uniqueEmail())))
	assert.Empty(t, fragment.Get("next"))
}

// An existing account isn't linked by email alone.
func TestGoogle_ExistingEmailIsNotLinked(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)

	b := &browser{}
	location := app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(p.email))
	requireOAuthError(t, location, "/signin", "account_exists")

	var links int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM oauth_accounts`).Scan(&links))
	assert.Zero(t, links)
}

func TestGoogle_UnverifiedEmailRefused(t *testing.T) {
	app.resetTables(t)
	b := &browser{}
	id := googleIdentity(uniqueEmail())
	id.EmailVerified = false
	requireOAuthError(t, app.googleCallback(t, b, app.startGoogle(t, b), id), "/signin", "email_unverified")
}

func TestGoogle_Canceled(t *testing.T) {
	b := &browser{}
	callback, err := app.google.Deny(app.startGoogle(t, b))
	require.NoError(t, err)
	requireOAuthError(t, app.navigate(t, b, callback), "/signin", "canceled")
}

// The state works once, only in the browser that started the flow, and
// the hand-off likewise.
func TestGoogle_StateAndHandoffAreSingleUseAndBound(t *testing.T) {
	app.resetTables(t)

	// Another browser can't use the callback.
	b := &browser{}
	callback, err := app.google.Approve(app.startGoogle(t, b), googleIdentity(uniqueEmail()))
	require.NoError(t, err)
	requireOAuthError(t, app.navigate(t, &browser{binding: strings.Repeat("A", 43)}, callback), "/signin", "expired")
	// ...and its attempt spent the state.
	requireOAuthError(t, app.navigate(t, b, callback), "/signin", "expired")

	// A callback can't be replayed.
	b = &browser{}
	callback, err = app.google.Approve(app.startGoogle(t, b), googleIdentity(uniqueEmail()))
	require.NoError(t, err)
	code := handoff(t, app.navigate(t, b, callback)).Get("code")
	requireOAuthError(t, app.navigate(t, b, callback), "/signin", "expired")

	// The hand-off needs this browser, and works once.
	other := app.complete(t, &browser{binding: strings.Repeat("B", 43)}, code)
	requireErrorCode(t, other.body, "oauth_flow_invalid")
	b = &browser{}
	code = handoff(t, app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(uniqueEmail()))).Get("code")
	require.Equal(t, http.StatusOK, app.complete(t, b, code).statusCode)
	again := app.complete(t, b, code)
	assert.Equal(t, http.StatusBadRequest, again.statusCode)
	requireErrorCode(t, again.body, "oauth_flow_invalid")

	// A made-up state does nothing.
	requireOAuthError(t, app.navigate(t, b, "/api/v1/auth/oauth/google/callback?state=nope&code=x"), "/signin", "expired")
	// Nor does an unknown provider, whose name isn't echoed back.
	assert.Equal(t, testWebURL+"/signin?oauth_error=unavailable", app.navigate(t, b, "/api/v1/auth/oauth/myspace"))
}

// An ID token that doesn't check out is refused: wrong audience, expired,
// another issuer, or another flow's nonce.
func TestGoogle_IDTokenChecks(t *testing.T) {
	app.resetTables(t)
	t.Cleanup(func() { app.google.Tamper(nil) })
	cases := map[string]func(jwt.MapClaims){
		"audience":   func(c jwt.MapClaims) { c["aud"] = "someone-else" },
		"expired":    func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"issuer":     func(c jwt.MapClaims) { c["iss"] = "https://evil.example" },
		"nonce":      func(c jwt.MapClaims) { c["nonce"] = "another-flow" },
		"no nonce":   func(c jwt.MapClaims) { delete(c, "nonce") },
		"no subject": func(c jwt.MapClaims) { delete(c, "sub") },
	}
	for name, tamper := range cases {
		t.Run(name, func(t *testing.T) {
			app.google.Tamper(tamper)
			b := &browser{}
			requireOAuthError(t, app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(uniqueEmail())), "/signin", "failed")
		})
	}
	app.google.Tamper(nil)
	var users int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM users`).Scan(&users))
	assert.Zero(t, users, "no account was made")
}

// Two-factor still applies after Google: the hand-off answers with a
// challenge, as a password would.
func TestGoogle_TwoFactorStillApplies(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t) // email codes on
	app.reverify(t, p.token)
	app.linkGoogle(t, p.token, googleIdentity(p.email))

	b := &browser{}
	code := handoff(t, app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(p.email))).Get("code")
	res := app.complete(t, b, code)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Nil(t, res.refreshCookie(), "no session before the second step")
	var ch dto.MFAChallengeResponse
	decodeData(t, res.body, &ch)
	require.True(t, ch.MFARequired)
	assert.Equal(t, []string{"email"}, ch.Methods)

	emailCode := app.emailCodeFor(t, p.id, p.email, func() response {
		return app.do(t, http.MethodPost, "/api/v1/auth/2fa/email/send", map[string]string{"mfaToken": ch.MFAToken})
	})
	done := app.secondStep(t, ch.MFAToken, emailCode)
	require.Equal(t, http.StatusOK, done.statusCode, string(done.body))
	var out dto.LoginResponse
	decodeData(t, done.body, &out)
	assert.Equal(t, p.id, out.User.ID)
}

// linkGoogle links id to the signed-in account (already re-verified).
func (a *testApp) linkGoogle(t *testing.T, token string, id fakeoidc.Identity) string {
	t.Helper()
	b := &browser{}
	res := a.authed(t, token, http.MethodPost, "/auth/oauth/google/link", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	for _, c := range res.cookies {
		if c.Name == cookie.OAuthBindingCookieName {
			b.binding = c.Value
		}
	}
	require.NotEmpty(t, b.binding, "linking sets the binding cookie")
	var link dto.OAuthLinkResponse
	decodeData(t, res.body, &link)
	return a.googleCallback(t, b, link.URL, id)
}

// Linking and unlinking need re-verification, tell the owner, and leave
// the account with a way in.
func TestGoogle_LinkAndUnlink(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	googleEmail := uniqueEmail() // a Google account under another address

	gated := app.authed(t, p.token, http.MethodPost, "/auth/oauth/google/link", nil)
	assert.Equal(t, http.StatusForbidden, gated.statusCode)
	requireErrorCode(t, gated.body, "reverification_required")

	app.reverify(t, p.token)
	before := app.mailCount()
	assert.Equal(t, testWebURL+"/settings/security?linked=google", app.linkGoogle(t, p.token, googleIdentity(googleEmail)))
	_, notified := app.mail.Last(service.AccountEmailGoogleLinked, p.email)
	assert.True(t, notified, "the owner is told")
	assert.Greater(t, app.mailCount(), before)

	// Linking twice is refused, before and after the provider.
	again := app.authed(t, p.token, http.MethodPost, "/auth/oauth/google/link", nil)
	assert.Equal(t, http.StatusConflict, again.statusCode)

	signedIn, _ := app.signInWithGoogle(t, googleIdentity(googleEmail))
	assert.Equal(t, p.id, signedIn.User.ID, "Google signs in to the linked account")
	assert.True(t, signedIn.User.HasPassword)

	unlink := app.authed(t, p.token, http.MethodDelete, "/auth/oauth/google", nil)
	require.Equal(t, http.StatusOK, unlink.statusCode, string(unlink.body))
	_, notified = app.mail.Last(service.AccountEmailGoogleUnlinked, p.email)
	assert.True(t, notified)
	missing := app.authed(t, p.token, http.MethodDelete, "/auth/oauth/google", nil)
	assert.Equal(t, http.StatusNotFound, missing.statusCode)

	// Unlinking also needs re-verification.
	app.expireReverification(t, p.id)
	gated = app.authed(t, p.token, http.MethodDelete, "/auth/oauth/google", nil)
	requireErrorCode(t, gated.body, "reverification_required")
}

// An identity linked to one account can't be linked to another.
func TestGoogle_IdentityTaken(t *testing.T) {
	app.resetTables(t)
	owner, other := app.newPlainPerson(t), app.newPlainPerson(t)
	shared := googleIdentity(uniqueEmail())
	app.reverify(t, owner.token)
	app.linkGoogle(t, owner.token, shared)

	app.reverify(t, other.token)
	requireOAuthError(t, app.linkGoogle(t, other.token, shared), "/settings/security", "identity_taken")
}

// An account made with Google has no password: it can't re-verify with
// one, set up a second factor, or unlink its only way in.
func TestGoogle_PasswordlessAccount(t *testing.T) {
	app.resetTables(t)
	session, refresh := app.signInWithGoogle(t, googleIdentity(uniqueEmail()))
	token := session.AccessToken

	// Re-verifying asks for an emailed code, not a password (ADR-054).
	res := app.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), `"field":"code"`)

	res = app.authed(t, token, http.MethodPost, "/auth/2fa/totp/setup", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusConflict, res.statusCode)
	requireErrorCode(t, res.body, "password_not_set")

	// Past the re-verification gate (marked directly), unlinking is still
	// refused: it would leave no way in.
	row := app.refreshRow(t, refresh)
	require.NoError(t, app.redis.Set(t.Context(), "reverify:"+row.FamilyID.String(), 1, time.Minute).Err())
	res = app.authed(t, token, http.MethodDelete, "/auth/oauth/google", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode)
	requireErrorCode(t, res.body, "last_sign_in_method")

	// Once it has a password (by the reset link), it can unlink.
	app.resetPasswordDirectly(t, session.User.Email)
	session2, _ := app.signInWithGoogle(t, googleIdentity(session.User.Email))
	app.reverify(t, session2.AccessToken)
	res = app.authed(t, session2.AccessToken, http.MethodDelete, "/auth/oauth/google", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// resetPasswordDirectly sets testPassword through the emailed reset link,
// the way an account made with Google sets its first password.
func (a *testApp) resetPasswordDirectly(t *testing.T, email string) {
	t.Helper()
	token := a.requestResetToken(t, email)
	res := a.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{"token": token, "password": testPassword})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	// The reset cut off every access token issued up to now, to the second
	// (iat's precision; ADR-024): a new session starts in the next one.
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
}
