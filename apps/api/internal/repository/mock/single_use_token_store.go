package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// suToken is the in-memory row for a single-use token, tracking the consumed
// (used) state that the SQL query filters on.
type suToken struct {
	service.OpaqueToken
	kind service.SingleUseKind
	used bool
}

// SingleUseTokenStore is an in-memory implementation of
// service.SingleUseTokenStore for testing. One store holds all kinds; the kind
// selects the logical partition.
type SingleUseTokenStore struct {
	mu     sync.RWMutex
	byHash map[string]*suToken // key: kind + "\x00" + hash
}

// NewSingleUseTokenStore creates a new in-memory single-use token store.
func NewSingleUseTokenStore() *SingleUseTokenStore {
	return &SingleUseTokenStore{
		byHash: make(map[string]*suToken),
	}
}

func suKey(kind service.SingleUseKind, hash string) string {
	return string(kind) + "\x00" + hash
}

func (s *SingleUseTokenStore) Create(ctx context.Context, kind service.SingleUseKind, userID uuid.UUID, tokenHash string, expiresAt time.Time) (service.OpaqueToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tok := &suToken{
		OpaqueToken: service.OpaqueToken{
			ID:        uuid.New(),
			UserID:    userID,
			TokenHash: tokenHash,
			ExpiresAt: expiresAt,
		},
		kind: kind,
	}
	s.byHash[suKey(kind, tokenHash)] = tok
	return tok.OpaqueToken, nil
}

func (s *SingleUseTokenStore) GetActiveByHash(ctx context.Context, kind service.SingleUseKind, tokenHash string) (service.OpaqueToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tok, exists := s.byHash[suKey(kind, tokenHash)]
	if !exists {
		return service.OpaqueToken{}, service.ErrUserNotFound
	}
	// Mirror the SQL query's used/expired filter — only unused, unexpired
	// tokens are "active". Used/expired/missing are uniformly "not found".
	if tok.used || tok.ExpiresAt.Before(time.Now()) {
		return service.OpaqueToken{}, service.ErrUserNotFound
	}
	return tok.OpaqueToken, nil
}

func (s *SingleUseTokenStore) MarkUsed(ctx context.Context, kind service.SingleUseKind, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, tok := range s.byHash {
		if tok.kind == kind && tok.ID == id {
			tok.used = true
			return nil
		}
	}
	return service.ErrUserNotFound
}

func (s *SingleUseTokenStore) RevokeAllForUser(ctx context.Context, kind service.SingleUseKind, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if kind == service.KindEmailVerification {
		// No bulk-revoke flow for verification tokens today.
		return nil
	}
	for _, tok := range s.byHash {
		if tok.kind == kind && tok.UserID == userID && !tok.used {
			tok.used = true
		}
	}
	return nil
}
