package mock

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// ShareLinkStore is an in-memory service.ShareLinkStore. Secrets is
// consulted for the shared secret's label, type, vault and liveness, like the
// postgres store's join.
type ShareLinkStore struct {
	mu      sync.Mutex
	links   map[uuid.UUID]*service.ShareLink
	byHash  map[string]uuid.UUID
	secrets *SecretStore
}

// NewShareLinkStore returns an empty store over secrets.
// Trashing a secret in secrets revokes its links here, as in postgres.
func NewShareLinkStore(secrets *SecretStore) *ShareLinkStore {
	s := &ShareLinkStore{links: map[uuid.UUID]*service.ShareLink{}, byHash: map[string]uuid.UUID{}, secrets: secrets}
	secrets.mu.Lock()
	secrets.onTrash = s.revokeForSecret
	secrets.mu.Unlock()
	return s
}

func (s *ShareLinkStore) revokeForSecret(secretID uuid.UUID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	now := time.Now()
	for _, l := range s.links {
		if l.SecretID == secretID && l.RevokedAt == nil {
			l.RevokedAt = &now
			n++
		}
	}
	return n
}

// Expire backdates a link's expiry (tests simulate time passing).
func (s *ShareLinkStore) Expire(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.links[id].ExpiresAt = time.Now().Add(-time.Minute)
}

func (s *ShareLinkStore) enrich(l *service.ShareLink) service.ShareLink {
	out := *l
	s.secrets.mu.Lock()
	defer s.secrets.mu.Unlock()
	if sec, ok := s.secrets.secrets[l.SecretID]; ok {
		out.SecretLabel, out.SecretType, out.VaultID = sec.Label, sec.Type, sec.VaultID
		status := service.EffectiveStatus(sec.Status, sec.ExpiresAt, time.Now())
		out.SecretLive = status != service.SecretStatusTrashed && status != service.SecretStatusExpired
	}
	for i := range s.secrets.versions[l.SecretID] {
		if s.secrets.versions[l.SecretID][i].ID == l.SecretVersionID {
			out.VersionNumber = s.secrets.versions[l.SecretID][i].Number
		}
	}
	return out
}

func (s *ShareLinkStore) Create(_ context.Context, rec *service.NewShareLinkRecord) (service.ShareLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := &service.ShareLink{
		ID: uuid.New(), WorkspaceID: rec.WorkspaceID, SecretID: rec.SecretID, SecretVersionID: rec.SecretVersionID,
		PasswordHash: rec.PasswordHash, HasPassword: rec.PasswordHash != "", MaxViews: rec.MaxViews,
		ExpiresAt: rec.ExpiresAt, CreatedBy: rec.CreatedBy, CreatedAt: time.Now(), SecretLive: true,
	}
	s.links[l.ID] = l
	s.byHash[rec.TokenHash] = l.ID
	return s.enrich(l), nil
}

func (s *ShareLinkStore) GetByTokenHash(_ context.Context, tokenHash string) (service.ShareLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byHash[tokenHash]
	if !ok {
		return service.ShareLink{}, service.ErrShareLinkNotFound
	}
	return s.enrich(s.links[id]), nil
}

func (s *ShareLinkStore) ConsumeView(_ context.Context, id uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.links[id]
	if l == nil || l.RevokedAt != nil || !l.ExpiresAt.After(time.Now()) ||
		(l.MaxViews != nil && l.ViewCount >= *l.MaxViews) || !s.enrich(l).SecretLive {
		return 0, service.ErrShareLinkUnusable
	}
	l.ViewCount++
	return l.ViewCount, nil
}

func (s *ShareLinkStore) List(_ context.Context, workspaceID, _ uuid.UUID, secretID, createdBy *uuid.UUID, activeOnly bool, limit, offset int) (service.ShareLinkPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []service.ShareLink
	for _, l := range s.links {
		e := s.enrich(l)
		trashed := s.secrets.isTrashed(e.SecretID)
		if e.WorkspaceID != workspaceID || (secretID != nil && e.SecretID != *secretID) || (createdBy != nil && e.CreatedBy != *createdBy) || trashed {
			continue
		}
		if activeOnly && e.State(time.Now()) != service.ShareStateActive {
			continue
		}
		e.PasswordHash = ""
		all = append(all, e)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	page := service.ShareLinkPage{Links: []service.ShareLink{}, Total: len(all)}
	if offset < len(all) {
		page.Links = all[offset:min(offset+limit, len(all))]
	}
	return page, nil
}

func (s *ShareLinkStore) Get(_ context.Context, workspaceID, id uuid.UUID) (service.ShareLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[id]
	if !ok || l.WorkspaceID != workspaceID {
		return service.ShareLink{}, service.ErrShareLinkNotFound
	}
	out := s.enrich(l)
	out.PasswordHash = ""
	return out, nil
}

func (s *ShareLinkStore) Revoke(_ context.Context, workspaceID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[id]
	if !ok || l.WorkspaceID != workspaceID || l.RevokedAt != nil {
		return service.ErrShareLinkNotFound
	}
	now := time.Now()
	l.RevokedAt = &now
	return nil
}

// RevokeAllBy revokes createdBy's still-usable links in the workspace that
// f selects. The mock knows no vault access, so LostAccessOnly selects
// nothing; the integration tests cover it.
func (s *ShareLinkStore) RevokeAllBy(_ context.Context, workspaceID, createdBy uuid.UUID, f service.ShareRevokeFilter) ([]service.ShareLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	out := []service.ShareLink{}
	if f.LostAccessOnly {
		return out, nil
	}
	for _, l := range s.links {
		if f.VaultID != nil && s.enrich(l).VaultID != *f.VaultID {
			continue
		}
		if l.WorkspaceID == workspaceID && l.CreatedBy == createdBy && l.RevokedAt == nil &&
			l.ExpiresAt.After(now) && (l.MaxViews == nil || l.ViewCount < *l.MaxViews) {
			l.RevokedAt = &now
			out = append(out, *l)
		}
	}
	return out, nil
}

// ShareUnlockStore is an in-memory service.ShareUnlockStore (TTL ignored;
// Revoke removes a grant to simulate expiry).
type ShareUnlockStore struct {
	mu     sync.Mutex
	grants map[string]bool
}

// NewShareUnlockStore returns an empty unlock store.
func NewShareUnlockStore() *ShareUnlockStore { return &ShareUnlockStore{grants: map[string]bool{}} }

func (u *ShareUnlockStore) Grant(_ context.Context, link, unlock string, _ time.Duration) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.grants[link+":"+unlock] = true
	return nil
}

func (u *ShareUnlockStore) Check(_ context.Context, link, unlock string) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.grants[link+":"+unlock], nil
}
