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
// failed sign-in attempts and is temporarily locked (ADR-027).
var ErrAccountLocked = errors.New("account temporarily locked after too many failed sign-in attempts")

// LoginThrottle is the storage port behind LoginGuard: a per-key failure
// counter with an expiry. The Redis adapter is ratelimit.RedisLoginThrottle;
// tests use mock.LoginThrottle.
type LoginThrottle interface {
	// Failures returns the current failure count for key (0 if none).
	Failures(ctx context.Context, key string) (int64, error)
	// RecordFailure adds one failure and (re)sets the counter to expire after
	// ttl, returning the new count.
	RecordFailure(ctx context.Context, key string, ttl time.Duration) (int64, error)
	// Reset clears the counter.
	Reset(ctx context.Context, key string) error
}

// LoginGuard locks an account after too many failed sign-in attempts
// (ADR-027, SECURITY.md §3.7). The per-IP rate limit stops one client from
// guessing quickly; this stops many clients guessing one account's password.
//
//   - Keyed by the normalized email, hashed, so a lockout behaves identically
//     whether or not the account exists (no enumeration) and no raw email is
//     stored in Redis.
//   - The counter expires lockout after the latest failure. Reaching
//     maxAttempts locks the account for that long; attempts during the lock
//     are refused before the password is checked, so they reveal nothing and
//     don't extend it.
//   - A successful sign-in resets the counter.
//   - If the store is unavailable the guard fails open and logs: the per-IP
//     limit (with its in-process fallback) still applies.
type LoginGuard struct {
	store       LoginThrottle
	maxAttempts int64
	lockout     time.Duration
	log         *zap.Logger
}

// NewLoginGuard creates a LoginGuard that locks an account for lockout after
// maxAttempts consecutive failures.
func NewLoginGuard(store LoginThrottle, maxAttempts int, lockout time.Duration, log *zap.Logger) *LoginGuard {
	return &LoginGuard{store: store, maxAttempts: int64(maxAttempts), lockout: lockout, log: log}
}

// loginGuardKey derives the counter key for an email: lowercased and trimmed
// (emails are case-insensitive, users.email is CITEXT), then SHA-256 hashed.
func loginGuardKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(sum[:])
}

// Check returns ErrAccountLocked if email is currently locked out.
func (g *LoginGuard) Check(ctx context.Context, email string) error {
	n, err := g.store.Failures(ctx, loginGuardKey(email))
	if err != nil {
		g.log.Warn("login guard unavailable; skipping lockout check", zap.Error(err))
		return nil
	}
	if n >= g.maxAttempts {
		return ErrAccountLocked
	}
	return nil
}

// Failed records a failed attempt for email.
func (g *LoginGuard) Failed(ctx context.Context, email string) {
	if _, err := g.store.RecordFailure(ctx, loginGuardKey(email), g.lockout); err != nil {
		g.log.Warn("login guard unavailable; failed attempt not recorded", zap.Error(err))
	}
}

// Succeeded clears email's failure count.
func (g *LoginGuard) Succeeded(ctx context.Context, email string) {
	if err := g.store.Reset(ctx, loginGuardKey(email)); err != nil {
		g.log.Warn("login guard unavailable; failure count not reset", zap.Error(err))
	}
}
