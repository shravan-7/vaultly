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

// WorkspaceStore is an in-memory service.WorkspaceStore. It enforces the same
// uniqueness rules as the postgres indexes: slugs globally, names per owner
// case-insensitively, both among live workspaces only.
type WorkspaceStore struct {
	mu      sync.Mutex
	rows    map[uuid.UUID]service.Workspace
	deleted map[uuid.UUID]bool
}

// NewWorkspaceStore returns an empty in-memory workspace store.
func NewWorkspaceStore() *WorkspaceStore {
	return &WorkspaceStore{rows: map[uuid.UUID]service.Workspace{}, deleted: map[uuid.UUID]bool{}}
}

func (s *WorkspaceStore) conflict(id, ownerID uuid.UUID, name, slug string) error {
	for wid := range s.rows {
		if wid == id || s.deleted[wid] {
			continue
		}
		w := s.rows[wid]
		if slug != "" && w.Slug == slug {
			return service.ErrWorkspaceSlugTaken
		}
		if w.OwnerID == ownerID && strings.EqualFold(w.Name, name) {
			return service.ErrWorkspaceNameTaken
		}
	}
	return nil
}

func (s *WorkspaceStore) Create(_ context.Context, ownerID uuid.UUID, name, slug string) (service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.conflict(uuid.Nil, ownerID, name, slug); err != nil {
		return service.Workspace{}, err
	}
	now := time.Now()
	w := service.Workspace{
		ID: uuid.New(), Name: name, Slug: slug, Type: "org", Plan: "free",
		OwnerID: ownerID, CreatedAt: now, UpdatedAt: now,
	}
	s.rows[w.ID] = w
	return w, nil
}

func (s *WorkspaceStore) ListByOwner(_ context.Context, ownerID uuid.UUID) ([]service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []service.Workspace{}
	for id := range s.rows {
		if s.rows[id].OwnerID == ownerID && !s.deleted[id] {
			out = append(out, s.rows[id])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (s *WorkspaceStore) GetByID(_ context.Context, id uuid.UUID) (service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || s.deleted[id] {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	return w, nil
}

func (s *WorkspaceStore) Rename(_ context.Context, id, ownerID uuid.UUID, name string) (service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || s.deleted[id] || w.OwnerID != ownerID {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	if err := s.conflict(id, ownerID, name, ""); err != nil {
		return service.Workspace{}, err
	}
	w.Name = name
	w.UpdatedAt = time.Now()
	s.rows[id] = w
	return w, nil
}

func (s *WorkspaceStore) SoftDelete(_ context.Context, id, ownerID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || s.deleted[id] || w.OwnerID != ownerID {
		return service.ErrWorkspaceNotFound
	}
	s.deleted[id] = true
	return nil
}
