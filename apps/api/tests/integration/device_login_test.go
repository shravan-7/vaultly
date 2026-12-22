//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/devicelogin"
	"github.com/shravan-7/vaultly/internal/service"
)

// The CLI's browser sign-in (Slice 8.2, ADR-066).

const cliUserAgent = "vaultly-cli/0.0.0-test (Linux; amd64)"

func startDeviceLogin(t *testing.T) dto.DeviceLoginStartResponse {
	t.Helper()
	res := app.do(t, http.MethodPost, "/api/v1/auth/device", nil, withUserAgent(cliUserAgent))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var start dto.DeviceLoginStartResponse
	decodeData(t, res.body, &start)
	return start
}

// startBody is a fresh start's raw response.
func startBody(t *testing.T) []byte {
	t.Helper()
	res := app.do(t, http.MethodPost, "/api/v1/auth/device", nil, withUserAgent(cliUserAgent))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	return res.body
}

func pollDeviceLogin(t *testing.T, deviceCode string) response {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/auth/device/token",
		map[string]string{"deviceCode": deviceCode}, withUserAgent(cliUserAgent))
}

// newPerson registers and signs in someone, returning their access token.
func newPerson(t *testing.T) string {
	t.Helper()
	email := uniqueEmail()
	app.register(t, email)
	token, _ := app.login(t, email, testPassword)
	return token
}

