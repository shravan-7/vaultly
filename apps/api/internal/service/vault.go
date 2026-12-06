package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Vault errors.
var (
	// ErrVaultNotFound: no live vault with this id in the workspace. A vault
	// in another workspace is "not found" too, so ids never leak across
	// tenants.
	ErrVaultNotFound = errors.New("vault not found")
	// ErrVaultNameTaken: the workspace already has a live vault with this
	// name (case-insensitive).
	ErrVaultNameTaken = errors.New("vault name already taken")
	// ErrInvalidVaultName: blank, too long, or contains control characters.
	ErrInvalidVaultName = errors.New("invalid vault name")
	// ErrInvalidVaultDescription: longer than VaultDescriptionMaxLen.
	ErrInvalidVaultDescription = errors.New("invalid vault description")
	// ErrInvalidVaultColor: not a #rrggbb hex color.
	ErrInvalidVaultColor = errors.New("invalid vault color")
)

// Vault limits, mirrored by the table's CHECK constraints.
const (
	VaultNameMaxLen        = 64
	VaultDescriptionMaxLen = 500
	// DefaultVaultColor is the indigo badge used when none is chosen.
	DefaultVaultColor = "#6366f1"
)

// Vault is the domain view of a vault plus its live secret count.
type Vault struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	Description string
	Color       string
	SecretCount int
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// VaultPatch is a partial update; nil fields are left unchanged.
type VaultPatch struct {
	Name        *string
	Description *string
	Color       *string
}

// VaultPage is one page of a vault listing plus the filtered total.
type VaultPage struct {
	Vaults []Vault
	Total  int
}

// VaultStore is the persistence port for vaults. Every method is scoped by
// workspace (SECURITY.md §8, layer 1).
type VaultStore interface {
	// Create inserts a vault; ErrVaultNameTaken on a name conflict.
	Create(ctx context.Context, workspaceID, createdBy uuid.UUID, name, description, color string) (Vault, error)
	// List returns live vaults by name, filtered by a case-insensitive
	// substring of name or description when search is non-empty.
	List(ctx context.Context, workspaceID uuid.UUID, search string, limit, offset int) (VaultPage, error)
	// Get returns a live vault, or ErrVaultNotFound.
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error)
	// Update applies the patch, or ErrVaultNotFound / ErrVaultNameTaken.
	Update(ctx context.Context, workspaceID, id uuid.UUID, patch VaultPatch) (Vault, error)
	// SoftDelete marks a live vault deleted, or ErrVaultNotFound.
	SoftDelete(ctx context.Context, workspaceID, id uuid.UUID) error
}

// VaultService owns vault CRUD inside a verified workspace. Callers pass the
// workspace id from the request's verified scope (middleware.RequireWorkspace),
// never from user input.
type VaultService struct {
	store VaultStore
	audit AuditRecorder
	tx    Transactor
}

// NewVaultService returns a VaultService over store. Every change is recorded
// in the audit log in the same transaction (ADR-035).
func NewVaultService(store VaultStore, audit AuditRecorder, tx Transactor) *VaultService {
	return &VaultService{store: store, audit: audit, tx: tx}
}

func (s *VaultService) record(ctx context.Context, v *Vault, userID uuid.UUID, action string, meta map[string]any) error {
	return s.audit.Record(ctx, &AuditEvent{
		WorkspaceID: v.WorkspaceID, ActorID: actor(userID), Action: action,
		ResourceType: ResourceVault, ResourceID: actor(v.ID), ResourceLabel: v.Name, Metadata: meta,
	})
}

// VaultInput is a new vault's fields. An empty Color gets the default.
type VaultInput struct {
	Name        string
	Description string
	Color       string
}

