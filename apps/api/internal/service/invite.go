package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
)

// Invitation defaults (Slice 2.5, ADR-043).
const (
	// DefaultInviteTTL is how long an invite link stays valid
	// (EMAIL_INVITE_TTL_HOURS).
	DefaultInviteTTL = 48 * time.Hour
	// InvitesPerHour caps invite and resend emails per workspace, so a
	// workspace can't be used to spray email through our sender.
	InvitesPerHour = 20
	// InvitesPerInviterHour caps them per person across all their
	// workspaces, so creating more workspaces doesn't buy more email.
	InvitesPerInviterHour = 30
)

// Invite audit actions and resources.
const (
	AuditMemberInvited        = "member.invited"
	AuditMemberInviteResent   = "member.invite_resent"
	AuditMemberInviteCanceled = "member.invite_canceled"
	AuditMemberJoined         = "member.joined"

	ResourceInvite = "invite"
	ResourceMember = "member"

	metaEmail = "email"
	metaRole  = "role"
)

var (
	// ErrInviteNotFound: no open, unexpired invite matches (a used,
	// canceled, replaced, expired or made-up link, or an unknown id).
	ErrInviteNotFound = errors.New("invite not found")
	// ErrInviteAlreadyOpen: the address already has an open invite to this
	// workspace; resend it instead.
	ErrInviteAlreadyOpen = errors.New("an invite is already open for this address")
	// ErrAlreadyMember: the address (or the caller) is already a member.
	ErrAlreadyMember = errors.New("already a member of this workspace")
	// ErrInviteWrongAccount: the signed-in account isn't the invited address.
	ErrInviteWrongAccount = errors.New("invite is for a different email address")
	// ErrEmailNotVerified: team actions need a verified email (Slice 2.1).
	ErrEmailNotVerified = errors.New("email not verified")
	// ErrInviteRateLimited: too many invite emails from this workspace.
	ErrInviteRateLimited = errors.New("too many invites from this workspace")
	// ErrInvalidInviteEmail: not a plain email address.
	ErrInvalidInviteEmail = errors.New("invalid invite email")
	// ErrInvalidInviteRole: invites are for admin, member or viewer.
	ErrInvalidInviteRole = errors.New("invalid invite role")
	// ErrInviteOpensEveryVault: an admin opens every vault, so an admin's
	// invite names none.
	ErrInviteOpensEveryVault = errors.New("admins already open every vault")
	// ErrInviteTooManyVaults: more vaults than one invite may open.
	ErrInviteTooManyVaults = errors.New("too many vaults for one invite")
	// ErrInviteEmailNotQueued: the invite was saved (or its link replaced)
	// but its email couldn't be queued; resending it is safe.
	ErrInviteEmailNotQueued = errors.New("invite saved but its email could not be queued")
)

// Invite is an invitation to a workspace.
type Invite struct {
	ID           uuid.UUID
	WorkspaceID  uuid.UUID
	Email        string
	Role         WorkspaceRole
	InvitedBy    uuid.UUID
	InviterName  string
	InviterEmail string
	ExpiresAt    time.Time
	AcceptedAt   *time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
	// AccessDays is how long Vaults stay open to them; nil until revoked.
	AccessDays *int
	// Vaults are those the invite opens; from Create and ListOpen only.
	Vaults []InviteVault
	// From GetByTokenHash only.
	WorkspaceName    string
	WorkspaceDeleted bool
	// InviterDisabled: an instance admin disabled whoever sent it (ADR-099).
	InviterDisabled bool
	// tokenHash is the hash the invite was looked up by (openByToken), so
	// Accept can insist the token wasn't replaced in the meantime.
	tokenHash string
}

// Open reports whether the invite can still be accepted at now.
func (i *Invite) Open(now time.Time) bool {
	return i.AcceptedAt == nil && i.RevokedAt == nil && !i.WorkspaceDeleted && !i.InviterDisabled && now.Before(i.ExpiresAt)
}

// InviteVault is a vault an invite opens.
type InviteVault struct {
	ID   uuid.UUID
	Name string
}

