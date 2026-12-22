package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Two-factor recovery (Slice 7.4, ADR-064). Someone who has lost their
// authenticator and their backup codes has no way back in on their own,
// and a self-hosted instance has no support desk. The operator, who holds
// the instance's keys anyway, turns their second factor off; nobody in a
// workspace can, because two-factor belongs to the account and anyone can
// invite anyone.

// AuditUserTwoFactorReset is the system event each of the person's
// workspaces records, and the instance log's action.
const AuditUserTwoFactorReset = "user.two_factor_reset"

// AccountEmailTwoFactorReset tells the person their second factor was
// turned off by the operator.
const AccountEmailTwoFactorReset AccountEmailKind = "two_factor_reset"

// ErrNoSecondFactor: the account has no second factor to reset.
var ErrNoSecondFactor = errors.New("this account has no two-factor to reset")

// InstanceAuditEvent is one entry in the instance audit log: what the
// operator or an instance admin did to an account.
type InstanceAuditEvent struct {
	// ActorLabel names who did it ("operator (migrate reset-2fa)").
	ActorLabel   string
	ActorID      *uuid.UUID // an instance admin's account (Slice 9.3); nil for the operator
	Action       string
	TargetUserID *uuid.UUID
	TargetEmail  string
	Metadata     map[string]any
}

// TwoFactorResetStore turns every second factor of an account off and
// writes the instance audit log. Only the database owner may write that
// log, so the store must run as the owner.
type TwoFactorResetStore interface {
	// ResetTwoFactor turns the authenticator and email codes off and
	// deletes the passkeys and backup codes; ErrNoSecondFactor if the live account has
	// none (any more).
	ResetTwoFactor(ctx context.Context, userID uuid.UUID) error
	CountBackupCodes(ctx context.Context, userID uuid.UUID) (int, error)
	RecordInstance(ctx context.Context, e *InstanceAuditEvent) error
}

// TwoFactorResetDeps are the reset's collaborators.
type TwoFactorResetDeps struct {
	Users      UserStore
	Store      TwoFactorResetStore
	Workspaces WorkspaceStore
	Sessions   *SessionRevoker
	Audit      AuditRecorder
	Tx         Transactor
	// Emails, when set, tells the person. Without it the operator must.
	Emails *AccountEmails
	// Notifications, when set, also tells them in the app, once they've
	// signed in again (Slice 10.1).
	Notifications *NotificationService
	Log           *zap.Logger
}

// TwoFactorReset is what a reset is about to do, or did.
type TwoFactorReset struct {
	User        User
	BackupCodes int
	Workspaces  []Workspace
	// Emailed: the person was told by email. EmailErr is why not, when
	// sending was tried and failed.
	Emailed  bool
	EmailErr error
}

// TwoFactorResetService resets an account's two-factor for the operator.
type TwoFactorResetService struct {
	d TwoFactorResetDeps
}

// NewTwoFactorResetService returns a TwoFactorResetService.
func NewTwoFactorResetService(d *TwoFactorResetDeps) *TwoFactorResetService {
	return &TwoFactorResetService{d: *d}
}

// Preview finds the live account with email and says what a reset would
// touch, changing nothing.
func (s *TwoFactorResetService) Preview(ctx context.Context, email string) (TwoFactorReset, error) {
	user, err := s.d.Users.GetUserByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return TwoFactorReset{}, err
	}
	if !user.TwoFactorEnabled() {
		return TwoFactorReset{User: user}, ErrNoSecondFactor
	}
	codes, err := s.d.Store.CountBackupCodes(ctx, user.ID)
	if err != nil {
		return TwoFactorReset{}, err
	}
	workspaces, err := s.d.Workspaces.ListForMember(ctx, user.ID)
	if err != nil {
		return TwoFactorReset{}, err
	}
	return TwoFactorReset{User: user, BackupCodes: codes, Workspaces: workspaces}, nil
}

// ResetActor is who resets: the operator (a label, no account), or an
// instance admin (Slice 9.3), whose account the log names.
type ResetActor struct {
	Label string
	ID    *uuid.UUID
	// By is what the person's workspaces are told: "operator" or
	// "instance admin".
	By string
}

// Reset turns off the second factor of the account with email for the
// operator, named actorLabel in the instance log; see ResetBy.
func (s *TwoFactorResetService) Reset(ctx context.Context, email, actorLabel string) (TwoFactorReset, error) {
	return s.ResetBy(ctx, email, ResetActor{Label: actorLabel, By: "operator"})
}

// ResetBy turns off the second factor of the account with email, ends
// every session, and records it: in the instance audit log with actor as
// the actor, and as a system event in each of the person's workspaces. It
// then emails them. Someone who must have two-factor (an owner or admin,
// Slice 4.5) is sent to set it up again at their next sign-in.
func (s *TwoFactorResetService) ResetBy(ctx context.Context, email string, by ResetActor) (TwoFactorReset, error) {
	plan, err := s.Preview(ctx, email)
	if err != nil {
		return plan, err
	}
	user := plan.User
	err = s.d.Tx.RunInTx(ctx, func(ctx context.Context) error {
		if resetErr := s.d.Store.ResetTwoFactor(ctx, user.ID); resetErr != nil {
			return resetErr
		}
		if revokeErr := s.d.Sessions.RevokeAllForUser(ctx, user.ID); revokeErr != nil {
			return revokeErr
		}
		if recErr := s.d.Store.RecordInstance(ctx, &InstanceAuditEvent{
			ActorLabel: by.Label, ActorID: by.ID, Action: AuditUserTwoFactorReset,
			TargetUserID: actor(user.ID), TargetEmail: user.Email,
			Metadata: map[string]any{
				"authenticator": user.TOTPEnabled, "emailCodes": user.EmailOTPEnabled, "passkeys": user.PasskeysEnabled,
				"backupCodes": plan.BackupCodes, "workspaces": len(plan.Workspaces),
			},
		}); recErr != nil {
			return recErr
		}
		for i := range plan.Workspaces {
			if recErr := s.d.Audit.Record(ctx, &AuditEvent{
				WorkspaceID: plan.Workspaces[i].ID, Action: AuditUserTwoFactorReset,
				ResourceType: ResourceMember, ResourceID: actor(user.ID), ResourceLabel: user.Email,
				Metadata: map[string]any{metaEmail: user.Email, "by": by.By},
			}); recErr != nil {
				return recErr
			}
		}
		return s.d.Notifications.Notify(ctx, &NewNotification{Kind: NotifyTwoFactorReset}, user.ID)
	})
	if err != nil {
		return plan, err
	}
	if s.d.Emails != nil {
		if mailErr := s.d.Emails.Notify(ctx, AccountEmailTwoFactorReset, &user); mailErr != nil {
			s.d.Log.Error("failed to queue two-factor reset notice", zap.String("user_id", user.ID.String()), zap.Error(mailErr))
			plan.EmailErr = mailErr
		} else {
			plan.Emailed = true
		}
	}
	return plan, nil
}
