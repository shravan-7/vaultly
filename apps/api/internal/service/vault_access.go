package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Vault access (Slice 3.1, ADR-044). Owners and admins open every vault in
// their workspace; members and viewers open only the vaults they hold a live
// grant for. A grant narrows what a role may do to the vaults it covers; it
// never widens the role (a viewer with a grant still can't reveal).

// Vault access audit actions and the share-link revocation reasons.
const (
	AuditVaultAccessGranted = "vault.access_granted"
	AuditVaultAccessRevoked = "vault.access_revoked"
	// AuditVaultAccessChanged: an owner or admin extended or shortened a
	// grant (Slice 3.3).
	AuditVaultAccessChanged = "vault.access_changed"
	// AuditVaultAccessExpired: a grant ran out (system, Slice 3.3).
	AuditVaultAccessExpired = "vault.access_expired"
	// AuditVaultAccessExported: an owner or admin downloaded the grants as
	// CSV (Slice 3.4).
	AuditVaultAccessExported = "vault.access_exported"

	// ShareRevokedVaultAccess is the "reason" on a share_link.revoked event
	// when the link's creator lost access to its vault.
	ShareRevokedVaultAccess = "vault_access_revoked"
	// ShareRevokedRoleChanged: the creator's new role no longer opens the
	// link's vault.
	ShareRevokedRoleChanged = "role_changed"
	// ShareRevokedVaultAccessExpired: the creator's grant had expired; the
	// link was ended when access was given back, so it can't wake up.
	ShareRevokedVaultAccessExpired = "vault_access_expired"
)

// Audit metadata keys for vault access events.
const (
	metaUserID             = "userId"
	metaExpiresAt          = "expiresAt"
	metaRevokedShareLinks  = "revokedShareLinks"
	metaRevokedVaultGrants = "revokedVaultGrants"
	metaAccessRequestID    = "accessRequestId"
)

// VaultAccessLevel is what someone may do with a vault they can see.
type VaultAccessLevel string

// Vault access levels.
const (
	// VaultAccessFull: an owner or admin, who opens every vault.
	VaultAccessFull VaultAccessLevel = "full"
	// VaultAccessGranted: a member or viewer with a live grant.
	VaultAccessGranted VaultAccessLevel = "granted"
	// VaultAccessNone: listed by name only; its contents stay hidden.
	VaultAccessNone VaultAccessLevel = "none"
)

var (
	// ErrVaultAccessDenied: the vault exists in the caller's workspace, but
	// they hold no live grant for it (403 vault_access_denied).
	ErrVaultAccessDenied = errors.New("no access to this vault")
	// ErrVaultGrantNotFound: the person holds no grant for the vault.
	ErrVaultGrantNotFound = errors.New("vault grant not found")
	// ErrVaultGrantExists: the person already holds a live grant for it.
	ErrVaultGrantExists = errors.New("vault access already granted")
	// ErrVaultGrantFullAccess: owners and admins open every vault, so they
	// are never granted one.
	ErrVaultGrantFullAccess = errors.New("owners and admins already open every vault")
	// ErrInvalidGrantExpiry: a grant's expiry must be in the future.
	ErrInvalidGrantExpiry = errors.New("grant expiry must be in the future")
)

// GrantMaxDuration bounds a time-limited grant; longer is "permanent".
const GrantMaxDuration = 366 * 24 * time.Hour

// opensEveryVault reports whether role r opens every vault in its workspace
// without a grant: the roles that manage vault access. The database's
// can_open_vault() (migration 000020) names the same roles, owner and admin.
func opensEveryVault(r WorkspaceRole) bool { return r.Can(PermManageVaultAccess) }

// VaultGate answers whether someone can open a vault. VaultStore satisfies
// it through the database's can_open_vault(), the one access predicate.
type VaultGate interface {
	// CanOpen reports whether userID can open the live vault, or
	// ErrVaultNotFound when the workspace has no such vault.
	CanOpen(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) (bool, error)
}

