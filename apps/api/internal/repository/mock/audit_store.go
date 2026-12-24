package mock

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// AuditStore is an in-memory service.AuditStore that keeps every event in
// order, so tests can assert exactly what was recorded. Fail makes Record
// return an error (to test that a failed record fails the operation).
type AuditStore struct {
	mu      sync.Mutex
	entries []service.AuditEntry
	Fail    error
}

// NewAuditStore returns an empty in-memory audit store.
func NewAuditStore() *AuditStore { return &AuditStore{} }

// Actions returns the recorded actions, oldest first.
func (s *AuditStore) Actions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.entries))
	for i := range s.entries {
		out[i] = s.entries[i].Action
	}
	return out
}

// Entries returns the recorded entries, oldest first.
func (s *AuditStore) Entries() []service.AuditEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.entries)
}

func (s *AuditStore) Record(ctx context.Context, e *service.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return s.Fail
	}
	meta, err := json.Marshal(e.Metadata)
	if err != nil {
		return err
	}
	info := service.RequestInfoFrom(ctx)
	s.entries = append(s.entries, service.AuditEntry{
		ID: uuid.New(), WorkspaceID: e.WorkspaceID, ActorID: e.ActorID, ActorEmail: e.ActorLabel, Action: e.Action,
		ResourceType: e.ResourceType, ResourceID: e.ResourceID, ResourceLabel: e.ResourceLabel,
		IPAddress: info.IP, UserAgent: info.UserAgent, Metadata: meta,
		CreatedAt: time.Now().Add(time.Duration(len(s.entries)) * time.Microsecond),
	})
	return nil
}

func (s *AuditStore) List(_ context.Context, workspaceID uuid.UUID, f *service.AuditFilter, after *service.AuditCursor, limit int) ([]service.AuditEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []service.AuditEntry
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if e.WorkspaceID != workspaceID || !auditMatches(&e, f) ||
			(after != nil && !e.CreatedAt.Before(after.CreatedAt)) {
			continue
		}
		out = append(out, e)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (s *AuditStore) Actors(_ context.Context, workspaceID uuid.UUID) ([]service.AuditActor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[uuid.UUID]bool{}
	var out []service.AuditActor
	for i := range s.entries {
		e := s.entries[i]
		if e.WorkspaceID == workspaceID && e.ActorID != nil && !seen[*e.ActorID] {
			seen[*e.ActorID] = true
			out = append(out, service.AuditActor{ID: *e.ActorID})
		}
	}
	return out, nil
}

func auditMatches(e *service.AuditEntry, f *service.AuditFilter) bool {
	switch {
	case f.Action != "" && e.Action != f.Action,
		f.ResourceType != "" && e.ResourceType != f.ResourceType,
		f.ActorID != nil && (e.ActorID == nil || *e.ActorID != *f.ActorID),
		f.ResourceID != nil && (e.ResourceID == nil || *e.ResourceID != *f.ResourceID),
		f.From != nil && e.CreatedAt.Before(*f.From),
		f.To != nil && !e.CreatedAt.Before(*f.To):
		return false
	}
	return true
}

// KnownSecrets isn't kept by the mock: the query is tested against Postgres.
func (s *AuditStore) KnownSecrets(context.Context, uuid.UUID, uuid.UUID, int, int) (service.KnownSecretPage, error) {
	return service.KnownSecretPage{}, nil
}

// KnownSecret isn't kept by the mock either.
func (s *AuditStore) KnownSecret(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (service.KnownSecret, error) {
	return service.KnownSecret{}, service.ErrSecretNotFound
}
