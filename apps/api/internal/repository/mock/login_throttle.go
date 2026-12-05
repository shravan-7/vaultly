package mock

import (
	"context"
	"sync"
	"time"
)

// LoginThrottle is an in-memory service.LoginThrottle for tests. Expiry is
// not modeled (tests that need it run against real Redis); Err, when set, is
// returned by every method.
type LoginThrottle struct {
	mu     sync.Mutex
	counts map[string]int64
	Err    error
}

// NewLoginThrottle creates an empty LoginThrottle.
func NewLoginThrottle() *LoginThrottle {
	return &LoginThrottle{counts: make(map[string]int64)}
}

func (t *LoginThrottle) Failures(_ context.Context, key string) (int64, error) {
	if t.Err != nil {
		return 0, t.Err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.counts[key], nil
}

func (t *LoginThrottle) RecordFailure(_ context.Context, key string, _ time.Duration) (int64, error) {
	if t.Err != nil {
		return 0, t.Err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.counts[key]++
	return t.counts[key], nil
}

func (t *LoginThrottle) Reset(_ context.Context, key string) error {
	if t.Err != nil {
		return t.Err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.counts, key)
	return nil
}
