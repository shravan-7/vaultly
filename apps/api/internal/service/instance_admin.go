package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Instance administration (Slice 9.3, ADR-071). An instance admin manages
// accounts: lists them, disables and enables them, resets two-factor,
// resends verification, and promotes or demotes other admins. Every act is
// recorded in the instance audit log (ADR-064). Being an admin grants
// nothing inside a workspace: none of this reads a vault or a secret.

// The instance audit log's actions for an admin's acts. A two-factor reset
// is AuditUserTwoFactorReset, as for the operator.
const (
	AuditUserDisabled           = "user.disabled"
	AuditUserEnabled            = "user.enabled"
	AuditUserVerificationResent = "user.verification_resent"
	AuditUserAdminGranted       = "user.admin_granted"
	AuditUserAdminRevoked       = "user.admin_revoked"
)

// InstanceUserPageSize is how many accounts a page of the admin list holds.
const InstanceUserPageSize = 50

// InstanceAuditPageSize is how many entries a page of the instance log holds.
const InstanceAuditPageSize = 50

var (
	// ErrNotInstanceAdmin: the caller isn't a live, enabled instance admin.
	ErrNotInstanceAdmin = errors.New("only an instance admin can do this")
	// ErrAccountDisabled: the account was disabled by an instance admin;
	// it gets no session and its tokens are refused.
	ErrAccountDisabled = errors.New("this account is disabled")
	// ErrAdminSelf: an admin can't disable, demote or reset themselves
	// here; another admin can.
	ErrAdminSelf = errors.New("an admin can't do this to their own account")
	// ErrTargetIsAdmin: another admin can't be disabled or have two-factor
	// reset; demote them first, so it takes two deliberate steps.
	ErrTargetIsAdmin = errors.New("this account is an instance admin")
	// ErrNoChange: the account is already in that state.
	ErrNoChange = errors.New("the account is already so")
)

// InstanceUser is an account as the admin area lists it: how it signs in
// and its state, never a secret.
type InstanceUser struct {
	ID              uuid.UUID
	Email           string
	FullName        string
	CreatedAt       time.Time
	EmailVerified   bool
	HasPassword     bool
	Providers       []string
	TOTPEnabled     bool
	EmailOTPEnabled bool
	PasskeysEnabled bool
	IsInstanceAdmin bool
	DisabledAt      *time.Time
	LastSeenAt      *time.Time
	Workspaces      []string
	// OwnedWorkspaces are the addresses of those they own.
	OwnedWorkspaces []string
}

// InstanceUserPage is one page of accounts and how many match in all.
type InstanceUserPage struct {
	Users []InstanceUser
	Total int
}

// InstanceAuditEntry is one entry of the instance audit log.
type InstanceAuditEntry struct {
	ID           uuid.UUID
	ActorLabel   string
	ActorID      *uuid.UUID
	Action       string
	TargetUserID *uuid.UUID
	TargetEmail  string
	Metadata     []byte
	CreatedAt    time.Time
}

// InstanceAuditCursor is where the next page of the instance log starts.
type InstanceAuditCursor struct {
	At time.Time
	ID uuid.UUID
}

// InstanceAdminStore is the admin area's persistence.
type InstanceAdminStore interface {
	ListUsers(ctx context.Context, filter InstanceUserFilter, limit, offset int) (InstanceUserPage, error)
	// SetDisabled reports false if nothing changed (gone, or already so).
	SetDisabled(ctx context.Context, userID uuid.UUID, disabled bool) (bool, error)
	// SetAdmin reports false if nothing changed (gone, disabled for a
	// promotion, or already so).
	SetAdmin(ctx context.Context, userID uuid.UUID, admin bool) (bool, error)
	ListAudit(ctx context.Context, before *InstanceAuditCursor, limit int) ([]InstanceAuditEntry, error)
	// LockAdmins serializes admin changes until the transaction ends.
	LockAdmins(ctx context.Context) error
	TwoFactorResetStore
}

// VerificationResender emails an account a new verification link;
// *UserService satisfies it.
type VerificationResender interface {
	ResendEmailVerification(ctx context.Context, userID uuid.UUID) error
}

// InstanceAdminDeps are the admin service's collaborators.
type InstanceAdminDeps struct {
	Users        UserStore
	Store        InstanceAdminStore
	Sessions     *SessionRevoker
	TwoFactor    *TwoFactorResetService
	Verification VerificationResender
	Tx           Transactor
}

