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
	// onTrash revokes a trashed secret's share links (set by ShareLinkStore).
	onTrash func(secretID uuid.UUID) int
}

func (s *SecretStore) isTrashed(id uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.secrets[id]
	return ok && sec.Status == service.SecretStatusTrashed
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
	out.Status = service.EffectiveStatus(sec.Status, sec.ExpiresAt, time.Now())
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
		RotateEveryDays: rec.RotateEveryDays, RotatedAt: time.Now(),
	}
	if rec.RotatedAt != nil {
		sec.RotatedAt = *rec.RotatedAt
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
	statuses := f.Statuses
	if f.Status != "" {
		statuses = append(slices.Clone(statuses), f.Status)
	}
	switch {
	case f.Type != "" && sec.Type != f.Type,
		len(f.Types) > 0 && !slices.Contains(f.Types, sec.Type),
		f.EnvironmentTag != "" && sec.EnvironmentTag != f.EnvironmentTag,
		len(f.Environments) > 0 && !slices.Contains(f.Environments, sec.EnvironmentTag),
		len(statuses) == 0 && sec.Status == service.SecretStatusTrashed,
		len(statuses) > 0 && !slices.Contains(statuses, service.EffectiveStatus(sec.Status, sec.ExpiresAt, time.Now())):
		return false
	}
	return hasTags(sec, f) && containsText(sec, f.Search)
}

// hasTags reports whether the secret carries all of the filter's tags, or
// with TagAny at least one.
func hasTags(sec *service.Secret, f *service.SecretFilter) bool {
	if len(f.Tags) == 0 {
		return true
	}
	has := func(t string) bool { return slices.Contains(sec.Tags, t) }
	if f.TagAny {
		return slices.ContainsFunc(f.Tags, has)
	}
	return !slices.ContainsFunc(f.Tags, func(t string) bool { return !has(t) })
}

