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
func (s *RedisStore) Create(ctx context.Context, c service.MFAChallenge, ttl time.Duration) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	k := key(token)
	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, k, "uid", c.UserID.String(), "pw", c.Password, "by_pw", c.ByPassword, "n", 0)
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
return {redis.call("HGET", KEYS[1], "uid"), n, redis.call("HGET", KEYS[1], "pw") or "", redis.call("HGET", KEYS[1], "by_pw") or "0"}
`)

// Attempt counts one attempt and returns the challenge and the attempt
// number.
func (s *RedisStore) Attempt(ctx context.Context, token string) (service.MFAChallenge, int, error) {
	if token == "" {
		return service.MFAChallenge{}, 0, service.ErrMFAChallengeInvalid
	}
	res, err := attemptScript.Run(ctx, s.rdb, []string{key(token)}).Slice()
	if errors.Is(err, redis.Nil) {
		return service.MFAChallenge{}, 0, service.ErrMFAChallengeInvalid
	}
	if err != nil {
		return service.MFAChallenge{}, 0, err
	}
	n, ok := res[1].(int64)
	if !ok {
		return service.MFAChallenge{}, 0, service.ErrMFAChallengeInvalid
	}
	c, err := challenge(res[0], res[2], res[3])
	return c, int(n), err
}

// Consume ends the challenge; true only for the call that removed it.
func (s *RedisStore) Consume(ctx context.Context, token string) (bool, error) {
	n, err := s.rdb.Del(ctx, key(token)).Result()
	return n == 1, err
}

// Peek returns the challenge without counting an attempt.
func (s *RedisStore) Peek(ctx context.Context, token string) (service.MFAChallenge, error) {
	if token == "" {
		return service.MFAChallenge{}, service.ErrMFAChallengeInvalid
	}
	f, err := s.rdb.HMGet(ctx, key(token), "uid", "pw", "by_pw").Result()
	if err != nil {
		return service.MFAChallenge{}, err
	}
	return challenge(f[0], f[1], f[2])
}

// challenge reads the stored fields; a missing or malformed one is
// ErrMFAChallengeInvalid.
func challenge(uid, password, byPassword any) (service.MFAChallenge, error) {
	raw, okUID := uid.(string)
	mark, okMark := password.(string)
	userID, err := uuid.Parse(raw)
	if !okUID || !okMark || err != nil {
		return service.MFAChallenge{}, service.ErrMFAChallengeInvalid
	}
	return service.MFAChallenge{UserID: userID, Password: mark, ByPassword: byPassword == "1"}, nil
}

// EmailCodes satisfies service.EmailCodeStore (Slice 4.3): one code per user
// and purpose, kept as a SHA-256 hash bound to both, so a Redis dump shows
// no codes.
type EmailCodes struct {
	rdb redis.UniversalClient
}

// NewEmailCodes returns an EmailCodes store.
func NewEmailCodes(rdb redis.UniversalClient) *EmailCodes {
	return &EmailCodes{rdb: rdb}
}

func codeKey(userID uuid.UUID, purpose string) string {
	return "mfa:emailcode:" + purpose + ":" + userID.String()
}

func codeHash(userID uuid.UUID, purpose, code string) string {
	sum := sha256.Sum256([]byte("vaultly/email-code/v1:" + purpose + ":" + userID.String() + ":" + code))
	return hex.EncodeToString(sum[:])
}

// Put stores code, replacing any earlier one for userID and purpose.
func (e *EmailCodes) Put(ctx context.Context, userID uuid.UUID, purpose, code string, ttl time.Duration) error {
	return e.rdb.Set(ctx, codeKey(userID, purpose), codeHash(userID, purpose, code), ttl).Err()
}

// takeScript deletes the code only if it matches, atomically: a code
// works once, even if two requests race.
var takeScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  redis.call("DEL", KEYS[1])
  return 1
end
return 0
`)

// Take spends the code if it matches.
func (e *EmailCodes) Take(ctx context.Context, userID uuid.UUID, purpose, code string) (bool, error) {
	n, err := takeScript.Run(ctx, e.rdb, []string{codeKey(userID, purpose)}, codeHash(userID, purpose, code)).Int()
	return n == 1, err
}

// countScript counts and sets the window's expiry in one step, so a key
// can never be left counting forever.
var countScript = redis.NewScript(`
local n = redis.call("INCR", KEYS[1])
if redis.call("PTTL", KEYS[1]) < 0 then
  redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return n
`)

// CountSend counts a send in the window that starts with the first one.
func (e *EmailCodes) CountSend(ctx context.Context, userID uuid.UUID, window time.Duration) (int, error) {
	n, err := countScript.Run(ctx, e.rdb, []string{"mfa:emailsends:" + userID.String()}, window.Milliseconds()).Int()
	return n, err
}

// ReverifyMarks satisfies service.ReverifyMarks: one key per re-verified
// session, expiring with the window (Slice 4.4, ADR-051).
type ReverifyMarks struct {
	rdb redis.UniversalClient
}

// NewReverifyMarks returns a ReverifyMarks.
func NewReverifyMarks(rdb redis.UniversalClient) *ReverifyMarks {
	return &ReverifyMarks{rdb: rdb}
}

func reverifyKey(sessionID uuid.UUID) string { return "reverify:" + sessionID.String() }

// Mark records that the session re-verified, for ttl.
func (m *ReverifyMarks) Mark(ctx context.Context, sessionID uuid.UUID, ttl time.Duration) error {
	return m.rdb.Set(ctx, reverifyKey(sessionID), 1, ttl).Err()
}

// IsMarked reports whether the session's mark is still there.
func (m *ReverifyMarks) IsMarked(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	n, err := m.rdb.Exists(ctx, reverifyKey(sessionID)).Result()
	return n == 1, err
}
