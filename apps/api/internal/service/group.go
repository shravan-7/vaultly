package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Group audit actions (ADR-090).
const (
	AuditGroupCreated       = "group.created"
	AuditGroupRenamed       = "group.renamed"
	AuditGroupDeleted       = "group.deleted"
	AuditGroupMemberAdded   = "group.member_added"
	AuditGroupMemberRemoved = "group.member_removed"
	AuditGroupVaultAdded    = "group.vault_added"
	AuditGroupVaultRemoved  = "group.vault_removed"

	// ResourceGroup is the audit resource type.
	ResourceGroup = "group"

	metaVaultName = "vaultName"
)

// Group limits.
const (
	GroupNameMaxLen = nameMaxLen
	// GroupLimit is how many groups a workspace can have.
	GroupLimit = 100
)

var (
	// ErrGroupNotFound: no such group in the workspace.
	ErrGroupNotFound = errors.New("group not found")
	// ErrGroupNameTaken: the workspace has a group of that name.
	ErrGroupNameTaken = errors.New("group name already in use")
	// ErrGroupLimit: the workspace has GroupLimit groups.
	ErrGroupLimit = errors.New("group limit reached")
	// ErrInvalidGroupName: blank, too long, or more than one line.
	ErrInvalidGroupName = errors.New("invalid group name")
)

// Group is people who get the same vaults.
type Group struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	// Members and Vaults count what's in it.
	Members, Vaults int
}

// GroupMember is someone in a group.
type GroupMember struct {
	UserID    uuid.UUID
	Email     string
	FullName  string
	AvatarURL *string
	Role      WorkspaceRole
	AddedAt   time.Time
}

// GroupVault is a vault a group opens.
type GroupVault struct {
	ID      uuid.UUID
	Name    string
	Color   string
	AddedAt time.Time
}

// GroupDetail is a group with everyone and every vault in it.
type GroupDetail struct {
	Group
	People []GroupMember
	Opens  []GroupVault
}

// GroupGrants selects some of a group's grants: nil is everyone, or every
// vault.
type GroupGrants struct {
	UserID  *uuid.UUID
	VaultID *uuid.UUID
}

// GroupStore is the persistence port for groups.
type GroupStore interface {
	// Create inserts a group, or ErrGroupNameTaken or ErrGroupLimit.
	Create(ctx context.Context, workspaceID uuid.UUID, name string, createdBy uuid.UUID) (Group, error)
	List(ctx context.Context, workspaceID uuid.UUID) ([]Group, error)
	// Get returns a group, or ErrGroupNotFound.
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Group, error)
	// Lock returns a group, locked for the transaction, or ErrGroupNotFound.
	Lock(ctx context.Context, workspaceID, id uuid.UUID) (Group, error)
	// Rename changes a group's name, or ErrGroupNameTaken.
	Rename(ctx context.Context, id uuid.UUID, name string) error
	// Delete takes everyone and every vault out of a group and hides it.
	Delete(ctx context.Context, id uuid.UUID) error

	Members(ctx context.Context, id uuid.UUID) ([]GroupMember, error)
	Vaults(ctx context.Context, id uuid.UUID) ([]GroupVault, error)
	// LockMembers returns who is in a group and holds them there for the
	// transaction.
	LockMembers(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error)

	// These four report whether anything changed.
	AddMember(ctx context.Context, id, userID, addedBy uuid.UUID) (bool, error)
	RemoveMember(ctx context.Context, id, userID uuid.UUID) (bool, error)
	AddVault(ctx context.Context, id, vaultID, addedBy uuid.UUID) (bool, error)
	RemoveVault(ctx context.Context, id, vaultID uuid.UUID) (bool, error)

	// Grant creates the grants the group gives and doesn't yet.
	Grant(ctx context.Context, id, grantedBy uuid.UUID, of GroupGrants) error
	// Revoke ends the grants the group gave.
	Revoke(ctx context.Context, id uuid.UUID, of GroupGrants) error
}

// GroupDeps are GroupService's collaborators.
type GroupDeps struct {
	Groups  GroupStore
	Vaults  VaultStore
	Members MembershipStore
	Links   ShareLinkRevoker
	Audit   AuditRecorder
	Tx      Transactor
}

// GroupService manages groups (ADR-090): owners and admins put people and
// vaults in one, and everyone in it can open every vault in it.
//
// What a group opens is held as each person's own grant, marked with the
// group. Someone can hold one grant of their own for a vault and one through
// each group, and can open it while any of them lasts.
//
// Locks go: membership, group, who is in it, grants, share links. Removing
// someone from the workspace takes them in the same order.
type GroupService struct {
	d GroupDeps
}

// NewGroupService returns a GroupService.
func NewGroupService(d *GroupDeps) *GroupService {
	return &GroupService{d: *d}
}

