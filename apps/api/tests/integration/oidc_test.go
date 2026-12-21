//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/oauth"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/testutil/fakeoidc"
)

// Sign in with the operator's OpenID Connect provider, and single sign-on
// required (Slice 9.4, ADR-072).

func oidcIdentity(email string) fakeoidc.Identity {
	return fakeoidc.Identity{Email: email, Name: "SSO User", EmailVerified: true}
}

// startOIDC starts a sign-in and returns the provider's authorization URL.
func (a *testApp) startOIDC(t *testing.T, b *browser) string {
	t.Helper()
	authURL := a.navigate(t, b, "/api/v1/auth/oauth/oidc")
	require.True(t, strings.HasPrefix(authURL, a.oidcURL+"/authorize?"), "redirects to the provider: %s", authURL)
	return authURL
}

// oidcCallback approves id at the provider and returns where the callback
// sends the browser.
func (a *testApp) oidcCallback(t *testing.T, b *browser, authURL string, id fakeoidc.Identity) string {
	t.Helper()
	callback, err := a.oidc.Approve(authURL, id)
	require.NoError(t, err)
	return a.navigate(t, b, callback)
}

// signInWithOIDC runs the whole sign-in for id and returns the session.
func (a *testApp) signInWithOIDC(t *testing.T, id fakeoidc.Identity) dto.LoginResponse {
	t.Helper()
	b := &browser{}
	location := a.oidcCallback(t, b, a.startOIDC(t, b), id)
	prefix := testWebURL + "/oauth/oidc#"
	require.True(t, strings.HasPrefix(location, prefix), "lands on the completion page: %s", location)
	fragment, err := url.ParseQuery(strings.TrimPrefix(location, prefix))
	require.NoError(t, err)
	res := a.complete(t, b, fragment.Get("code"))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.LoginResponse
	decodeData(t, res.body, &out)
	return out
}

