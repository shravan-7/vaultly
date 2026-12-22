package live

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// holdFor is how long a stream counts without being renewed, so those of an
// instance that died stop counting.
const holdFor = 90 * time.Second

// Limiter counts each user's open streams across API instances.
type Limiter struct {
	rdb *redis.Client
	max int
}

// NewLimiter allows each user most streams at once.
func NewLimiter(rdb *redis.Client, most int) *Limiter {
	return &Limiter{rdb: rdb, max: most}
}

func streamsKey(user uuid.UUID) string { return "live:streams:" + user.String() }

// hold counts a stream, or renews it: ARGV is its id, the limit and holdFor
// in milliseconds. 0 when the user is at the limit.
var hold = redis.NewScript(`
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
if not redis.call('ZSCORE', KEYS[1], ARGV[1]) and redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[2]) then
  return 0
end
redis.call('ZADD', KEYS[1], now + ARGV[3], ARGV[1])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return 1`)

// Hold counts stream id as the user's, or renews it; false when they have
// as many as they may.
func (l *Limiter) Hold(ctx context.Context, user, id uuid.UUID) (bool, error) {
	n, err := hold.Run(ctx, l.rdb, []string{streamsKey(user)}, id.String(), l.max, holdFor.Milliseconds()).Int()
	if err != nil {
		return false, fmt.Errorf("count live streams: %w", err)
	}
	return n == 1, nil
}

// Release stops counting a stream.
func (l *Limiter) Release(ctx context.Context, user, id uuid.UUID) error {
	return l.rdb.ZRem(ctx, streamsKey(user), id.String()).Err()
}
