package service

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Member management audit actions and share-link revocation reasons
// (Slice 2.6).
const (
	AuditMemberRoleChanged = "member.role_changed"
	AuditMemberRemoved     = "member.removed"
	AuditMemberLeft        = "member.left"
	// AuditOwnershipTransferred: the owner handed the workspace to an admin
	// (Slice 2.7).
	AuditOwnershipTransferred = "workspace.ownership_transferred"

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
	// ErrTransferTarget: ownership goes only to a live admin of the
	// workspace, other than the owner.
	ErrTransferTarget = errors.New("ownership can only be transferred to an admin")
	// ErrTransferNameConflict: the new owner already owns a workspace with
	// this name (names are unique per owner, ADR-030).
	ErrTransferNameConflict = errors.New("the new owner already has a workspace with this name")
)

// ShareLinkRevoker ends a person's share links when they stop being a
// member (ShareLinkStore satisfies it).
type ShareLinkRevoker interface {
	RevokeAllBy(ctx context.Context, workspaceID, createdBy uuid.UUID, f ShareRevokeFilter) ([]ShareLink, error)
}

// VaultGrantRevoker ends every vault grant someone holds in a workspace when
// they stop being a member (VaultGrantStore satisfies it).
type VaultGrantRevoker interface {
	LockAllFor(ctx context.Context, workspaceID, userID uuid.UUID) error
	RevokeAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error)
}

// InviteRevoker ends the open invites someone sent, when they may no longer
// grant them (InviteStore satisfies it).
type InviteRevoker interface {
	RevokeOpenBy(ctx context.Context, workspaceID, invitedBy uuid.UUID, keep []WorkspaceRole) (int, error)
}

// PasswordVerifier re-checks a signed-in user's password, counting the
// attempt toward the login lockout (UserService satisfies it).
type PasswordVerifier interface {
	VerifyPassword(ctx context.Context, userID uuid.UUID, plainPassword string) error
}

// MemberDeps are the MemberService's collaborators.
type MemberDeps struct {
	Workspaces *WorkspaceService
	Members    MembershipStore
	Links      ShareLinkRevoker
	Invites    InviteRevoker
	Grants     VaultGrantRevoker
	// SavedFilters, when set, has someone's saved filters deleted as they
	// leave (Slice 5.5).
	SavedFilters SavedFilterEraser
	Passwords    PasswordVerifier
	Audit        AuditRecorder
	Tx           Transactor
	// Notifications and Mailer, when set, tell someone their role changed
	// (Slice 10.1).
	Notifications *NotificationService
	Mailer        RoleChangeMailer
	Log           *zap.Logger
}

// RoleChangeEmail tells someone their role in a workspace changed.
type RoleChangeEmail struct {
	To            string
	WorkspaceName string
	From          WorkspaceRole
	Role          WorkspaceRole
}

// RoleChangeMailer queues the email (the sealing outbox, ADR-040).
type RoleChangeMailer interface {
	SendRoleChangeEmail(ctx context.Context, e *RoleChangeEmail) error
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
	deps := *d
	if deps.Log == nil {
		deps.Log = zap.NewNop()
	}
	return &MemberService{d: deps}
}

// memberIDs are the members' account ids.
func memberIDs(members []Member) []uuid.UUID {
	ids := make([]uuid.UUID, len(members))
	for i := range members {
		ids[i] = members[i].UserID
	}
	return ids
}

// notifyRole tells `to` in the app that by (nil for the operator) changed
// their role, inside the change's transaction. to.Role is still the old one.
func (s *MemberService) notifyRole(ctx context.Context, workspaceID uuid.UUID, by *uuid.UUID, to *Member, role WorkspaceRole) error {
	return s.d.Notifications.Notify(ctx, &NewNotification{
		Kind: NotifyRoleChanged, WorkspaceID: &workspaceID, ActorID: by, SubjectID: &workspaceID,
		Data: NotificationData{Role: string(role), PreviousRole: string(to.Role)},
	}, to.UserID)
}

