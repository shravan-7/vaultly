package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Workspace errors. Stores return ErrWorkspaceNotFound and the two *Taken
// conflicts; the service adds the authorization and validation outcomes.
var (
	// ErrWorkspaceNotFound: no live workspace has this id.
	ErrWorkspaceNotFound = errors.New("workspace not found")
	// ErrWorkspaceForbidden: the workspace exists but the caller isn't a live
	// member, or their role doesn't allow the action (ADR-041).
	ErrWorkspaceForbidden = errors.New("workspace access forbidden")
	// ErrWorkspaceSlugTaken: another live workspace already uses the slug.
	ErrWorkspaceSlugTaken = errors.New("workspace slug already taken")
	// ErrWorkspaceNameTaken: the caller already has a live workspace with
	// this name (case-insensitive).
	ErrWorkspaceNameTaken = errors.New("workspace name already taken")
	// ErrInvalidWorkspaceName: blank, too long, or contains control characters.
	ErrInvalidWorkspaceName = errors.New("invalid workspace name")
	// ErrInvalidWorkspaceSlug: not lowercase letters, digits and single
	// hyphens, or outside the length bounds.
	ErrInvalidWorkspaceSlug = errors.New("invalid workspace slug")
)

// Workspace limits, mirrored by the table's CHECK constraints.
const (
	WorkspaceNameMaxLen = nameMaxLen
	WorkspaceSlugMinLen = 2
	WorkspaceSlugMaxLen = 48
)

// Workspace is the domain view of a workspace row plus its live contents
// counts and, from List and Authorize, the caller's role there.
type Workspace struct {
	ID          uuid.UUID
	Name        string
	Slug        string
	Type        string
	OwnerID     uuid.UUID
	Role        WorkspaceRole // the caller's; empty from store reads that have no caller
	LogoURL     *string
	VaultCount  int
	SecretCount int
	// MemberCount is how many people are in it; from List only.
	MemberCount int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	IPAllowlist IPAllowlist
	// IPBlocked: List found that the caller can't use it from where they are.
	IPBlocked bool
	// DeletedAt is set in ListDeleted only.
	DeletedAt *time.Time
}

// WorkspaceStore is the persistence port for workspaces. Rename and SoftDelete
// are owner-scoped in SQL as well as in the service, so a bug above the store
// can't touch a workspace the caller doesn't own.
type WorkspaceStore interface {
	// Create inserts a workspace; ErrWorkspaceSlugTaken / ErrWorkspaceNameTaken
	// on a unique conflict.
	Create(ctx context.Context, ownerID uuid.UUID, name, slug string) (Workspace, error)
	// ListForMember returns the live workspaces the user is a live member
	// of, oldest first, each with the user's Role.
	ListForMember(ctx context.Context, userID uuid.UUID) ([]Workspace, error)
	// GetForUser returns a live workspace with userID's Role, which is empty
	// if they aren't a live member, or ErrWorkspaceNotFound. It carries no
	// counts: every workspace request reads it.
	GetForUser(ctx context.Context, id, userID uuid.UUID) (Workspace, error)
	// GetByID returns a live workspace, or ErrWorkspaceNotFound.
	GetByID(ctx context.Context, id uuid.UUID) (Workspace, error)
	// CountContents counts a workspace's live vaults, and the secrets in the
	// ones viewerID can open (ADR-044).
	CountContents(ctx context.Context, id, viewerID uuid.UUID) (vaults, secrets int, err error)
	// Rename sets the name of a live workspace the owner owns, or
	// ErrWorkspaceNotFound; ErrWorkspaceNameTaken on conflict.
	Rename(ctx context.Context, id, ownerID uuid.UUID, name string) (Workspace, error)
	// SoftDelete marks a live owned workspace deleted, or ErrWorkspaceNotFound.
	// It revokes the share links into it and returns how many.
	SoftDelete(ctx context.Context, id, ownerID uuid.UUID) (int, error)
	// ListDeleted returns the workspaces ownerID owns that were deleted
	// after since, last deleted first, with DeletedAt.
	ListDeleted(ctx context.Context, ownerID uuid.UUID, since time.Time) ([]Workspace, error)
	// Restore undoes SoftDelete on one of them, or ErrWorkspaceNotFound;
	// ErrWorkspaceNameTaken or ErrWorkspaceSlugTaken if a live workspace has
	// its name or address now. Share links stay revoked, and people whose
	// account was deleted meanwhile stay out.
	Restore(ctx context.Context, id, ownerID uuid.UUID, since time.Time) (Workspace, error)
	// Lock is GetByID, holding the row until the transaction ends.
	Lock(ctx context.Context, id uuid.UUID) (Workspace, error)
	// GetBySlug is GetByID by address.
	GetBySlug(ctx context.Context, slug string) (Workspace, error)
	// SetIPAllowlist replaces a live workspace's ranges, or
	// ErrWorkspaceNotFound.
	SetIPAllowlist(ctx context.Context, id uuid.UUID, l *IPAllowlist) error
	// SetOwner moves owner_id from ownerID to newOwnerID on a live workspace
	// (Slice 2.7), or ErrWorkspaceNotFound; ErrWorkspaceNameTaken if the new
	// owner already owns a live workspace with this name.
	SetOwner(ctx context.Context, id, ownerID, newOwnerID uuid.UUID) error
}