// List returns the workspace's groups, by name.
func (s *GroupService) List(ctx context.Context, workspaceID uuid.UUID) ([]Group, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaultAccess); err != nil {
		return nil, err
	}
	return s.d.Groups.List(ctx, workspaceID)
}

// Get returns a group with everyone and every vault in it.
func (s *GroupService) Get(ctx context.Context, workspaceID, id uuid.UUID) (GroupDetail, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaultAccess); err != nil {
		return GroupDetail{}, err
	}
	g, err := s.d.Groups.Get(ctx, workspaceID, id)
	if err != nil {
		return GroupDetail{}, err
	}
	people, err := s.d.Groups.Members(ctx, id)
	if err != nil {
		return GroupDetail{}, err
	}
	vaults, err := s.d.Groups.Vaults(ctx, id)
	if err != nil {
		return GroupDetail{}, err
	}
	g.Members, g.Vaults = len(people), len(vaults)
	return GroupDetail{Group: g, People: people, Opens: vaults}, nil
}

// Create makes an empty group.
func (s *GroupService) Create(ctx context.Context, workspaceID uuid.UUID, rawName string) (Group, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return Group{}, err
	}
	name, ok := normalizeName(rawName)
	if !ok {
		return Group{}, ErrInvalidGroupName
	}
	var g Group
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		var createErr error
		if g, createErr = s.d.Groups.Create(ctx, workspaceID, name, a.UserID); createErr != nil {
			return createErr
		}
		return s.record(ctx, workspaceID, &g, a.UserID, AuditGroupCreated, nil)
	})
	return g, err
}

// Rename changes a group's name.
func (s *GroupService) Rename(ctx context.Context, workspaceID, id uuid.UUID, rawName string) error {
	name, ok := normalizeName(rawName)
	return s.change(ctx, workspaceID, id, func(ctx context.Context, g *Group, by uuid.UUID) error {
		if !ok {
			return ErrInvalidGroupName
		}
		if name == g.Name {
			return nil
		}
		if err := s.d.Groups.Rename(ctx, id, name); err != nil {
			return err
		}
		from := g.Name
		g.Name = name
		return s.record(ctx, workspaceID, g, by, AuditGroupRenamed, map[string]any{metaFrom: from, metaTo: name})
	})
}

// Delete ends a group and the access it gave.
func (s *GroupService) Delete(ctx context.Context, workspaceID, id uuid.UUID) error {
	return s.change(ctx, workspaceID, id, func(ctx context.Context, g *Group, by uuid.UUID) error {
		people, err := s.d.Groups.LockMembers(ctx, id)
		if err != nil {
			return err
		}
		if deleteErr := s.d.Groups.Delete(ctx, id); deleteErr != nil {
			return deleteErr
		}
		links, err := s.revoke(ctx, workspaceID, id, by, people, GroupGrants{})
		if err != nil {
			return err
		}
		return s.record(ctx, workspaceID, g, by, AuditGroupDeleted, map[string]any{"members": len(people), metaRevokedShareLinks: links})
	})
}

// AddMember puts a member or viewer in a group. Someone already in it stays.
func (s *GroupService) AddMember(ctx context.Context, workspaceID, id, userID uuid.UUID) error {
	return s.changeMember(ctx, workspaceID, id, userID, func(ctx context.Context, g *Group, m *Member, by uuid.UUID) error {
		if opensEveryVault(m.Role) {
			return ErrVaultGrantFullAccess
		}
		added, err := s.d.Groups.AddMember(ctx, id, userID, by)
		if err != nil || !added {
			return err
		}
		if err := s.grant(ctx, workspaceID, id, by, []uuid.UUID{userID}, GroupGrants{UserID: &userID}); err != nil {
			return err
		}
		return s.record(ctx, workspaceID, g, by, AuditGroupMemberAdded, map[string]any{metaUserID: userID.String(), metaEmail: m.Email})
	})
}

// RemoveMember takes someone out of a group. Someone not in it is no error.
func (s *GroupService) RemoveMember(ctx context.Context, workspaceID, id, userID uuid.UUID) error {
	return s.changeMember(ctx, workspaceID, id, userID, func(ctx context.Context, g *Group, m *Member, by uuid.UUID) error {
		removed, err := s.d.Groups.RemoveMember(ctx, id, userID)
		if err != nil || !removed {
			return err
		}
		links, err := s.revoke(ctx, workspaceID, id, by, []uuid.UUID{userID}, GroupGrants{UserID: &userID})
		if err != nil {
			return err
		}
		return s.record(ctx, workspaceID, g, by, AuditGroupMemberRemoved, map[string]any{
			metaUserID: userID.String(), metaEmail: m.Email, metaRevokedShareLinks: links,
		})
	})
}

