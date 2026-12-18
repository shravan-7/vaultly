//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/service"
)

// TestRefresh_Replay_TriggersMassRevocation is the SECURITY.md reuse invariant
// the unit tests cannot prove (they defer it to a real database): submitting an
// already-rotated (revoked) refresh token signals theft, so EVERY refresh token
// for that user — including ones that were never touched — must be revoked. The
// "B" token below is never rotated, yet the replay of "A" must kill it.
func TestRefresh_Replay_TriggersMassRevocation(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, refreshA := app.login(t, email, testPassword)
	_, refreshB := app.login(t, email, testPassword) // a second live token

	// Rotate A — it is now revoked and replaced by a fresh token.
	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshA))
	require.Equalf(t, http.StatusOK, res.statusCode, "rotate A: %s", res.body)
	app.pastReuseGrace(t, refreshA)

	// Replay A — a reused (revoked) token signals theft → mass-revocation.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshA))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "replay A should be rejected: %s", res.body)

	// Mass-revocation killed B even though B was never rotated: this is the
	// sharp assertion that only a real, shared database can prove.
	assert.True(t, app.refreshRow(t, refreshB).RevokedAt.Valid,
		"replay must mass-revoke ALL of the user's refresh tokens, including unused ones")

	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshB))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "B must be dead after mass-revocation: %s", res.body)
}

// TestPasswordReset_InvalidatesSessions proves the transactional reset cascade
// (ADR-019) runs end-to-end through HTTP: confirming a reset revokes every
// active session. A session refresh token issued before the reset must be
// revoked in the database and refused on the next refresh.
func TestPasswordReset_InvalidatesSessions(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, refreshSession := app.login(t, email, testPassword)

	resetToken := app.requestResetToken(t, email)

	res := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token":    resetToken,
		"password": newPassword,
	})
	require.Equalf(t, http.StatusOK, res.statusCode, "password-reset confirm: %s", res.body)

	assert.True(t, app.refreshRow(t, refreshSession).RevokedAt.Valid,
		"password reset must revoke all active sessions")

	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshSession))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode,
		"the pre-reset session must no longer refresh: %s", res.body)
}

// TestPasswordResetRequest_UnknownEmail_IsEnumerationSafe asserts the password-
// reset request endpoint is not an account-existence oracle: an unknown email
// returns the same 200 + body as a known one and issues no reset token. This is
// the SECURITY.md enumeration guarantee, proven end-to-end: the body over
// HTTP, and the absence of an email.
func TestPasswordResetRequest_UnknownEmail_IsEnumerationSafe(t *testing.T) {
	app.resetTables(t)
	known := uniqueEmail()
	app.register(t, known)

	// Known email: 200, the canonical message, and a reset email IS sent.
	app.cooldown.Clear()
	knownBefore := app.mailCount()
	knownRes := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/request",
		map[string]string{"email": known})
	require.Equalf(t, http.StatusOK, knownRes.statusCode, "known email: %s", knownRes.body)
	require.NotEmpty(t, app.tokensSince(knownBefore, service.AccountEmailPasswordReset),
		"a known email must issue a reset token")

	// Unknown email: same status, same body, and no token issued — a client
	// cannot tell the two responses apart, so the endpoint cannot probe which
	// addresses have accounts.
	unknownBefore := app.mailCount()
	unknownRes := app.do(t, http.MethodPost, "/api/v1/auth/password-reset/request",
		map[string]string{"email": uniqueEmail()})
	require.Equalf(t, http.StatusOK, unknownRes.statusCode, "unknown email: %s", unknownRes.body)

	assert.JSONEq(t, string(knownRes.body), string(unknownRes.body),
		"reset-request body must be identical for known vs unknown email")

	assert.Empty(t, app.tokensSince(unknownBefore, service.AccountEmailPasswordReset),
		"an unknown email must not issue a reset token (no enumeration oracle)")
}

// TestEmailVerificationRequest_UnknownEmail_IsEnumerationSafe is the email-
// verification twin of the password-reset test above (#44). The endpoint used
// to answer an unknown email with 404 "No account found with this email.",
// an account-existence oracle for any unauthenticated caller. It must now
// return the same 200 + body for known and unknown emails and issue a token
// only for the known one.
func TestEmailVerificationRequest_UnknownEmail_IsEnumerationSafe(t *testing.T) {
	app.resetTables(t)
	known := uniqueEmail()
	app.register(t, known)

	app.cooldown.Clear()
	knownBefore := app.mailCount()
	knownRes := app.do(t, http.MethodPost, "/api/v1/auth/email-verification/request",
		map[string]string{"email": known})
	require.Equalf(t, http.StatusOK, knownRes.statusCode, "known email: %s", knownRes.body)
	require.NotEmpty(t, app.tokensSince(knownBefore, service.AccountEmailVerify),
		"a known email must issue a verification token")

	unknownBefore := app.mailCount()
	unknownRes := app.do(t, http.MethodPost, "/api/v1/auth/email-verification/request",
		map[string]string{"email": uniqueEmail()})
	require.Equalf(t, http.StatusOK, unknownRes.statusCode, "unknown email: %s", unknownRes.body)

	assert.JSONEq(t, string(knownRes.body), string(unknownRes.body),
		"verification-request body must be identical for known vs unknown email")

	assert.Empty(t, app.tokensSince(unknownBefore, service.AccountEmailVerify),
		"an unknown email must not issue a verification token (no enumeration oracle)")
}