// openVault is requirePermission for everything inside a vault: the
// caller's role must allow p, the vault must exist in the workspace (else
// ErrVaultNotFound, so ids never leak across workspaces), and the caller
// must be able to open it (else ErrVaultAccessDenied). Every secret, version
// and share-link action on a vault goes through it.
func openVault(ctx context.Context, gate VaultGate, workspaceID, vaultID uuid.UUID, p Permission) error {
	a, err := requirePermission(ctx, workspaceID, p)
	if err != nil {
		return err
	}
	ok, err := gate.CanOpen(ctx, workspaceID, vaultID, a.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrVaultAccessDenied
	}
	return nil
}

// VaultGrant is one person's grant to one vault.
type VaultGrant struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	VaultID     uuid.UUID
	UserID      uuid.UUID
	GrantedBy   uuid.UUID
	ExpiresAt   *time.Time // nil: permanent
	// AccessRequestID is the request whose approval made the grant (3.2).
	AccessRequestID *uuid.UUID
	// GroupID is the group it came through (ADR-090), nil for the person's own.
	GroupID   *uuid.UUID
	CreatedAt time.Time
}

// VaultGrantView is a live grant as a vault's Access panel shows it.
type VaultGrantView struct {
	VaultGrant
	Email          string
	FullName       string
	AvatarURL      *string
	Role           WorkspaceRole
	GrantedByEmail string
	GroupName      string // empty without a GroupID
}

// VaultAccessList is who can open a vault: the owners and admins, who open
// every vault, and the live grants.
type VaultAccessList struct {
	FullAccess []Member
	Grants     []VaultGrantView
}

// VaultGrantStore is the persistence port for vault grants. The database
// keeps one unrevoked grant per person per vault, and one more for each group
// that gives it (migrations 000020 and 000060).
type VaultGrantStore interface {
	// LockUnrevoked returns the person's own unrevoked grant for the vault (live
	// or past its expiry), locked for the transaction, or
	// ErrVaultGrantNotFound.
	LockUnrevoked(ctx context.Context, vaultID, userID uuid.UUID) (VaultGrant, error)
	// Create inserts a grant.
	Create(ctx context.Context, g *VaultGrant) (VaultGrant, error)
	// Revoke ends a grant, or ErrVaultGrantNotFound if already revoked.
	Revoke(ctx context.Context, id uuid.UUID) error
	// ListWorkspace returns a page of the workspace's live grants under f,
	// and how many there are in all (Slice 3.4).
	ListWorkspace(ctx context.Context, workspaceID uuid.UUID, f *GrantFilter, limit, offset int) ([]GrantOverview, int, error)
	// LockAllFor locks userID's places in the workspace's groups, then every
	// unrevoked grant they hold in it.
	// Anything that changes a person's grants and share links together locks
	// membership, then grants, then links, the order the expiry job also
	// follows (grant, then links), so they can't deadlock.
	LockAllFor(ctx context.Context, workspaceID, userID uuid.UUID) error
	// RevokeAllFor takes userID out of the workspace's groups, ends every
	// unrevoked grant they hold in it and returns how many.
	RevokeAllFor(ctx context.Context, workspaceID, userID uuid.UUID) (int, error)
	// ListLive returns the vault's live grants of live members.
	ListLive(ctx context.Context, workspaceID, vaultID uuid.UUID) ([]VaultGrantView, error)
	// ListFullAccess returns the workspace's live owner and admins.
	ListFullAccess(ctx context.Context, workspaceID uuid.UUID) ([]Member, error)

	// SetExpiry changes an unrevoked grant's expiry (nil: permanent) and
	// re-arms its warning, or ErrVaultGrantNotFound.
	SetExpiry(ctx context.Context, id uuid.UUID, expiresAt *time.Time) (VaultGrant, error)
	// LockDue locks up to limit unrevoked grants past their expiry,
	// skipping any another transaction holds (Slice 3.3).
	LockDue(ctx context.Context, limit int) ([]EndingGrant, error)
	// ClaimWarnings marks up to limit live grants ending within the hour
	// as warned and returns them; each grant is returned once.
	ClaimWarnings(ctx context.Context, limit int) ([]EndingGrant, error)
	// ExpireRequest moves an approved access request to expired, reporting
	// whether it did.
	ExpireRequest(ctx context.Context, requestID uuid.UUID) (bool, error)
	// SetRequestExpiry records a changed grant expiry on the approved
	// request that made the grant.
	SetRequestExpiry(ctx context.Context, requestID uuid.UUID, expiresAt *time.Time) error
}

