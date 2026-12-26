package mock

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// WorkspaceStore is an in-memory service.WorkspaceStore and
// service.MembershipStore (pass it as both). It enforces the same uniqueness
// rules as the postgres indexes: slugs globally, names per owner
// case-insensitively, both among live workspaces only, and one live
// membership per person per workspace.
type WorkspaceStore struct {
	mu      sync.Mutex
	rows    map[uuid.UUID]service.Workspace
	deleted map[uuid.UUID]bool
	members map[memberKey]service.Membership
}

type memberKey struct{ workspace, user uuid.UUID }

// errDuplicateMembership mirrors workspace_memberships_live_idx.
var errDuplicateMembership = errors.New("duplicate live membership")

// NewWorkspaceStore returns an empty in-memory workspace store.
func NewWorkspaceStore() *WorkspaceStore {
	return &WorkspaceStore{
		rows: map[uuid.UUID]service.Workspace{}, deleted: map[uuid.UUID]bool{},
		members: map[memberKey]service.Membership{},
	}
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

// Lock is GetByID: the mock's transactions hold nothing.
func (s *WorkspaceStore) Lock(ctx context.Context, id uuid.UUID) (service.Workspace, error) {
	return s.GetByID(ctx, id)
}

// GetBySlug returns the live workspace with slug.
func (s *WorkspaceStore) GetBySlug(_ context.Context, slug string) (service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.rows {
		if w := s.rows[id]; w.Slug == slug && !s.deleted[id] {
			return w, nil
		}
	}
	return service.Workspace{}, service.ErrWorkspaceNotFound
}

// SetIPAllowlist replaces the workspace's ranges.
func (s *WorkspaceStore) SetIPAllowlist(_ context.Context, id uuid.UUID, l *service.IPAllowlist) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || s.deleted[id] {
		return service.ErrWorkspaceNotFound
	}
	w.IPAllowlist = *l
	s.rows[id] = w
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
		ID: uuid.New(), Name: name, Slug: slug, Type: "org",
		OwnerID: ownerID, CreatedAt: now, UpdatedAt: now,
	}
	s.rows[w.ID] = w
	return w, nil
}

