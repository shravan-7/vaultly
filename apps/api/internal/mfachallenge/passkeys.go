package mfachallenge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/shravan-7/vaultly/internal/service"
)

// PasskeyCeremonies satisfies service.PasskeyCeremonies (Slice 12.2): one key
// per prompt, named by a hash of its token, gone once it's answered.
type PasskeyCeremonies struct {
	rdb redis.UniversalClient
}

// NewPasskeyCeremonies returns a PasskeyCeremonies.
func NewPasskeyCeremonies(rdb redis.UniversalClient) *PasskeyCeremonies {
	return &PasskeyCeremonies{rdb: rdb}
}

func ceremonyKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "passkey:ceremony:" + hex.EncodeToString(sum[:])
}

// Begin keeps c under token for ttl.
func (p *PasskeyCeremonies) Begin(ctx context.Context, token string, c *service.PasskeyCeremony, ttl time.Duration) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return p.rdb.Set(ctx, ceremonyKey(token), raw, ttl).Err()
}

// Take returns the ceremony and forgets it, atomically.
func (p *PasskeyCeremonies) Take(ctx context.Context, token string) (service.PasskeyCeremony, error) {
	var c service.PasskeyCeremony
	raw, err := p.rdb.GetDel(ctx, ceremonyKey(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return c, service.ErrPasskeyCeremonyExpired
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(raw, &c)
	return c, err
}