// WorkspaceService owns workspace CRUD and the membership check every
// workspace-scoped request goes through (ADR-030, ADR-041).
type WorkspaceService struct {
	store   WorkspaceStore
	members MembershipStore
	audit   AuditRecorder
	tx      Transactor
	// randomSuffix generates the disambiguating slug suffix; replaceable in
	// tests so collisions are deterministic.
	randomSuffix func() string
}

// NewWorkspaceService returns a WorkspaceService over the workspace and
// membership stores.
func NewWorkspaceService(store WorkspaceStore, members MembershipStore, audit AuditRecorder, tx Transactor) *WorkspaceService {
	return &WorkspaceService{store: store, members: members, audit: audit, tx: tx, randomSuffix: randomSlugSuffix}
}

// create inserts the workspace, its creator's owner membership and its
// workspace.created record in one transaction. Each slug attempt gets its own transaction: a unique violation
// aborts the transaction it happens in.
func (s *WorkspaceService) create(ctx context.Context, ownerID uuid.UUID, name, slug string) (Workspace, error) {
	var ws Workspace
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if ws, err = s.store.Create(ctx, ownerID, name, slug); err != nil {
			return err
		}
		if _, err = s.members.Add(ctx, ws.ID, ownerID, RoleOwner, nil); err != nil {
			return err
		}
		ws.Role = RoleOwner
		return s.audit.Record(ctx, &AuditEvent{
			WorkspaceID: ws.ID, ActorID: actor(ownerID), Action: AuditWorkspaceCreated,
			ResourceType: ResourceWorkspace, ResourceID: actor(ws.ID), ResourceLabel: ws.Name,
			Metadata: map[string]any{"slug": ws.Slug},
		})
	})
	return ws, err
}

// slugAttempts bounds how many suffixed slugs Create tries after the plain
// slugified name is taken. Each suffix has 36^4 ≈ 1.7M values, so exhausting
// this means something is wrong, not unlucky.
const slugAttempts = 5

// Create makes a workspace owned by ownerID. With an explicit slug, a conflict
// is the caller's to resolve (ErrWorkspaceSlugTaken). Without one, the slug is
// derived from the name, and a taken slug gets a short random suffix instead
// of failing: users pick names, not addresses.
func (s *WorkspaceService) Create(ctx context.Context, ownerID uuid.UUID, name, slug string) (Workspace, error) {
	name, err := normalizeWorkspaceName(name)
	if err != nil {
		return Workspace{}, err
	}
	if slug != "" {
		if !validSlug(slug) {
			return Workspace{}, ErrInvalidWorkspaceSlug
		}
		return s.create(ctx, ownerID, name, slug)
	}

	base := Slugify(name)
	candidate := base
	for range slugAttempts {
		ws, err := s.create(ctx, ownerID, name, candidate)
		if !errors.Is(err, ErrWorkspaceSlugTaken) {
			return ws, err
		}
		candidate = withSuffix(base, s.randomSuffix())
	}
	return Workspace{}, fmt.Errorf("generate a free slug for %q: %w", base, ErrWorkspaceSlugTaken)
}

