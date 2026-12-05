package database

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// Redis wraps a go-redis client (ADR-026). Like Pool for Postgres, it is the
// one place that knows how the connection is built. Its Ping returns a plain
// error, so it satisfies the readiness probe's one-method Pinger port.
type Redis struct {
	*redis.Client
}

// NewRedis connects to REDIS_URL with the configured retry budget and pool
// size, and pings once so a bad URL or password fails at startup rather than
// on the first rate-limited request.
func NewRedis(ctx context.Context, redisURL string, maxRetries, poolSize int) (*Redis, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse redis url: %w", err)
	}
	opts.MaxRetries = maxRetries
	opts.PoolSize = poolSize

	client := redis.NewClient(opts)
	r := &Redis{Client: client}
	if err := r.Ping(ctx); err != nil {
		_ = client.Close() //nolint:errcheck // the ping error is the one worth returning
		return nil, fmt.Errorf("failed to ping redis: %w", err)
	}
	return r, nil
}

// Ping checks the connection, returning a plain error (go-redis returns a
// *StatusCmd).
func (r *Redis) Ping(ctx context.Context) error {
	return r.Client.Ping(ctx).Err()
}
