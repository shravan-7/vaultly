package middleware

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// Rate-limit response headers, in Go's canonical form (header names are
// case-insensitive; PRD §17 writes them as X-RateLimit-*).
const (
	HeaderRateLimitLimit     = "X-Ratelimit-Limit"
	HeaderRateLimitRemaining = "X-Ratelimit-Remaining"
	HeaderRateLimitReset     = "X-Ratelimit-Reset"
)

// RateLimitStore counts requests per key in fixed windows. The production
// adapter is ratelimit.RedisStore (shared across API instances); tests supply
// an in-memory stub.
type RateLimitStore interface {
	// Hit records one request for key in the current window and returns the
	// window's count so far and when the window resets.
	Hit(ctx context.Context, key string, window time.Duration) (count int64, resetAt time.Time, err error)
}

// RateLimit limits each client IP to limit requests per window across every
// route it wraps (ADR-026, PRD §17). scope names the bucket, so different
// route groups can have separate limits.
//
// Every response carries X-RateLimit-Limit / -Remaining / -Reset (unix
// seconds). Over the limit, the request is refused with 429
// rate_limit_exceeded and a Retry-After header, and never reaches the handler.
//
// The client IP comes from the RealIP middleware, so X-Forwarded-For counts
// only from trusted proxies (ADR-020) and a client can't dodge the limit by
// forging it.
//
// If the store is unreachable the request is allowed (fail open) and the
// error is logged. Rate limiting is abuse protection, not authentication; a
// Redis outage should not take sign-in down with it.
func RateLimit(store RateLimitStore, scope string, limit int, window time.Duration, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := ClientIPFromContext(r.Context())
			count, resetAt, err := store.Hit(r.Context(), scope+":"+ip, window)
			if err != nil {
				log.Warn("rate limit store unavailable; allowing request",
					zap.String("scope", scope), zap.Error(err))
				next.ServeHTTP(w, r)
				return
			}

			remaining := max(int64(limit)-count, 0)
			h := w.Header()
			h.Set(HeaderRateLimitLimit, strconv.Itoa(limit))
			h.Set(HeaderRateLimitRemaining, strconv.FormatInt(remaining, 10))
			h.Set(HeaderRateLimitReset, strconv.FormatInt(resetAt.Unix(), 10))

			if count > int64(limit) {
				retryAfter := max(int64(math.Ceil(time.Until(resetAt).Seconds())), 1)
				h.Set("Retry-After", strconv.FormatInt(retryAfter, 10))
				response.Error(w, apperrors.New(apperrors.ErrRateLimitExceeded,
					"Too many requests. Please try again later.", http.StatusTooManyRequests))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
