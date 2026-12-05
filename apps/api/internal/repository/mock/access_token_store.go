package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// AccessTokenStore is an in-memory service.AccessTokenRevocationStore for
// testing. It mirrors the postgres adapter's semantics: an idempotent jti
// denylist with expiry-based purge, and a monotonic per-user cutoff that
// revokes tokens issued at or before it. Safe for concurrent use.
type AccessTokenStore struct {
	mu      sync.RWMutex
	revoked map[uuid.UUID]time.Time // jti → token expiry
	cutoffs map[uuid.UUID]time.Time // user id → access_tokens_revoked_at

	// Err, when set, is returned by every method (store-outage tests).
	Err error
}

// NewAccessTokenStore creates an empty in-memory access-token store.
func NewAccessTokenStore() *AccessTokenStore {
	return &AccessTokenStore{
		revoked: make(map[uuid.UUID]time.Time),
		cutoffs: make(map[uuid.UUID]time.Time),
	}
}

func (s *AccessTokenStore) RevokeAccessToken(_ context.Context, jti, _ uuid.UUID, expiresAt time.Time) error {
	if s.Err != nil {
		return s.Err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.revoked[jti]; !exists {
		s.revoked[jti] = expiresAt
	}
	return nil
}

func (s *AccessTokenStore) PurgeExpired(_ context.Context) error {
	if s.Err != nil {
		return s.Err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for jti, exp := range s.revoked {
		if exp.Before(now) {
			delete(s.revoked, jti)
		}
	}
	return nil
}

func (s *AccessTokenStore) RevokeAllForUser(_ context.Context, userID uuid.UUID, revokedAt time.Time) error {
	if s.Err != nil {
		return s.Err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.cutoffs[userID]; !ok || revokedAt.After(cur) {
		s.cutoffs[userID] = revokedAt
	}
	return nil
}

func (s *AccessTokenStore) IsRevoked(_ context.Context, jti, userID uuid.UUID, issuedAt time.Time) (bool, error) {
	if s.Err != nil {
		return false, s.Err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.revoked[jti]; ok {
		return true, nil
	}
	cutoff, ok := s.cutoffs[userID]
	return ok && !cutoff.Before(issuedAt), nil
}

// Denylisted reports whether jti is on the denylist (test inspection).
func (s *AccessTokenStore) Denylisted(jti uuid.UUID) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.revoked[jti]
	return ok
}