// AddVault opens a vault to everyone in a group.
func (s *GroupService) AddVault(ctx context.Context, workspaceID, id, vaultID uuid.UUID) error {
	return s.changeVault(ctx, workspaceID, id, vaultID, func(ctx context.Context, g *Group, v *Vault, people []uuid.UUID, by uuid.UUID) error {
		added, err := s.d.Groups.AddVault(ctx, id, vaultID, by)
		if err != nil || !added {
			return err
		}
		if err := s.grant(ctx, workspaceID, id, by, people, GroupGrants{VaultID: &vaultID}); err != nil {
			return err
		}
		return s.record(ctx, workspaceID, g, by, AuditGroupVaultAdded, map[string]any{metaVaultID: vaultID.String(), metaVaultName: v.Name})
	})
}

// RemoveVault closes a vault to everyone in a group who can't open it some
// other way.
func (s *GroupService) RemoveVault(ctx context.Context, workspaceID, id, vaultID uuid.UUID) error {
	return s.changeVault(ctx, workspaceID, id, vaultID, func(ctx context.Context, g *Group, v *Vault, people []uuid.UUID, by uuid.UUID) error {
		removed, err := s.d.Groups.RemoveVault(ctx, id, vaultID)
		if err != nil || !removed {
			return err
		}
		links, err := s.revoke(ctx, workspaceID, id, by, people, GroupGrants{VaultID: &vaultID})
		if err != nil {
			return err
		}
		return s.record(ctx, workspaceID, g, by, AuditGroupVaultRemoved, map[string]any{
			metaVaultID: vaultID.String(), metaVaultName: v.Name, metaRevokedShareLinks: links,
		})
	})
}

// change runs fn on the locked group, in a transaction.
func (s *GroupService) change(ctx context.Context, workspaceID, id uuid.UUID, fn func(ctx context.Context, g *Group, by uuid.UUID) error) error {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		g, err := s.d.Groups.Lock(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		return fn(ctx, &g, a.UserID)
	})
}

// changeMember is change with userID's membership locked first.
func (s *GroupService) changeMember(ctx context.Context, workspaceID, id, userID uuid.UUID, fn func(ctx context.Context, g *Group, m *Member, by uuid.UUID) error) error {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaultAccess); err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		m, err := s.d.Members.LockLive(ctx, workspaceID, userID)
		if errors.Is(err, ErrMembershipNotFound) {
			return ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		return s.change(ctx, workspaceID, id, func(ctx context.Context, g *Group, by uuid.UUID) error {
			return fn(ctx, g, &m, by)
		})
	})
}

// changeVault is change with a live vault, and everyone in the group held
// there.
func (s *GroupService) changeVault(ctx context.Context, workspaceID, id, vaultID uuid.UUID, fn func(ctx context.Context, g *Group, v *Vault, people []uuid.UUID, by uuid.UUID) error) error {
	return s.change(ctx, workspaceID, id, func(ctx context.Context, g *Group, by uuid.UUID) error {
		v, err := s.d.Vaults.Get(ctx, workspaceID, vaultID)
		if err != nil {
			return err
		}
		people, err := s.d.Groups.LockMembers(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, g, &v, people, by)
	})
}

// grant gives people what the group now opens. Links they made into a vault
// they could open once must not wake up: sharing again is a new act (ADR-044).
func (s *GroupService) grant(ctx context.Context, workspaceID, id, by uuid.UUID, people []uuid.UUID, of GroupGrants) error {
	if _, err := s.endLinks(ctx, workspaceID, by, people, of.VaultID, ShareRevokedVaultAccessExpired); err != nil {
		return err
	}
	return s.d.Groups.Grant(ctx, id, by, of)
}

// revoke ends what the group gave people, and their links into the vaults
// they can't open any more. It returns how many links that was.
func (s *GroupService) revoke(ctx context.Context, workspaceID, id, by uuid.UUID, people []uuid.UUID, of GroupGrants) (int, error) {
	if err := s.d.Groups.Revoke(ctx, id, of); err != nil {
		return 0, err
	}
	return s.endLinks(ctx, workspaceID, by, people, of.VaultID, ShareRevokedVaultAccess)
}

func (s *GroupService) endLinks(ctx context.Context, workspaceID, by uuid.UUID, people []uuid.UUID, vaultID *uuid.UUID, reason string) (int, error) {
	total := 0
	for _, userID := range people {
		n, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, workspaceID, actor(by), userID,
			ShareRevokeFilter{VaultID: vaultID, LostAccessOnly: true}, reason)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func (s *GroupService) record(ctx context.Context, workspaceID uuid.UUID, g *Group, by uuid.UUID, action string, meta map[string]any) error {
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(by), Action: action,
		ResourceType: ResourceGroup, ResourceID: actor(g.ID), ResourceLabel: g.Name, Metadata: meta,
	})
}