// emailRole emails `to` about their new role once it's committed, unless
// they turned that email off. to.Role is still the old one. A failure is
// logged: the change stands, and the app tells them.
func (s *MemberService) emailRole(ctx context.Context, workspaceName string, to *Member, role WorkspaceRole) {
	if s.d.Mailer == nil || s.d.Notifications.MutedEmails(ctx, NotifyRoleChanged, to.UserID)[to.UserID] {
		return
	}
	if err := s.d.Mailer.SendRoleChangeEmail(ctx, &RoleChangeEmail{
		To: to.Email, WorkspaceName: workspaceName, From: to.Role, Role: role,
	}); err != nil {
		s.d.Log.Warn("member: queue role change email", zap.Error(err))
	}
}

// authorizeManager is the up-front check that the caller may manage members
// at all; the locked re-check in the transaction is the one that counts.
func (s *MemberService) authorizeManager(ctx context.Context, callerID, workspaceID uuid.UUID) (Workspace, error) {
	ws, err := s.d.Workspaces.Authorize(ctx, callerID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	if !ws.Role.Can(PermManageMembers) {
		return Workspace{}, ErrForbidden
	}
	return ws, nil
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
		if lockErr == nil && m.ServiceAccount {
			// Service accounts are managed on their own routes (ADR-065).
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

// Audit metadata keys for a change from one value to another.
const (
	metaFrom = "from"
	metaTo   = "to"
)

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
	ws, err := s.authorizeManager(ctx, callerID, workspaceID)
	if err != nil {
		return Member{}, err
	}
	switch {
	case role == RoleOwner:
		return Member{}, ErrOwnerRoleNotAssignable
	case !role.Valid(), role == RoleReader:
		return Member{}, ErrInvalidMemberRole
	case callerID == targetID:
		return Member{}, ErrCannotManageSelf
	}
	var before, target Member
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		caller, t, lockErr := s.lockPair(ctx, workspaceID, callerID, targetID)
		if lockErr != nil {
			return lockErr
		}
		if !mayManage(caller.Role, t.Role) || !caller.Role.CanAssign(role) {
			return ErrForbidden
		}
		before, target = t, t
		if t.Role == role {
			return nil
		}
		if setErr := s.setRole(ctx, workspaceID, roleChanger{id: &callerID}, &t, role); setErr != nil {
			return setErr
		}
		target.Role = role
		return s.notifyRole(ctx, workspaceID, &callerID, &t, role)
	})
	if err != nil {
		return Member{}, err
	}
	if before.Role != role {
		s.emailRole(ctx, ws.Name, &before, role)
	}
	return target, nil
}

// roleChanger is who changes a role: a member, or the operator, who has no
// account and is named by label in the audit log.
type roleChanger struct {
	id    *uuid.UUID
	label string
}

// setRole moves t to role inside the caller's transaction, ends what the
// change makes stale, and records it.
func (s *MemberService) setRole(ctx context.Context, workspaceID uuid.UUID, by roleChanger, t *Member, role WorkspaceRole) error {
	// Grants before links, like the expiry job, so the two can't deadlock
	// (ADR-046 §3).
	if err := s.d.Grants.LockAllFor(ctx, workspaceID, t.UserID); err != nil {
		return err
	}
	// A promotion opens every vault, which would wake the person's dormant
	// links into vaults they can't open now (an expired grant): end those
	// first, while the old role still decides (ADR-044 §5).
	dormant := 0
	if !opensEveryVault(t.Role) && opensEveryVault(role) {
		var err error
		if dormant, err = revokeShareLinks(ctx, s.d.Links, s.d.Audit, workspaceID, by.id, t.UserID,
			ShareRevokeFilter{LostAccessOnly: true}, ShareRevokedVaultAccessExpired); err != nil {
			return err
		}
	}
	if err := s.d.Members.SetRole(ctx, workspaceID, t.UserID, role); err != nil {
		return err
	}
	meta, err := s.endWhatTheRoleNoLongerAllows(ctx, workspaceID, by, t, role)
	if err != nil {
		return err
	}
	if dormant > 0 {
		meta[metaRevokedShareLinks] = dormant
	}
	// Invites that just ended, and requests they can no longer review.
	if err := s.d.Notifications.SettleStale(ctx, workspaceID); err != nil {
		return err
	}
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: by.id, ActorLabel: by.label, Action: AuditMemberRoleChanged,
		ResourceType: ResourceMember, ResourceID: actor(t.UserID), ResourceLabel: t.Email,
		Metadata: meta,
	})
}

