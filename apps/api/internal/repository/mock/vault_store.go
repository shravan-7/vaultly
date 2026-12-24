package mock

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// VaultStore is an in-memory service.VaultStore with the postgres store's
// scoping and uniqueness rules: every lookup is by workspace, and names are
// unique per workspace case-insensitively among live vaults.
//
// Access: everyone can open every vault unless Deny says otherwise; the
// real rule (roles and grants) lives in the database and is covered by the
// integration tests.
type VaultStore struct {
	mu      sync.Mutex
	rows    map[uuid.UUID]*service.Vault
	deleted map[uuid.UUID]bool
	denied  map[[2]uuid.UUID]bool
}

// NewVaultStore returns an empty in-memory vault store.
func NewVaultStore() *VaultStore {
	return &VaultStore{rows: map[uuid.UUID]*service.Vault{}, deleted: map[uuid.UUID]bool{}, denied: map[[2]uuid.UUID]bool{}}
}

// Deny makes vaultID locked for userID.
func (s *VaultStore) Deny(vaultID, userID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.denied[[2]uuid.UUID{vaultID, userID}] = true
}

// CanOpen reports whether userID may open the live vault.
func (s *VaultStore) CanOpen(_ context.Context, workspaceID, vaultID, userID uuid.UUID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.live(workspaceID, vaultID); !ok {
		return false, service.ErrVaultNotFound
	}
	return !s.denied[[2]uuid.UUID{vaultID, userID}], nil
}

func (s *VaultStore) live(workspaceID, id uuid.UUID) (*service.Vault, bool) {
	v, ok := s.rows[id]
	if !ok || s.deleted[id] || v.WorkspaceID != workspaceID {
		return nil, false
	}
	return v, true
}

func (s *VaultStore) nameTaken(workspaceID, except uuid.UUID, name string) bool {
	for id, v := range s.rows {
		if id != except && !s.deleted[id] && v.WorkspaceID == workspaceID && strings.EqualFold(v.Name, name) {
			return true
		}
	}
	return false
}

func (s *VaultStore) Create(_ context.Context, workspaceID, createdBy uuid.UUID, name, description, color string) (service.Vault, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nameTaken(workspaceID, uuid.Nil, name) {
		return service.Vault{}, service.ErrVaultNameTaken
	}
	now := time.Now()
	v := &service.Vault{
		ID: uuid.New(), WorkspaceID: workspaceID, Name: name, Description: description,
		Color: color, CreatedBy: createdBy, CreatedAt: now, UpdatedAt: now,
	}
	s.rows[v.ID] = v
	return *v, nil
}

func (s *VaultStore) List(_ context.Context, workspaceID, userID uuid.UUID, search string, order service.VaultSort, limit, offset int) (service.VaultPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	needle := strings.ToLower(search)
	var all []service.Vault
	for id, v := range s.rows {
		if s.deleted[id] || v.WorkspaceID != workspaceID {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(v.Name), needle) &&
			!strings.Contains(strings.ToLower(v.Description), needle) {
			continue
		}
		out := *v
		out.CanOpen = !s.denied[[2]uuid.UUID{id, userID}]
		all = append(all, out)
	}
	sort.Slice(all, func(i, j int) bool {
		if order == service.VaultSortCreated {
			return all[i].CreatedAt.After(all[j].CreatedAt)
		}
		return strings.ToLower(all[i].Name) < strings.ToLower(all[j].Name)
	})
	page := service.VaultPage{Vaults: []service.Vault{}, Total: len(all)}
	if offset < len(all) {
		page.Vaults = all[offset:min(offset+limit, len(all))]
	}
	return page, nil
}

func (s *VaultStore) Get(_ context.Context, workspaceID, id uuid.UUID) (service.Vault, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.live(workspaceID, id)
	if !ok {
		return service.Vault{}, service.ErrVaultNotFound
	}
	return *v, nil
}

func (s *VaultStore) GetAs(ctx context.Context, workspaceID, id, userID uuid.UUID) (service.Vault, error) {
	v, err := s.Get(ctx, workspaceID, id)
	if err != nil {
		return service.Vault{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v.CanOpen = !s.denied[[2]uuid.UUID{id, userID}]
	return v, nil
}

func (s *VaultStore) Update(_ context.Context, workspaceID, id uuid.UUID, patch service.VaultPatch) (service.Vault, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.live(workspaceID, id)
	if !ok {
		return service.Vault{}, service.ErrVaultNotFound
	}
	if patch.Name != nil {
		if s.nameTaken(workspaceID, id, *patch.Name) {
			return service.Vault{}, service.ErrVaultNameTaken
		}
		v.Name = *patch.Name
	}
	if patch.Description != nil {
		v.Description = *patch.Description
	}
	if patch.Color != nil {
		v.Color = *patch.Color
	}
	v.UpdatedAt = time.Now()
	return *v, nil
}

func (s *VaultStore) SoftDelete(_ context.Context, workspaceID, id uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.live(workspaceID, id); !ok {
		return 0, service.ErrVaultNotFound
	}
	s.deleted[id] = true
	return 0, nil
}

// ListDeleted returns the deleted vaults, unordered.
func (s *VaultStore) ListDeleted(_ context.Context, workspaceID uuid.UUID, _, _ int) (service.VaultPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var page service.VaultPage
	for id := range s.deleted {
		if v, ok := s.rows[id]; ok && v.WorkspaceID == workspaceID && s.deleted[id] {
			page.Vaults = append(page.Vaults, *v)
		}
	}
	page.Total = len(page.Vaults)
	return page, nil
}

// Restore undoes SoftDelete.
func (s *VaultStore) Restore(_ context.Context, workspaceID, id uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.rows[id]
	if !ok || !s.deleted[id] || v.WorkspaceID != workspaceID {
		return 0, service.ErrVaultNotFound
	}
	delete(s.deleted, id)
	return 0, nil
}

// Pin does nothing: the integration tests cover pins (ADR-096).
func (s *VaultStore) Pin(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error { return nil }

// Unpin does nothing.
func (s *VaultStore) Unpin(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error { return nil }