func TestDeviceLogin_ApprovedSignsTheCLIIn(t *testing.T) {
	person := newPerson(t)
	start := startDeviceLogin(t)
	assert.Regexp(t, `^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`, start.UserCode)
	assert.True(t, strings.HasSuffix(start.VerificationURI, "/device"), start.VerificationURI)
	assert.Equal(t, 600, start.ExpiresIn)
	assert.Equal(t, 5, start.Interval)

	// Waiting, and polled too soon.
	res := pollDeviceLogin(t, start.DeviceCode)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "authorization_pending")
	res = pollDeviceLogin(t, start.DeviceCode)
	assert.Contains(t, string(res.body), "slow_down")

	// The person sees which CLI asks, typed however they like.
	typed := strings.ToLower(strings.ReplaceAll(start.UserCode, "-", " "))
	res = app.authed(t, person, http.MethodGet, "/auth/device/"+typed, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var shown dto.DeviceLoginRequestResponse
	decodeData(t, res.body, &shown)
	assert.Equal(t, start.UserCode, shown.UserCode)
	assert.Equal(t, "Vaultly CLI on Linux", shown.Client)
	assert.True(t, shown.SameIP, "the test's CLI and browser share an address")
	assert.NotContains(t, string(startBody(t)), "?code=", "no link carries a code")

	// Approving signs a device in, so it needs a recent re-verification.
	res = app.authed(t, person, http.MethodPost, "/auth/device/"+start.UserCode+"/approve", nil)
	require.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "reverification_required")
	app.reverify(t, person)
	res = app.authed(t, person, http.MethodPost, "/auth/device/"+start.UserCode+"/approve", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Decided: the code no longer shows or decides anything.
	res = app.authed(t, person, http.MethodGet, "/auth/device/"+start.UserCode, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	res = app.authed(t, person, http.MethodPost, "/auth/device/"+start.UserCode+"/deny", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))

	// The CLI's next poll, after the interval, gets a session, once.
	time.Sleep(time.Duration(start.Interval)*time.Second + 100*time.Millisecond)
	res = pollDeviceLogin(t, start.DeviceCode)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Empty(t, res.header.Values("Set-Cookie"), "the CLI gets no cookies")
	var session dto.CLISessionResponse
	decodeData(t, res.body, &session)
	require.NotEmpty(t, session.AccessToken)
	require.NotEmpty(t, session.RefreshToken)
	res = pollDeviceLogin(t, start.DeviceCode)
	assert.Contains(t, string(res.body), "expired_token", "a device code yields one session")

	res = app.authed(t, session.AccessToken, http.MethodGet, "/users/me", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// It's an ordinary session: listed as the CLI.
	res = app.authed(t, person, http.MethodGet, "/users/me/sessions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "Vaultly CLI")

	// It refreshes with the token in the body, rotating it.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh",
		map[string]string{"refreshToken": session.RefreshToken}, withUserAgent(cliUserAgent))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Empty(t, res.header.Values("Set-Cookie"), "a body refresh sets no cookie")
	var refreshed dto.RefreshTokenResponse
	decodeData(t, res.body, &refreshed)
	require.NotEmpty(t, refreshed.RefreshToken)
	assert.NotEqual(t, session.RefreshToken, refreshed.RefreshToken)
	res = app.authed(t, refreshed.AccessToken, http.MethodGet, "/users/me", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

func TestDeviceLogin_DeniedAndUnknown(t *testing.T) {
	person := newPerson(t)
	start := startDeviceLogin(t)

	res := app.authed(t, person, http.MethodPost, "/auth/device/"+start.UserCode+"/deny", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = pollDeviceLogin(t, start.DeviceCode)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "access_denied")

	for _, code := range []string{"BCDF-GHJK", "nope", "AAAA-AAAA", strings.Repeat("B", 200)} {
		res = app.authed(t, person, http.MethodGet, "/auth/device/"+code, nil)
		assert.Equalf(t, http.StatusNotFound, res.statusCode, "%s: %s", code, res.body)
	}
	res = pollDeviceLogin(t, "made-up")
	assert.Contains(t, string(res.body), "expired_token")

	// Seeing or deciding needs a person signed in.
	res = app.do(t, http.MethodGet, "/api/v1/auth/device/"+start.UserCode, nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, string(res.body))
}

// A password reset ends an approval not collected yet, as it ends sessions:
// whoever approved it may have had the old password.
func TestDeviceLogin_PasswordResetEndsAnApproval(t *testing.T) {
	p := app.newPlainPerson(t)
	start := startDeviceLogin(t)
	app.reverify(t, p.token)
	res := app.authed(t, p.token, http.MethodPost, "/auth/device/"+start.UserCode+"/approve", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.resetPasswordDirectly(t, p.email)
	res = pollDeviceLogin(t, start.DeviceCode)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "expired_token")
}

// An approval is leased to the poll that collects it: handed back if the
// session couldn't be issued, so the CLI's next poll gets it, and ended
// once it was, so nothing collects a second session.
func TestDeviceLogin_ApprovalIsLeasedUntilIssued(t *testing.T) {
	logins := service.NewDeviceLoginService(devicelogin.NewRedisStore(app.rdb))
	ctx := t.Context()
	start, err := logins.Start(ctx, "192.0.2.1", cliUserAgent)
	require.NoError(t, err)
	approver := &service.User{ID: uuid.New(), PasswordHash: "x"}
	require.NoError(t, logins.Approve(ctx, start.UserCode, approver))

	got, err := logins.Poll(ctx, start.DeviceCode)
	require.NoError(t, err)
	assert.Equal(t, approver.ID, got.UserID)
	assert.True(t, got.Still(approver))
	_, err = logins.Poll(ctx, start.DeviceCode)
	require.ErrorIs(t, err, service.ErrDeviceLoginPending, "leased: another poll waits")

	require.NoError(t, logins.IssueFailed(ctx, start.DeviceCode))
	got, err = logins.Poll(ctx, start.DeviceCode)
	require.NoError(t, err, "handed back: the next poll collects it")
	assert.Equal(t, approver.ID, got.UserID)
	assert.True(t, got.Still(approver))

	require.NoError(t, logins.Issued(ctx, start.DeviceCode))
	_, err = logins.Poll(ctx, start.DeviceCode)
	require.ErrorIs(t, err, service.ErrDeviceLoginExpired, "issued: nothing left to collect")
}
