package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
)

// Permission is one thing a workspace role may do (Slice 2.4, ADR-042).
type Permission string

// Permissions, each the right to a group of actions.
const (
	// PermView: see the workspace, its vaults, secret metadata, tags and
	// version lists. Every member; inside a vault, members and viewers also
	// need a grant for it (ADR-044).
	PermView Permission = "view"
	// PermRevealSecrets: see secret values, current or past.
	PermRevealSecrets Permission = "reveal_secrets"
	// PermEditSecrets: create and edit secrets, restore and label versions.
	PermEditSecrets Permission = "edit_secrets"
	// PermTrashSecrets: move secrets to the trash and bring them back.
	PermTrashSecrets Permission = "trash_secrets"
	// PermManageVaults: create, rename and delete vaults.
	PermManageVaults Permission = "manage_vaults"
	// PermManageVaultAccess: grant and revoke vault access (Slice 3.1,
	// ADR-044). The roles holding it open every vault without a grant.
	PermManageVaultAccess Permission = "manage_vault_access"
	// PermShareSecrets: create share links, and list and revoke your own.
	PermShareSecrets Permission = "share_secrets"
	// PermManageShareLinks: list and revoke anyone's share links.
	PermManageShareLinks Permission = "manage_share_links"
	// PermViewAudit: read and export the audit log.
	PermViewAudit Permission = "view_audit"
	// PermManageMembers: invite people and manage invitations (Slice 2.5);
	// which roles someone may grant is WorkspaceRole.CanAssign.
	PermManageMembers Permission = "manage_members"
	// PermManageWorkspace: rename and delete the workspace.
	PermManageWorkspace Permission = "manage_workspace"
)

// Permissions lists every permission, in the order the matrix shows them.
var Permissions = []Permission{
	PermView, PermRevealSecrets, PermEditSecrets, PermTrashSecrets, PermManageVaults, PermManageVaultAccess,
	PermShareSecrets, PermManageShareLinks, PermViewAudit, PermManageMembers, PermManageWorkspace,
}

// rolePermissions is the permission matrix: the single place that decides
// what each role may do. The web app mirrors it (lib/workspace/permissions.ts)
// and a test keeps the two in step through testdata/permissions.json.
var rolePermissions = map[WorkspaceRole][]Permission{
	RoleOwner: Permissions,
	RoleAdmin: {
		PermView, PermRevealSecrets, PermEditSecrets, PermTrashSecrets, PermManageVaults, PermManageVaultAccess,
		PermShareSecrets, PermManageShareLinks, PermViewAudit, PermManageMembers,
	},
	RoleMember: {PermView, PermRevealSecrets, PermEditSecrets, PermShareSecrets},
	RoleViewer: {PermView},
	RoleReader: {PermView, PermRevealSecrets},
}

// tokenPermissions is everything a service account's token may ever do
// (ADR-065), whatever its role: read the vaults it is granted, reveal and,
// as a member, write secrets. Sharing, exporting, trash, access and member
// management are for people.
var tokenPermissions = []Permission{PermView, PermRevealSecrets, PermEditSecrets}

// Can reports whether role r may do p. An unknown role may do nothing.
func (r WorkspaceRole) Can(p Permission) bool {
	return slices.Contains(rolePermissions[r], p)
}

// assignable lists the roles each role may grant (invite as, Slice 2.5;
// change to, Slice 2.6). Nobody grants owner: ownership moves only by
// transfer (Slice 2.7).
var assignable = map[WorkspaceRole][]WorkspaceRole{
	RoleOwner: {RoleAdmin, RoleMember, RoleViewer},
	RoleAdmin: {RoleMember, RoleViewer},
}

// CanAssign reports whether role r may grant target.
func (r WorkspaceRole) CanAssign(target WorkspaceRole) bool {
	return slices.Contains(assignable[r], target)
}

// AssignableRoles returns the roles r may grant.
func AssignableRoles(r WorkspaceRole) []WorkspaceRole {
	return slices.Clone(assignable[r])
}

// RolePermissions returns the matrix row for r, for the parity test and
// the docs.
func RolePermissions(r WorkspaceRole) []Permission {
	return slices.Clone(rolePermissions[r])
}

// ErrForbidden: the caller's role doesn't allow the action (403 forbidden).
var ErrForbidden = errors.New("role does not allow this action")

// Actor is who is acting in a workspace and with which role. RequireWorkspace
// puts it on the request context after verifying the membership; the
// services read it from there, so the check happens in the service layer
// without every signature carrying the role.
type Actor struct {
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	Role        WorkspaceRole
	// TokenID is set when a service account acts with a token (Slice 8.1):
	// it may then do only what tokenPermissions allows.
	TokenID *uuid.UUID
}

// Can reports whether the actor may do p: their role allows it and, acting
// with a token, tokens may.
func (a Actor) Can(p Permission) bool {
	if a.TokenID != nil && !slices.Contains(tokenPermissions, p) {
		return false
	}
	return a.Role.Can(p)
}

type actorKey struct{}

// WithActor returns ctx carrying the verified actor. Only the workspace
// middleware (and tests) call it.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the actor on ctx, if any.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// requirePermission is the guard every workspace-scoped service method calls
// first, with the workspace it is about to act in. It fails closed:
//   - no actor on the context (a route without the workspace middleware, a
//     background job) is refused like a missing permission;
//   - an actor verified for another workspace is refused, so a role in one
//     workspace can never authorize an action in another.
//
// The workspace middleware always binds the actor to its workspace. Only
// tests construct unbound actors (WorkspaceID zero), which skip that one
// comparison; production code must never do so.
func requirePermission(ctx context.Context, workspaceID uuid.UUID, p Permission) (Actor, error) {
	a, ok := ActorFrom(ctx)
	if !ok || !a.Can(p) {
		return Actor{}, ErrForbidden
	}
	if a.WorkspaceID != uuid.Nil && a.WorkspaceID != workspaceID {
		return Actor{}, ErrForbidden
	}
	return a, nil
}