// ShareRevokeFilter narrows which of a person's still-usable share links
// RevokeAllBy ends. The zero value is every link they made in the workspace.
type ShareRevokeFilter struct {
	// VaultID limits it to links into one vault.
	VaultID *uuid.UUID
	// LostAccessOnly limits it to links into vaults the creator can no
	// longer open (after a role change in the same transaction).
	LostAccessOnly bool
}

// VaultAccessDeps are VaultAccessService's collaborators.
type VaultAccessDeps struct {
	Vaults  VaultStore
	Members MembershipStore
	Grants  VaultGrantStore
	Links   ShareLinkRevoker
	// Invites names the vaults an invite opens (GrantInvited).
	Invites InviteStore
	Audit   AuditRecorder
	Tx      Transactor
	Now     func() time.Time
	// Mailer and Log serve the expiry job (Slice 3.3); the API leaves
	// Mailer nil.
	Mailer VaultAccessMailer
	// Notifications, when set, has the job tell people in the app too, and
	// leave out the emails they turned off (Slice 10.1).
	Notifications *NotificationService
	Log           *zap.Logger
}

// VaultAccessService grants and revokes vault access (Slice 3.1). Owners and
// admins manage it (PermManageVaultAccess).
//
// A grant or revoke locks the person's membership, then their grant, the
// same order member removal (Slice 2.6) locks them in, so a grant can't land
// on someone being removed. Revoking also revokes the share links the person
// made into the vault: a link would otherwise keep serving its secret on
// behalf of someone who can no longer open it.
type VaultAccessService struct {
	d VaultAccessDeps
}

// NewVaultAccessService returns a VaultAccessService.
func NewVaultAccessService(d *VaultAccessDeps) *VaultAccessService {
	deps := *d
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Log == nil {
		deps.Log = zap.NewNop()
	}
	return &VaultAccessService{d: deps}
}

// List returns who can open the vault.
func (s *VaultAccessService) List(ctx context.Context, workspaceID, vaultID uuid.UUID) (VaultAccessList, error) {
	if _, err := requirePermission(ctx, workspaceID, PermManageVaultAccess); err != nil {
		return VaultAccessList{}, err
	}
	if _, err := s.d.Vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return VaultAccessList{}, err
	}
	full, err := s.d.Grants.ListFullAccess(ctx, workspaceID)
	if err != nil {
		return VaultAccessList{}, err
	}
	grants, err := s.d.Grants.ListLive(ctx, workspaceID, vaultID)
	if err != nil {
		return VaultAccessList{}, err
	}
	return VaultAccessList{FullAccess: full, Grants: grants}, nil
}

// Grant gives a member or viewer access to the vault, permanently (nil
// expiresAt) or until expiresAt. A grant past its expiry that the cleanup
// job hasn't revoked yet is replaced; a live one is ErrVaultGrantExists.
func (s *VaultAccessService) Grant(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, expiresAt *time.Time) (VaultGrantView, error) {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return VaultGrantView{}, err
	}
	if expiryErr := s.checkExpiry(expiresAt); expiryErr != nil {
		return VaultGrantView{}, expiryErr
	}
	var view VaultGrantView
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		v, getErr := s.d.Vaults.Get(ctx, workspaceID, vaultID)
		if getErr != nil {
			return getErr
		}
		m, lockErr := s.lockMember(ctx, workspaceID, userID)
		if lockErr != nil {
			return lockErr
		}
		if opensEveryVault(m.Role) {
			return ErrVaultGrantFullAccess
		}
		g, grantErr := s.grantTo(ctx, &v, &m, a.UserID, expiresAt, nil)
		if grantErr != nil {
			return grantErr
		}
		view = VaultGrantView{VaultGrant: g, Email: m.Email, FullName: m.FullName, AvatarURL: m.AvatarURL, Role: m.Role}
		return nil
	})
	if err != nil {
		return VaultGrantView{}, err
	}
	return view, nil
}

