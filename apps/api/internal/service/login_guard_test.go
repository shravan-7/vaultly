package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

const lockoutAttempts = 5

// newGuardedUserService wires a UserService whose LoginGuard counts in an
// in-memory throttle, returning both.
func newGuardedUserService(t *testing.T) (*service.UserService, *mock.LoginThrottle) {
	t.Helper()
	tx := mock.NewTransactor()
	st := newSessionStack(mock.NewRefreshTokenStore(), tx)
	throttle := mock.NewLoginThrottle()
	guard := service.NewLoginGuard(throttle, lockoutAttempts, 15*time.Minute, zap.NewNop())
	// Minimal Argon2 cost: these tests hash many times.
	hasher := password.NewHasher(password.Params{Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
	tokens := mock.NewSingleUseTokenStore()
	svc := service.NewUserService(mock.NewUserStore(), tokens, st.sessions, guard, hasher, tx, newMailbox().emails(tokens), zap.NewNop())
	return svc, throttle
}

func failLogins(t *testing.T, svc *service.UserService, email string, n int) {
	t.Helper()
	for i := range n {
		_, err := svc.Login(context.Background(), email, "wrong-password-1")
		require.ErrorIsf(t, err, service.ErrInvalidCredentials, "attempt %d", i+1)
	}
}

// After maxAttempts failures the account is locked: even the right password
// is refused, before it is checked (ADR-027).
func TestLogin_LocksAfterTooManyFailures(t *testing.T) {
	svc, _ := newGuardedUserService(t)
	ctx := context.Background()
	_, err := svc.RegisterUser(ctx, "victim@example.com", "Password123!", "Victim")
	require.NoError(t, err)

	failLogins(t, svc, "victim@example.com", lockoutAttempts)

	_, err = svc.Login(ctx, "victim@example.com", "Password123!")
	assert.ErrorIs(t, err, service.ErrAccountLocked)
}

// An unknown email locks exactly like a real one, so the lockout can't be used
// to tell which emails have accounts.
func TestLogin_UnknownEmailLocksIdentically(t *testing.T) {
	svc, _ := newGuardedUserService(t)

	failLogins(t, svc, "nobody@example.com", lockoutAttempts)

	_, err := svc.Login(context.Background(), "nobody@example.com", "anything-at-all")
	assert.ErrorIs(t, err, service.ErrAccountLocked)
}

// A successful sign-in resets the count, so occasional typos never add up to
// a lockout.
func TestLogin_SuccessResetsFailureCount(t *testing.T) {
	svc, _ := newGuardedUserService(t)
	ctx := context.Background()
	_, err := svc.RegisterUser(ctx, "typo@example.com", "Password123!", "Typo")
	require.NoError(t, err)

	failLogins(t, svc, "typo@example.com", lockoutAttempts-1)
	_, err = svc.Login(ctx, "typo@example.com", "Password123!")
	require.NoError(t, err)

	failLogins(t, svc, "typo@example.com", lockoutAttempts-1)
	_, err = svc.Login(ctx, "typo@example.com", "Password123!")
	assert.NoError(t, err, "the earlier failures were cleared by the success")
}

// Emails are case-insensitive, so the counter is too: an attacker can't reset
// the budget by changing case or adding whitespace.
func TestLogin_FailureCountIgnoresEmailCaseAndSpace(t *testing.T) {
	svc, _ := newGuardedUserService(t)

	failLogins(t, svc, "Mixed@Example.com", lockoutAttempts-1)
	failLogins(t, svc, " mixed@example.COM ", 1)

	_, err := svc.Login(context.Background(), "mixed@example.com", "anything-at-all")
	assert.ErrorIs(t, err, service.ErrAccountLocked)
}

// If the counter store is down, sign-in still works (fail open); the per-IP
// limit still applies.
func TestLogin_GuardStoreOutage_FailsOpen(t *testing.T) {
	svc, throttle := newGuardedUserService(t)
	ctx := context.Background()
	_, err := svc.RegisterUser(ctx, "outage@example.com", "Password123!", "Outage")
	require.NoError(t, err)
	throttle.Err = errors.New("redis down")

	_, err = svc.Login(ctx, "outage@example.com", "Password123!")
	assert.NoError(t, err)
}
