package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// loginKeyPrefix namespaces the failed-login counters. Keys are SHA-256
// hashes of the normalized email (service.LoginGuard derives them), so no
// email address is stored in Redis.
const loginKeyPrefix = "loginfail:"

// RedisLoginThrottle is the Redis adapter for service.LoginThrottle: one
// counter per account key, shared by every API instance (ADR-027).
type RedisLoginThrottle struct {
	client redis.Cmdable
}

// NewRedisLoginThrottle creates a RedisLoginThrottle over client.
func NewRedisLoginThrottle(client redis.Cmdable) *RedisLoginThrottle {
	return &RedisLoginThrottle{client: client}
}

// Failures returns the current failure count for key, or 0 if there is none.
func (t *RedisLoginThrottle) Failures(ctx context.Context, key string) (int64, error) {
	n, err := t.client.Get(ctx, loginKeyPrefix+key).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("login throttle get: %w", err)
	}
	return n, nil
}

// RecordFailure adds one failure and resets the counter's expiry to ttl, in
// one MULTI/EXEC so the counter can never be left without an expiry.
func (t *RedisLoginThrottle) RecordFailure(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	k := loginKeyPrefix + key
	pipe := t.client.TxPipeline()
	incr := pipe.Incr(ctx, k)
	pipe.Expire(ctx, k, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("login throttle record: %w", err)
	}
	return incr.Val(), nil
}

// Reset clears the counter for key.
func (t *RedisLoginThrottle) Reset(ctx context.Context, key string) error {
	if err := t.client.Del(ctx, loginKeyPrefix+key).Err(); err != nil {
		return fmt.Errorf("login throttle reset: %w", err)
	}
	return nil
}