// InviteAccess is the vaults an invite opens as the person joins (ADR-087).
// The zero value is none.
type InviteAccess struct {
	VaultIDs []uuid.UUID
	// Days is how long they stay open, from joining; nil until revoked.
	Days *int
}

// Bounds of an invite's vault access.
const (
	InviteMaxVaults     = 50
	InviteMaxAccessDays = 365
)

// check validates the access asked for with role.
func (a *InviteAccess) check(role WorkspaceRole) error {
	switch {
	case len(a.VaultIDs) == 0:
		return nil
	case opensEveryVault(role):
		return ErrInviteOpensEveryVault
	case len(a.VaultIDs) > InviteMaxVaults:
		return ErrInviteTooManyVaults
	case a.Days != nil && (*a.Days < 1 || *a.Days > InviteMaxAccessDays):
		return ErrInvalidGrantExpiry
	}
	return nil
}

// NewInvite is what InviteStore.Create inserts.
type NewInvite struct {
	WorkspaceID uuid.UUID
	Email       string
	Role        WorkspaceRole
	TokenHash   string
	InvitedBy   uuid.UUID
	ExpiresAt   time.Time
	Access      InviteAccess
}

// InviteStore is the persistence port for invitations. Rows are never
// deleted; Revoke and Accept end an open invite.
type InviteStore interface {
	// Create inserts the invite with the vaults it opens, or
	// ErrVaultNotFound if one isn't a live vault of the workspace.
	Create(ctx context.Context, rec *NewInvite) (Invite, error)
	// OpenedVaults are the live vaults an invite opens.
	OpenedVaults(ctx context.Context, id uuid.UUID) ([]InviteVault, error)
	// GetOpenByEmail / GetOpen return an open invite (expired or not), or
	// ErrInviteNotFound.
	GetOpenByEmail(ctx context.Context, workspaceID uuid.UUID, email string) (Invite, error)
	GetOpen(ctx context.Context, workspaceID, id uuid.UUID) (Invite, error)
	// ListOpen returns the open invites, newest first, with inviter details.
	ListOpen(ctx context.Context, workspaceID uuid.UUID) ([]Invite, error)
	// Revoke ends an open invite, or ErrInviteNotFound.
	Revoke(ctx context.Context, workspaceID, id uuid.UUID) error
	// RotateToken gives an open invite a new token and expiry and makes by its
	// sender, or ErrInviteNotFound.
	RotateToken(ctx context.Context, workspaceID, id, by uuid.UUID, tokenHash string, expiresAt time.Time) (Invite, error)
	// GetByTokenHash returns the invite in any state, with workspace and
	// inviter details, or ErrInviteNotFound.
	GetByTokenHash(ctx context.Context, tokenHash string) (Invite, error)
	// GetByID is the same by id, with the invite's current token hash.
	GetByID(ctx context.Context, id uuid.UUID) (Invite, string, error)
	// Accept marks an open, unexpired invite accepted by userID, if its token
	// is still tokenHash (a resend replaces it); a lost race or a replaced
	// token is ErrInviteNotFound.
	Accept(ctx context.Context, id, userID uuid.UUID, tokenHash string) error
	IsLiveMemberByEmail(ctx context.Context, workspaceID uuid.UUID, email string) (bool, error)
	// RevokeOpenBy ends the open invites invitedBy sent in the workspace,
	// except those for a role in keep, and returns how many (Slice 2.6).
	RevokeOpenBy(ctx context.Context, workspaceID, invitedBy uuid.UUID, keep []WorkspaceRole) (int, error)
}

// InviteEmail is an invitation to deliver.
type InviteEmail struct {
	To            string
	Token         string
	ExpiresAt     time.Time
	InviterName   string
	InviterEmail  string
	WorkspaceName string
	Role          WorkspaceRole
}

// InviteMailer queues an invitation email (the sealing outbox, ADR-040).
type InviteMailer interface {
	SendInviteEmail(ctx context.Context, email *InviteEmail) error
}

// InviteLimiter counts invite emails per workspace in fixed windows
// (ratelimit.RedisStore satisfies it).
type InviteLimiter interface {
	Hit(ctx context.Context, key string, window time.Duration) (int64, time.Time, error)
}

