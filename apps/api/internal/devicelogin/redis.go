// Package devicelogin keeps the CLI's pending browser sign-ins in Redis
// (Slice 8.2, ADR-066). Nothing here outlives DeviceLoginTTL.
package devicelogin

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/shravan-7/vaultly/internal/service"
)

// RedisStore satisfies service.DeviceLoginStore. A request is a hash under
// its device code's hash; the user code points to it. Both keys carry the
// {dl} hash tag, so the scripts' keys share a cluster slot.
type RedisStore struct {
	rdb redis.UniversalClient
	now func() time.Time
}

// NewRedisStore returns a RedisStore.
func NewRedisStore(rdb redis.UniversalClient) *RedisStore {
	return &RedisStore{rdb: rdb, now: time.Now}
}

func deviceKey(hash []byte) string { return "{dl}:dev:" + hex.EncodeToString(hash) }
func userKey(code string) string   { return "{dl}:user:" + code }
func deviceKeyHex(h string) string { return "{dl}:dev:" + h }
func ms(t time.Time) string        { return strconv.FormatInt(t.UnixMilli(), 10) }
func fromMS(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(n).UTC()
}

// createScript claims the user code, then stores the request; a taken
// code stores nothing.
var createScript = redis.NewScript(`
if not redis.call("SET", KEYS[1], ARGV[1], "NX", "PX", ARGV[2]) then return 0 end
redis.call("HSET", KEYS[2], "code", ARGV[3], "state", "pending", "uid", "",
  "ip", ARGV[4], "ua", ARGV[5], "created", ARGV[6], "expires", ARGV[7], "polled", "0")
redis.call("PEXPIRE", KEYS[2], ARGV[2])
return 1
`)

// Create stores a pending request.
func (s *RedisStore) Create(ctx context.Context, deviceHash []byte, userCode string, req *service.DeviceLoginRequest, ttl time.Duration) (bool, error) {
	n, err := createScript.Run(ctx, s.rdb, []string{userKey(userCode), deviceKey(deviceHash)},
		hex.EncodeToString(deviceHash), ttl.Milliseconds(), userCode, req.IPAddress, req.UserAgent,
		ms(req.CreatedAt), ms(req.ExpiresAt)).Int()
	return n == 1, err
}

// request reads the request behind a user code, in any state.
func (s *RedisStore) request(ctx context.Context, userCode string) (devHex string, fields map[string]string, err error) {
	devHex, err = s.rdb.Get(ctx, userKey(userCode)).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil, service.ErrDeviceLoginNotFound
	}
	if err != nil {
		return "", nil, err
	}
	fields, err = s.rdb.HGetAll(ctx, deviceKeyHex(devHex)).Result()
	if err != nil {
		return "", nil, err
	}
	if len(fields) == 0 {
		return "", nil, service.ErrDeviceLoginNotFound
	}
	return devHex, fields, nil
}

// Lookup returns a pending request; any other state is not found.
func (s *RedisStore) Lookup(ctx context.Context, userCode string) (service.DeviceLoginRequest, error) {
	_, f, err := s.request(ctx, userCode)
	if err != nil {
		return service.DeviceLoginRequest{}, err
	}
	if f["state"] != service.DeviceLoginPending {
		return service.DeviceLoginRequest{}, service.ErrDeviceLoginNotFound
	}
	return service.DeviceLoginRequest{
		UserCode: f["code"], IPAddress: f["ip"], UserAgent: f["ua"],
		CreatedAt: fromMS(f["created"]), ExpiresAt: fromMS(f["expires"]),
	}, nil
}

// decideScript decides a request only while it's pending: one decision.
var decideScript = redis.NewScript(`
if redis.call("HGET", KEYS[1], "state") ~= "pending" then return 0 end
redis.call("HSET", KEYS[1], "state", ARGV[1], "uid", ARGV[2], "pw", ARGV[3])
return 1
`)

// Decide approves or denies a pending request.
func (s *RedisStore) Decide(ctx context.Context, userCode, state string, by service.DeviceLoginApproval) error {
	devHex, _, err := s.request(ctx, userCode)
	if err != nil {
		return err
	}
	uid := ""
	if by.UserID != uuid.Nil {
		uid = by.UserID.String()
	}
	n, err := decideScript.Run(ctx, s.rdb, []string{deviceKeyHex(devHex)}, state, uid, by.Password).Int()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrDeviceLoginNotFound
	}
	return nil
}

// pollScript answers one poll. Pending: too soon after the last poll is
// slow_down. Approved: the request is leased (issuing) to this poll, which
// ends it with Finish once the session is issued, or hands it back with
// Release if that failed; other polls meanwhile wait as if pending, so an
// approval yields one session. Denied: deleted as it's answered.
var pollScript = redis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 0 then return false end
local state = redis.call("HGET", KEYS[1], "state")
if state == "issuing" then return {"pending", "", ""} end
if state == "approved" then
  redis.call("HSET", KEYS[1], "state", "issuing")
  return {state, redis.call("HGET", KEYS[1], "uid"), redis.call("HGET", KEYS[1], "pw") or ""}
end
if state == "pending" then
  local polled = tonumber(redis.call("HGET", KEYS[1], "polled")) or 0
  if tonumber(ARGV[1]) - polled < tonumber(ARGV[2]) then return {"slow_down", "", ""} end
  redis.call("HSET", KEYS[1], "polled", ARGV[1])
  return {"pending", "", ""}
end
local uid = redis.call("HGET", KEYS[1], "uid")
redis.call("DEL", KEYS[1])
return {state, uid, ""}
`)

// releaseScript hands a leased approval back.
var releaseScript = redis.NewScript(`
if redis.call("HGET", KEYS[1], "state") == "issuing" then
  redis.call("HSET", KEYS[1], "state", "approved")
end
return 1
`)

// Finish ends a request whose session was issued.
func (s *RedisStore) Finish(ctx context.Context, deviceHash []byte) error {
	return s.rdb.Del(ctx, deviceKey(deviceHash)).Err()
}

// Release hands a leased approval back, for the next poll to collect.
func (s *RedisStore) Release(ctx context.Context, deviceHash []byte) error {
	return releaseScript.Run(ctx, s.rdb, []string{deviceKey(deviceHash)}).Err()
}

// Poll reports the request's state for its device code.
func (s *RedisStore) Poll(ctx context.Context, deviceHash []byte, interval time.Duration) (string, service.DeviceLoginApproval, error) {
	res, err := pollScript.Run(ctx, s.rdb, []string{deviceKey(deviceHash)}, s.now().UnixMilli(), interval.Milliseconds()).StringSlice()
	if errors.Is(err, redis.Nil) {
		return "", service.DeviceLoginApproval{}, service.ErrDeviceLoginNotFound
	}
	if err != nil {
		return "", service.DeviceLoginApproval{}, err
	}
	if len(res) != 3 {
		return "", service.DeviceLoginApproval{}, service.ErrDeviceLoginNotFound
	}
	switch res[0] {
	case "slow_down":
		return "", service.DeviceLoginApproval{}, service.ErrDeviceLoginSlowDown
	case service.DeviceLoginApproved:
		userID, parseErr := uuid.Parse(res[1])
		if parseErr != nil {
			return "", service.DeviceLoginApproval{}, service.ErrDeviceLoginNotFound
		}
		return res[0], service.DeviceLoginApproval{UserID: userID, Password: res[2]}, nil
	default:
		return res[0], service.DeviceLoginApproval{}, nil
	}
}
