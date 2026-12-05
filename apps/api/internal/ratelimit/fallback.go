package ratelimit

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Store is the counter contract shared by RedisStore, MemoryStore, and
// FallbackStore. It matches middleware.RateLimitStore.
type Store interface {
	Hit(ctx context.Context, key string, window time.Duration) (int64, time.Time, error)
}

// MemoryStore is an in-process fixed-window counter. It is the fallback used
// while Redis is unreachable: each API instance then enforces the limit on its
// own, rather than not at all. Expired windows are pruned whenever a new window
// starts, so memory stays bounded by the keys seen in the current window.
type MemoryStore struct {
	mu          sync.Mutex
	counts      map[string]int64
	windowStart time.Time
	now         func() time.Time
}

// NewMemoryStore creates an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{counts: make(map[string]int64), now: time.Now}
}

// Hit records one request for key in the current window. It never fails.
func (s *MemoryStore) Hit(_ context.Context, key string, window time.Duration) (int64, time.Time, error) {
	start := s.now().Truncate(window)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !start.Equal(s.windowStart) {
		s.counts = make(map[string]int64) // a new window: drop the old counts
		s.windowStart = start
	}
	s.counts[key]++
	return s.counts[key], start.Add(window), nil
}

// FallbackStore counts in primary (Redis, shared by every instance) and, when
// primary errors, in fallback (in-process memory). A Redis outage therefore
// degrades the limit from cluster-wide to per-instance instead of dropping it,
// and sign-in keeps working (ADR-026).
type FallbackStore struct {
	primary  Store
	fallback Store
	log      *zap.Logger
}

// NewFallbackStore creates a FallbackStore. log receives a warning for every
// request served by the fallback, so an outage is visible.
func NewFallbackStore(primary, fallback Store, log *zap.Logger) *FallbackStore {
	return &FallbackStore{primary: primary, fallback: fallback, log: log}
}

// Hit counts in primary, or in fallback if primary fails.
func (s *FallbackStore) Hit(ctx context.Context, key string, window time.Duration) (int64, time.Time, error) {
	count, resetAt, err := s.primary.Hit(ctx, key, window)
	if err == nil {
		return count, resetAt, nil
	}
	s.log.Warn("rate limit store unavailable; using in-process fallback", zap.Error(err))
	return s.fallback.Hit(ctx, key, window)
}
