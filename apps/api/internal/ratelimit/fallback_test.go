package ratelimit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestMemoryStore_CountsPerKeyAndResetsEachWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 10, 0, time.UTC)
	s := NewMemoryStore()
	s.now = func() time.Time { return now }
	ctx := context.Background()

	c, reset, err := s.Hit(ctx, "a", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, int64(1), c)
	assert.Equal(t, time.Date(2026, 1, 1, 12, 1, 0, 0, time.UTC), reset)

	c, _, _ = s.Hit(ctx, "a", time.Minute)
	assert.Equal(t, int64(2), c)
	c, _, _ = s.Hit(ctx, "b", time.Minute)
	assert.Equal(t, int64(1), c, "keys are counted separately")

	now = now.Add(time.Minute) // next window
	c, _, _ = s.Hit(ctx, "a", time.Minute)
	assert.Equal(t, int64(1), c, "a new window starts from zero")
	assert.Len(t, s.counts, 1, "the previous window's keys are pruned")
}

type failingStore struct{ calls int }

func (f *failingStore) Hit(context.Context, string, time.Duration) (int64, time.Time, error) {
	f.calls++
	return 0, time.Time{}, errors.New("redis down")
}

// While Redis is down the limit still applies, per instance, instead of
// being dropped (ADR-026).
func TestFallbackStore_UsesMemoryWhenPrimaryFails(t *testing.T) {
	primary := &failingStore{}
	s := NewFallbackStore(primary, NewMemoryStore(), zap.NewNop())
	ctx := context.Background()

	for want := int64(1); want <= 3; want++ {
		c, _, err := s.Hit(ctx, "auth:203.0.113.7", time.Minute)
		require.NoError(t, err)
		assert.Equal(t, want, c, "the fallback keeps counting")
	}
	assert.Equal(t, 3, primary.calls, "Redis is retried on every request, so recovery is immediate")
}
