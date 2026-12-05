//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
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

// Parallel guesses can't slip past the limit. Every attempt reserves its slot
// atomically before the password is checked, so of N concurrent wrong-password
// requests at most LOGIN_MAX_FAILED_ATTEMPTS reach the password check
// (invalid_auth); the rest are refused (account_locked). With check-then-record
// they would all pass the check while the slow Argon2 verification ran.
func TestLoginLockout_ConcurrentGuessesCannotExceedLimit(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)

	const parallel = 20
	type outcome struct {
		code string
		err  error
	}
	results := make(chan outcome, parallel)
	var wg sync.WaitGroup
	for range parallel {
		wg.Add(1)
		// No require/assert in here: they must run on the test goroutine.
		go func() {
			defer wg.Done()
			code, err := rawLoginErrorCode(t.Context(), email, "wrong-password-123")
			results <- outcome{code, err}
		}()
	}
	wg.Wait()
	close(results)

	counts := map[string]int{}
	for r := range results {
		require.NoError(t, r.err)
		counts[r.code]++
	}
	assert.LessOrEqualf(t, counts["invalid_auth"], testLoginMaxAttempts,
		"at most %d guesses may reach the password check; got %v", testLoginMaxAttempts, counts)
	assert.Equal(t, parallel, counts["invalid_auth"]+counts["account_locked"], "every attempt is one or the other: %v", counts)
}

// rawLoginErrorCode posts a login and returns the error envelope's code. It
// makes no assertions, so it is safe to call from any goroutine.
func rawLoginErrorCode(ctx context.Context, email, pw string) (string, error) {
	body, err := json.Marshal(map[string]string{"email": email, "password": pw})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, app.server.URL+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var env struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return "", err
	}
	if env.Error == nil {
		return "", fmt.Errorf("expected an error envelope, got status %d", resp.StatusCode)
	}
	return env.Error.Code, nil
}

// The Redis counter really expires, so a lockout ends on its own, and
// attempts made during the lock don't extend it.
func TestRedisLoginThrottle_LockExpiresAndIsNotExtended(t *testing.T) {
	throttle := ratelimit.NewRedisLoginThrottle(app.redis)
	ctx := t.Context()
	key := "expiry-test-" + uuid.NewString()
	const maxAttempts, ttl = 1, time.Second

	start := time.Now()
	n, err := throttle.Attempt(ctx, key, maxAttempts, ttl)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n, "the first attempt is within the limit and sets the expiry")

	// Keep hammering while locked: each is counted but must not push the
	// expiry out.
	for i := int64(2); i <= 4; i++ {
		n, err = throttle.Attempt(ctx, key, maxAttempts, ttl)
		require.NoError(t, err)
		assert.Equal(t, i, n)
	}

	// Once the original TTL has passed, the counter is gone and a new attempt
	// starts from 1.
	require.Eventually(t, func() bool {
		exists, existsErr := app.redis.Exists(ctx, "loginfail:"+key).Result()
		return existsErr == nil && exists == 0
	}, 3*time.Second, 50*time.Millisecond, "the lock must expire")
	assert.Less(t, time.Since(start), 2*time.Second, "attempts during the lock must not extend it")

	n, err = throttle.Attempt(ctx, key, maxAttempts, ttl)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
}
