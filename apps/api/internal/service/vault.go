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
	VaultNameMaxLen        = nameMaxLen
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

	// CanOpen is whether the user the vault was read for can open it, and
	// AccessExpiresAt when their grant ends (nil: no grant, or permanent).
	CanOpen         bool
	AccessExpiresAt *time.Time
	// Access is what the caller may do with it, set by the service. A
	// locked vault (VaultAccessNone) shows no contents: SecretCount is 0.
	Access VaultAccessLevel
	// DeletedAt is set in ListDeleted only.
	DeletedAt *time.Time
}

// withAccess sets v.Access for a caller with role, and hides a locked
// vault's contents.
func (v *Vault) withAccess(role WorkspaceRole) {
	switch {
	case opensEveryVault(role):
		v.Access, v.AccessExpiresAt = VaultAccessFull, nil
	case v.CanOpen:
		v.Access = VaultAccessGranted
	default:
		v.Access, v.SecretCount, v.AccessExpiresAt = VaultAccessNone, 0, nil
	}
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
	VaultGate
	// Create inserts a vault; ErrVaultNameTaken on a name conflict.
	Create(ctx context.Context, workspaceID, createdBy uuid.UUID, name, description, color string) (Vault, error)
	// List returns live vaults in the order of sort, filtered by a case-insensitive
	// substring of name or description when search is non-empty, each with
	// whether userID can open it.
	List(ctx context.Context, workspaceID, userID uuid.UUID, search string, sort VaultSort, limit, offset int) (VaultPage, error)
	// Get returns a live vault, or ErrVaultNotFound.
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error)
	// GetAs is Get with whether userID can open the vault.
	GetAs(ctx context.Context, workspaceID, id, userID uuid.UUID) (Vault, error)
	// Update applies the patch, or ErrVaultNotFound / ErrVaultNameTaken.
	Update(ctx context.Context, workspaceID, id uuid.UUID, patch VaultPatch) (Vault, error)
	// SoftDelete marks a live vault deleted, or ErrVaultNotFound.
	// It revokes the share links into it, so a restore brings none back, and
	// returns how many.
	SoftDelete(ctx context.Context, workspaceID, id uuid.UUID) (int, error)
	// ListDeleted returns the workspace's deleted vaults, last deleted
	// first, with DeletedAt and the secrets they'd bring back.
	ListDeleted(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (VaultPage, error)
	// Restore undoes SoftDelete: ErrVaultNotFound if it isn't deleted (or is
	// purged), ErrVaultNameTaken if a live vault has its name now.
	// It revokes any link left from a deletion that didn't, and returns how
	// many.
	Restore(ctx context.Context, workspaceID, id uuid.UUID) (int, error)
}

// VaultService owns vault CRUD inside a verified workspace. Callers pass the
// workspace id from the request's verified scope (middleware.RequireWorkspace),
// never from user input.
type VaultService struct {
	store VaultStore
	audit AuditRecorder
	tx    Transactor
	notes *NotificationService
}

// NewVaultService returns a VaultService over store. Every change is recorded
// in the audit log in the same transaction (ADR-035). notes may be nil.
func NewVaultService(store VaultStore, audit AuditRecorder, tx Transactor, notes *NotificationService) *VaultService {
	return &VaultService{store: store, audit: audit, tx: tx, notes: notes}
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
	v.Access = VaultAccessFull
	return v, err
}

// VaultSort is the order of a vault listing; empty is by name.
type VaultSort string

// The sorts a caller may ask for.
const (
	VaultSortName VaultSort = "name"
	// VaultSortCreated: the newest first.
	VaultSortCreated VaultSort = "created"
)

// ParseVaultSort reads ?sort=.
func ParseVaultSort(raw string) (VaultSort, error) {
	switch s := VaultSort(raw); s {
	case "", VaultSortName, VaultSortCreated:
		return s, nil
	default:
		return "", invalidField("sort", "must be name or created")
	}
}

// List returns one page of the workspace's vaults: every live vault, each
// with the caller's access to it. Locked vaults show no contents (ADR-044).
func (s *VaultService) List(ctx context.Context, workspaceID uuid.UUID, search string, sort VaultSort, limit, offset int) (VaultPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return VaultPage{}, err
	}
	page, err := s.store.List(ctx, workspaceID, a.UserID, strings.TrimSpace(search), sort, limit, offset)
	if err != nil {
		return VaultPage{}, err
	}
	for i := range page.Vaults {
		page.Vaults[i].withAccess(a.Role)
	}
	return page, nil
}

// Get returns one vault in the workspace with the caller's access to it. A
// locked vault is returned too, without its contents, so the page can say
// so (ADR-044).
func (s *VaultService) Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return Vault{}, err
	}
	v, err := s.store.GetAs(ctx, workspaceID, id, a.UserID)
	if err != nil {
		return Vault{}, err
	}
	v.withAccess(a.Role)
	return v, nil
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
	v.Access = VaultAccessFull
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

// Delete moves a vault to the trash. Its secrets become unreachable with it,
// until it's restored; after the retention it's purged (ADR-085).
func (s *VaultService) Delete(ctx context.Context, workspaceID, id, userID uuid.UUID) error {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		v, err := s.store.Get(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		revoked, err := s.store.SoftDelete(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		// Requests for it have nothing left to review.
		if err := s.notes.SettleStale(ctx, workspaceID); err != nil {
			return err
		}
		return s.record(ctx, &v, userID, AuditVaultDeleted, map[string]any{metaSecretCount: v.SecretCount, metaRevokedLinks: revoked})
	})
}

// ListDeleted returns a page of the workspace's deleted vaults, for those who
// can restore them.
func (s *VaultService) ListDeleted(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (VaultPage, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return VaultPage{}, err
	}
	return s.store.ListDeleted(ctx, workspaceID, limit, offset)
}

// Restore brings a deleted vault back with its secrets, and the access people
// had to it that hasn't ended since. Share links stay revoked.
func (s *VaultService) Restore(ctx context.Context, workspaceID, id, userID uuid.UUID) (Vault, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return Vault{}, err
	}
	var v Vault
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		revoked, err := s.store.Restore(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if v, err = s.store.Get(ctx, workspaceID, id); err != nil {
			return err
		}
		return s.record(ctx, &v, userID, AuditVaultRestored, map[string]any{metaSecretCount: v.SecretCount, metaRevokedLinks: revoked})
	})
	v.Access = VaultAccessFull
	return v, err
}

func normalizeVaultName(name string) (string, error) {
	name, ok := normalizeName(name)
	if !ok {
		return "", ErrInvalidVaultName
	}
	return name, nil
}

// nameMaxLen is how long the name of a workspace, vault or group can be.
const nameMaxLen = 64

// normalizeName trims a user-chosen name and reports whether it is 1 to
// nameMaxLen characters with no control characters (so it stays on one line).
func normalizeName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > nameMaxLen || hasControl(name) {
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
