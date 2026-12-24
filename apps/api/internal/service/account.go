package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
)

// Account self-service (Slice 7.2, ADR-062): a signed-in person changes
// their own password, name and email, or deletes their account.

// Audit actions for account changes. An account belongs to no workspace, so
// each is recorded in every workspace the person is a member of: the people
// who share secrets with them see who they are now.
const (
	AuditUserPasswordChanged = "user.password_changed"
	AuditUserNameChanged     = "user.name_changed"
	AuditUserEmailChanged    = "user.email_changed"
	// AuditUserDeleted ends the person's membership in a workspace, like
	// member.left; a workspace they owned alone records workspace.deleted.
	AuditUserDeleted = "user.deleted"

	// ShareRevokedAccountDeleted is the "reason" on a share_link.revoked
	// event when its creator deleted their account.
	ShareRevokedAccountDeleted = "account_deleted"
)

// metaReason is the audit metadata key for why something ended.
const metaReason = "reason"

// metaFormat is the audit metadata key for the format something was written
// or read in.
const metaFormat = "format"

// EmailChangeTTL is how long the link to confirm a new address works.
const EmailChangeTTL = 24 * time.Hour

// MaxFullNameLength bounds a display name, in characters.
const MaxFullNameLength = 100

var (
	// ErrInvalidEmailChangeToken: the link is unknown, used or expired.
	ErrInvalidEmailChangeToken = errors.New("invalid or expired email change link")
	// ErrEmailTaken: another account uses the address.
	ErrEmailTaken = errors.New("another account uses this email")
	// ErrEmailUnchanged: the new address is the current one.
	ErrEmailUnchanged = errors.New("that's already your email")
	// ErrInvalidFullName: empty after trimming, or too long.
	ErrInvalidFullName = errors.New("invalid name")
)

// OwnsSharedWorkspacesError refuses an account deletion while the person
// owns workspaces others belong to. They transfer each one first.
type OwnsSharedWorkspacesError struct {
	Workspaces []OwnedWorkspace
}

func (e *OwnsSharedWorkspacesError) Error() string {
	names := make([]string, len(e.Workspaces))
	for i := range e.Workspaces {
		names[i] = e.Workspaces[i].Name
	}
	return "transfer these workspaces first: " + strings.Join(names, ", ")
}

// OwnedWorkspace names a workspace in OwnsSharedWorkspacesError.
type OwnedWorkspace struct {
	ID   uuid.UUID
	Name string
}

// EmailChange is a claimed email-change link: whose, and to what.
type EmailChange struct {
	UserID   uuid.UUID
	NewEmail string
}

// AccountStore is the persistence the account changes need beyond
// UserStore.
type AccountStore interface {
	// SetFullName sets the display name, or ErrUserNotFound.
	SetFullName(ctx context.Context, userID uuid.UUID, name string) (User, error)
	// StartEmailChange retires the user's earlier email-change links and
	// stores a new one.
	StartEmailChange(ctx context.Context, userID uuid.UUID, newEmail, tokenHash string, expiresAt time.Time) error
	// ClaimEmailChange spends a live link, or ErrInvalidEmailChangeToken.
	ClaimEmailChange(ctx context.Context, tokenHash string) (EmailChange, error)
	// SetEmail sets a proven address; ErrEmailTaken if another account
	// has it.
	SetEmail(ctx context.Context, userID uuid.UUID, email string) (User, error)
	// OwnedWorkspacesWithOthers lists the live workspaces the user owns
	// that someone else belongs to.
	OwnedWorkspacesWithOthers(ctx context.Context, userID uuid.UUID) ([]OwnedWorkspace, error)
	// WithdrawAllRequests withdraws the user's pending access requests.
	WithdrawAllRequests(ctx context.Context, userID uuid.UUID) (int, error)
	// Erase tombstones the account (ADR-062).
	Erase(ctx context.Context, userID uuid.UUID) error
	// LockOwnedWorkspaces holds the user's live workspaces against anyone
	// joining until the transaction ends.
	LockOwnedWorkspaces(ctx context.Context, userID uuid.UUID) error
	// RevokeEmailChanges retires the user's pending email-change links.
	RevokeEmailChanges(ctx context.Context, userID uuid.UUID) error
}

// AccountDeps are the AccountService's collaborators.
type AccountDeps struct {
	Users      UserStore
	Accounts   AccountStore
	Workspaces WorkspaceStore
	Members    *MemberService
	Links      ShareLinkRevoker
	Sessions   *SessionRevoker
	Emails     *AccountEmails
	Hasher     *password.Hasher
	Audit      AuditRecorder
	Tx         Transactor
	// Signup, when set, limits a new address to SIGNUP_ALLOWED_DOMAINS.
	Signup *SignupPolicy
	Log    *zap.Logger
}

// AccountService changes and deletes the signed-in person's own account.
// The routes that change the password or email or delete the account sit
// behind re-verification (ADR-051).
type AccountService struct {
	d AccountDeps
}