// List returns the caller's workspaces. One they can't use from their address
// is marked IPBlocked, and says nothing of what's in it.
func (s *WorkspaceService) List(ctx context.Context, userID uuid.UUID) ([]Workspace, error) {
	list, err := s.store.ListForMember(ctx, userID)
	for i := range list {
		if ws := &list[i]; ws.IPAllowlist.check(ctx) != nil {
			ws.IPBlocked, ws.VaultCount, ws.SecretCount, ws.MemberCount = true, 0, 0, 0
		}
	}
	return list, err
}

// Authorize returns the workspace, with the caller's Role, if userID is a
// live member; ErrWorkspaceNotFound if it doesn't exist (or is deleted), and
// ErrWorkspaceForbidden if they aren't a member; an IPNotAllowedError if they
// are, but not from this address (ADR-083). It is the single membership
// check: both the /workspaces/{id} routes and the X-Workspace-ID middleware
// go through it (ADR-041).
func (s *WorkspaceService) Authorize(ctx context.Context, userID, workspaceID uuid.UUID) (Workspace, error) {
	ws, err := s.membership(ctx, userID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	if ipErr := ws.IPAllowlist.check(ctx); ipErr != nil {
		return Workspace{}, ipErr
	}
	return ws, nil
}

// membership is Authorize from any address: only for leaving, which ends the
// caller's own access.
func (s *WorkspaceService) membership(ctx context.Context, userID, workspaceID uuid.UUID) (Workspace, error) {
	ws, err := s.store.GetForUser(ctx, workspaceID, userID)
	if err != nil {
		return Workspace{}, err
	}
	if ws.Role == "" {
		return Workspace{}, ErrWorkspaceForbidden
	}
	return ws, nil
}

// Get is Authorize with the workspace's counts, to show it.
func (s *WorkspaceService) Get(ctx context.Context, userID, workspaceID uuid.UUID) (Workspace, error) {
	ws, err := s.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	ws.VaultCount, ws.SecretCount, err = s.store.CountContents(ctx, workspaceID, userID)
	return ws, err
}

// authorizeOwner is Authorize for renaming and deleting the workspace
// (PermManageWorkspace: the owner). These routes take the workspace from the
// path, not the workspace middleware, so the role comes from Authorize.
func (s *WorkspaceService) authorizeOwner(ctx context.Context, userID, workspaceID uuid.UUID) (Workspace, error) {
	ws, err := s.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	if !ws.Role.Can(PermManageWorkspace) {
		return Workspace{}, ErrForbidden
	}
	return ws, nil
}

// ListMembers pages through the workspace's live members for any member of
// it. role, when set, filters to that role.
func (s *WorkspaceService) ListMembers(ctx context.Context, userID, workspaceID uuid.UUID, role WorkspaceRole, limit, offset int) (MemberPage, error) {
	if role != "" && !role.Valid() {
		return MemberPage{}, ErrInvalidWorkspaceRole
	}
	ws, err := s.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return MemberPage{}, err
	}
	page, err := s.members.ListMembers(ctx, workspaceID, role, limit, offset)
	if err != nil || !ws.Role.Can(PermManageMembers) {
		return page, err
	}
	return page, s.members.Describe(ctx, workspaceID, page.Members)
}