// containsText is the substring search over label, description and tags.
func containsText(sec *service.Secret, search string) bool {
	if search == "" {
		return true
	}
	needle := strings.ToLower(search)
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

func (s *SecretStore) Get(_ context.Context, ref service.SecretRef) (service.Secret, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok {
		return service.Secret{}, service.ErrSecretNotFound
	}
	return s.snapshot(sec), nil
}

func (s *SecretStore) GetWithVersion(ctx context.Context, ref service.SecretRef) (service.Secret, service.SecretVersion, error) {
	sec, err := s.Get(ctx, ref)
	if err != nil {
		return service.Secret{}, service.SecretVersion{}, err
	}
	v, err := s.CurrentVersion(ctx, ref)
	return sec, v, err
}

func (s *SecretStore) CreateMany(ctx context.Context, recs []*service.NewSecretRecord) error {
	for _, rec := range recs {
		if _, err := s.Create(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func (s *SecretStore) CurrentVersion(_ context.Context, ref service.SecretRef) (service.SecretVersion, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, id); !ok {
		return service.SecretVersion{}, service.ErrSecretNotFound
	}
	return s.currentVersion(id), nil
}

func (s *SecretStore) LockForUpdate(_ context.Context, ref service.SecretRef) (service.LockedSecret, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status == service.SecretStatusTrashed {
		return service.LockedSecret{}, service.ErrSecretNotFound
	}
	v := s.currentVersion(id)
	return service.LockedSecret{Type: sec.Type, CurrentVersionID: v.ID, CurrentVersion: v.Number, CurrentFieldsEnc: v.FieldsEnc}, nil
}

// numberOf is the number of one of a secret's versions, nil for no id.
func (s *SecretStore) numberOf(secretID uuid.UUID, id *uuid.UUID) *int {
	if id == nil {
		return nil
	}
	for i := range s.versions[secretID] {
		if v := &s.versions[secretID][i]; v.ID == *id {
			n := v.Number
			return &n
		}
	}
	return nil
}

func (s *SecretStore) AddVersion(_ context.Context, rec *service.NewVersionRecord) (service.SecretVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := service.SecretVersion{
		ID: rec.ID, SecretID: rec.SecretID, Number: rec.Number, FieldsEnc: rec.FieldsEnc,
		CreatedBy: rec.CreatedBy, CreatedAt: time.Now(), RestoredFromID: rec.RestoredFrom,
	}
	v.RestoredFromNumber = s.numberOf(rec.SecretID, rec.RestoredFrom)
	s.versions[rec.SecretID] = append(s.versions[rec.SecretID], v)
	return v, nil
}

func (s *SecretStore) VersionValues(_ context.Context, ref service.SecretRef) ([]service.SecretVersion, error) {
	return s.Versions(ref.SecretID), nil
}

func (s *SecretStore) Update(_ context.Context, ref service.SecretRef, u *service.SecretMetadataUpdate) error {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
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
	updateRotation(sec, u)
	sec.UpdatedAt = time.Now()
	return nil
}

func updateRotation(sec *service.Secret, u *service.SecretMetadataUpdate) {
	if u.SetRotateEvery {
		sec.RotateEveryDays = u.RotateEveryDays
	}
	if u.Rotated {
		sec.RotatedAt = time.Now()
	}
}

// IDsForHealth lists the workspace's live secrets. The mock knows no vault
// access, so every vault counts as open.
func (s *SecretStore) IDsForHealth(_ context.Context, workspaceID, _ uuid.UUID, limit int) ([]uuid.UUID, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var live []*service.Secret
	for _, sec := range s.secrets {
		if sec.WorkspaceID == workspaceID && sec.Status != service.SecretStatusTrashed {
			live = append(live, sec)
		}
	}
	slices.SortFunc(live, func(a, b *service.Secret) int { return a.RotatedAt.Compare(b.RotatedAt) })
	ids := make([]uuid.UUID, 0, len(live))
	for _, sec := range live {
		ids = append(ids, sec.ID)
	}
	return ids[:min(limit, len(ids))], len(ids), nil
}

// ListForHealth returns those secrets with their ciphertext, in ids' order.
func (s *SecretStore) ListForHealth(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]service.SealedSecret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]service.SealedSecret, 0, len(ids))
	for _, id := range ids {
		sec, ok := s.secrets[id]
		if !ok || sec.Status == service.SecretStatusTrashed {
			continue
		}
		v := s.currentVersion(id)
		out = append(out, service.SealedSecret{Secret: s.snapshot(sec), VersionID: v.ID, FieldsEnc: v.FieldsEnc})
	}
	return out, nil
}

// SetRotatedAt backdates a secret's values (tests simulate time passing).
func (s *SecretStore) SetRotatedAt(id uuid.UUID, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[id].RotatedAt = at
}

func (s *SecretStore) Trash(_ context.Context, ref service.SecretRef) (int, error) {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
	s.mu.Lock()
	sec, ok := s.find(workspaceID, vaultID, id)
	if !ok || sec.Status == service.SecretStatusTrashed {
		s.mu.Unlock()
		return 0, service.ErrSecretNotFound
	}
	sec.Status = service.SecretStatusTrashed
	sec.UpdatedAt = time.Now()
	onTrash := s.onTrash
	s.mu.Unlock()
	if onTrash == nil {
		return 0, nil
	}
	// Like the postgres query, trashing revokes the secret's share links.
	return onTrash(id), nil
}

