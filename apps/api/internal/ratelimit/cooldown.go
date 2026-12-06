package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// cooldownKeyPrefix namespaces the cooldown markers.
const cooldownKeyPrefix = "cooldown:"

// RedisCooldown is the Redis adapter for service.EmailCooldown: a marker key
// per action that exists for the cooldown's length. Unlike Hit's fixed
// windows, the wait is always the full duration from the last start.
type RedisCooldown struct {
	client redis.Cmdable
}

// NewRedisCooldown creates a RedisCooldown over client.
func NewRedisCooldown(client redis.Cmdable) *RedisCooldown {
	return &RedisCooldown{client: client}
}

// Start sets the marker for key if it's absent (SET NX PX, atomic) and reports
// true. If a cooldown is already running it reports false and the time left.
func (c *RedisCooldown) Start(ctx context.Context, key string, d time.Duration) (started bool, retryAfter time.Duration, err error) {
	k := cooldownKeyPrefix + key
	ok, err := c.client.SetNX(ctx, k, 1, d).Result()
	if err != nil {
		return false, 0, fmt.Errorf("cooldown start: %w", err)
	}
	if ok {
		return true, 0, nil
	}
	left, err := c.client.PTTL(ctx, k).Result()
	if err != nil {
		return false, 0, fmt.Errorf("cooldown ttl: %w", err)
	}
	if left <= 0 {
		// Expired between the two calls: report a minimal wait rather than
		// racing a second SET.
		left = time.Second
	}
	return false, left, nil
}

// Release ends the cooldown for key.
func (c *RedisCooldown) Release(ctx context.Context, key string) error {
	if err := c.client.Del(ctx, cooldownKeyPrefix+key).Err(); err != nil {
		return fmt.Errorf("cooldown release: %w", err)
	}
	return nil
}
