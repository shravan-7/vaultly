package middleware

import (
	"context"
	"math"
	"net/http"
	"net/netip"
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
// IPv6 clients are keyed by their /64 (see rateLimitClientKey), since one
// client typically controls the whole prefix.
//
// The production store (ratelimit.FallbackStore) falls back to an in-process
// counter while Redis is unreachable, so the limit degrades to per-instance
// rather than disappearing. Only if the store still errors is the request
// allowed (fail open) and the error logged: rate limiting is abuse
// protection, not authentication, and must not take sign-in down with it.
func RateLimit(store RateLimitStore, scope string, limit int, window time.Duration, log *zap.Logger) func(http.Handler) http.Handler {
	return rateLimit(store, scope, window, log,
		func(r *http.Request) (string, int, error) {
			return rateLimitClientKey(ClientIPFromContext(r.Context())), limit, nil
		})
}

// HealthChecksPerMinute is each person's budget of secret health checks.
const HealthChecksPerMinute = 10

// UserRateLimit limits each authenticated user to limit requests per window
// across every route it wraps, whatever IP the requests come from (PRD §17).
// The limit is the same for everyone (RATE_LIMIT_USER_RPM; there are no
// plans, ADR-056). Mount it after RequireAuth. If no user is on the context it
// keys by client IP rather than lumping everyone into one bucket. Headers, the
// 429, and fail-open behavior are the same as RateLimit.
func UserRateLimit(store RateLimitStore, scope string, limit int, window time.Duration, log *zap.Logger) func(http.Handler) http.Handler {
	return rateLimit(store, scope, window, log,
		func(r *http.Request) (string, int, error) {
			if userID, err := UserIDFromContext(r.Context()); err == nil {
				return userID.String(), limit, nil
			}
			return "ip:" + rateLimitClientKey(ClientIPFromContext(r.Context())), limit, nil
		})
}

// rateLimitSubject returns the bucket key (within the scope) and the limit
// for a request. An error means "count it, but don't enforce": the request is
// allowed and the error logged.
// ServiceTokenRateLimit is each service token's budget per window, apart
// from people's (Slice 8.1). A request without a token falls back to the
// client IP; ByPrincipal only sends token requests here.
func ServiceTokenRateLimit(store RateLimitStore, scope string, limit int, window time.Duration, log *zap.Logger) func(http.Handler) http.Handler {
	return rateLimit(store, scope, window, log,
		func(r *http.Request) (string, int, error) {
			if id, ok := ServiceTokenFromContext(r.Context()); ok {
				return id.TokenID.String(), limit, nil
			}
			return "ip:" + rateLimitClientKey(ClientIPFromContext(r.Context())), limit, nil
		})
}

type rateLimitSubject func(r *http.Request) (key string, limit int, err error)

// rateLimit is the shared fixed-window core behind RateLimit and
// UserRateLimit.
func rateLimit(store RateLimitStore, scope string, window time.Duration, log *zap.Logger, subject rateLimitSubject) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, limit, subjectErr := subject(r)
			count, resetAt, err := store.Hit(r.Context(), scope+":"+key, window)
			if err != nil || subjectErr != nil {
				log.Warn("rate limit not enforced; allowing request",
					zap.String("scope", scope), zap.NamedError("store_error", err), zap.NamedError("subject_error", subjectErr))
				next.ServeHTTP(w, r)
				return
			}

			remaining := max(int64(limit)-count, 0)
			h := w.Header()
			h.Set(HeaderRateLimitLimit, strconv.Itoa(limit))
			h.Set(HeaderRateLimitRemaining, strconv.FormatInt(remaining, 10))
			h.Set(HeaderRateLimitReset, strconv.FormatInt(resetAt.Unix(), 10))

			if count > int64(limit) {
				NoteLimit(r.Context(), scope)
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

// ipv6ClientPrefixBits is the IPv6 prefix treated as one client. ISPs and
// clouds routinely hand a single subscriber or VM a whole /64.
const ipv6ClientPrefixBits = 64

// rateLimitClientKey identifies the client a rate-limit budget belongs to.
// IPv4 (including IPv4-mapped IPv6) is keyed per address. IPv6 is keyed by
// its /64, because a client holding a /64 could otherwise rotate through 2^64
// addresses to dodge the limit. An unparseable value is used as-is.
func rateLimitClientKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	return netip.PrefixFrom(addr.WithZone(""), ipv6ClientPrefixBits).Masked().String()
}