// GrantInvited opens to userID the vaults their invite names, on behalf of
// whoever sent it, inside the transaction that made them a member (ADR-087).
// A vault deleted since is left out. The sender could still give access:
// losing that ends the invites they sent (RevokeOpenBy).
func (s *VaultAccessService) GrantInvited(ctx context.Context, inv *Invite, userID uuid.UUID) error {
	vaults, err := s.d.Invites.OpenedVaults(ctx, inv.ID)
	if err != nil || len(vaults) == 0 {
		return err
	}
	m, err := s.lockMember(ctx, inv.WorkspaceID, userID)
	if err != nil {
		return err
	}
	var expiresAt *time.Time
	if inv.AccessDays != nil {
		at := s.d.Now().AddDate(0, 0, *inv.AccessDays)
		expiresAt = &at
	}
	for i := range vaults {
		v, err := s.d.Vaults.Get(ctx, inv.WorkspaceID, vaults[i].ID)
		if errors.Is(err, ErrVaultNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := s.grantTo(ctx, &v, &m, inv.InvitedBy, expiresAt, nil); err != nil {
			return err
		}
	}
	return nil
}

// checkExpiry validates a grant's expiry: nil (permanent), or in the
// future and within GrantMaxDuration.
func (s *VaultAccessService) checkExpiry(expiresAt *time.Time) error {
	now := s.d.Now()
	if expiresAt != nil && (!expiresAt.After(now) || expiresAt.Sub(now) > GrantMaxDuration) {
		return ErrInvalidGrantExpiry
	}
	return nil
}

// grantTo creates m's grant to v and records it, inside the caller's
// transaction, with m's membership already locked. requestID links a grant
// made by approving an access request (Slice 3.2). A live grant is
// ErrVaultGrantExists.
func (s *VaultAccessService) grantTo(ctx context.Context, v *Vault, m *Member, grantedBy uuid.UUID, expiresAt *time.Time, requestID *uuid.UUID) (VaultGrant, error) {
	if err := s.freeSlot(ctx, v, m); err != nil {
		return VaultGrant{}, err
	}
	// Usable links they hold into a vault they can't open (a group might
	// open it) are dormant ones from an expired grant. A new grant must not wake them:
	// sharing again is a new act (ADR-044 §5).
	vaultID := v.ID
	if _, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, v.WorkspaceID, actor(grantedBy), m.UserID,
		ShareRevokeFilter{VaultID: &vaultID, LostAccessOnly: true}, ShareRevokedVaultAccessExpired); err != nil {
		return VaultGrant{}, err
	}
	g, err := s.d.Grants.Create(ctx, &VaultGrant{
		WorkspaceID: v.WorkspaceID, VaultID: v.ID, UserID: m.UserID, GrantedBy: grantedBy,
		ExpiresAt: expiresAt, AccessRequestID: requestID,
	})
	if err != nil {
		return VaultGrant{}, err
	}
	meta := map[string]any{metaUserID: m.UserID.String(), metaEmail: m.Email, metaExpiresAt: formatExpiry(expiresAt)}
	if requestID != nil {
		meta[metaAccessRequestID] = requestID.String()
	}
	return g, s.record(ctx, v, actor(grantedBy), AuditVaultAccessGranted, meta)
}

