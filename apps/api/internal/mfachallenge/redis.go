// Package mfachallenge keeps sign-in challenges in Redis: the step between
// a correct password and the second factor (Slice 4.2, ADR-049).
package mfachallenge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/shravan-7/vaultly/internal/service"
)

// RedisStore satisfies service.MFAChallenges. Only a hash of each token is
// stored, so a Redis dump can't complete anyone's sign-in.
type RedisStore struct {
	rdb redis.UniversalClient
}

// NewRedisStore returns a RedisStore.
func NewRedisStore(rdb redis.UniversalClient) *RedisStore {
	return &RedisStore{rdb: rdb}
}

func key(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "mfa:challenge:" + hex.EncodeToString(sum[:])
}

// Create starts a challenge with a 256-bit random token.
func (s *RedisStore) Create(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	k := key(token)
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, k, "uid", userID.String(), "n", 0)
	pipe.Expire(ctx, k, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return "", err
	}
	return token, nil
}

// attemptScript counts an attempt only on a challenge that exists (HINCRBY
// alone would create one).
var attemptScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 0 then return false end
local n = redis.call("HINCRBY", KEYS[1], "n", 1)
return {redis.call("HGET", KEYS[1], "uid"), n}
`)

// Attempt counts one attempt and returns the challenge's user and the
// attempt number.
func (s *RedisStore) Attempt(ctx context.Context, token string) (uuid.UUID, int, error) {
	if token == "" {
		return uuid.Nil, 0, service.ErrMFAChallengeInvalid
	}
	res, err := attemptScript.Run(ctx, s.rdb, []string{key(token)}).Slice()
	if errors.Is(err, redis.Nil) {
		return uuid.Nil, 0, service.ErrMFAChallengeInvalid
	}
	if err != nil {
		return uuid.Nil, 0, err
	}
	raw, okUID := res[0].(string)
	n, okN := res[1].(int64)
	userID, err := uuid.Parse(raw)
	if !okUID || !okN || err != nil {
		return uuid.Nil, 0, service.ErrMFAChallengeInvalid
	}
	return userID, int(n), nil
}

// Consume ends the challenge; true only for the call that removed it.
func (s *RedisStore) Consume(ctx context.Context, token string) (bool, error) {
	n, err := s.rdb.Del(ctx, key(token)).Result()
	return n == 1, err
}
