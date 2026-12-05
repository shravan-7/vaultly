package mock

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// SecretStore is an in-memory service.SecretStore with the postgres store's
// scoping, filtering and trash rules. It doesn't lock: unit tests drive it
// from one goroutine.
type SecretStore struct {
	mu       sync.Mutex
	secrets  map[uuid.UUID]*service.Secret
	versions map[uuid.UUID][]service.SecretVersion // by secret id, oldest first
	current  map[uuid.UUID]uuid.UUID               // secret id -> current version id
}

// NewSecretStore returns an empty in-memory secret store.
func NewSecretStore() *SecretStore {
	return &SecretStore{
		secrets:  map[uuid.UUID]*service.Secret{},
		versions: map[uuid.UUID][]service.SecretVersion{},
		current:  map[uuid.UUID]uuid.UUID{},
	}
}

// Versions returns a secret's stored versions (tests inspect ciphertext).
func (s *SecretStore) Versions(secretID uuid.UUID) []service.SecretVersion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.versions[secretID])
}

// SetFieldsEnc overwrites a version's ciphertext (tests simulate tampering).
func (s *SecretStore) SetFieldsEnc(secretID uuid.UUID, number int, enc string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.versions[secretID] {
		if s.versions[secretID][i].Number == number {
			s.versions[secretID][i].FieldsEnc = enc
		}
	}
}

func (s *SecretStore) find(workspaceID, vaultID, id uuid.UUID) (*service.Secret, bool) {
	sec, ok := s.secrets[id]
	if !ok || sec.WorkspaceID != workspaceID || sec.VaultID != vaultID {
		return nil, false
	}
	return sec, true
}

func (s *SecretStore) currentVersion(id uuid.UUID) service.SecretVersion {
	for i := range s.versions[id] {
		if s.versions[id][i].ID == s.current[id] {
			return s.versions[id][i]
		}
	}
	return service.SecretVersion{}
}

func (s *SecretStore) snapshot(sec *service.Secret) service.Secret {
	out := *sec
	out.Tags = slices.Clone(sec.Tags)
	out.CurrentVersion = s.currentVersion(sec.ID).Number
	return out
}

func (s *SecretStore) Create(_ context.Context, rec *service.NewSecretRecord) (service.Secret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	sec := &service.Secret{
		ID: rec.ID, VaultID: rec.VaultID, WorkspaceID: rec.WorkspaceID, Type: rec.Type,
		Label: rec.Label, Description: rec.Description, Tags: slices.Clone(rec.Tags),
		EnvironmentTag: rec.EnvironmentTag, Status: service.SecretStatusActive,
		ExpiresAt: rec.ExpiresAt, CreatedBy: rec.CreatedBy, CreatedAt: now, UpdatedAt: now,
	}
	s.secrets[sec.ID] = sec
	s.versions[sec.ID] = []service.SecretVersion{{
		ID: rec.VersionID, SecretID: sec.ID, Number: 1, FieldsEnc: rec.FieldsEnc,
		CreatedBy: rec.CreatedBy, CreatedAt: now,
	}}
	s.current[sec.ID] = rec.VersionID
	return s.snapshot(sec), nil
}

func (s *SecretStore) matches(sec *service.Secret, f *service.SecretFilter) bool {
	switch {
	case f.Type != "" && sec.Type != f.Type,
		f.EnvironmentTag != "" && sec.EnvironmentTag != f.EnvironmentTag,
		f.Status == "" && sec.Status == service.SecretStatusTrashed,
		f.Status != "" && sec.Status != f.Status:
		return false
	}
	for _, t := range f.Tags {
		if !slices.Contains(sec.Tags, t) {
			return false
		}
	}
	if f.Search == "" {
		return true
	}
	needle := strings.ToLower(f.Search)
	if strings.Contains(strings.ToLower(sec.Label), needle) || strings.Contains(strings.ToLower(sec.Description), needle) {
		return true
	}
	return slices.ContainsFunc(sec.Tags, func(t string) bool { return strings.Contains(t, needle) })
}

func (s *SecretStore) List(_ context.Context, workspaceID, vaultID uuid.UUID, f *service.SecretFilter, limit, offset int) (service.SecretPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []service.Secret
	for _, sec := range s.secrets {
		if sec.WorkspaceID == workspaceID && sec.VaultID == vaultID && s.matches(sec, f) {
			all = append(all, s.snapshot(sec))
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].UpdatedAt.After(all[j].UpdatedAt) })
	page := service.SecretPage{Secrets: []service.Secret{}, Total: len(all)}
	if offset < len(all) {
		page.Secrets = all[offset:min(offset+limit, len(all))]
	}
	return page, nil
}