func (s *WorkspaceStore) ListForMember(_ context.Context, userID uuid.UUID) ([]service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []service.Workspace{}
	for id := range s.rows {
		m, ok := s.members[memberKey{id, userID}]
		if ok && !s.deleted[id] {
			w := s.rows[id]
			w.Role = m.Role
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// Add records a live membership.
func (s *WorkspaceStore) Add(_ context.Context, workspaceID, userID uuid.UUID, role service.WorkspaceRole, invitedBy *uuid.UUID) (service.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memberKey{workspaceID, userID}
	if _, ok := s.members[key]; ok {
		return service.Membership{}, errDuplicateMembership
	}
	m := service.Membership{
		ID: uuid.New(), WorkspaceID: workspaceID, UserID: userID, Role: role, InvitedBy: invitedBy, JoinedAt: time.Now(),
	}
	s.members[key] = m
	return m, nil
}

// GetLive returns the live membership, or service.ErrMembershipNotFound.
func (s *WorkspaceStore) GetLive(_ context.Context, workspaceID, userID uuid.UUID) (service.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[memberKey{workspaceID, userID}]
	if !ok {
		return service.Membership{}, service.ErrMembershipNotFound
	}
	return m, nil
}

// LockLive returns the live membership as a Member (no user details; the
// mock has no locks), or service.ErrMembershipNotFound.
func (s *WorkspaceStore) LockLive(_ context.Context, workspaceID, userID uuid.UUID) (service.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[memberKey{workspaceID, userID}]
	if !ok {
		return service.Member{}, service.ErrMembershipNotFound
	}
	return service.Member{UserID: m.UserID, Role: m.Role, JoinedAt: m.JoinedAt}, nil
}

// SetRole changes a live membership's role.
func (s *WorkspaceStore) SetRole(_ context.Context, workspaceID, userID uuid.UUID, role service.WorkspaceRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memberKey{workspaceID, userID}
	m, ok := s.members[key]
	if !ok {
		return service.ErrMembershipNotFound
	}
	m.Role = role
	s.members[key] = m
	return nil
}

// Remove ends a live membership (the mock keeps no history).
func (s *WorkspaceStore) Remove(_ context.Context, workspaceID, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := memberKey{workspaceID, userID}
	if _, ok := s.members[key]; !ok {
		return service.ErrMembershipNotFound
	}
	delete(s.members, key)
	return nil
}

// Describe does nothing: the mock knows no groups or activity.
func (s *WorkspaceStore) Describe(context.Context, uuid.UUID, []service.Member) error { return nil }

// ListMembers pages the live members, owner first then by join time. The
// mock knows no user details: Email and FullName are empty.
func (s *WorkspaceStore) ListMembers(_ context.Context, workspaceID uuid.UUID, role service.WorkspaceRole, limit, offset int) (service.MemberPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := []service.Member{}
	for key := range s.members {
		m := s.members[key]
		if key.workspace == workspaceID && (role == "" || m.Role == role) {
			all = append(all, service.Member{UserID: m.UserID, Role: m.Role, JoinedAt: m.JoinedAt})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if (all[i].Role == service.RoleOwner) != (all[j].Role == service.RoleOwner) {
			return all[i].Role == service.RoleOwner
		}
		return all[i].JoinedAt.Before(all[j].JoinedAt)
	})
	page := service.MemberPage{Total: len(all), Members: []service.Member{}}
	if offset < len(all) {
		page.Members = all[offset:min(offset+limit, len(all))]
	}
	return page, nil
}

// GetForUser returns a workspace with the user's role.
func (s *WorkspaceStore) GetForUser(ctx context.Context, id, userID uuid.UUID) (service.Workspace, error) {
	w, err := s.GetByID(ctx, id)
	if err != nil {
		return service.Workspace{}, err
	}
	m, err := s.GetLive(ctx, id, userID)
	if err != nil && !errors.Is(err, service.ErrMembershipNotFound) {
		return service.Workspace{}, err
	}
	w.Role = m.Role
	return w, nil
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

// CountContents counts nothing: the stores' own tests cover it.
func (s *WorkspaceStore) CountContents(_ context.Context, _, _ uuid.UUID) (vaults, secrets int, err error) {
	return 0, 0, nil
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

// SetOwner moves ownership, enforcing per-owner name uniqueness.
func (s *WorkspaceStore) SetOwner(_ context.Context, id, ownerID, newOwnerID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws, ok := s.rows[id]
	if !ok || s.deleted[id] || ws.OwnerID != ownerID {
		return service.ErrWorkspaceNotFound
	}
	for oid := range s.rows {
		other := s.rows[oid]
		if oid != id && !s.deleted[oid] && other.OwnerID == newOwnerID && strings.EqualFold(other.Name, ws.Name) {
			return service.ErrWorkspaceNameTaken
		}
	}
	ws.OwnerID = newOwnerID
	s.rows[id] = ws
	return nil
}

func (s *WorkspaceStore) SoftDelete(_ context.Context, id, ownerID uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || s.deleted[id] || w.OwnerID != ownerID {
		return 0, service.ErrWorkspaceNotFound
	}
	s.deleted[id] = true
	return 0, nil
}

// HoldsManagerRole reports whether userID is an owner or admin of a live
// workspace.
func (s *WorkspaceStore) HoldsManagerRole(_ context.Context, userID uuid.UUID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.members {
		if k.user == userID && !s.deleted[k.workspace] && s.members[k].Role.ManagesWorkspace() {
			return true, nil
		}
	}
	return false, nil
}

// ListDeleted returns the owner's deleted workspaces, whenever they were
// deleted.
func (s *WorkspaceStore) ListDeleted(_ context.Context, ownerID uuid.UUID, _ time.Time) ([]service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []service.Workspace
	for id := range s.deleted {
		if w, ok := s.rows[id]; ok && s.deleted[id] && w.OwnerID == ownerID {
			out = append(out, w)
		}
	}
	return out, nil
}

// Restore undoes SoftDelete, whenever it was.
func (s *WorkspaceStore) Restore(_ context.Context, id, ownerID uuid.UUID, _ time.Time) (service.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.rows[id]
	if !ok || !s.deleted[id] || w.OwnerID != ownerID {
		return service.Workspace{}, service.ErrWorkspaceNotFound
	}
	delete(s.deleted, id)
	return w, nil
}
