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
	// ExpiredRequests are the requests ExpireRequest moved to expired.
	ExpiredRequests []uuid.UUID
}

type grantRow struct {
	service.VaultGrant
	revoked bool
	warned  bool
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

func (s *VaultGrantStore) SetExpiry(_ context.Context, id uuid.UUID, expiresAt *time.Time) (service.VaultGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[id]
	if !ok || g.revoked {
		return service.VaultGrant{}, service.ErrVaultGrantNotFound
	}
	g.ExpiresAt = expiresAt
	g.warned = false
	return g.VaultGrant, nil
}

// LockDue returns the unrevoked grants past their expiry. Names and emails
// are left empty.
func (s *VaultGrantStore) LockDue(_ context.Context, limit int) ([]service.EndingGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var out []service.EndingGrant
	for _, g := range s.grants {
		if len(out) < limit && !g.revoked && g.ExpiresAt != nil && !g.ExpiresAt.After(now) {
			out = append(out, service.EndingGrant{VaultGrant: g.VaultGrant, Notify: true})
		}
	}
	return out, nil
}

// ClaimWarnings claims the live grants ending within the hour, each once.
func (s *VaultGrantStore) ClaimWarnings(_ context.Context, limit int) ([]service.EndingGrant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var out []service.EndingGrant
	for _, g := range s.grants {
		if len(out) < limit && !g.revoked && !g.warned && g.ExpiresAt != nil &&
			g.ExpiresAt.After(now) && !g.ExpiresAt.After(now.Add(time.Hour)) {
			g.warned = true
			out = append(out, service.EndingGrant{VaultGrant: g.VaultGrant, Notify: true})
		}
	}
	return out, nil
}

// ExpireRequest records the request as expired.
func (s *VaultGrantStore) ExpireRequest(_ context.Context, requestID uuid.UUID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ExpiredRequests = append(s.ExpiredRequests, requestID)
	return true, nil
}

// SetRequestExpiry is a no-op.
func (s *VaultGrantStore) SetRequestExpiry(context.Context, uuid.UUID, *time.Time) error { return nil }

// LockAllFor is a no-op: the mock has no row locks.
func (s *VaultGrantStore) LockAllFor(context.Context, uuid.UUID, uuid.UUID) error { return nil }

// ListWorkspace returns the live grants matching f (no names), unpaged.
func (s *VaultGrantStore) ListWorkspace(_ context.Context, workspaceID uuid.UUID, f *service.GrantFilter, _, _ int) ([]service.GrantOverview, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var out []service.GrantOverview
	for _, g := range s.grants {
		if g.revoked || g.WorkspaceID != workspaceID || (g.ExpiresAt != nil && !g.ExpiresAt.After(now)) ||
			(f.VaultID != nil && g.VaultID != *f.VaultID) || (f.UserID != nil && g.UserID != *f.UserID) {
			continue
		}
		out = append(out, service.GrantOverview{VaultGrantView: service.VaultGrantView{VaultGrant: g.VaultGrant}})
	}
	return out, len(out), nil
}