// freeSlot makes room for m's new grant to v: none unrevoked is fine, a
// live one is ErrVaultGrantExists, and one past its expiry that the expiry
// job hasn't reached yet (it still holds the one-grant slot) is expired
// here, exactly as the job would, minus the email.
func (s *VaultAccessService) freeSlot(ctx context.Context, v *Vault, m *Member) error {
	existing, err := s.d.Grants.LockUnrevoked(ctx, v.ID, m.UserID)
	switch {
	case errors.Is(err, ErrVaultGrantNotFound):
		return nil
	case err != nil:
		return err
	case grantLive(&existing, s.d.Now()):
		return ErrVaultGrantExists
	default:
		return s.expire(ctx, &EndingGrant{VaultGrant: existing, VaultName: v.Name, Email: m.Email})
	}
}

// grantLive reports whether g still opens its vault at now.
func grantLive(g *VaultGrant, now time.Time) bool {
	return g.ExpiresAt == nil || g.ExpiresAt.After(now)
}

// Revoke ends the person's own grant to the vault, and the share links they
// made into it, unless a group still opens it to them. An expired grant not yet cleaned up can be revoked too.
func (s *VaultAccessService) Revoke(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermManageVaultAccess)
	if err != nil {
		return err
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		v, err := s.d.Vaults.Get(ctx, workspaceID, vaultID)
		if err != nil {
			return err
		}
		m, err := s.lockMember(ctx, workspaceID, userID)
		if errors.Is(err, ErrMemberNotFound) {
			// A removed member's grants ended with their membership.
			return ErrVaultGrantNotFound
		}
		if err != nil {
			return err
		}
		g, err := s.d.Grants.LockUnrevoked(ctx, vaultID, userID)
		if err != nil {
			return err
		}
		if revokeErr := s.d.Grants.Revoke(ctx, g.ID); revokeErr != nil {
			return revokeErr
		}
		links, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, workspaceID, actor(a.UserID), userID,
			ShareRevokeFilter{VaultID: &vaultID, LostAccessOnly: true}, ShareRevokedVaultAccess)
		if err != nil {
			return err
		}
		return s.record(ctx, &v, actor(a.UserID), AuditVaultAccessRevoked, map[string]any{
			metaUserID: userID.String(), metaEmail: m.Email, metaRevokedShareLinks: links,
		})
	})
}

// lockMember locks userID's live membership, or ErrMemberNotFound.
func (s *VaultAccessService) lockMember(ctx context.Context, workspaceID, userID uuid.UUID) (Member, error) {
	m, err := s.d.Members.LockLive(ctx, workspaceID, userID)
	if errors.Is(err, ErrMembershipNotFound) {
		return Member{}, ErrMemberNotFound
	}
	return m, err
}

// record records an event on vault v. A nil actorID is the system (the
// expiry job).
func (s *VaultAccessService) record(ctx context.Context, v *Vault, actorID *uuid.UUID, action string, meta map[string]any) error {
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: v.WorkspaceID, ActorID: actorID, Action: action,
		ResourceType: ResourceVault, ResourceID: actor(v.ID), ResourceLabel: v.Name, Metadata: meta,
	})
}

// formatExpiry renders a grant expiry for audit metadata: RFC 3339, or nil
// for a permanent grant.
func formatExpiry(at *time.Time) any {
	if at == nil {
		return nil
	}
	return at.UTC().Format(time.RFC3339)
}

// revokeShareLinks ends createdBy's still-usable links that f selects and
// records a share_link.revoked event for each, with reason and actorID (nil:
// the system). It returns how many it revoked. Run it inside the change's
// transaction.
func revokeShareLinks(ctx context.Context, links ShareLinkRevoker, audit AuditRecorder, workspaceID uuid.UUID, actorID *uuid.UUID, createdBy uuid.UUID, f ShareRevokeFilter, reason string) (int, error) {
	revoked, err := links.RevokeAllBy(ctx, workspaceID, createdBy, f)
	if err != nil {
		return 0, err
	}
	for i := range revoked {
		if err := audit.Record(ctx, shareLinkEvent(&revoked[i], actorID, "", AuditShareLinkRevoked, map[string]any{
			metaViewCount: revoked[i].ViewCount, metaReason: reason, "createdBy": createdBy.String(),
		})); err != nil {
			return 0, err
		}
	}
	return len(revoked), nil
}