// InstanceAdminService is what an instance admin can do.
type InstanceAdminService struct {
	d InstanceAdminDeps
}

// NewInstanceAdminService returns an InstanceAdminService.
func NewInstanceAdminService(d *InstanceAdminDeps) *InstanceAdminService {
	return &InstanceAdminService{d: *d}
}

// IsAdmin reports whether userID is a live, enabled instance admin.
func (s *InstanceAdminService) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	u, err := s.d.Users.GetUserByID(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return u.IsInstanceAdmin && !u.Disabled, nil
}

func (s *InstanceAdminService) requireAdmin(ctx context.Context, userID uuid.UUID) error {
	ok, err := s.IsAdmin(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotInstanceAdmin
	}
	return nil
}

// InstanceUserFilter narrows the list of accounts.
type InstanceUserFilter struct {
	// Q matches part of the email or name.
	Q string
	// SSOUnlinked keeps the accounts that must still link single sign-on
	// (ADR-072): not admins, and not linked.
	SSOUnlinked bool
}

// ListUsers is one page (from 1) of the instance's people matching filter.
func (s *InstanceAdminService) ListUsers(ctx context.Context, adminID uuid.UUID, filter InstanceUserFilter, page int) (InstanceUserPage, error) {
	if err := s.requireAdmin(ctx, adminID); err != nil {
		return InstanceUserPage{}, err
	}
	page = max(page, 1)
	filter.Q = likeEscape(strings.TrimSpace(filter.Q))
	return s.d.Store.ListUsers(ctx, filter, InstanceUserPageSize, (page-1)*InstanceUserPageSize)
}

// likeEscape makes q match itself literally inside ILIKE '%…%'.
func likeEscape(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

// ListAudit is a page of the instance audit log, newest first.
func (s *InstanceAdminService) ListAudit(ctx context.Context, adminID uuid.UUID, before *InstanceAuditCursor) ([]InstanceAuditEntry, error) {
	if err := s.requireAdmin(ctx, adminID); err != nil {
		return nil, err
	}
	return s.d.Store.ListAudit(ctx, before, InstanceAuditPageSize)
}

// target loads the account an admin acts on: a live person, not the admin.
func (s *InstanceAdminService) target(ctx context.Context, adminID, userID uuid.UUID) (User, error) {
	if err := s.requireAdmin(ctx, adminID); err != nil {
		return User{}, err
	}
	if adminID == userID {
		return User{}, ErrAdminSelf
	}
	return s.d.Users.GetUserByID(ctx, userID)
}

// record writes the instance audit log as adminID.
func (s *InstanceAdminService) record(ctx context.Context, adminID uuid.UUID, action string, target *User, meta map[string]any) error {
	return s.d.Store.RecordInstance(ctx, &InstanceAuditEvent{
		ActorID: actor(adminID), Action: action, TargetUserID: actor(target.ID), TargetEmail: target.Email, Metadata: meta,
	})
}

// change runs do in a transaction holding the instance-admin lock, with
// the actor and the target read again under it. Admin changes therefore run
// one at a time and each sees the last: a disable racing a promotion can't
// leave a disabled admin, and two admins demoting each other can't leave
// none (each must still be an admin, and nobody demotes themselves).
func (s *InstanceAdminService) change(ctx context.Context, adminID, userID uuid.UUID, do func(ctx context.Context, user *User) error) error {
	if _, err := s.target(ctx, adminID, userID); err != nil {
		return err // refused without taking the lock
	}
	return s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.d.Store.LockAdmins(ctx); err != nil {
			return err
		}
		user, err := s.target(ctx, adminID, userID)
		if err != nil {
			return err
		}
		return do(ctx, &user)
	})
}

// SetDisabled disables an account (ending every session and refusing its
// tokens at once) or enables it again. Another admin must be demoted
// first.
func (s *InstanceAdminService) SetDisabled(ctx context.Context, adminID, userID uuid.UUID, disabled bool) error {
	action := AuditUserEnabled
	if disabled {
		action = AuditUserDisabled
	}
	return s.change(ctx, adminID, userID, func(ctx context.Context, user *User) error {
		if disabled && user.IsInstanceAdmin {
			return ErrTargetIsAdmin
		}
		changed, err := s.d.Store.SetDisabled(ctx, userID, disabled)
		if err != nil {
			return err
		}
		if !changed {
			return ErrNoChange
		}
		if disabled {
			if err := s.d.Sessions.RevokeAllForUser(ctx, userID); err != nil {
				return err
			}
		}
		return s.record(ctx, adminID, action, user, nil)
	})
}

