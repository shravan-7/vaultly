//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/testutil/fakegithub"
)

// Sign in with GitHub (Slice 4.7, ADR-054), against the fake GitHub, and
// re-verifying with a provider.

func githubIdentity(email string) fakegithub.Identity {
	return fakegithub.Identity{
		Login: strings.SplitN(email, "@", 2)[0], Name: "Octo Cat",
		Emails: []fakegithub.Email{{Email: email, Primary: true, Verified: true}},
	}
}

// startGitHub starts a GitHub sign-in and returns the authorization URL.
func (a *testApp) startGitHub(t *testing.T, b *browser) string {
	t.Helper()
	authURL := a.navigate(t, b, "/api/v1/auth/oauth/github")
	require.True(t, strings.HasPrefix(authURL, a.githubSrv.URL+"/login/oauth/authorize?"), "redirects to GitHub: %s", authURL)
	return authURL
}

// githubCallback approves id at GitHub and returns where the callback
// sends the browser.
func (a *testApp) githubCallback(t *testing.T, b *browser, authURL string, id fakegithub.Identity) string {
	t.Helper()
	callback, err := a.github.Approve(authURL, id)
	require.NoError(t, err)
	return a.navigate(t, b, callback)
}

// signInWithGitHub runs the whole sign-in for id and returns the session.
func (a *testApp) signInWithGitHub(t *testing.T, id fakegithub.Identity) dto.LoginResponse {
	t.Helper()
	b := &browser{}
	location := a.githubCallback(t, b, a.startGitHub(t, b), id)
	prefix := testWebURL + "/oauth/github#"
	require.True(t, strings.HasPrefix(location, prefix), "lands on the completion page: %s", location)
	fragment, err := url.ParseQuery(strings.TrimPrefix(location, prefix))
	require.NoError(t, err)
	res := a.complete(t, b, fragment.Get("code"))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var session dto.LoginResponse
	decodeData(t, res.body, &session)
	require.NotNil(t, res.refreshCookie())
	return session
}

// startProviderFlow posts to a signed-in OAuth endpoint that answers a URL
// (link, reverify) and returns the browser holding its binding and the URL.
func (a *testApp) startProviderFlow(t *testing.T, token, path string, body any) (b *browser, authURL string) {
	t.Helper()
	res := a.authed(t, token, http.MethodPost, path, body)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	b = &browser{}
	for _, c := range res.cookies {
		if c.Name == cookie.OAuthBindingCookieName {
			b.binding = c.Value
		}
	}
	require.NotEmpty(t, b.binding)
	var out dto.OAuthLinkResponse
	decodeData(t, res.body, &out)
	return b, out.URL
}

func TestGitHub_ProvidersListsBoth(t *testing.T) {
	res := app.do(t, http.MethodGet, "/api/v1/auth/oauth/providers", nil)
	var out dto.OAuthProvidersResponse
	decodeData(t, res.body, &out)
	assert.Equal(t, []string{"github", "google", "oidc"}, out.Providers)
}

// A verified primary email signs up; the same GitHub user signs back in.
func TestGitHub_SignUpThenSignIn(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()

	b := &browser{}
	authURL := app.startGitHub(t, b)
	q, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, "S256", q.Query().Get("code_challenge_method"), "PKCE")
	assert.Equal(t, testGitHubRedirectURL, q.Query().Get("redirect_uri"))

	first := app.signInWithGitHub(t, githubIdentity(email))
	assert.Equal(t, email, first.User.Email)
	assert.Equal(t, "Octo Cat", first.User.FullName)
	assert.True(t, first.User.EmailVerified)
	assert.False(t, first.User.HasPassword)

	again := app.signInWithGitHub(t, githubIdentity(email))
	assert.Equal(t, first.User.ID, again.User.ID)

	// The link is by GitHub's user id: a changed email still signs in.
	moved := githubIdentity(email)
	moved.ID = fakegithub.IDFor(email)
	moved.Emails = []fakegithub.Email{{Email: uniqueEmail(), Primary: true, Verified: true}}
	same := app.signInWithGitHub(t, moved)
	assert.Equal(t, first.User.ID, same.User.ID)
}

