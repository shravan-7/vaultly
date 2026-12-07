package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// VaultGrantStore is an in-memory service.VaultGrantStore with the postgres
// store's one-unrevoked-grant rule. Locks are no-ops; FullAccess is whatever
// the test sets.
type VaultGrantStore struct {
	mu         sync.Mutex
	grants     map[uuid.UUID]*grantRow
	FullAccess []service.Member
}

type grantRow struct {
	service.VaultGrant
	revoked bool
}

// NewVaultGrantStore returns an empty grant store.
func NewVaultGrantStore() *VaultGrantStore {
	return &VaultGrantStore{grants: map[uuid.UUID]*grantRow{}}
}

func (s *VaultGrantStore) unrevoked(vaultID, userID uuid.UUID) *grantRow {
	for _, g := range s.grants {
		if !g.revoked && g.VaultID == vaultID && g.UserID == userID {
			return g
		}
	}
	return nil
}

func (s *VaultGrantStore) LockUnrevoked(_ context.Context, vaultID, userID uuid.UUID) (service.VaultGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g := s.unrevoked(vaultID, userID); g != nil {
		return g.VaultGrant, nil
	}
	return service.VaultGrant{}, service.ErrVaultGrantNotFound
}

func (s *VaultGrantStore) HoldLive(_ context.Context, vaultID, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.unrevoked(vaultID, userID)
	if g == nil || (g.ExpiresAt != nil && !g.ExpiresAt.After(time.Now())) {
		return service.ErrVaultAccessDenied
	}
	return nil
}

func (s *VaultGrantStore) Create(_ context.Context, g *service.VaultGrant) (service.VaultGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unrevoked(g.VaultID, g.UserID) != nil {
		return service.VaultGrant{}, service.ErrVaultGrantExists
	}
	row := &grantRow{VaultGrant: *g}
	row.ID, row.CreatedAt = uuid.New(), time.Now()
	s.grants[row.ID] = row
	return row.VaultGrant, nil
}

// Put stores a grant as is (for an already-expired one, say).
func (s *VaultGrantStore) Put(g *service.VaultGrant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := &grantRow{VaultGrant: *g}
	if row.ID == uuid.Nil {
		row.ID = uuid.New()
	}
	s.grants[row.ID] = row
}

func (s *VaultGrantStore) Revoke(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[id]
	if !ok || g.revoked {
		return service.ErrVaultGrantNotFound
	}
	g.revoked = true
	return nil
}

func (s *VaultGrantStore) RevokeAllFor(_ context.Context, workspaceID, userID uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, g := range s.grants {
		if !g.revoked && g.WorkspaceID == workspaceID && g.UserID == userID {
			g.revoked = true
			n++
		}
	}
	return n, nil
}

func (s *VaultGrantStore) ListLive(_ context.Context, workspaceID, vaultID uuid.UUID) ([]service.VaultGrantView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []service.VaultGrantView{}
	now := time.Now()
	for _, g := range s.grants {
		if !g.revoked && g.WorkspaceID == workspaceID && g.VaultID == vaultID &&
			(g.ExpiresAt == nil || g.ExpiresAt.After(now)) {
			out = append(out, service.VaultGrantView{VaultGrant: g.VaultGrant})
		}
	}
	return out, nil
}

func (s *VaultGrantStore) ListFullAccess(_ context.Context, _ uuid.UUID) ([]service.Member, error) {
	return s.FullAccess, nil
}
