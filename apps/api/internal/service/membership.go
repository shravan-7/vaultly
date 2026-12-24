package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// WorkspaceRole is someone's role in one workspace (the workspace_role
// enum). Roles live on memberships, never on the user (PRD §6, ADR-041).
type WorkspaceRole string

// Workspace roles, most powerful first.
const (
	RoleOwner  WorkspaceRole = "owner"
	RoleAdmin  WorkspaceRole = "admin"
	RoleMember WorkspaceRole = "member"
	RoleViewer WorkspaceRole = "viewer"
	// RoleReader reveals secrets in the vaults it is granted and changes
	// nothing. Only service accounts hold it (Slice 8.1, ADR-065).
	RoleReader WorkspaceRole = "reader"
)

// WorkspaceRoles lists every role, most powerful first.
var WorkspaceRoles = []WorkspaceRole{RoleOwner, RoleAdmin, RoleMember, RoleViewer, RoleReader}

// ServiceAccountRoles are the roles a service account may hold: member
// (reveal and write) or reader (reveal only). ADR-065.
var ServiceAccountRoles = []WorkspaceRole{RoleMember, RoleReader}

// Valid reports whether r is a known role.
func (r WorkspaceRole) Valid() bool { return slices.Contains(WorkspaceRoles, r) }

// ManagesWorkspace reports whether r is owner or admin: the roles that
// must use two-factor authentication (Slice 4.5, ADR-052).
func (r WorkspaceRole) ManagesWorkspace() bool { return r == RoleOwner || r == RoleAdmin }

var (
	// ErrMembershipNotFound: the user has no live membership in the
	// workspace. Stores return it; the service turns it into
	// ErrWorkspaceForbidden.
	ErrMembershipNotFound = errors.New("membership not found")
	// ErrInvalidWorkspaceRole: not one of WorkspaceRoles.
	ErrInvalidWorkspaceRole = errors.New("invalid workspace role")
)

// Membership is one person's live place in a workspace.
type Membership struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Role        WorkspaceRole
	InvitedBy   *uuid.UUID // nil for the workspace's creator
	JoinedAt    time.Time
}

// Member is a membership as the members list shows it.
type Member struct {
	UserID    uuid.UUID
	Email     string
	FullName  string
	AvatarURL *string
	Role      WorkspaceRole
	JoinedAt  time.Time
	// TwoFactorEnabled: they have a second factor on (Slice 4.5).
	TwoFactorEnabled bool
	// ServiceAccount: a service account, not a person (Slice 8.1). The
	// member routes never change or remove one; it has its own.
	ServiceAccount bool
	// LastActiveAt is when they last did something in the workspace, and
	// Groups the names of the groups they're in. From Describe only.
	LastActiveAt *time.Time
	Groups       []string
}

// MemberPage is one page of a workspace's live members and their total.
type MemberPage struct {
	Members []Member
	Total   int
}

// MembershipStore is the persistence port for workspace memberships. The
// database keeps one live membership per person per workspace and exactly
// one live owner, the user workspaces.owner_id names (migration 000018).
type MembershipStore interface {
	ManagerRoles
	// Add creates a live membership.
	Add(ctx context.Context, workspaceID, userID uuid.UUID, role WorkspaceRole, invitedBy *uuid.UUID) (Membership, error)
	// GetLive returns the user's live membership, or ErrMembershipNotFound.
	GetLive(ctx context.Context, workspaceID, userID uuid.UUID) (Membership, error)
	// ListMembers pages through the live members, owner first then by join
	// date; role, when set, filters to that role.
	ListMembers(ctx context.Context, workspaceID uuid.UUID, role WorkspaceRole, limit, offset int) (MemberPage, error)
	// Describe fills in LastActiveAt and Groups.
	Describe(ctx context.Context, workspaceID uuid.UUID, members []Member) error
	// LockLive returns the user's live membership locked for the rest of the
	// transaction, or ErrMembershipNotFound (Slice 2.6).
	LockLive(ctx context.Context, workspaceID, userID uuid.UUID) (Member, error)
	// SetRole changes a live membership's role, or ErrMembershipNotFound.
	SetRole(ctx context.Context, workspaceID, userID uuid.UUID, role WorkspaceRole) error
	// Remove ends a live membership, or ErrMembershipNotFound.
	Remove(ctx context.Context, workspaceID, userID uuid.UUID) error
}