// Only the primary address counts, and only if GitHub verified it.
func TestGitHub_PrimaryVerifiedEmailOnly(t *testing.T) {
	app.resetTables(t)
	cases := map[string][]fakegithub.Email{
		"unverified primary": {{Email: uniqueEmail(), Primary: true}},
		"verified secondary": {{Email: uniqueEmail(), Primary: true}, {Email: uniqueEmail(), Verified: true}},
		"no email":           {},
	}
	for name, emails := range cases {
		t.Run(name, func(t *testing.T) {
			b := &browser{}
			id := fakegithub.Identity{ID: fakegithub.IDFor(uniqueEmail()), Login: "octo", Emails: emails}
			requireProviderError(t, app.githubCallback(t, b, app.startGitHub(t, b), id), "/signin", "email_unverified", "github")
		})
	}
}

func TestGitHub_ExistingEmailIsNotLinked(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)
	b := &browser{}
	requireProviderError(t, app.githubCallback(t, b, app.startGitHub(t, b), githubIdentity(p.email)), "/signin", "account_exists", "github")
}

// A state is its provider's: GitHub's callback can't finish a Google flow.
func TestGitHub_StateIsTheProvidersOwn(t *testing.T) {
	b := &browser{}
	googleCallback, err := app.google.Approve(app.startGoogle(t, b), googleIdentity(uniqueEmail()))
	require.NoError(t, err)
	u, err := url.Parse(googleCallback)
	require.NoError(t, err)
	location := app.navigate(t, b, "/api/v1/auth/oauth/github/callback?"+u.RawQuery)
	requireProviderError(t, location, "/signin", "expired", "github")
}

// An account without a password confirms it's you with an emailed code,
// then links another provider; with two links it can drop one, but never
// the last.
func TestGitHub_PasswordlessReverifiesByEmailThenLinksBoth(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	session := app.signInWithGitHub(t, githubIdentity(email))
	token := session.AccessToken

	gated := app.authed(t, token, http.MethodPost, "/auth/oauth/google/link", nil)
	requireErrorCode(t, gated.body, "reverification_required")

	// No password to give: it asks for a code, and emails one on request.
	res := app.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"password": testPassword})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), `"field":"code"`)
	wrong := app.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"code": "000000"})
	assert.Equal(t, http.StatusBadRequest, wrong.statusCode, "a wrong code fails")
	code := app.emailCodeFor(t, session.User.ID, email, func() response {
		return app.authed(t, token, http.MethodPost, "/auth/2fa/email/code", nil)
	})
	res = app.authed(t, token, http.MethodPost, "/auth/reverify", map[string]string{"code": code})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Re-verified: Google links too.
	b, authURL := app.startProviderFlow(t, token, "/auth/oauth/google/link", nil)
	assert.Equal(t, testWebURL+"/settings/security?linked=google", app.googleCallback(t, b, authURL, googleIdentity(uniqueEmail())))
	_, notified := app.mail.Last(service.AccountEmailGoogleLinked, email)
	assert.True(t, notified)

	var methods dto.SignInMethodsResponse
	decodeData(t, app.authed(t, token, http.MethodGet, "/auth/oauth/accounts", nil).body, &methods)
	require.Len(t, methods.Accounts, 2, "both providers linked")

	// One of two can go; the last can't.
	res = app.authed(t, token, http.MethodDelete, "/auth/oauth/github", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	_, notified = app.mail.Last(service.AccountEmailGitHubUnlinked, email)
	assert.True(t, notified)
	res = app.authed(t, token, http.MethodDelete, "/auth/oauth/google", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode)
	requireErrorCode(t, res.body, "last_sign_in_method")
}

// Accounts with a password can't ask for a confirmation code without
// two-factor: they confirm with the password.
func TestGitHub_ConfirmCodesNeedNoPassword(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	res := app.authed(t, p.token, http.MethodPost, "/auth/2fa/email/code", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
}

// Link and unlink GitHub on a password account.
func TestGitHub_LinkAndUnlink(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	app.reverify(t, p.token)
	b, authURL := app.startProviderFlow(t, p.token, "/auth/oauth/github/link", nil)
	ghEmail := uniqueEmail()
	assert.Equal(t, testWebURL+"/settings/security?linked=github", app.githubCallback(t, b, authURL, githubIdentity(ghEmail)))
	_, notified := app.mail.Last(service.AccountEmailGitHubLinked, p.email)
	assert.True(t, notified)

	signedIn := app.signInWithGitHub(t, githubIdentity(ghEmail))
	assert.Equal(t, p.id, signedIn.User.ID)

	res := app.authed(t, p.token, http.MethodDelete, "/auth/oauth/github", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}