// InviteGranter gives someone who just joined their invite's vaults, inside
// the caller's transaction (VaultAccessService satisfies it).
type InviteGranter interface {
	GrantInvited(ctx context.Context, inv *Invite, userID uuid.UUID) error
}

// InviteDeps are the InviteService's collaborators.
type InviteDeps struct {
	Invites    InviteStore
	Workspaces *WorkspaceService
	Members    MembershipStore
	Users      UserStore
	Mailer     InviteMailer
	// Notifications, when set, tells an invitee who already has an account
	// in the app (Slice 10.1).
	Notifications *NotificationService
	// Access opens the vaults an invite names as the person joins.
	Access  InviteGranter
	Limiter InviteLimiter
	Audit   AuditRecorder
	Tx      Transactor
	// TTL is the invite lifetime; zero means DefaultInviteTTL.
	TTL time.Duration
}

// InviteService runs workspace invitations (Slice 2.5, ADR-043).
type InviteService struct {
	d   InviteDeps
	now func() time.Time
}

// NewInviteService returns an InviteService.
func NewInviteService(d *InviteDeps) *InviteService {
	deps := *d
	if deps.TTL <= 0 {
		deps.TTL = DefaultInviteTTL
	}
	return &InviteService{d: deps, now: time.Now}
}

// InviteView is what an invitee is shown before accepting.
type InviteView struct {
	WorkspaceID   uuid.UUID
	WorkspaceName string
	InviterName   string
	Role          WorkspaceRole
	ExpiresAt     time.Time
	// MaskedEmail hints at the invited address without spelling it out.
	MaskedEmail string
	// ForYou: the signed-in account is the invited address.
	ForYou bool
}

// Create invites email into the workspace with role and queues the email.
// The inviter must be allowed to manage members and to grant role, and must
// have a verified email. The person gets access's vaults when they join;
// whoever manages members also manages vault access.
func (s *InviteService) Create(ctx context.Context, inviterID, workspaceID uuid.UUID, email string, role WorkspaceRole, access *InviteAccess) (Invite, error) {
	email, err := validateInvite(email, role, access)
	if err != nil {
		return Invite{}, err
	}
	ws, inviter, err := s.authorizeInviter(ctx, inviterID, workspaceID, role)
	if err != nil {
		return Invite{}, err
	}
	// Refuse members and duplicates before spending the email budget on
	// them. The transaction repeats the open-invite check (and the unique
	// index backs it).
	if invitableErr := s.checkInvitable(ctx, workspaceID, email); invitableErr != nil {
		return Invite{}, invitableErr
	}
	if budgetErr := s.spendInviteBudget(ctx, workspaceID, inviterID); budgetErr != nil {
		return Invite{}, budgetErr
	}
	invitee, err := s.invitee(ctx, email)
	if err != nil {
		return Invite{}, err
	}
	token, err := opaquetoken.Generate(s.d.TTL)
	if err != nil {
		return Invite{}, err
	}

	var inv Invite
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if lockErr := s.recheckInviter(ctx, inviterID, workspaceID, role); lockErr != nil {
			return lockErr
		}
		if clearErr := s.clearExpiredInvite(ctx, workspaceID, email); clearErr != nil {
			return clearErr
		}
		var createErr error
		inv, createErr = s.d.Invites.Create(ctx, &NewInvite{
			WorkspaceID: workspaceID, Email: email, Role: role, TokenHash: token.Hash,
			InvitedBy: inviterID, ExpiresAt: token.ExpiresAt, Access: *access,
		})
		if createErr != nil {
			return createErr
		}
		if auditErr := s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(inviterID), Action: AuditMemberInvited,
			ResourceType: ResourceInvite, ResourceID: actor(inv.ID), ResourceLabel: email,
			Metadata: invitedMeta(&inv),
		}); auditErr != nil {
			return auditErr
		}
		return s.notifyInvitee(ctx, &inv, &inviter, invitee)
	})
	if err != nil {
		return Invite{}, err
	}
	// Queued after the commit, so no email ever carries a link to an invite
	// that was rolled back. If queueing fails the invite exists without an
	// email; the caller is told, and resending is safe.
	err = s.email(ctx, inviteEmail(&inv, token, &ws, &inviter), invitee)
	return inv, err
}