// endWhatTheRoleNoLongerAllows ends what t's new role can no longer back,
// and returns the role change's audit metadata:
//   - an invite is only as good as its sender's right to grant it, so a
//     demoted admin's invites for roles they can no longer grant end;
//   - becoming owner or admin ends the person's vault grants;
//   - leaving owner or admin closes every vault the person holds no grant
//     for, and with it their share links into those vaults (ADR-044).
func (s *MemberService) endWhatTheRoleNoLongerAllows(ctx context.Context, workspaceID uuid.UUID, by roleChanger, t *Member, role WorkspaceRole) (map[string]any, error) {
	invites, err := s.d.Invites.RevokeOpenBy(ctx, workspaceID, t.UserID, grantable(role))
	if err != nil {
		return nil, err
	}
	meta := map[string]any{
		metaEmail: t.Email, metaFrom: string(t.Role), metaTo: string(role), metaRevokedInvites: invites,
	}
	// Becoming owner or admin opens every vault: grants would only lie in
	// wait for a later demotion, so they end (ADR-044).
	if !opensEveryVault(t.Role) && opensEveryVault(role) {
		grants, err := s.d.Grants.RevokeAllFor(ctx, workspaceID, t.UserID)
		if err != nil {
			return nil, err
		}
		meta[metaRevokedVaultGrants] = grants
	}
	if opensEveryVault(t.Role) && !opensEveryVault(role) {
		links, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, workspaceID, by.id, t.UserID,
			ShareRevokeFilter{LostAccessOnly: true}, ShareRevokedRoleChanged)
		if err != nil {
			return nil, err
		}
		meta[metaRevokedShareLinks] = links
	}
	return meta, nil
}

// Remove ends someone else's membership: the owner may remove anyone but
// themselves, an admin only members and viewers. Their share links in the
// workspace are revoked; their secrets and history stay.
func (s *MemberService) Remove(ctx context.Context, callerID, workspaceID, targetID uuid.UUID) error {
	if _, err := s.authorizeManager(ctx, callerID, workspaceID); err != nil {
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
// transfer ownership first (Slice 2.7). Their share links are revoked. It
// works from any address (ADR-083).
func (s *MemberService) Leave(ctx context.Context, userID, workspaceID uuid.UUID) error {
	if _, err := s.d.Workspaces.membership(ctx, userID, workspaceID); err != nil {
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
	// Grants before links, like the expiry job, so the two can't deadlock
	// (ADR-046 §3).
	if err := s.d.Grants.LockAllFor(ctx, workspaceID, m.UserID); err != nil {
		return err
	}
	if err := s.d.Members.Remove(ctx, workspaceID, m.UserID); err != nil {
		return err
	}
	// Their open invites end with them: nobody joins on the word of someone
	// who is gone.
	invites, err := s.d.Invites.RevokeOpenBy(ctx, workspaceID, m.UserID, nil)
	if err != nil {
		return err
	}
	links, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, workspaceID, actor(actorID), m.UserID, ShareRevokeFilter{}, reason)
	if err != nil {
		return err
	}
	// And their vault grants (Slice 3.1): rejoining starts with none.
	grants, err := s.d.Grants.RevokeAllFor(ctx, workspaceID, m.UserID)
	if err != nil {
		return err
	}
	// And what they saved here (Slice 5.5): filters are private to them.
	if s.d.SavedFilters != nil {
		if _, err := s.d.SavedFilters.DeleteAllFor(ctx, workspaceID, m.UserID); err != nil {
			return err
		}
	}
	// And what they were told about it (Slice 10.1).
	if err := s.d.Notifications.Forget(ctx, workspaceID, m.UserID); err != nil {
		return err
	}
	// Others can't act on their invites or requests any more.
	if err := s.d.Notifications.SettleStale(ctx, workspaceID); err != nil {
		return err
	}
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(actorID), Action: action,
		ResourceType: ResourceMember, ResourceID: actor(m.UserID), ResourceLabel: m.Email,
		Metadata: map[string]any{
			metaEmail: m.Email, metaRole: string(m.Role), metaRevokedShareLinks: links,
			metaRevokedInvites: invites, metaRevokedVaultGrants: grants,
		},
	})
}