func (s *SecretStore) Restore(_ context.Context, ref service.SecretRef) error {
	workspaceID, vaultID, id := ref.WorkspaceID, ref.VaultID, ref.SecretID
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

// Search is unsupported by the mock (the unit tests don't search across
// vaults): the integration tests cover it.
func (s *SecretStore) Search(context.Context, uuid.UUID, uuid.UUID, *service.SecretFilter, int) ([]service.SecretSearchResult, error) {
	return nil, nil
}

// ListExpiring lists the workspace's active secrets expiring within a week.
// The mock knows no vault access, so every vault counts as open.
func (s *SecretStore) ListExpiring(_ context.Context, workspaceID, _ uuid.UUID, limit int) ([]service.ExpiringSecretSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var out []service.ExpiringSecretSummary
	for _, sec := range s.secrets {
		snap := s.snapshot(sec)
		if sec.WorkspaceID == workspaceID && snap.ExpiringSoon(now) {
			out = append(out, service.ExpiringSecretSummary{
				ID: sec.ID, VaultID: sec.VaultID, Type: sec.Type, Label: sec.Label, ExpiresAt: *snap.ExpiresAt,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiresAt.Before(out[j].ExpiresAt) })
	return out[:min(limit, len(out))], nil
}

func (s *SecretStore) ListVersions(_ context.Context, ref service.SecretRef, f *service.SecretVersionFilter) ([]service.SecretVersion, error) {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(workspaceID, vaultID, secretID); !ok {
		return nil, service.ErrSecretNotFound
	}
	out := slices.Clone(s.versions[secretID])
	slices.Reverse(out)
	out = slices.DeleteFunc(out, func(v service.SecretVersion) bool {
		label := ""
		if v.Label != nil {
			label = *v.Label
		}
		return (f.Q != "" && !strings.Contains(strings.ToLower(label), strings.ToLower(f.Q))) ||
			(f.From != nil && v.CreatedAt.Before(*f.From)) || (f.To != nil && v.CreatedAt.After(*f.To))
	})
	for i := range out {
		out[i].FieldsEnc = ""
		out[i].RestoredFromNumber = s.numberOf(secretID, out[i].RestoredFromID)
	}
	return out, nil
}

func (s *SecretStore) GetVersion(_ context.Context, ref service.SecretRef, versionID uuid.UUID) (service.SecretVersion, error) {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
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

func (s *SecretStore) SetVersionLabel(_ context.Context, ref service.SecretRef, versionID uuid.UUID, label *string) error {
	workspaceID, vaultID, secretID := ref.WorkspaceID, ref.VaultID, ref.SecretID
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

func (s *SecretStore) Tags(_ context.Context, workspaceID, _ uuid.UUID) ([]service.TagCount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := map[string]int{}
	for _, sec := range s.secrets {
		if sec.WorkspaceID != workspaceID || sec.Status == service.SecretStatusTrashed {
			continue
		}
		for _, t := range sec.Tags {
			counts[t]++
		}
	}
	out := make([]service.TagCount, 0, len(counts))
	for t, n := range counts {
		out = append(out, service.TagCount{Tag: t, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out, nil
}

// ExpireDue implements service.SecretExpiryStore over the same rows.
func (s *SecretStore) ExpireDue(_ context.Context, limit int) ([]service.ExpiredSecret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []service.ExpiredSecret
	now := time.Now()
	for _, sec := range s.secrets {
		if len(out) < limit && sec.Status == service.SecretStatusActive && sec.ExpiresAt != nil && !sec.ExpiresAt.After(now) {
			sec.Status = service.SecretStatusExpired
			out = append(out, service.ExpiredSecret{
				ID: sec.ID, WorkspaceID: sec.WorkspaceID, VaultID: sec.VaultID, Label: sec.Label, ExpiresAt: *sec.ExpiresAt,
			})
		}
	}
	return out, nil
}

// SetExpiresAt backdates a secret's expiry (tests simulate time passing).
func (s *SecretStore) SetExpiresAt(id uuid.UUID, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[id].ExpiresAt = &at
}

// StoredStatus is the persisted status, before the effective-status overlay.
func (s *SecretStore) StoredStatus(id uuid.UUID) service.SecretStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secrets[id].Status
}

// Move puts a live secret in another vault. The mock keeps no share links.
func (s *SecretStore) Move(_ context.Context, ref service.SecretRef, to uuid.UUID) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sec, ok := s.find(ref.WorkspaceID, ref.VaultID, ref.SecretID)
	if !ok || s.isTrashed(ref.SecretID) {
		return 0, service.ErrSecretNotFound
	}
	sec.VaultID = to
	return 0, nil
}

// VaultOf returns the vault a secret is in.
func (s *SecretStore) VaultOf(_ context.Context, workspaceID, secretID uuid.UUID) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sec := range s.secrets {
		if sec.ID == secretID && sec.WorkspaceID == workspaceID {
			return sec.VaultID, nil
		}
	}
	return uuid.Nil, service.ErrSecretNotFound
}
