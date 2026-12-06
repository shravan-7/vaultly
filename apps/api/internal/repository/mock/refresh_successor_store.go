package mock

import (
	"context"
	"sync"
	"time"
)

// RefreshSuccessorStore is an in-memory service.RefreshSuccessorStore (TTL
// ignored; tests step the service clock instead).
type RefreshSuccessorStore struct {
	mu   sync.Mutex
	kept map[string]string
}

// NewRefreshSuccessorStore returns an empty store.
func NewRefreshSuccessorStore() *RefreshSuccessorStore {
	return &RefreshSuccessorStore{kept: map[string]string{}}
}

func (s *RefreshSuccessorStore) Put(_ context.Context, oldTokenHash, sealed string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept[oldTokenHash] = sealed
	return nil
}

func (s *RefreshSuccessorStore) Take(_ context.Context, oldTokenHash string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.kept[oldTokenHash]
	delete(s.kept, oldTokenHash)
	return v, nil
}

// Sealed returns what's kept for oldTokenHash, so tests can check it holds
// no plaintext token.
func (s *RefreshSuccessorStore) Sealed(oldTokenHash string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kept[oldTokenHash]
}