// TransferOwnership hands the workspace to one of its admins (Slice 2.7):
// the admin becomes the owner and the caller becomes an admin, atomically.
// Only the owner may do it, and only after re-entering their password, since
// it gives away full control; wrong passwords count toward the login lockout.
//
// The caller's and the target's memberships are locked and re-checked inside
// the transaction, so two transfers started at once serialize: the second
// finds the caller is no longer the owner. The database's deferred owner
// trigger and one-owner index (migration 000018) back this at commit. The
// former owner's open invites as admin end, since an admin can't grant admin.
func (s *MemberService) TransferOwnership(ctx context.Context, callerID, workspaceID, targetID uuid.UUID, password string) (Workspace, error) {
	ws, err := s.precheckTransfer(ctx, callerID, workspaceID, targetID)
	if err != nil {
		return Workspace{}, err
	}
	if pwErr := s.d.Passwords.VerifyPassword(ctx, callerID, password); pwErr != nil {
		return Workspace{}, pwErr
	}
	var newOwner Member
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		caller, target, lockErr := s.lockPair(ctx, workspaceID, callerID, targetID)
		switch {
		case errors.Is(lockErr, ErrMemberNotFound):
			return ErrTransferTarget
		case lockErr != nil:
			return lockErr
		case caller.Role != RoleOwner:
			return ErrForbidden
		case target.Role != RoleAdmin:
			return ErrTransferTarget
		}
		newOwner = target
		if swapErr := s.swapOwner(ctx, &ws, roleChanger{id: &callerID}, &caller, &target); swapErr != nil {
			return swapErr
		}
		// For the answer. Here, so that it can't fail once it's done.
		var countErr error
		if ws.VaultCount, ws.SecretCount, countErr = s.d.Workspaces.store.CountContents(ctx, workspaceID, callerID); countErr != nil {
			return countErr
		}
		return s.notifyRole(ctx, workspaceID, &callerID, &target, RoleOwner)
	})
	if err != nil {
		return Workspace{}, err
	}
	s.emailRole(ctx, ws.Name, &newOwner, RoleOwner)
	ws.OwnerID = targetID
	ws.Role = RoleAdmin
	return ws, nil
}

// precheckTransfer is everything about a transfer that can be refused
// before the password is checked, so a refusal never spends a lockout
// attempt: the caller owns the workspace, and the target is another of its
// live admins. The transaction checks both again under locks.
func (s *MemberService) precheckTransfer(ctx context.Context, callerID, workspaceID, targetID uuid.UUID) (Workspace, error) {
	ws, err := s.d.Workspaces.Authorize(ctx, callerID, workspaceID)
	if err != nil {
		return Workspace{}, err
	}
	if ws.Role != RoleOwner {
		return Workspace{}, ErrForbidden
	}
	if targetID == callerID {
		return Workspace{}, ErrTransferTarget
	}
	target, err := s.d.Members.GetLive(ctx, workspaceID, targetID)
	if errors.Is(err, ErrMembershipNotFound) || (err == nil && target.Role != RoleAdmin) {
		return Workspace{}, ErrTransferTarget
	}
	return ws, err
}

// swapOwner writes a transfer inside its transaction: the old owner steps
// down first, freeing the one-owner index for the new one.
func (s *MemberService) swapOwner(ctx context.Context, ws *Workspace, by roleChanger, from, to *Member) error {
	workspaceID := ws.ID
	if err := s.d.Members.SetRole(ctx, workspaceID, from.UserID, RoleAdmin); err != nil {
		return err
	}
	if err := s.d.Members.SetRole(ctx, workspaceID, to.UserID, RoleOwner); err != nil {
		return err
	}
	if err := s.d.Workspaces.store.SetOwner(ctx, workspaceID, from.UserID, to.UserID); err != nil {
		if errors.Is(err, ErrWorkspaceNameTaken) {
			return ErrTransferNameConflict
		}
		return err
	}
	invites, err := s.d.Invites.RevokeOpenBy(ctx, workspaceID, from.UserID, grantable(RoleAdmin))
	if err != nil {
		return err
	}
	if err := s.d.Notifications.SettleStale(ctx, workspaceID); err != nil {
		return err
	}
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: by.id, ActorLabel: by.label, Action: AuditOwnershipTransferred,
		ResourceType: ResourceWorkspace, ResourceID: actor(workspaceID), ResourceLabel: ws.Name,
		Metadata: map[string]any{
			metaFrom: from.UserID.String(), metaTo: to.UserID.String(),
			"fromEmail": from.Email, "toEmail": to.Email, metaRevokedInvites: invites,
		},
	})
}
