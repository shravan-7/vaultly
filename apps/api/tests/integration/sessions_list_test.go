//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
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
	// Only the caller's own sessions: someone else's are untouched.
	other := app.newPlainPerson(t)
	assert.Equal(t, http.StatusOK, app.getMe(t, other.token).statusCode)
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
	assert.GreaterOrEqual(t, after[0].LastUsedAt, before[0].LastUsedAt, "last use moves with the refresh")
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

// A refresh in flight when its session is signed out: the sign-out waits
// for it and marks the token it issued too, so nothing of the session
// survives (Slice 7.3).
func TestSessions_SignOutWaitsForARefreshInFlight(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	_, refreshB := app.login(t, p.email, testPassword)
	rowB := app.refreshRow(t, refreshB)
	ctx := t.Context()

	// The refresh: rotate B's token out and issue its successor, not yet
	// committed.
	rotating, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = rotating.Rollback(ctx) }()
	q := sqlc.New(rotating)
	_, err = q.RotateOutRefreshToken(ctx, rowB.ID)
	require.NoError(t, err)
	successor, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID: rowB.UserID, TokenHash: "successor-" + uuid.NewString(), FamilyID: rowB.FamilyID,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
	})
	require.NoError(t, err)

	// The sign-out, from another goroutine: plain HTTP, no assertions there.
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		app.server.URL+"/api/v1/users/me/sessions/"+uuid.UUID(rowB.FamilyID.Bytes).String(), http.NoBody)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+p.token)
	type outcome struct {
		status int
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		resp, doErr := app.client.Do(req)
		if doErr != nil {
			done <- outcome{err: doErr}
			return
		}
		_ = resp.Body.Close()
		done <- outcome{status: resp.StatusCode}
	}()
	select {
	case o := <-done:
		t.Fatalf("the sign-out must wait for the refresh, got %d %v", o.status, o.err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, rotating.Commit(ctx))
	o := <-done
	require.NoError(t, o.err)
	require.Equal(t, http.StatusNoContent, o.status)

	var signedOut bool
	require.NoError(t, app.pool.QueryRow(ctx,
		`SELECT signed_out_at IS NOT NULL FROM refresh_tokens WHERE id = $1`, successor.ID).Scan(&signedOut))
	assert.True(t, signedOut, "the token the refresh issued is signed out too")
}

// The other order: a token whose session was signed out after it was read
// no longer rotates; the refresh is told to retry, and the retry is
// refused.
func TestSessions_SignedOutTokenDoesNotRotate(t *testing.T) {
	app.resetTables(t)
	p := app.newPlainPerson(t)
	_, refreshB := app.login(t, p.email, testPassword)
	rowB := app.refreshRow(t, refreshB)

	res := app.authed(t, p.token, http.MethodDelete, "/users/me/sessions/"+uuid.UUID(rowB.FamilyID.Bytes).String(), nil)
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))

	_, err := sqlc.New(app.pool).RotateOutRefreshToken(t.Context(), rowB.ID)
	require.ErrorIs(t, err, pgx.ErrNoRows, "a signed-out token can't rotate")
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshB))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	assert.Equal(t, http.StatusOK, app.getMe(t, p.token).statusCode)
}