// linkOIDC links id to the signed-in account (already re-verified) and
// returns where the callback sends the browser.
func (a *testApp) linkOIDC(t *testing.T, token string, id fakeoidc.Identity) string {
	t.Helper()
	b := &browser{}
	res := a.authed(t, token, http.MethodPost, "/auth/oauth/oidc/link", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	for _, c := range res.cookies {
		if c.Name == cookie.OAuthBindingCookieName {
			b.binding = c.Value
		}
	}
	var link dto.OAuthLinkResponse
	decodeData(t, res.body, &link)
	return a.oidcCallback(t, b, link.URL, id)
}

// signInMethods is GET /auth/oauth/accounts.
func (a *testApp) signInMethods(t *testing.T, token string) dto.SignInMethodsResponse {
	t.Helper()
	res := a.authed(t, token, http.MethodGet, "/auth/oauth/accounts", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.SignInMethodsResponse
	decodeData(t, res.body, &out)
	return out
}

// requireSSO turns SSO_REQUIRED on for the rest of the test.
func (a *testApp) requireSSO(t *testing.T) {
	t.Helper()
	a.sso.SetRequired(true)
	t.Cleanup(func() { a.sso.SetRequired(false) })
}

func TestOIDC_ProvidersNameIt(t *testing.T) {
	res := app.do(t, http.MethodGet, "/api/v1/auth/oauth/providers", nil)
	var out dto.OAuthProvidersResponse
	decodeData(t, res.body, &out)
	assert.Equal(t, []string{"github", "google", "oidc"}, out.Providers)
	assert.Equal(t, testOIDCName, out.OIDCName)
	assert.False(t, out.SSORequired)
}

// A new verified email signs up through the provider; the same identity
// signs back in. An existing account isn't linked by email alone.
func TestOIDC_SignUpSignInAndNoEmailLinking(t *testing.T) {
	app.resetTables(t)
	id := oidcIdentity(uniqueEmail())
	id.Subject = "sso-" + id.Email
	first := app.signInWithOIDC(t, id)
	assert.Equal(t, id.Email, first.User.Email)
	assert.False(t, first.User.HasPassword)
	assert.Equal(t, first.User.ID, app.signInWithOIDC(t, id).User.ID, "the same identity signs back in")

	p := app.newPlainPerson(t)
	b := &browser{}
	requireProviderError(t, app.oidcCallback(t, b, app.startOIDC(t, b), oidcIdentity(p.email)), "/signin", "account_exists", "oidc")
}

// email_verified: false is refused; a missing claim is refused unless the
// operator trusts the provider's email (OIDC_TRUST_EMAIL).
func TestOIDC_EmailVerifiedClaim(t *testing.T) {
	app.resetTables(t)
	b := &browser{}
	unverified := oidcIdentity(uniqueEmail())
	unverified.EmailVerified = false
	requireProviderError(t, app.oidcCallback(t, b, app.startOIDC(t, b), unverified), "/signin", "email_unverified", "oidc")

	app.oidc.Tamper(func(c jwt.MapClaims) { delete(c, "email_verified") })
	t.Cleanup(func() { app.oidc.Tamper(nil) })
	b = &browser{}
	requireProviderError(t, app.oidcCallback(t, b, app.startOIDC(t, b), oidcIdentity(uniqueEmail())), "/signin", "email_unverified", "oidc")

	// The client itself, trusting the provider: a missing claim passes, an
	// explicit false still doesn't.
	trusting := oauth.NewOIDC(&oauth.Config{
		Issuer: app.oidcURL, ClientID: testOIDCClientID, ClientSecret: testOIDCClientSecret,
		RedirectURL: testOIDCRedirectURL, TrustEmail: true,
	})
	assert.True(t, exchangeAt(t, trusting, oidcIdentity(uniqueEmail())).EmailVerified, "no claim, trusted")
	app.oidc.Tamper(func(c jwt.MapClaims) { c["email_verified"] = false })
	assert.False(t, exchangeAt(t, trusting, oidcIdentity(uniqueEmail())).EmailVerified, "false, even trusted")
}

// exchangeAt runs client's side of a flow against the fake provider.
func exchangeAt(t *testing.T, client *oauth.OIDC, id fakeoidc.Identity) service.OAuthIdentity {
	t.Helper()
	ctx := context.Background()
	authURL, err := client.AuthCodeURL(ctx, "state", "nonce-1", strings.Repeat("v", 43))
	require.NoError(t, err)
	callback, err := app.oidc.Approve(authURL, id)
	require.NoError(t, err)
	u, err := url.Parse(callback)
	require.NoError(t, err)
	identity, err := client.Exchange(ctx, u.Query().Get("code"), strings.Repeat("v", 43), "nonce-1")
	require.NoError(t, err)
	return identity
}

// The ID token is checked as Google's is: another audience or issuer fails.
func TestOIDC_IDTokenChecks(t *testing.T) {
	app.resetTables(t)
	t.Cleanup(func() { app.oidc.Tamper(nil) })
	for _, tamper := range []func(jwt.MapClaims){
		func(c jwt.MapClaims) { c["aud"] = "someone-else" },
		func(c jwt.MapClaims) { c["iss"] = "https://evil.example.com" },
		func(c jwt.MapClaims) { c["nonce"] = "replayed" },
	} {
		app.oidc.Tamper(tamper)
		b := &browser{}
		requireProviderError(t, app.oidcCallback(t, b, app.startOIDC(t, b), oidcIdentity(uniqueEmail())), "/signin", "failed", "oidc")
	}
}

// With SSO_REQUIRED: new accounts come only through the provider; a linked
// account signs in only through it and can't unlink it; an unlinked one
// still signs in and is asked to link, and the admin area lists it;
// instance admins are exempt from all of it.
func TestSSO_Required(t *testing.T) {
	e := newAdminEnv(t)
	plain := app.newPlainPerson(t)
	app.reverify(t, plain.token)
	googleID := googleIdentity(uniqueEmail())
	app.linkGoogle(t, plain.token, googleID)
	app.requireSSO(t)

	res := app.do(t, http.MethodGet, "/api/v1/auth/oauth/providers", nil)
	var providers dto.OAuthProvidersResponse
	decodeData(t, res.body, &providers)
	assert.True(t, providers.SSORequired)

	// New accounts: not with a password or Google; through the provider, yes.
	res = app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": uniqueEmail(), "password": testPassword, "fullName": "New Person",
	})
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "sso_required")
	b := &browser{}
	requireOAuthError(t, app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(uniqueEmail())), "/signin", "sso_required")
	assert.NotEmpty(t, app.signInWithOIDC(t, oidcIdentity(uniqueEmail())).AccessToken)

	// Not linked yet: the password still works, and linking is asked for.
	assert.Equal(t, http.StatusOK, app.loginAttempt(t, plain.email, testPassword).statusCode)
	assert.True(t, app.signInMethods(t, plain.token).SSOLinkRequired)
	assert.False(t, app.signInMethods(t, e.admin.token).SSOLinkRequired, "admins are never asked")
	app.reverify(t, e.admin.token)
	list := e.call(t, &e.admin, http.MethodGet, "/users?sso=unlinked")
	require.Equal(t, http.StatusOK, list.statusCode, string(list.body))
	var page dto.AdminUserListResponse
	decodeData(t, list.body, &page)
	emails := make([]string, len(page.Users))
	for i := range page.Users {
		emails[i] = page.Users[i].Email
	}
	assert.Contains(t, emails, plain.email)
	assert.NotContains(t, emails, e.admin.email, "admins needn't link")

	// Linked: only the provider signs in, and it can't be unlinked.
	ssoID := oidcIdentity(uniqueEmail())
	assert.Equal(t, testWebURL+"/settings/security?linked=oidc", app.linkOIDC(t, plain.token, ssoID))
	assert.False(t, app.signInMethods(t, plain.token).SSOLinkRequired)
	res = app.loginAttempt(t, plain.email, testPassword)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "sso_required")
	// A right password refused for SSO isn't a failed attempt: retrying it
	// never locks the account (nor its "Confirm it's you").
	for range testLoginMaxAttempts + 1 {
		res = app.loginAttempt(t, plain.email, testPassword)
		requireErrorCode(t, res.body, "sso_required")
	}
	app.reverify(t, plain.token)
	res = app.loginAttempt(t, plain.email, "wrong-password-123")
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "a wrong password says nothing about SSO")
	b = &browser{}
	requireOAuthError(t, app.googleCallback(t, b, app.startGoogle(t, b), googleID), "/signin", "sso_required")
	assert.Equal(t, plain.id, app.signInWithOIDC(t, ssoID).User.ID)
	res = app.authed(t, plain.token, http.MethodDelete, "/auth/oauth/oidc", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "sso_required")
	list = e.call(t, &e.admin, http.MethodGet, "/users?sso=unlinked")
	decodeData(t, list.body, &page)
	assert.False(t, slices.ContainsFunc(page.Users, func(u dto.AdminUserResponse) bool { return u.Email == plain.email }))

	// An admin linked to it keeps the password, and may unlink.
	adminID := oidcIdentity(uniqueEmail())
	app.linkOIDC(t, e.admin.token, adminID)
	assert.Equal(t, http.StatusOK, app.loginAttempt(t, e.admin.email, testPassword).statusCode)
	res = app.authed(t, e.admin.token, http.MethodDelete, "/auth/oauth/oidc", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Off again: the password works.
	app.sso.SetRequired(false)
	assert.Equal(t, http.StatusOK, app.loginAttempt(t, plain.email, testPassword).statusCode)
}