// NewAccountService returns an AccountService.
func NewAccountService(d *AccountDeps) *AccountService {
	return &AccountService{d: *d}
}

// ChangePassword sets a new password and ends every session, this one
// included: the handler starts a fresh one for the caller. An account that
// signed up with Google or GitHub sets its first password this way. The
// owner is emailed.
func (s *AccountService) ChangePassword(ctx context.Context, userID uuid.UUID, newPassword string) error {
	hashed, err := s.d.Hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	var user User
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		u, updateErr := s.d.Users.UpdateUserPassword(ctx, userID, hashed)
		if updateErr != nil {
			return updateErr
		}
		user = u
		if revokeErr := s.d.Sessions.RevokeAllForUser(ctx, userID); revokeErr != nil {
			return revokeErr
		}
		return s.recordEverywhere(ctx, &user, AuditUserPasswordChanged, nil)
	})
	if err != nil {
		return err
	}
	if err := s.d.Emails.Notify(ctx, AccountEmailPasswordChanged, &user); err != nil {
		s.d.Log.Error("failed to queue password-changed notice", zap.String("user_id", userID.String()), zap.Error(err))
	}
	return nil
}

// ChangeName sets the display name. The same name changes nothing.
func (s *AccountService) ChangeName(ctx context.Context, userID uuid.UUID, name string) (User, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxFullNameLength {
		return User{}, ErrInvalidFullName
	}
	current, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if current.FullName == name {
		return current, nil
	}
	var user User
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		u, setErr := s.d.Accounts.SetFullName(ctx, userID, name)
		if setErr != nil {
			return setErr
		}
		user = u
		return s.recordEverywhere(ctx, &user, AuditUserNameChanged, map[string]any{metaFrom: current.FullName, metaTo: name})
	})
	return user, err
}

// RequestEmailChange emails a confirmation link to newEmail. Nothing
// changes until it's followed (ConfirmEmailChange). Paced like the other
// account emails: *EmailCooldownError within a minute of the last one.
func (s *AccountService) RequestEmailChange(ctx context.Context, userID uuid.UUID, newEmail string) error {
	newEmail = strings.TrimSpace(newEmail)
	user, err := s.d.Users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if strings.EqualFold(user.Email, newEmail) {
		return ErrEmailUnchanged
	}
	if s.d.Signup != nil && !s.d.Signup.DomainAllowed(newEmail) {
		return ErrSignupDomainNotAllowed
	}
	switch _, lookupErr := s.d.Users.GetUserByEmail(ctx, newEmail); {
	case lookupErr == nil:
		return ErrEmailTaken
	case !errors.Is(lookupErr, ErrUserNotFound):
		return lookupErr
	}
	err = s.d.Emails.SendEmailChange(ctx, &user, newEmail, func(ctx context.Context, token *opaquetoken.Token) error {
		return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
			return s.d.Accounts.StartEmailChange(ctx, userID, newEmail, token.Hash, token.ExpiresAt)
		})
	})
	if err != nil {
		return err
	}
	// Tell the current address now, not only once it's done: if it wasn't
	// them, changing the password (or a reset) retires the link.
	if notifyErr := s.d.Emails.NotifyEmailChangeRequested(ctx, &user, newEmail); notifyErr != nil {
		s.d.Log.Error("failed to queue email-change-requested notice", zap.String("user_id", userID.String()), zap.Error(notifyErr))
	}
	return nil
}

// ConfirmEmailChange applies the change a link carries. The new address is
// verified by following it; the old one is told. Sessions and linked
// sign-in providers carry on: they're tied to the account, not the address
// (ADR-053).
func (s *AccountService) ConfirmEmailChange(ctx context.Context, plainToken string) (User, error) {
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return User{}, ErrInvalidEmailChangeToken
	}
	var before, after User
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		change, claimErr := s.d.Accounts.ClaimEmailChange(ctx, tokenHash)
		if claimErr != nil {
			return claimErr
		}
		// The rules may have tightened since the link was sent.
		if s.d.Signup != nil && !s.d.Signup.DomainAllowed(change.NewEmail) {
			return ErrSignupDomainNotAllowed
		}
		var getErr error
		if before, getErr = s.d.Users.GetUserByID(ctx, change.UserID); getErr != nil {
			if errors.Is(getErr, ErrUserNotFound) {
				return ErrInvalidEmailChangeToken
			}
			return getErr
		}
		var setErr error
		if after, setErr = s.d.Accounts.SetEmail(ctx, change.UserID, change.NewEmail); setErr != nil {
			return setErr
		}
		return s.recordEverywhere(ctx, &after, AuditUserEmailChanged, map[string]any{metaFrom: before.Email, metaTo: after.Email})
	})
	if err != nil {
		return User{}, err
	}
	if err := s.d.Emails.NotifyEmailChanged(ctx, &before, after.Email); err != nil {
		s.d.Log.Error("failed to queue email-changed notice", zap.String("user_id", after.ID.String()), zap.Error(err))
	}
	return after, nil
}

