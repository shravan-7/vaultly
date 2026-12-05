package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// loginKeyPrefix namespaces the sign-in attempt counters. Keys are SHA-256
// hashes of the normalized email (service.LoginGuard derives them), so no
// email address is stored in Redis.
const loginKeyPrefix = "loginfail:"

// attemptScript increments the counter and, while it is still within the
// limit, (re)sets its expiry. It runs atomically in Redis, so concurrent
// sign-in attempts each get a distinct count: no two can both see a count
// under the limit after it has been reached. Past the limit the expiry is
// left alone, so attempts during a lockout don't extend it.
//
// KEYS[1] = counter key; ARGV[1] = max attempts; ARGV[2] = ttl in ms.
var attemptScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n <= tonumber(ARGV[1]) then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return n
`)

// RedisLoginThrottle is the Redis adapter for service.LoginThrottle: one
// counter per account key, shared by every API instance (ADR-027).
type RedisLoginThrottle struct {
	client redis.Cmdable
}

// NewRedisLoginThrottle creates a RedisLoginThrottle over client.
func NewRedisLoginThrottle(client redis.Cmdable) *RedisLoginThrottle {
	return &RedisLoginThrottle{client: client}
}

// Attempt atomically records one attempt and returns the new count.
func (t *RedisLoginThrottle) Attempt(ctx context.Context, key string, maxAttempts int64, ttl time.Duration) (int64, error) {
	n, err := attemptScript.Run(ctx, t.client, []string{loginKeyPrefix + key}, maxAttempts, ttl.Milliseconds()).Int64()
	if err != nil {
		return 0, fmt.Errorf("login throttle attempt: %w", err)
	}
	return n, nil
}

// Reset clears the counter for key.
func (t *RedisLoginThrottle) Reset(ctx context.Context, key string) error {
	if err := t.client.Del(ctx, loginKeyPrefix+key).Err(); err != nil {
		return fmt.Errorf("login throttle reset: %w", err)
	}
	return nil
}
