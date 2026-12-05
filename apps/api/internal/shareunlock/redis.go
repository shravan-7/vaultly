// Package shareunlock keeps share-link unlock grants in Redis (ADR-036).
//
// A grant says "whoever holds this unlock token may reveal this link" for a
// few minutes. It is keyed by the link's token hash *and* the unlock token's
// hash, so an unlock benefits only the recipient who entered the password,
// not everyone else holding the link.
package shareunlock

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const keyPrefix = "share_unlock:"

// RedisStore implements service.ShareUnlockStore.
type RedisStore struct {
	rdb redis.UniversalClient
}

// NewRedisStore returns a RedisStore.
func NewRedisStore(rdb redis.UniversalClient) *RedisStore {
	return &RedisStore{rdb: rdb}
}

func key(linkTokenHash, unlockTokenHash string) string {
	return keyPrefix + linkTokenHash + ":" + unlockTokenHash
}

// Grant records an unlock that expires after ttl.
func (s *RedisStore) Grant(ctx context.Context, linkTokenHash, unlockTokenHash string, ttl time.Duration) error {
	return s.rdb.Set(ctx, key(linkTokenHash, unlockTokenHash), "1", ttl).Err()
}

// Check reports whether the unlock is still granted.
func (s *RedisStore) Check(ctx context.Context, linkTokenHash, unlockTokenHash string) (bool, error) {
	n, err := s.rdb.Exists(ctx, key(linkTokenHash, unlockTokenHash)).Result()
	return n == 1, err
}
