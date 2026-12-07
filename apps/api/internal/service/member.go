package service

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"
)

// Member management audit actions and share-link revocation reasons
// (Slice 2.6).
const (
	AuditMemberRoleChanged = "member.role_changed"
	AuditMemberRemoved     = "member.removed"
	AuditMemberLeft        = "member.left"

	// ShareRevokedMemberRemoved and ShareRevokedMemberLeft are the "reason"
	// on a share_link.revoked event when the link's creator stopped being a
	// member.
	ShareRevokedMemberRemoved = "member_removed"
	ShareRevokedMemberLeft    = "member_left"
)

var (
	// ErrMemberNotFound: the target isn't a live member of the workspace.
	ErrMemberNotFound = errors.New("member not found")
	// ErrCannotManageSelf: nobody changes their own role or removes
	// themselves; leaving is its own action.
	ErrCannotManageSelf = errors.New("cannot change your own membership")
	// ErrOwnerRoleNotAssignable: owner is never set by a role change; it
	// moves only by transfer (Slice 2.7).
	ErrOwnerRoleNotAssignable = errors.New("ownership moves only by transfer")
	// ErrInvalidMemberRole: a role change is to admin, member or viewer.
	ErrInvalidMemberRole = errors.New("invalid member role")
	// ErrOwnerCannotLeave: the owner transfers ownership before leaving.
	ErrOwnerCannotLeave = errors.New("the owner must transfer ownership before leaving")
)

// ShareLinkRevoker ends a person's share links when they stop being a
// member (ShareLinkStore satisfies it).
type ShareLinkRevoker interface {
	RevokeAllBy(ctx context.Context, workspaceID, createdBy uuid.UUID) ([]ShareLink, error)
}

// InviteRevoker ends the open invites someone sent, when they may no longer
// grant them (InviteStore satisfies it).
type InviteRevoker interface {
	RevokeOpenBy(ctx context.Context, workspaceID, invitedBy uuid.UUID, keep []WorkspaceRole) (int, error)
}

// MemberDeps are the MemberService's collaborators.
type MemberDeps struct {
	Workspaces *WorkspaceService
	Members    MembershipStore
	Links      ShareLinkRevoker
	Invites    InviteRevoker
	Audit      AuditRecorder
	Tx         Transactor
}

// MemberService manages the people already in a workspace: their roles,
// removing them, and leaving (Slice 2.6, ADR-042).
//
// Every change re-reads the caller's and the target's roles under row locks
// inside its transaction, so it decides on roles nobody is changing at the
// same moment: an admin demoted mid-request can't still demote someone else.
// A removed person loses access on their next request, because every
// workspace request re-checks the membership; their share links are revoked
// in the same transaction, since a link would otherwise keep serving secrets
// to someone who no longer belongs.
type MemberService struct {
	d MemberDeps
}

// NewMemberService returns a MemberService.
func NewMemberService(d *MemberDeps) *MemberService {
	return &MemberService{d: *d}
}

// authorizeManager is the up-front check that the caller may manage members
// at all; the locked re-check in the transaction is the one that counts.
func (s *MemberService) authorizeManager(ctx context.Context, callerID, workspaceID uuid.UUID) error {
	ws, err := s.d.Workspaces.Authorize(ctx, callerID, workspaceID)
	if err != nil {
		return err
	}
	if !ws.Role.Can(PermManageMembers) {
		return ErrForbidden
	}
	return nil
}

// lockPair locks the caller's and the target's live memberships, always in
// user-id order so two changes in one workspace can't deadlock. A caller who
// is no longer a member is ErrWorkspaceForbidden; a target who isn't is
// ErrMemberNotFound.
func (s *MemberService) lockPair(ctx context.Context, workspaceID, callerID, targetID uuid.UUID) (caller, target Member, err error) {
	lock := func(id uuid.UUID) (Member, error) {
		m, lockErr := s.d.Members.LockLive(ctx, workspaceID, id)
		if errors.Is(lockErr, ErrMembershipNotFound) {
			if id == callerID {
				return Member{}, ErrWorkspaceForbidden
			}
			return Member{}, ErrMemberNotFound
		}
		return m, lockErr
	}
	first, second := callerID, targetID
	swapped := bytes.Compare(first[:], second[:]) > 0
	if swapped {
		first, second = second, first
	}
	a, err := lock(first)
	if err != nil {
		return Member{}, Member{}, err
	}
	b, err := lock(second)
	if err != nil {
		return Member{}, Member{}, err
	}
	if swapped {
		return b, a, nil
	}
	return a, b, nil
}

// metaRevokedInvites counts the open invites a change ended.
const metaRevokedInvites = "revokedInvites"

// grantable is the roles someone with role may still invite people as.
func grantable(role WorkspaceRole) []WorkspaceRole {
	if !role.Can(PermManageMembers) {
		return nil
	}
	return AssignableRoles(role)
}

// mayManage reports whether caller may change or remove target: they manage
// members, and target's role is one they could grant. So the owner manages
// admins, members and viewers; an admin manages members and viewers; nobody
// manages the owner.
func mayManage(caller, target WorkspaceRole) bool {
	return caller.Can(PermManageMembers) && caller.CanAssign(target)
}

