// Package ratelimit holds the Redis-backed counter behind the API's rate
// limiting middleware (ADR-026).
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// keyPrefix namespaces every rate-limit key in Redis.
const keyPrefix = "ratelimit:"

// RedisStore counts requests per key in fixed windows aligned to the clock
// (e.g. 12:00:00–12:00:59 for a one-minute window). It satisfies
// middleware.RateLimitStore. Counts live in Redis, so every API instance
// shares them.
type RedisStore struct {
	client redis.Cmdable
	now    func() time.Time
}

// NewRedisStore creates a RedisStore over client.
func NewRedisStore(client redis.Cmdable) *RedisStore {
	return &RedisStore{client: client, now: time.Now}
}

// Hit records one request for key in the current window and returns the
// window's count so far and when the window ends.
//
// INCR and EXPIRE NX run in one MULTI/EXEC, so the counter can never be left
// without an expiry (a crash between the two would otherwise leave a key that
// throttles its client forever). NX sets the expiry only on the window's first
// hit. The expiry outlives the window by a second so a late request can't see
// a recycled key.
func (s *RedisStore) Hit(ctx context.Context, key string, window time.Duration) (int64, time.Time, error) {
	start := s.now().Truncate(window)
	resetAt := start.Add(window)
	windowKey := fmt.Sprintf("%s%s:%d", keyPrefix, key, start.Unix())

	pipe := s.client.TxPipeline()
	incr := pipe.Incr(ctx, windowKey)
	pipe.ExpireNX(ctx, windowKey, window+time.Second)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, resetAt, fmt.Errorf("rate limit hit %s: %w", key, err)
	}
	return incr.Val(), resetAt, nil
}