// Create adds a vault to the workspace.
func (s *VaultService) Create(ctx context.Context, workspaceID, userID uuid.UUID, in VaultInput) (Vault, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return Vault{}, err
	}
	name, err := normalizeVaultName(in.Name)
	if err != nil {
		return Vault{}, err
	}
	description, err := normalizeVaultDescription(in.Description)
	if err != nil {
		return Vault{}, err
	}
	color := DefaultVaultColor
	if in.Color != "" {
		if color, err = normalizeVaultColor(in.Color); err != nil {
			return Vault{}, err
		}
	}
	var v Vault
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var createErr error
		if v, createErr = s.store.Create(ctx, workspaceID, userID, name, description, color); createErr != nil {
			return createErr
		}
		return s.record(ctx, &v, userID, AuditVaultCreated, map[string]any{"color": v.Color})
	})
	return v, err
}

// List returns one page of the workspace's vaults.
func (s *VaultService) List(ctx context.Context, workspaceID uuid.UUID, search string, limit, offset int) (VaultPage, error) {
	if _, err := requirePermission(ctx, workspaceID, PermView); err != nil {
		return VaultPage{}, err
	}
	return s.store.List(ctx, workspaceID, strings.TrimSpace(search), limit, offset)
}

// Get returns one vault in the workspace.
func (s *VaultService) Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error) {
	if _, err := requirePermission(ctx, workspaceID, PermView); err != nil {
		return Vault{}, err
	}
	return s.store.Get(ctx, workspaceID, id)
}

// Update renames a vault or changes its description or color.
func (s *VaultService) Update(ctx context.Context, workspaceID, id, userID uuid.UUID, patch VaultPatch) (Vault, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return Vault{}, err
	}
	if patch.Name != nil {
		name, err := normalizeVaultName(*patch.Name)
		if err != nil {
			return Vault{}, err
		}
		patch.Name = &name
	}
	if patch.Description != nil {
		description, err := normalizeVaultDescription(*patch.Description)
		if err != nil {
			return Vault{}, err
		}
		patch.Description = &description
	}
	if patch.Color != nil {
		color, err := normalizeVaultColor(*patch.Color)
		if err != nil {
			return Vault{}, err
		}
		patch.Color = &color
	}
	var v Vault
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		before, err := s.store.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if v, err = s.store.Update(ctx, workspaceID, id, patch); err != nil {
			return err
		}
		return s.record(ctx, &v, userID, AuditVaultUpdated, vaultChanges(&before, &v))
	})
	return v, err
}

// vaultChanges describes an update for the audit record.
func vaultChanges(before, after *Vault) map[string]any {
	changed := []string{}
	meta := map[string]any{}
	if before.Name != after.Name {
		changed = append(changed, "name")
		meta["from"] = before.Name
	}
	if before.Description != after.Description {
		changed = append(changed, "description")
	}
	if before.Color != after.Color {
		changed = append(changed, "color")
	}
	meta["changed"] = changed
	return meta
}

// Delete soft-deletes a vault. Its secrets become unreachable with it.
func (s *VaultService) Delete(ctx context.Context, workspaceID, id, userID uuid.UUID) error {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		v, err := s.store.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if err := s.store.SoftDelete(ctx, workspaceID, id); err != nil {
			return err
		}
		return s.record(ctx, &v, userID, AuditVaultDeleted, map[string]any{"secretCount": v.SecretCount})
	})
}

func normalizeVaultName(name string) (string, error) {
	name, ok := normalizeName(name, VaultNameMaxLen)
	if !ok {
		return "", ErrInvalidVaultName
	}
	return name, nil
}

// normalizeName trims a user-chosen name and reports whether it is 1 to
// maxLen characters with no control characters (so it stays on one line).
func normalizeName(name string, maxLen int) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxLen || hasControl(name) {
		return "", false
	}
	return name, true
}

func normalizeVaultDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > VaultDescriptionMaxLen {
		return "", ErrInvalidVaultDescription
	}
	return description, nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// normalizeVaultColor lowercases and validates a #rrggbb color.
func normalizeVaultColor(color string) (string, error) {
	color = strings.ToLower(strings.TrimSpace(color))
	if !hexColor.MatchString(color) {
		return "", ErrInvalidVaultColor
	}
	return color, nil
}

// hasControl reports whether s contains a control character. Newlines and
// tabs are control characters too: names are single-line.
func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}