// Rename changes the workspace's display name. The slug is an address and
// stays put.
func (s *WorkspaceService) Rename(ctx context.Context, userID, workspaceID uuid.UUID, name string) (Workspace, error) {
	name, err := normalizeWorkspaceName(name)
	if err != nil {
		return Workspace{}, err
	}
	before, err := s.authorizeOwner(ctx, userID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	var ws Workspace
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var renameErr error
		if ws, renameErr = s.store.Rename(ctx, workspaceID, userID, name); renameErr != nil {
			return renameErr
		}
		if ws.VaultCount, ws.SecretCount, renameErr = s.store.CountContents(ctx, workspaceID, userID); renameErr != nil {
			return renameErr
		}
		return s.audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditWorkspaceRenamed,
			ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID), ResourceLabel: ws.Name,
			Metadata: map[string]any{metaFrom: before.Name, metaTo: ws.Name},
		})
	})
	ws.Role = before.Role
	return ws, err
}

// Delete soft-deletes the workspace. Everything inside it becomes unreachable
// at once, because every workspace-scoped request is authorized against a
// live workspace first.
func (s *WorkspaceService) Delete(ctx context.Context, userID, workspaceID uuid.UUID) error {
	ws, err := s.authorizeOwner(ctx, userID, workspaceID)
	if err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		revoked, err := s.store.SoftDelete(ctx, workspaceID, userID)
		if err != nil {
			return err
		}
		return s.audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditWorkspaceDeleted,
			ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID), ResourceLabel: ws.Name,
			Metadata: map[string]any{metaRevokedLinks: revoked},
		})
	})
}

// ListDeleted returns the caller's own workspaces deleted after since: the
// ones they can still restore. What's older is purged, or about to be.
func (s *WorkspaceService) ListDeleted(ctx context.Context, userID uuid.UUID, since time.Time) ([]Workspace, error) {
	return s.store.ListDeleted(ctx, userID, since)
}

// Restore brings back a workspace its owner deleted after since, with its
// vaults, members and settings as they were (ADR-085).
func (s *WorkspaceService) Restore(ctx context.Context, userID, workspaceID uuid.UUID, since time.Time) (Workspace, error) {
	var ws Workspace
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if ws, err = s.store.Restore(ctx, workspaceID, userID, since); err != nil {
			return err
		}
		if ipErr := ws.IPAllowlist.check(ctx); ipErr != nil {
			return ipErr
		}
		if ws.VaultCount, ws.SecretCount, err = s.store.CountContents(ctx, workspaceID, userID); err != nil {
			return err
		}
		return s.audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditWorkspaceRestored,
			ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID), ResourceLabel: ws.Name,
		})
	})
	if err != nil {
		return Workspace{}, err
	}
	ws.Role = RoleOwner
	return ws, nil
}

func normalizeWorkspaceName(name string) (string, error) {
	name, ok := normalizeName(name)
	if !ok {
		return "", ErrInvalidWorkspaceName
	}
	return name, nil
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validSlug(slug string) bool {
	return len(slug) >= WorkspaceSlugMinLen && len(slug) <= WorkspaceSlugMaxLen && slugPattern.MatchString(slug)
}

// slugBaseMaxLen leaves room for a "-xxxx" suffix inside WorkspaceSlugMaxLen.
const slugBaseMaxLen = WorkspaceSlugMaxLen - 5

// Slugify turns a display name into a URL-safe slug: ASCII letters and digits
// lowercased, every other run of characters collapsed to one hyphen, trimmed
// to fit. A name with too little ASCII to make a slug ("日本", "!!") becomes
// "workspace"; the suffix logic keeps those unique.
func Slugify(name string) string {
	var b strings.Builder
	pendingHyphen := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if pendingHyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingHyphen = false
			b.WriteRune(r)
			continue
		}
		pendingHyphen = true
	}
	slug := b.String()
	if len(slug) > slugBaseMaxLen {
		slug = strings.TrimRight(slug[:slugBaseMaxLen], "-")
	}
	if len(slug) < WorkspaceSlugMinLen {
		return "workspace"
	}
	return slug
}

func withSuffix(base, suffix string) string {
	return base + "-" + suffix
}

const slugAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// randomSlugSuffix returns 4 random base-36 characters.
func randomSlugSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error (Go 1.24+)
	for i := range b {
		b[i] = slugAlphabet[int(b[i])%len(slugAlphabet)]
	}
	return string(b)
}