// DeleteAccount deletes the account (ADR-062). It's refused while the
// person owns a workspace someone else belongs to. A workspace they own
// alone is deleted with it, so their address must be one it allows
// (ADR-083). Everywhere else their membership ends as if
// they'd left: grants, share links and open invites go with it. Their
// pending access requests are withdrawn, every session ends, and the row
// is tombstoned. The old address is told.
func (s *AccountService) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	var user User
	err := s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetUserByID(ctx, userID); err != nil {
			return err
		}
		// Lock first, so nobody joins one of them between the check below
		// and its deletion (joining takes FOR SHARE on the workspace).
		if lockErr := s.d.Accounts.LockOwnedWorkspaces(ctx, userID); lockErr != nil {
			return lockErr
		}
		shared, err := s.d.Accounts.OwnedWorkspacesWithOthers(ctx, userID)
		if err != nil {
			return err
		}
		if len(shared) > 0 {
			return &OwnsSharedWorkspacesError{Workspaces: shared}
		}
		if err := s.leaveAllForDeletion(ctx, &user); err != nil {
			return err
		}
		if _, err := s.d.Accounts.WithdrawAllRequests(ctx, userID); err != nil {
			return err
		}
		if err := s.d.Sessions.RevokeAllForUser(ctx, userID); err != nil {
			return err
		}
		// Last: everything above still reads the user's email.
		return s.d.Accounts.Erase(ctx, userID)
	})
	if err != nil {
		return err
	}
	if err := s.d.Emails.Notify(ctx, AccountEmailAccountDeleted, &user); err != nil {
		s.d.Log.Error("failed to queue account-deleted notice", zap.String("user_id", userID.String()), zap.Error(err))
	}
	return nil
}

// ownedAllowHere refuses to delete an account from an address where one of
// the workspaces that would go with it can't be used.
func ownedAllowHere(ctx context.Context, userID uuid.UUID, workspaces []Workspace) error {
	for i := range workspaces {
		ws := &workspaces[i]
		if ws.OwnerID != userID {
			continue
		}
		if err := ws.IPAllowlist.check(ctx); err != nil {
			return &IPNotAllowedError{IP: RequestInfoFrom(ctx).IP, Owned: ws.Name}
		}
	}
	return nil
}

// leaveAllForDeletion takes the user out of every workspace, or refuses
// before touching any.
func (s *AccountService) leaveAllForDeletion(ctx context.Context, user *User) error {
	workspaces, err := s.d.Workspaces.ListForMember(ctx, user.ID)
	if err != nil {
		return err
	}
	if err := ownedAllowHere(ctx, user.ID, workspaces); err != nil {
		return err
	}
	for i := range workspaces {
		if err := s.leaveForDeletion(ctx, user, &workspaces[i]); err != nil {
			return err
		}
	}
	return nil
}

// leaveForDeletion takes the user out of one workspace: a workspace they
// own (alone, by now) is deleted, after their share links in it are
// revoked; anywhere else their membership ends.
func (s *AccountService) leaveForDeletion(ctx context.Context, user *User, ws *Workspace) error {
	if ws.OwnerID != user.ID {
		m, err := s.d.Members.d.Members.LockLive(ctx, ws.ID, user.ID)
		if errors.Is(err, ErrMembershipNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.d.Members.end(ctx, ws.ID, user.ID, &m, AuditUserDeleted, ShareRevokedAccountDeleted)
	}
	if _, err := revokeShareLinks(ctx, s.d.Links, s.d.Audit, ws.ID, actor(user.ID), user.ID, ShareRevokeFilter{}, ShareRevokedAccountDeleted); err != nil {
		return err
	}
	if _, err := s.d.Workspaces.SoftDelete(ctx, ws.ID, user.ID); err != nil {
		return err
	}
	return s.d.Audit.Record(ctx, &AuditEvent{
		WorkspaceID: ws.ID, ActorID: actor(user.ID), Action: AuditWorkspaceDeleted,
		ResourceType: ResourceWorkspace, ResourceID: actor(ws.ID), ResourceLabel: ws.Name,
		Metadata: map[string]any{metaReason: ShareRevokedAccountDeleted},
	})
}

// recordEverywhere records an account change in each workspace the user
// belongs to, inside the caller's transaction.
func (s *AccountService) recordEverywhere(ctx context.Context, user *User, action string, meta map[string]any) error {
	workspaces, err := s.d.Workspaces.ListForMember(ctx, user.ID)
	if err != nil {
		return err
	}
	for i := range workspaces {
		if err := s.d.Audit.Record(ctx, &AuditEvent{
			WorkspaceID: workspaces[i].ID, ActorID: actor(user.ID), Action: action,
			ResourceType: ResourceMember, ResourceID: actor(user.ID), ResourceLabel: user.Email,
			Metadata: meta,
		}); err != nil {
			return err
		}
	}
	return nil
}