// ChangeRole sets a member's role. The owner may set any non-owner to admin,
// member or viewer; an admin may move members and viewers between member and
// viewer. Nobody changes their own role, and owner is never a target role.
// Setting the role someone already has changes nothing and records nothing.
func (s *MemberService) ChangeRole(ctx context.Context, callerID, workspaceID, targetID uuid.UUID, role WorkspaceRole) (Member, error) {
	// Membership first: someone no longer in the workspace hears that
	// (workspace_access_denied), whatever else is wrong with the request.
	if err := s.authorizeManager(ctx, callerID, workspaceID); err != nil {
		return Member{}, err
	}
	switch {
	case role == RoleOwner:
		return Member{}, ErrOwnerRoleNotAssignable
	case !role.Valid():
		return Member{}, ErrInvalidMemberRole
	case callerID == targetID:
		return Member{}, ErrCannotManageSelf
	}
	var target Member
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		caller, t, err := s.lockPair(ctx, workspaceID, callerID, targetID)
		if err != nil {
			return err
		}
		if !mayManage(caller.Role, t.Role) || !caller.Role.CanAssign(role) {
			return ErrForbidden
		}
		target = t
		if t.Role == role {
			return nil
		}
		if setErr := s.d.Members.SetRole(ctx, workspaceID, targetID, role); setErr != nil {
			return setErr
		}
		target.Role = role
		// An invite is only as good as its sender's right to grant it: a
		// demoted admin's invites for roles they can no longer grant end.
		invites, err := s.d.Invites.RevokeOpenBy(ctx, workspaceID, targetID, grantable(role))
		if err != nil {
			return err
		}
		return s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(callerID), Action: AuditMemberRoleChanged,
			ResourceType: ResourceMember, ResourceID: actor(targetID), ResourceLabel: t.Email,
			Metadata: map[string]any{
				metaEmail: t.Email, "from": string(t.Role), "to": string(role), metaRevokedInvites: invites,
			},
		})
	})
	if err != nil {
		return Member{}, err
	}
	return target, nil
}

// Remove ends someone else's membership: the owner may remove anyone but
// themselves, an admin only members and viewers. Their share links in the
// workspace are revoked; their secrets and history stay.
func (s *MemberService) Remove(ctx context.Context, callerID, workspaceID, targetID uuid.UUID) error {
	if err := s.authorizeManager(ctx, callerID, workspaceID); err != nil {
		return err
	}
	if callerID == targetID {
		return ErrCannotManageSelf
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		caller, target, err := s.lockPair(ctx, workspaceID, callerID, targetID)
		if err != nil {
			return err
		}
		if !mayManage(caller.Role, target.Role) {
			return ErrForbidden
		}
		return s.end(ctx, workspaceID, callerID, &target, AuditMemberRemoved, ShareRevokedMemberRemoved)
	})
}

// Leave ends the caller's own membership. The owner can't leave: they
// transfer ownership first (Slice 2.7). Their share links are revoked.
func (s *MemberService) Leave(ctx context.Context, userID, workspaceID uuid.UUID) error {
	if _, err := s.d.Workspaces.Authorize(ctx, userID, workspaceID); err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		m, err := s.d.Members.LockLive(ctx, workspaceID, userID)
		if errors.Is(err, ErrMembershipNotFound) {
			return ErrWorkspaceForbidden
		}
		if err != nil {
			return err
		}
		if m.Role == RoleOwner {
			return ErrOwnerCannotLeave
		}
		return s.end(ctx, workspaceID, userID, &m, AuditMemberLeft, ShareRevokedMemberLeft)
	})
}

// end removes m, revokes their share links and records it all, inside the
// caller's transaction. actorID is who did it (m themselves when leaving).
func (s *MemberService) end(ctx context.Context, workspaceID, actorID uuid.UUID, m *Member, action, reason string) error {
	if err := s.d.Members.Remove(ctx, workspaceID, m.UserID); err != nil {
		return err
	}
	// Their open invites end with them: nobody joins on the word of someone
	// who is gone.
	invites, err := s.d.Invites.RevokeOpenBy(ctx, workspaceID, m.UserID, nil)
	if err != nil {
		return err
	}
	links, err := s.d.Links.RevokeAllBy(ctx, workspaceID, m.UserID)
	if err != nil {
		return err
	}
	for i := range links {
		if err := s.d.Audit.Record(ctx, shareLinkEvent(&links[i], actor(actorID), "", AuditShareLinkRevoked, map[string]any{
			metaViewCount: links[i].ViewCount, "reason": reason, "createdBy": m.UserID.String(),
		})); err != nil {
			return err
		}
	}
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(actorID), Action: action,
		ResourceType: ResourceMember, ResourceID: actor(m.UserID), ResourceLabel: m.Email,
		Metadata: map[string]any{
			metaEmail: m.Email, metaRole: string(m.Role), "revokedShareLinks": len(links), metaRevokedInvites: invites,
		},
	})
}
