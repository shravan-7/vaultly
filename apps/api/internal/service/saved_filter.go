package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Saved filter errors (Slice 5.5).
var (
	// ErrSavedFilterNotFound: no such filter among the caller's own.
	ErrSavedFilterNotFound = errors.New("saved filter not found")
	// ErrSavedFilterExists: the caller already has a filter of that name in
	// that place (a vault, or workspace search).
	ErrSavedFilterExists = errors.New("a saved filter with this name already exists")
	// ErrSavedFilterLimit: SavedFilterLimit filters per person per workspace.
	ErrSavedFilterLimit = errors.New("saved filter limit reached")
)

// Saved filter limits.
const (
	SavedFilterLimit      = 25
	SavedFilterNameMaxLen = 64
	// savedFilterValuesMax bounds each list in a filter.
	savedFilterValuesMax = 25
)

// SavedFilter is a named combination of the secret list's filters, private
// to its owner. VaultID nil means workspace search.
type SavedFilter struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	VaultID     *uuid.UUID
	Name        string
	Filters     json.RawMessage
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// SavedFilterStore is the persistence port for saved filters.
type SavedFilterStore interface {
	// Lock serializes the caller's writes in the workspace until the
	// transaction ends.
	Lock(ctx context.Context, workspaceID, userID uuid.UUID) error
	Count(ctx context.Context, workspaceID, userID uuid.UUID) (int, error)
	List(ctx context.Context, workspaceID, userID uuid.UUID, vaultID *uuid.UUID) ([]SavedFilter, error)
	// Create inserts a filter, or ErrSavedFilterExists.
	Create(ctx context.Context, f *SavedFilter) (SavedFilter, error)
	// Update renames and/or replaces a filter's JSON (nil leaves it), or
	// ErrSavedFilterNotFound / ErrSavedFilterExists.
	Update(ctx context.Context, workspaceID, userID, id uuid.UUID, name *string, filters json.RawMessage) (SavedFilter, error)
	Delete(ctx context.Context, workspaceID, userID, id uuid.UUID) error
	// DeleteAllFor removes everything a person saved in a workspace, favorites
	// too, and returns how many filters that was.
	DeleteAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error)
}

// SavedFilterEraser deletes a person's saved filters when they stop being a
// member (SavedFilterStore satisfies it).
type SavedFilterEraser interface {
	DeleteAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error)
}

// SavedFilterService keeps people's saved filters (Slice 5.5). They are
// private: every call is for the caller's own, and a vault's go through the
// vault's access check.
type SavedFilterService struct {
	store  SavedFilterStore
	vaults VaultGate
	tx     Transactor
}

// NewSavedFilterService returns a SavedFilterService.
func NewSavedFilterService(store SavedFilterStore, vaults VaultGate, tx Transactor) *SavedFilterService {
	return &SavedFilterService{store: store, vaults: vaults, tx: tx}
}

// savedFilterSpec is the shape of the filters JSON: the secret list's
// filters (Slice 5.4). Unknown keys are rejected.
type savedFilterSpec struct {
	Q            string   `json:"q"`
	Types        []string `json:"types"`
	Environments []string `json:"environments"`
	Statuses     []string `json:"statuses"`
	Tags         []string `json:"tags"`
	TagMatch     string   `json:"tagMatch"`
}

// CanonicalFilters checks a filters JSON against the filter schema and
// returns it in canonical form: every key present, arrays never null.
func CanonicalFilters(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, invalidField("filters", "is required")
	}
	var spec savedFilterSpec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return nil, invalidField("filters", "must be an object of q, types, environments, statuses, tags and tagMatch")
	}
	if dec.More() {
		return nil, invalidField("filters", "must be a single object")
	}
	if err := spec.validate(); err != nil {
		return nil, err
	}
	spec.Types, spec.Environments, spec.Statuses = nonNil(spec.Types), nonNil(spec.Environments), nonNil(spec.Statuses)
	spec.Tags = nonNil(spec.Tags)
	out, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// validate checks every value against the secret list's filters and puts the