// invitedMeta is member.invited's metadata, with any vaults it opens.
func invitedMeta(inv *Invite) map[string]any {
	meta := map[string]any{metaEmail: inv.Email, metaRole: string(inv.Role)}
	if len(inv.Vaults) == 0 {
		return meta
	}
	names := make([]string, len(inv.Vaults))
	for i := range inv.Vaults {
		names[i] = inv.Vaults[i].Name
	}
	meta["vaults"] = names
	if inv.AccessDays != nil {
		meta["accessDays"] = *inv.AccessDays
	}
	return meta
}

// invitee is the account the invited address belongs to, if there is one
// and it has proven the address: nobody else may learn of the invite. The
// inviter is never told which it was.
func (s *InviteService) invitee(ctx context.Context, email string) (*uuid.UUID, error) {
	user, err := s.d.Users.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, ErrUserNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case !user.EmailVerified:
		return nil, nil
	}
	return &user.ID, nil
}

// notifyInvitee tells an invitee with an account in the app, inside the
// invite's transaction, replacing what an earlier send told them.
func (s *InviteService) notifyInvitee(ctx context.Context, inv *Invite, inviter *User, invitee *uuid.UUID) error {
	if invitee == nil {
		return nil
	}
	if err := s.d.Notifications.Settle(ctx, NotifyWorkspaceInvited, inv.ID); err != nil {
		return err
	}
	return s.d.Notifications.Notify(ctx, &NewNotification{
		Kind: NotifyWorkspaceInvited, WorkspaceID: &inv.WorkspaceID, ActorID: &inviter.ID, SubjectID: &inv.ID,
		Data: NotificationData{InviteID: &inv.ID, Role: string(inv.Role), ExpiresAt: &inv.ExpiresAt},
	}, *invitee)
}

// email queues the invitation, unless the invitee has an account and turned
// that email off: they accept from the notification instead.
func (s *InviteService) email(ctx context.Context, e *InviteEmail, invitee *uuid.UUID) error {
	if invitee != nil && s.d.Notifications.MutedEmails(ctx, NotifyWorkspaceInvited, *invitee)[*invitee] {
		return nil
	}
	if err := s.d.Mailer.SendInviteEmail(ctx, e); err != nil {
		return fmt.Errorf("%w: %w", ErrInviteEmailNotQueued, err)
	}
	return nil
}

// checkInvitable is ErrAlreadyMember if the address belongs to a live
// member, and ErrInviteAlreadyOpen if it has an open, unexpired invite.
func (s *InviteService) checkInvitable(ctx context.Context, workspaceID uuid.UUID, email string) error {
	member, err := s.d.Invites.IsLiveMemberByEmail(ctx, workspaceID, email)
	if err != nil {
		return err
	}
	if member {
		return ErrAlreadyMember
	}
	open, err := s.d.Invites.GetOpenByEmail(ctx, workspaceID, email)
	switch {
	case errors.Is(err, ErrInviteNotFound):
		return nil
	case err != nil:
		return err
	case s.now().Before(open.ExpiresAt):
		return ErrInviteAlreadyOpen
	default:
		return nil
	}
}

// clearExpiredInvite makes room for a new invite: an open invite that has
// expired is revoked; one still valid is ErrInviteAlreadyOpen.
func (s *InviteService) clearExpiredInvite(ctx context.Context, workspaceID uuid.UUID, email string) error {
	open, err := s.d.Invites.GetOpenByEmail(ctx, workspaceID, email)
	switch {
	case errors.Is(err, ErrInviteNotFound):
		return nil
	case err != nil:
		return err
	case s.now().Before(open.ExpiresAt):
		return ErrInviteAlreadyOpen
	default:
		if err := s.d.Invites.Revoke(ctx, workspaceID, open.ID); err != nil {
			return err
		}
		return s.d.Notifications.Settle(ctx, NotifyWorkspaceInvited, open.ID)
	}
}

