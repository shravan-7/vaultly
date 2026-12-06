// Package refreshsuccessor keeps, for a few seconds after a refresh-token
// rotation, the new token sealed under a key derived from the old one
// (ADR-037 §5). A reuse of the old token inside the grace window then gets
// the same successor back instead of a "retry".
package refreshsuccessor

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const keyPrefix = "refresh_successor:"

// RedisStore implements service.RefreshSuccessorStore.
type RedisStore struct {
	rdb redis.UniversalClient
}

// NewRedisStore returns a RedisStore.
func NewRedisStore(rdb redis.UniversalClient) *RedisStore {
	return &RedisStore{rdb: rdb}
}

// Put keeps the sealed successor of oldTokenHash for ttl.
func (s *RedisStore) Put(ctx context.Context, oldTokenHash, sealed string, ttl time.Duration) error {
	return s.rdb.Set(ctx, keyPrefix+oldTokenHash, sealed, ttl).Err()
}

// Take returns the sealed successor and deletes it atomically (GETDEL), or
// "" when there is none.
func (s *RedisStore) Take(ctx context.Context, oldTokenHash string) (string, error) {
	v, err := s.rdb.GetDel(ctx, keyPrefix+oldTokenHash).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return v, err
}
