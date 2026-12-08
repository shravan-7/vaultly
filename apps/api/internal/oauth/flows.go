package oauth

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

// Flows satisfies service.OAuthFlows in Redis. Keys are hashes of the
// state and hand-off code, so a Redis dump can't finish anyone's sign-in,
// and GETDEL makes each single-use even when two requests race.
type Flows struct {
	rdb redis.UniversalClient
}

// NewFlows returns a Redis-backed flow store.
func NewFlows(rdb redis.UniversalClient) *Flows {
	return &Flows{rdb: rdb}
}

func flowKey(prefix, token string) string {
	sum := sha256.Sum256([]byte(token))
	return "oauth:" + prefix + ":" + hex.EncodeToString(sum[:])
}

// Begin keeps flow under state for ttl.
func (f *Flows) Begin(ctx context.Context, state string, flow *service.OAuthFlow, ttl time.Duration) error {
	raw, err := json.Marshal(flow)
	if err != nil {
		return err
	}
	return f.rdb.Set(ctx, flowKey("state", state), raw, ttl).Err()
}

// Take returns the flow and forgets it.
func (f *Flows) Take(ctx context.Context, state string) (service.OAuthFlow, error) {
	var flow service.OAuthFlow
	err := f.take(ctx, flowKey("state", state), &flow)
	return flow, err
}

// Hand keeps a checked sign-in under code for ttl.
func (f *Flows) Hand(ctx context.Context, code string, handoff service.OAuthHandoff, ttl time.Duration) error {
	raw, err := json.Marshal(handoff)
	if err != nil {
		return err
	}
	return f.rdb.Set(ctx, flowKey("handoff", code), raw, ttl).Err()
}

// Redeem returns the hand-off and forgets it.
func (f *Flows) Redeem(ctx context.Context, code string) (service.OAuthHandoff, error) {
	var handoff service.OAuthHandoff
	err := f.take(ctx, flowKey("handoff", code), &handoff)
	return handoff, err
}

func (f *Flows) take(ctx context.Context, key string, into any) error {
	raw, err := f.rdb.GetDel(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return service.ErrOAuthFlowInvalid
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, into) != nil {
		return service.ErrOAuthFlowInvalid
	}
	return nil
}