// SetAdmin promotes an enabled account to instance admin, or demotes one.
// Nobody demotes themselves, so an instance keeps the admin acting.
func (s *InstanceAdminService) SetAdmin(ctx context.Context, adminID, userID uuid.UUID, admin bool) error {
	action := AuditUserAdminRevoked
	if admin {
		action = AuditUserAdminGranted
	}
	return s.change(ctx, adminID, userID, func(ctx context.Context, user *User) error {
		if admin && user.Disabled {
			return ErrAccountDisabled
		}
		changed, err := s.d.Store.SetAdmin(ctx, userID, admin)
		if err != nil {
			return err
		}
		if !changed {
			return ErrNoChange
		}
		return s.record(ctx, adminID, action, user, nil)
	})
}

// ResetTwoFactor turns another person's two-factor off, as the operator's
// command does (ADR-064): every session ends, the instance log and the
// person's workspaces record it, and they're emailed. Not another admin's.
//
// It runs under the admin lock like the other changes, so a promotion
// racing it can't have its new admin's two-factor removed. The reset's
// transaction joins this one; its email is queued as the last step.
func (s *InstanceAdminService) ResetTwoFactor(ctx context.Context, adminID, userID uuid.UUID) (TwoFactorReset, error) {
	var res TwoFactorReset
	err := s.change(ctx, adminID, userID, func(ctx context.Context, user *User) error {
		if user.IsInstanceAdmin {
			return ErrTargetIsAdmin
		}
		var resetErr error
		res, resetErr = s.d.TwoFactor.ResetBy(ctx, user.Email, ResetActor{ID: actor(adminID), By: "instance admin"})
		return resetErr
	})
	return res, err
}

// ResendVerification emails an unverified account a new verification link.
func (s *InstanceAdminService) ResendVerification(ctx context.Context, adminID, userID uuid.UUID) error {
	user, err := s.target(ctx, adminID, userID)
	if err != nil {
		return err
	}
	if user.EmailVerified {
		return ErrEmailAlreadyVerified
	}
	if err := s.d.Verification.ResendEmailVerification(ctx, userID); err != nil {
		return err
	}
	return s.record(ctx, adminID, AuditUserVerificationResent, &user, nil)
}

// OperatorGrant makes accounts instance admins for the operator's
// command (`migrate make-admin`), the way back when no admin is left. It
// writes the instance audit log by INSERT, so its store runs on the
// owner's pool.
type OperatorGrant struct {
	Users UserStore
	Store InstanceAdminStore
	Tx    Transactor
}

// Grant makes the live account with email an instance admin, enabling it
// first if it was disabled, and records it with actorLabel as the actor.
// ErrNoChange if it already is one.
func (g *OperatorGrant) Grant(ctx context.Context, email, actorLabel string) (User, error) {
	var user User
	err := g.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if lockErr := g.Store.LockAdmins(ctx); lockErr != nil {
			return lockErr
		}
		// Read under the lock, so what's recorded is what changed.
		var getErr error
		user, getErr = g.Users.GetUserByEmail(ctx, strings.TrimSpace(email))
		if getErr != nil {
			return getErr
		}
		if user.IsInstanceAdmin && !user.Disabled {
			return ErrNoChange
		}
		// Each update must land as the read said it would, or nothing is
		// recorded: the account changed (or went) under us.
		if user.Disabled {
			enabled, enableErr := g.Store.SetDisabled(ctx, user.ID, false)
			if enableErr != nil {
				return enableErr
			}
			if !enabled {
				return ErrNoChange
			}
		}
		if !user.IsInstanceAdmin {
			promoted, setErr := g.Store.SetAdmin(ctx, user.ID, true)
			if setErr != nil {
				return setErr
			}
			if !promoted {
				return ErrNoChange
			}
		}
		return g.Store.RecordInstance(ctx, &InstanceAuditEvent{
			ActorLabel: actorLabel, Action: AuditUserAdminGranted, TargetUserID: actor(user.ID), TargetEmail: user.Email,
			Metadata: map[string]any{"enabled": user.Disabled, "wasAdmin": user.IsInstanceAdmin},
		})
	})
	return user, err
}
