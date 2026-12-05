package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// memoryRateStore is a fixed-window counter in memory, standing in for
// ratelimit.RedisStore (which the integration suite covers against real Redis).
type memoryRateStore struct {
	mu      sync.Mutex
	counts  map[string]int64
	resetAt time.Time
	err     error
	keys    []string
}

func newMemoryRateStore() *memoryRateStore {
	return &memoryRateStore{counts: map[string]int64{}, resetAt: time.Now().Add(30 * time.Second)}
}

func (s *memoryRateStore) Hit(_ context.Context, key string, _ time.Duration) (int64, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = append(s.keys, key)
	if s.err != nil {
		return 0, time.Time{}, s.err
	}
	s.counts[key]++
	return s.counts[key], s.resetAt, nil
}

// limitedHandler wraps an OK handler in RateLimit, recording whether it ran.
func limitedHandler(store middleware.RateLimitStore, limit int) (h http.Handler, calls *int) {
	calls = new(int)
	h = middleware.RateLimit(store, "auth", limit, time.Minute, zap.NewNop())(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			*calls++
			w.WriteHeader(http.StatusOK)
		}),
	)
	return h, calls
}

// fromIP sends one request whose resolved client IP (set by RealIP in
// production) is ip.
func fromIP(h http.Handler, ip string) *httptest.ResponseRecorder {
	ctx := middleware.WithClientIP(context.Background(), ip)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodPost, "/auth/login", nil))
	return w
}

func TestRateLimit_AllowsUpToLimitThen429(t *testing.T) {
	store := newMemoryRateStore()
	h, calls := limitedHandler(store, 3)

	for i := 1; i <= 3; i++ {
		w := fromIP(h, "203.0.113.7")
		require.Equal(t, http.StatusOK, w.Code, "request %d is within the limit", i)
		assert.Equal(t, "3", w.Header().Get(middleware.HeaderRateLimitLimit))
		assert.Equal(t, strconv.Itoa(3-i), w.Header().Get(middleware.HeaderRateLimitRemaining))
		assert.Equal(t, strconv.FormatInt(store.resetAt.Unix(), 10), w.Header().Get(middleware.HeaderRateLimitReset))
	}

	w := fromIP(h, "203.0.113.7")
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Contains(t, w.Body.String(), `"rate_limit_exceeded"`)
	assert.Equal(t, "0", w.Header().Get(middleware.HeaderRateLimitRemaining))
	retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.Positive(t, retryAfter)
	assert.Equal(t, 3, *calls, "the over-limit request must never reach the handler")
}

// The limit is per client IP: one address hitting it doesn't throttle another.
func TestRateLimit_IsPerClientIP(t *testing.T) {
	store := newMemoryRateStore()
	h, _ := limitedHandler(store, 1)

	require.Equal(t, http.StatusOK, fromIP(h, "203.0.113.7").Code)
	require.Equal(t, http.StatusTooManyRequests, fromIP(h, "203.0.113.7").Code)
	assert.Equal(t, http.StatusOK, fromIP(h, "198.51.100.9").Code, "a different IP has its own budget")
	assert.Equal(t, []string{"auth:203.0.113.7", "auth:203.0.113.7", "auth:198.51.100.9"}, store.keys,
		"keys are scoped by bucket and resolved client IP")
}

// A Redis outage must not take sign-in down: the request is allowed (fail open).
func TestRateLimit_StoreError_FailsOpen(t *testing.T) {
	store := newMemoryRateStore()
	store.err = errors.New("redis down")
	h, calls := limitedHandler(store, 1)

	for range 3 {
		assert.Equal(t, http.StatusOK, fromIP(h, "203.0.113.7").Code)
	}
	assert.Equal(t, 3, *calls)
}
