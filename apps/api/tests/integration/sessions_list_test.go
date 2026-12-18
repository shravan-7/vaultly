//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// Active sessions (Slice 7.3, ADR-063).

func (a *testApp) sessions(t *testing.T, token string) []dto.SessionResponse {
	t.Helper()
	res := a.authed(t, token, http.MethodGet, "/users/me/sessions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out []dto.SessionResponse
	decodeData(t, res.body, &out)
	return out
}

func otherSession(t *testing.T, list []dto.SessionResponse) string {
	t.Helper()
	for i := range list {
		if !list[i].Current {
			return list[i].ID
		}
	}
	t.Fatal("no other session")
	return ""
}

// withDevice sends the vaultly_device cookie, as a browser that signed in
// before would.
func withDevice(token string) requestOpt {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: cookie.DeviceCookieName, Value: token}) //nolint:gosec // test-only cookie over loopback
	}
}

func deviceCookie(res response) string {
	for _, c := range res.cookies {
		if c.Name == cookie.DeviceCookieName {
			return c.Value
		}
	}
	return ""
}

func (a *testApp) newSignInNotices(to string) int {
	n := 0
	sent := a.mail.Sent()
	for i := range sent {
		if sent[i].Kind == service.AccountEmailNewSignIn && sent[i].To == to {
			n++
		}
	}
	return n
}

func TestSessions_ListAndSignOutOne(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	otherAccess, otherRefresh := app.login(t, p.email, testPassword)

	list := app.sessions(t, p.token)
	require.Len(t, list, 2)
	current := 0
	for _, s := range list {
		if s.Current {
			current++
		}
		assert.NotEmpty(t, s.StartedAt)
		assert.NotEmpty(t, s.LastUsedAt)
		assert.NotEmpty(t, s.Browser)
	}
	assert.Equal(t, 1, current, "exactly one is this session")
	other := otherSession(t, list)

	// Someone else can't sign it out: it isn't theirs.
	stranger := app.newPlainPerson(t)
	res := app.authed(t, stranger.token, http.MethodDelete, "/users/me/sessions/"+other, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	assert.Equal(t, http.StatusOK, app.getMe(t, otherAccess).statusCode)

	res = app.authed(t, p.token, http.MethodDelete, "/users/me/sessions/"+other, nil)
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))

	// Its access token stops at once, and its refresh token with it.
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, otherAccess).statusCode)
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(otherRefresh))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	// This one carries on, even after the signed-out browser tried its
	// refresh token again: that's not theft, so it ends nothing else.
	assert.Equal(t, http.StatusOK, app.getMe(t, p.token).statusCode)
	assert.Len(t, app.sessions(t, p.token), 1)

	// Gone already, or never there.
	res = app.authed(t, p.token, http.MethodDelete, "/users/me/sessions/"+other, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	res = app.authed(t, p.token, http.MethodDelete, "/users/me/sessions/not-a-uuid", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

func TestSessions_SignOutEverywhereElse(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	b, _ := app.login(t, p.email, testPassword)
	c, _ := app.login(t, p.email, testPassword)

	res := app.authed(t, p.token, http.MethodPost, "/users/me/sessions/sign-out-others", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out map[string]int
	decodeData(t, res.body, &out)
	assert.Equal(t, 2, out["signedOut"])

	assert.Equal(t, http.StatusOK, app.getMe(t, p.token).statusCode, "this session stays")
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, b).statusCode)
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, c).statusCode)
	assert.Len(t, app.sessions(t, p.token), 1)
}

// The session's start survives refreshes; its last use moves with them.
func TestSessions_StartOutlivesRotation(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	access, refresh := app.login(t, email, testPassword)
	before := app.sessions(t, access)
	require.Len(t, before, 1)

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var rotated dto.RefreshTokenResponse
	decodeData(t, res.body, &rotated)

	after := app.sessions(t, rotated.AccessToken)
	require.Len(t, after, 1)
	assert.Equal(t, before[0].ID, after[0].ID, "the same session")
	assert.Equal(t, before[0].StartedAt, after[0].StartedAt)
	assert.True(t, after[0].Current)
}

// A sign-in from a browser the account hasn't used before is emailed, but
// not the account's first, not a known browser, and not once the owner
// turns it off.
func TestSessions_NewBrowserNotice(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t) // its first browser: no notice
	assert.Zero(t, app.newSignInNotices(p.email))

	signIn := func(opts ...requestOpt) response {
		res := app.do(t, http.MethodPost, "/api/v1/auth/login",
			map[string]string{"email": p.email, "password": testPassword}, opts...)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		return res
	}

	res := signIn() // a new browser
	assert.Equal(t, 1, app.newSignInNotices(p.email))
	notice, ok := app.mail.Last(service.AccountEmailNewSignIn, p.email)
	require.True(t, ok)
	require.NotNil(t, notice.SignIn)
	assert.NotEmpty(t, notice.SignIn.Browser)
	device := deviceCookie(res)
	require.NotEmpty(t, device, "the browser is marked")

	signIn(withDevice(device)) // the same browser again
	assert.Equal(t, 1, app.newSignInNotices(p.email))

	res = app.authed(t, p.token, http.MethodPut, "/users/me/preferences", map[string]bool{"notifyNewSignIn": false})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var me dto.UserResponse
	decodeData(t, res.body, &me)
	assert.False(t, me.NotifyNewSignIn)

	signIn() // another new browser, with the email off
	assert.Equal(t, 1, app.newSignInNotices(p.email))
}
