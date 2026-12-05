package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"
)

// ErrAccountLocked is returned by Login when an account has had too many
// sign-in attempts without success and is temporarily locked (ADR-027).
var ErrAccountLocked = errors.New("account temporarily locked after too many failed sign-in attempts")

// LoginThrottle is the storage port behind LoginGuard: a per-key attempt
// counter. The Redis adapter is ratelimit.RedisLoginThrottle; tests use
// mock.LoginThrottle.
type LoginThrottle interface {
	// Attempt atomically records one attempt for key and returns the new
	// count. While the count is at most maxAttempts it (re)sets the counter to
	// expire after ttl; past that it leaves the expiry alone, so attempts made
	// during a lockout don't extend it.
	Attempt(ctx context.Context, key string, maxAttempts int64, ttl time.Duration) (int64, error)
	// Reset clears the counter.
	Reset(ctx context.Context, key string) error
}

// LoginGuard locks an account after too many sign-in attempts without a
// success (ADR-027, SECURITY.md §3.7). The per-IP rate limit stops one client
// guessing quickly; this stops many clients guessing one account's password.
//
//   - Every attempt reserves its slot atomically **before** the password is
//     checked. Concurrent guesses can't all pass a check while the slow Argon2
//     verification runs: of any number of parallel attempts, at most
//     maxAttempts reach the password check.
//   - Keyed by the normalized email, hashed, so a lockout behaves identically
//     whether or not the account exists (no enumeration) and no raw email is
//     stored in Redis.
//   - The counter expires lockout after the latest counted attempt, so
//     reaching maxAttempts locks the account for that long. A successful
//     sign-in resets it.
//   - If the store is unavailable the guard fails open and logs: the per-IP
//     limit (with its in-process fallback) still applies.
type LoginGuard struct {
	store       LoginThrottle
	maxAttempts int64
	lockout     time.Duration
	log         *zap.Logger
}

// NewLoginGuard creates a LoginGuard that locks an account for lockout once
// maxAttempts attempts have been made without a success.
func NewLoginGuard(store LoginThrottle, maxAttempts int, lockout time.Duration, log *zap.Logger) *LoginGuard {
	return &LoginGuard{store: store, maxAttempts: int64(maxAttempts), lockout: lockout, log: log}
}

// loginGuardKey derives the counter key for an email: lowercased and trimmed
// (emails are case-insensitive, users.email is CITEXT), then SHA-256 hashed.
func loginGuardKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// Begin reserves an attempt for email. It returns ErrAccountLocked if the
// reservation is past maxAttempts; the caller must then refuse the sign-in
// without checking the password.
func (g *LoginGuard) Begin(ctx context.Context, email string) error {
	n, err := g.store.Attempt(ctx, loginGuardKey(email), g.maxAttempts, g.lockout)
	if err != nil {
		g.log.Warn("login guard unavailable; skipping lockout", zap.Error(err))
		return nil
	}
	if n > g.maxAttempts {
		return ErrAccountLocked
	}
	return nil
}

// Succeeded clears email's attempt count after a successful sign-in.
func (g *LoginGuard) Succeeded(ctx context.Context, email string) {
	if err := g.store.Reset(ctx, loginGuardKey(email)); err != nil {
		g.log.Warn("login guard unavailable; attempt count not reset", zap.Error(err))
	}
}