// List returns the workspace's open invites for those who manage members.
func (s *InviteService) List(ctx context.Context, userID, workspaceID uuid.UUID) ([]Invite, error) {
	ws, err := s.d.Workspaces.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !ws.Role.Can(PermManageMembers) {
		return nil, ErrForbidden
	}
	return s.d.Invites.ListOpen(ctx, workspaceID)
}

// Resend gives an open invite a new link and expiry and emails it again;
// the old link stops working.
func (s *InviteService) Resend(ctx context.Context, userID, workspaceID, inviteID uuid.UUID) (Invite, error) {
	open, err := s.d.Invites.GetOpen(ctx, workspaceID, inviteID)
	if err != nil {
		return Invite{}, err
	}
	ws, inviter, err := s.authorizeInviter(ctx, userID, workspaceID, open.Role)
	if err != nil {
		return Invite{}, err
	}
	if budgetErr := s.spendInviteBudget(ctx, workspaceID, userID); budgetErr != nil {
		return Invite{}, budgetErr
	}
	invitee, err := s.invitee(ctx, open.Email)
	if err != nil {
		return Invite{}, err
	}
	token, err := opaquetoken.Generate(s.d.TTL)
	if err != nil {
		return Invite{}, err
	}
	var inv Invite
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if lockErr := s.recheckInviter(ctx, userID, workspaceID, open.Role); lockErr != nil {
			return lockErr
		}
		var rotErr error
		if inv, rotErr = s.d.Invites.RotateToken(ctx, workspaceID, inviteID, userID, token.Hash, token.ExpiresAt); rotErr != nil {
			return rotErr
		}
		if auditErr := s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditMemberInviteResent,
			ResourceType: ResourceInvite, ResourceID: actor(inv.ID), ResourceLabel: inv.Email,
			Metadata: map[string]any{metaEmail: inv.Email, metaRole: string(inv.Role)},
		}); auditErr != nil {
			return auditErr
		}
		return s.notifyInvitee(ctx, &inv, &inviter, invitee)
	})
	if err != nil {
		return Invite{}, err
	}
	// After the commit, as in Create.
	err = s.email(ctx, inviteEmail(&inv, token, &ws, &inviter), invitee)
	return inv, err
}

// Cancel ends an open invite; its link stops working.
func (s *InviteService) Cancel(ctx context.Context, userID, workspaceID, inviteID uuid.UUID) error {
	open, err := s.d.Invites.GetOpen(ctx, workspaceID, inviteID)
	if err != nil {
		return err
	}
	ws, err := s.d.Workspaces.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return err
	}
	if !ws.Role.Can(PermManageMembers) || !ws.Role.CanAssign(open.Role) {
		return ErrForbidden
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.d.Invites.Revoke(ctx, workspaceID, inviteID); err != nil {
			return err
		}
		if err := s.d.Notifications.Settle(ctx, NotifyWorkspaceInvited, inviteID); err != nil {
			return err
		}
		return s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditMemberInviteCanceled,
			ResourceType: ResourceInvite, ResourceID: actor(inviteID), ResourceLabel: open.Email,
			Metadata: map[string]any{metaEmail: open.Email, metaRole: string(open.Role)},
		})
	})
}

// Inspect shows the signed-in user what an invite link offers. A link that
// can't be accepted (used, canceled, replaced, expired, unknown, or for a
// deleted workspace) is ErrInviteNotFound.
func (s *InviteService) Inspect(ctx context.Context, userID uuid.UUID, token string) (InviteView, error) {
	inv, err := s.openByToken(ctx, token)
	if err != nil {
		return InviteView{}, err
	}
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return InviteView{}, err
	}
	return inviteView(&inv, &user), nil
}

// InspectByID is Inspect from a notification, without the link's token.
func (s *InviteService) InspectByID(ctx context.Context, userID, inviteID uuid.UUID) (InviteView, error) {
	inv, user, err := s.openByID(ctx, userID, inviteID)
	if err != nil {
		return InviteView{}, err
	}
	return inviteView(&inv, &user), nil
}