// spec in canonical form (tags normalized, tagMatch defaulted).
func (spec *savedFilterSpec) validate() error {
	spec.Q = strings.TrimSpace(spec.Q)
	if utf8.RuneCountInString(spec.Q) > SecretSearchMaxLen {
		return invalidField("filters.q", "must be at most %d characters", SecretSearchMaxLen)
	}
	if err := checkValues("filters.types", spec.Types, func(v string) bool { return SecretType(v).Valid() }); err != nil {
		return err
	}
	if err := checkValues("filters.environments", spec.Environments, func(v string) bool { return EnvironmentTag(v).Valid() }); err != nil {
		return err
	}
	if err := checkValues("filters.statuses", spec.Statuses, func(v string) bool { return v == "expiring" || SecretStatus(v).Valid() }); err != nil {
		return err
	}
	tags, err := NormalizeTags(spec.Tags)
	if err != nil {
		return invalidField("filters.tags", "invalid tags")
	}
	spec.Tags = tags
	switch spec.TagMatch {
	case "":
		spec.TagMatch = tagMatchAll
	case tagMatchAll, tagMatchAny:
	default:
		return invalidField("filters.tagMatch", "must be all or any")
	}
	return nil
}

func nonNil(v []string) []string {
	// Sorted and de-duplicated; never nil, which would marshal as null.
	return append([]string{}, slices.Compact(slices.Sorted(slices.Values(v)))...)
}

func checkValues(field string, values []string, valid func(string) bool) error {
	if len(values) > savedFilterValuesMax {
		return invalidField(field, "has too many values")
	}
	for _, v := range values {
		if !valid(v) {
			return invalidField(field, "has an unknown value")
		}
	}
	return nil
}

func validSavedFilterName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > SavedFilterNameMaxLen {
		return "", invalidField("name", "must be 1 to %d characters", SavedFilterNameMaxLen)
	}
	return name, nil
}

// List returns the caller's filters for a vault, or (vaultID nil) for
// workspace search. A vault's need the vault to be open to the caller.
func (s *SavedFilterService) List(ctx context.Context, workspaceID uuid.UUID, vaultID *uuid.UUID) ([]SavedFilter, error) {
	a, err := s.authorize(ctx, workspaceID, vaultID)
	if err != nil {
		return nil, err
	}
	return s.store.List(ctx, workspaceID, a.UserID, vaultID)
}

// Create saves a filter for a vault (or workspace search), up to
// SavedFilterLimit per person per workspace.
func (s *SavedFilterService) Create(ctx context.Context, workspaceID uuid.UUID, vaultID *uuid.UUID, name string, filters json.RawMessage) (SavedFilter, error) {
	a, err := s.authorize(ctx, workspaceID, vaultID)
	if err != nil {
		return SavedFilter{}, err
	}
	name, err = validSavedFilterName(name)
	if err != nil {
		return SavedFilter{}, err
	}
	canonical, err := CanonicalFilters(filters)
	if err != nil {
		return SavedFilter{}, err
	}
	var out SavedFilter
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if lockErr := s.store.Lock(ctx, workspaceID, a.UserID); lockErr != nil {
			return lockErr
		}
		n, countErr := s.store.Count(ctx, workspaceID, a.UserID)
		if countErr != nil {
			return countErr
		}
		if n >= SavedFilterLimit {
			return ErrSavedFilterLimit
		}
		var createErr error
		out, createErr = s.store.Create(ctx, &SavedFilter{
			WorkspaceID: workspaceID, UserID: a.UserID, VaultID: vaultID, Name: name, Filters: canonical,
		})
		return createErr
	})
	return out, err
}

// Update renames a filter and/or replaces its filters (nil leaves them).
func (s *SavedFilterService) Update(ctx context.Context, workspaceID, id uuid.UUID, name *string, filters json.RawMessage) (SavedFilter, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return SavedFilter{}, err
	}
	if name != nil {
		trimmed, nameErr := validSavedFilterName(*name)
		if nameErr != nil {
			return SavedFilter{}, nameErr
		}
		name = &trimmed
	}
	if trimmed := bytes.TrimSpace(filters); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		if filters, err = CanonicalFilters(filters); err != nil {
			return SavedFilter{}, err
		}
	} else {
		filters = nil
	}
	return s.store.Update(ctx, workspaceID, a.UserID, id, name, filters)
}

// Delete removes one of the caller's filters.
func (s *SavedFilterService) Delete(ctx context.Context, workspaceID, id uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return err
	}
	return s.store.Delete(ctx, workspaceID, a.UserID, id)
}

// authorize is the caller, and for a vault's filters their right to open it
// (the usual 403 if they can't).
func (s *SavedFilterService) authorize(ctx context.Context, workspaceID uuid.UUID, vaultID *uuid.UUID) (Actor, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return Actor{}, err
	}
	if vaultID != nil {
		if err := openVault(ctx, s.vaults, workspaceID, *vaultID, PermView); err != nil {
			return Actor{}, err
		}
	}
	return a, nil
}
