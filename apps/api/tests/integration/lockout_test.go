//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/ratelimit"
)

func (a *testApp) loginAttempt(t *testing.T, email, pw string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": pw})
}

// After LOGIN_MAX_FAILED_ATTEMPTS failures the account is locked (ADR-027):
// even the right password gets 401 account_locked, counted in real Redis.
func TestLoginLockout_LocksAfterTooManyFailures(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	for i := range testLoginMaxAttempts {
		res := app.loginAttempt(t, email, "wrong-password-123")
		require.Equalf(t, http.StatusUnauthorized, res.statusCode, "attempt %d: %s", i+1, res.body)
		requireErrorCode(t, res.body, "invalid_auth")
	}

	res := app.loginAttempt(t, email, testPassword)
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "correct password while locked: %s", res.body)
	requireErrorCode(t, res.body, "account_locked")
}

// The lockout can't be used to enumerate accounts: an unknown email gets the
// same responses, before and after locking, as a real one.
func TestLoginLockout_UnknownEmailIsIndistinguishable(t *testing.T) {
	app.resetTables(t)
	known := uniqueEmail()
	app.register(t, known)
	unknown := uniqueEmail()

	for range testLoginMaxAttempts {
		k := app.loginAttempt(t, known, "wrong-password-123")
		u := app.loginAttempt(t, unknown, "wrong-password-123")
		require.Equal(t, k.statusCode, u.statusCode)
		require.JSONEq(t, string(k.body), string(u.body))
	}
	k := app.loginAttempt(t, known, "wrong-password-123")
	u := app.loginAttempt(t, unknown, "wrong-password-123")
	assert.Equal(t, k.statusCode, u.statusCode)
	assert.JSONEq(t, string(k.body), string(u.body), "both are locked the same way")
	requireErrorCode(t, u.body, "account_locked")
}

// A successful sign-in clears the count, so occasional typos never add up.
func TestLoginLockout_SuccessResetsCount(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	for range 2 {
		for range testLoginMaxAttempts - 1 {
			app.loginAttempt(t, email, "wrong-password-123")
		}
		res := app.loginAttempt(t, email, testPassword)
		require.Equalf(t, http.StatusOK, res.statusCode, "login after %d typos: %s", testLoginMaxAttempts-1, res.body)
	}
}

// The Redis counter really expires, so a lockout ends on its own.
func TestRedisLoginThrottle_CounterExpires(t *testing.T) {
	throttle := ratelimit.NewRedisLoginThrottle(app.redis)
	ctx := t.Context()
	key := "expiry-test-" + uuid.NewString()

	n, err := throttle.RecordFailure(ctx, key, time.Second)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	n, err = throttle.Failures(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)

	require.Eventually(t, func() bool {
		n, err := throttle.Failures(ctx, key)
		return err == nil && n == 0
	}, 5*time.Second, 100*time.Millisecond, "the counter must expire after its TTL")
}