func inviteView(inv *Invite, user *User) InviteView {
	return InviteView{
		WorkspaceID: inv.WorkspaceID, WorkspaceName: inv.WorkspaceName, InviterName: inviterName(inv),
		Role: inv.Role, ExpiresAt: inv.ExpiresAt, MaskedEmail: maskAddress(inv.Email),
		ForYou: strings.EqualFold(user.Email, inv.Email),
	}
}

// Accept makes the signed-in user a member with the invite's role. They must
// be the invited address, verified, and not already a member. Single-use:
// of two racing accepts, one wins.
func (s *InviteService) Accept(ctx context.Context, userID uuid.UUID, token string) (Membership, error) {
	inv, err := s.openByToken(ctx, token)
	if err != nil {
		return Membership{}, err
	}
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return Membership{}, err
	}
	if !strings.EqualFold(user.Email, inv.Email) {
		return Membership{}, ErrInviteWrongAccount
	}
	if !user.EmailVerified {
		return Membership{}, ErrEmailNotVerified
	}
	return s.join(ctx, &inv, &user)
}

// AcceptByID is Accept from a notification, without the link's token.
func (s *InviteService) AcceptByID(ctx context.Context, userID, inviteID uuid.UUID) (Membership, error) {
	inv, user, err := s.openByID(ctx, userID, inviteID)
	if err != nil {
		return Membership{}, err
	}
	return s.join(ctx, &inv, &user)
}

// join makes user a member by inv, which is open and theirs.
func (s *InviteService) join(ctx context.Context, inv *Invite, user *User) (Membership, error) {
	userID := user.ID
	switch _, liveErr := s.d.Members.GetLive(ctx, inv.WorkspaceID, userID); {
	case liveErr == nil:
		return Membership{}, ErrAlreadyMember
	case !errors.Is(liveErr, ErrMembershipNotFound):
		return Membership{}, liveErr
	}

	var m Membership
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if acceptErr := s.d.Invites.Accept(ctx, inv.ID, userID, inv.tokenHash); acceptErr != nil {
			return acceptErr
		}
		var addErr error
		if m, addErr = s.d.Members.Add(ctx, inv.WorkspaceID, userID, inv.Role, &inv.InvitedBy); addErr != nil {
			return addErr
		}
		if settleErr := s.d.Notifications.Settle(ctx, NotifyWorkspaceInvited, inv.ID); settleErr != nil {
			return settleErr
		}
		if auditErr := s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: inv.WorkspaceID, ActorID: actor(userID), Action: AuditMemberJoined,
			ResourceType: ResourceMember, ResourceID: actor(userID), ResourceLabel: user.Email,
			Metadata: map[string]any{metaRole: string(inv.Role), "invitedBy": inv.InvitedBy.String(), "inviteId": inv.ID.String()},
		}); auditErr != nil {
			return auditErr
		}
		return s.d.Access.GrantInvited(ctx, inv, userID)
	})
	return m, err
}

// authorizeInviter checks that userID may send an invite for role in the
// workspace: a member who manages members, may grant that role, and has a
// verified email.
func (s *InviteService) authorizeInviter(ctx context.Context, userID, workspaceID uuid.UUID, role WorkspaceRole) (Workspace, User, error) {
	ws, err := s.d.Workspaces.Authorize(ctx, userID, workspaceID)
	if err != nil {
		return Workspace{}, User{}, err
	}
	if !ws.Role.Can(PermManageMembers) || !ws.Role.CanAssign(role) {
		return Workspace{}, User{}, ErrForbidden
	}
	inviter, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return Workspace{}, User{}, err
	}
	if !inviter.EmailVerified {
		return Workspace{}, User{}, ErrEmailNotVerified
	}
	return ws, inviter, nil
}

// recheckInviter repeats the role check inside the invite's transaction,
// under a lock on the inviter's membership: the same lock a role change or
// removal takes (Slice 2.6). A demotion or removal committing at the same
// time either lands first, and the invite is refused, or waits and then
// cancels the new invite along with the inviter's others.
func (s *InviteService) recheckInviter(ctx context.Context, userID, workspaceID uuid.UUID, role WorkspaceRole) error {
	m, err := s.d.Members.LockLive(ctx, workspaceID, userID)
	if errors.Is(err, ErrMembershipNotFound) {
		return ErrWorkspaceForbidden
	}
	if err != nil {
		return err
	}
	if !m.Role.Can(PermManageMembers) || !m.Role.CanAssign(role) {
		return ErrForbidden
	}
	return nil
}