func (s *SecretStore) Get(_ context.Context, workspaceID, vaultID, id uuid.UUID) (service.Secret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok {
		return service.Secret{}, service.ErrSecretNotFound
	}
	return s.snapshot(sec), nil
}

func (s *SecretStore) CurrentVersion(_ context.Context, workspaceID, vaultID, id uuid.UUID) (service.SecretVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, id); !ok {
		return service.SecretVersion{}, service.ErrSecretNotFound
	}
	return s.currentVersion(id), nil
}

func (s *SecretStore) LockForUpdate(_ context.Context, workspaceID, vaultID, id uuid.UUID) (service.LockedSecret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status == service.SecretStatusTrashed {
		return service.LockedSecret{}, service.ErrSecretNotFound
	}
	v := s.currentVersion(id)
	return service.LockedSecret{Type: sec.Type, CurrentVersion: v.Number, CurrentFieldsEnc: v.FieldsEnc}, nil
}

func (s *SecretStore) AddVersion(_ context.Context, _, secretID, versionID uuid.UUID, number int, fieldsEnc string, createdBy uuid.UUID) (service.SecretVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := service.SecretVersion{
		ID: versionID, SecretID: secretID, Number: number, FieldsEnc: fieldsEnc,
		CreatedBy: createdBy, CreatedAt: time.Now(),
	}
	s.versions[secretID] = append(s.versions[secretID], v)
	return v, nil
}

func (s *SecretStore) Update(_ context.Context, workspaceID, vaultID, id uuid.UUID, u *service.SecretMetadataUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status == service.SecretStatusTrashed {
		return service.ErrSecretNotFound
	}
	if u.Label != nil {
		sec.Label = *u.Label
	}
	if u.Description != nil {
		sec.Description = *u.Description
	}
	if u.Tags != nil {
		sec.Tags = slices.Clone(u.Tags)
	}
	if u.EnvironmentTag != nil {
		sec.EnvironmentTag = *u.EnvironmentTag
	}
	if u.CurrentVersionID != nil {
		s.current[id] = *u.CurrentVersionID
	}
	if u.SetExpiresAt {
		sec.ExpiresAt = u.ExpiresAt
		if sec.Status == service.SecretStatusExpired && (u.ExpiresAt == nil || u.ExpiresAt.After(time.Now())) {
			sec.Status = service.SecretStatusActive
		}
	}
	sec.UpdatedAt = time.Now()
	return nil
}

func (s *SecretStore) Trash(_ context.Context, workspaceID, vaultID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status == service.SecretStatusTrashed {
		return service.ErrSecretNotFound
	}
	sec.Status = service.SecretStatusTrashed
	sec.UpdatedAt = time.Now()
	return nil
}

func (s *SecretStore) Restore(_ context.Context, workspaceID, vaultID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status != service.SecretStatusTrashed {
		return service.ErrSecretNotFound
	}
	sec.Status = service.SecretStatusActive
	if sec.ExpiresAt != nil && !sec.ExpiresAt.After(time.Now()) {
		sec.Status = service.SecretStatusExpired
	}
	sec.UpdatedAt = time.Now()
	return nil
}

func (s *SecretStore) ListVersions(_ context.Context, workspaceID, vaultID, secretID uuid.UUID) ([]service.SecretVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, secretID); !ok {
		return nil, service.ErrSecretNotFound
	}
	out := slices.Clone(s.versions[secretID])
	slices.Reverse(out)
	for i := range out {
		out[i].FieldsEnc = ""
	}
	return out, nil
}

func (s *SecretStore) GetVersion(_ context.Context, workspaceID, vaultID, secretID, versionID uuid.UUID) (service.SecretVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, secretID); !ok {
		return service.SecretVersion{}, service.ErrSecretVersionNotFound
	}
	for i := range s.versions[secretID] {
		if s.versions[secretID][i].ID == versionID {
			return s.versions[secretID][i], nil
		}
	}
	return service.SecretVersion{}, service.ErrSecretVersionNotFound
}

func (s *SecretStore) SetVersionLabel(_ context.Context, workspaceID, vaultID, secretID, versionID uuid.UUID, label *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, secretID); !ok {
		return service.ErrSecretVersionNotFound
	}
	for i := range s.versions[secretID] {
		if s.versions[secretID][i].ID == versionID {
			s.versions[secretID][i].Label = label
			return nil
		}
	}
	return service.ErrSecretVersionNotFound
}
