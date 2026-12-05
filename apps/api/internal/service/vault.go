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
}

// NewVaultService returns a VaultService over store.
func NewVaultService(store VaultStore) *VaultService {
	return &VaultService{store: store}
}

// VaultInput is a new vault's fields. An empty Color gets the default.
type VaultInput struct {
	Name        string
	Description string
	Color       string
}

// Create adds a vault to the workspace.
func (s *VaultService) Create(ctx context.Context, workspaceID, userID uuid.UUID, in VaultInput) (Vault, error) {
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
	return s.store.Create(ctx, workspaceID, userID, name, description, color)
}

// List returns one page of the workspace's vaults.
func (s *VaultService) List(ctx context.Context, workspaceID uuid.UUID, search string, limit, offset int) (VaultPage, error) {
	return s.store.List(ctx, workspaceID, strings.TrimSpace(search), limit, offset)
}

// Get returns one vault in the workspace.
func (s *VaultService) Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error) {
	return s.store.Get(ctx, workspaceID, id)
}

// Update renames a vault or changes its description or color.
func (s *VaultService) Update(ctx context.Context, workspaceID, id uuid.UUID, patch VaultPatch) (Vault, error) {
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
	return s.store.Update(ctx, workspaceID, id, patch)
}

// Delete soft-deletes a vault. Its secrets become unreachable with it.
func (s *VaultService) Delete(ctx context.Context, workspaceID, id uuid.UUID) error {
	return s.store.SoftDelete(ctx, workspaceID, id)
}

func normalizeVaultName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > VaultNameMaxLen || hasControl(name) {
		return "", ErrInvalidVaultName
	}
	return name, nil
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