// A rejected refresh must clear the refresh cookie. The cookie is dead (unknown,
// expired, or reused), and leaving it in the browser strands the user: the web
// edge proxy treats "refresh cookie present" as "signed in" and bounces /signin
// back to /dashboard, so the client's terminal logout lands on a signed-out
// shell instead of the sign-in page. Found by the #56 E2E replay scenario.
func TestRefresh_Rejected_ClearsRefreshCookie(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, original := app.login(t, email, testPassword)

	// Rotate once so the original is a revoked, replayable token.
	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusOK, res.statusCode, "rotate: %s", res.body)
	app.pastReuseGrace(t, original)

	cases := map[string]string{
		"replayed (reuse detected)": original,
		"unknown token":             "not-a-real-refresh-token",
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(token))
			require.Equalf(t, http.StatusUnauthorized, res.statusCode, "refresh: %s", res.body)
			c := res.refreshCookie()
			require.NotNil(t, c, "a rejected refresh must send a Set-Cookie for the refresh cookie")
			assert.Negative(t, c.MaxAge, "the refresh cookie must be cleared")
		})
	}
}

// Two tabs refresh with the same cookie at once (ADR-037). The one that loses
// the race presents a token the other just rotated: inside the grace window
// it gets 409 refresh_superseded, keeps its cookie jar intact (no Set-Cookie
// that would wipe the winner's new cookie), and nothing is revoked. Outside
// the window the same reuse is theft. A token ended by sign-out gets no grace.
func TestRefresh_ConcurrentRefreshIsNotTheft(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, original := app.login(t, email, testPassword)
	_, otherDevice := app.login(t, email, testPassword)

	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusOK, res.statusCode, "winner: %s", res.body)
	winner := res.refreshCookie().Value

	// The second tab (or a browser that never got the first response) gets
	// the very same successor back, cookie and all (ADR-037 §5).
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusOK, res.statusCode, "second: %s", res.body)
	require.NotNil(t, res.refreshCookie())
	assert.Equal(t, winner, res.refreshCookie().Value, "the same successor, not a new one")
	assert.False(t, app.refreshRow(t, otherDevice).RevokedAt.Valid, "no session was ended")

	// The successor is handed back once. A third request with the old
	// token (or a lost Redis entry) gets the retry instead: 409, and the
	// cookie left alone so the first response's cookie survives.
	oldHash, err := opaquetoken.Hash(original)
	require.NoError(t, err)
	exists, err := app.redis.Exists(t.Context(), "refresh_successor:"+oldHash).Result()
	require.NoError(t, err)
	assert.Zero(t, exists, "taken on first use")
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusConflict, res.statusCode, "%s", res.body)
	requireErrorCode(t, res.body, "refresh_superseded")
	assert.Nil(t, res.refreshCookie())

	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(winner))
	require.Equalf(t, http.StatusOK, res.statusCode, "the retry with the successor works: %s", res.body)

	// After the window the same token is a replay: every session ends.
	app.pastReuseGrace(t, original)
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(original))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "%s", res.body)
	assert.True(t, app.refreshRow(t, otherDevice).RevokedAt.Valid, "theft ends every session")
}

// A token ended by sign-out, not rotation, is dead at once: no grace.
func TestRefresh_SignedOutTokenHasNoGrace(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	access, refresh := app.login(t, email, testPassword)
	res := app.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(access))
	require.Equalf(t, http.StatusOK, res.statusCode, "logout: %s", res.body)
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "%s", res.body)
}

// TestAPI_NothingIsCacheable proves Slice 7.1's rule through the real router:
// responses that carry a token (sign-in, refresh) or nothing secret at all
// (an error) are all marked no-store, so neither a browser nor a shared
// proxy keeps one.
func TestAPI_NothingIsCacheable(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	signIn := app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": testPassword,
	})
	require.Equalf(t, http.StatusOK, signIn.statusCode, "login: %s", signIn.body)
	assert.Equal(t, "no-store", signIn.header.Get("Cache-Control"), "sign-in")

	refresh := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(signIn.refreshCookie().Value))
	require.Equalf(t, http.StatusOK, refresh.statusCode, "refresh: %s", refresh.body)
	assert.Equal(t, "no-store", refresh.header.Get("Cache-Control"), "refresh")

	denied := app.do(t, http.MethodGet, "/api/v1/users/me", nil)
	require.Equal(t, http.StatusUnauthorized, denied.statusCode)
	assert.Equal(t, "no-store", denied.header.Get("Cache-Control"), "an error")
}