// spendInviteBudget counts one invite email against the workspace's and the
// inviter's hourly budgets; either one spent is ErrInviteRateLimited. It is
// called only once every other check has passed, so refused invites cost
// nothing. If the counter is unreachable the email goes out: the per-user
// API rate limit still bounds it, and only verified members can send.
func (s *InviteService) spendInviteBudget(ctx context.Context, workspaceID, inviterID uuid.UUID) error {
	for _, b := range []struct {
		key   string
		limit int64
	}{
		{"invites:ws:" + workspaceID.String(), InvitesPerHour},
		{"invites:user:" + inviterID.String(), InvitesPerInviterHour},
	} {
		n, _, err := s.d.Limiter.Hit(ctx, b.key, time.Hour)
		if err == nil && n > b.limit {
			return ErrInviteRateLimited
		}
	}
	return nil
}

// openByToken resolves a link's token to an invite that can be accepted now.
func (s *InviteService) openByToken(ctx context.Context, token string) (Invite, error) {
	hash, err := opaquetoken.Hash(token)
	if err != nil {
		return Invite{}, ErrInviteNotFound
	}
	inv, err := s.d.Invites.GetByTokenHash(ctx, hash)
	if err != nil {
		return Invite{}, err
	}
	if !inv.Open(s.now()) {
		return Invite{}, ErrInviteNotFound
	}
	inv.tokenHash = hash
	return inv, nil
}

// openByID resolves an invite by id for the account its address belongs to.
// The link's token proves its holder reads that mailbox; here the account's
// own verified address does. An id is no secret, so to anyone else, or an
// unverified account, there's no such invite.
func (s *InviteService) openByID(ctx context.Context, userID, inviteID uuid.UUID) (Invite, User, error) {
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return Invite{}, User{}, err
	}
	inv, tokenHash, err := s.d.Invites.GetByID(ctx, inviteID)
	if err != nil {
		return Invite{}, User{}, err
	}
	if !user.EmailVerified || !strings.EqualFold(user.Email, inv.Email) || !inv.Open(s.now()) {
		return Invite{}, User{}, ErrInviteNotFound
	}
	inv.tokenHash = tokenHash
	return inv, user, nil
}

func inviteEmail(inv *Invite, token *opaquetoken.Token, ws *Workspace, inviter *User) *InviteEmail {
	return &InviteEmail{
		To: inv.Email, Token: token.Plain, ExpiresAt: token.ExpiresAt,
		InviterName: inviter.FullName, InviterEmail: inviter.Email,
		WorkspaceName: ws.Name, Role: inv.Role,
	}
}

func inviterName(inv *Invite) string {
	if inv.InviterName != "" {
		return inv.InviterName
	}
	return inv.InviterEmail
}

// validateInvite checks an invite's address (returned normalized), role and
// vaults: invites are for admin, member or viewer, never owner or reader.
func validateInvite(email string, role WorkspaceRole, access *InviteAccess) (string, error) {
	if !role.Valid() || role == RoleOwner || role == RoleReader {
		return "", ErrInvalidInviteRole
	}
	if err := access.check(role); err != nil {
		return "", err
	}
	return normalizeInviteEmail(email)
}

// normalizeInviteEmail trims and checks a bare address ("a@b.co", no
// display name). Case is kept; the column is case-insensitive.
func normalizeInviteEmail(raw string) (string, error) {
	email := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email || len(email) > 254 {
		return "", ErrInvalidInviteEmail
	}
	return email, nil
}

// maskAddress hints at an address without spelling it out:
// "alice@example.com" becomes "a***@example.com".
func maskAddress(addr string) string {
	at := strings.LastIndexByte(addr, '@')
	if at <= 0 {
		return "***"
	}
	return fmt.Sprintf("%s***%s", addr[:1], addr[at:])
}
