package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// EffectiveStatus is a secret's status as of now: an active secret whose
// expiry has passed reads as expired, even before the daily job persists it
// (ADR-034). Trashed and already-expired secrets are unchanged.
func EffectiveStatus(status SecretStatus, expiresAt *time.Time, now time.Time) SecretStatus {
	if status == SecretStatusActive && expiresAt != nil && !expiresAt.After(now) {
		return SecretStatusExpired
	}
	return status
}

// ExpiredSecret is a secret the expiry job just marked expired.
type ExpiredSecret struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	VaultID     uuid.UUID
	Label       string
	ExpiresAt   time.Time
}

// SecretExpiryStore persists expiry: it marks every active secret past its
// expires_at as expired, up to limit of them, and returns them. It must enlist in the caller's
// transaction (RunInTx).
type SecretExpiryStore interface {
	ExpireDue(ctx context.Context, limit int) ([]ExpiredSecret, error)
}

// ExpiringSecret is a secret the job just claimed to warn of: it expires
// within SecretExpiryWarnWindow or, for a rotation reminder, was due to change
// at ExpiresAt.
type ExpiringSecret struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	VaultID       uuid.UUID
	CreatedBy     uuid.UUID
	ExpiresAt     time.Time
	Label         string // for the audit log; the emails don't name the secret
	VaultName     string
	WorkspaceName string
}

// SecretExpiryWarningStore claims secrets to warn of, once per expiry date.
// It must enlist in the caller's transaction (RunInTx).
type SecretExpiryWarningStore interface {
	// ClaimWarnings marks up to limit unwarned, live secrets expiring within
	// the window as warned and returns them. Concurrent runs never claim the
	// same secret.
	ClaimWarnings(ctx context.Context, limit int) ([]ExpiringSecret, error)
	// ClaimRotations does the same for secrets whose values should have
	// changed by now (ADR-089): once, until they or the interval change.
	ClaimRotations(ctx context.Context, limit int) ([]ExpiringSecret, error)
	// Recipients are the people to tell: the workspace's current owners and
	// admins, and the secret's creator if they can still open the vault.
	Recipients(ctx context.Context, s *ExpiringSecret) ([]ExpiryRecipient, error)
}

// ExpiryRecipient is someone to tell that a secret expires.
type ExpiryRecipient struct {
	UserID uuid.UUID
	Email  string
}

// SecretExpiryEmail is the "a secret expires soon" email. It names the vault
// and workspace, never the secret's label (ADR-046 §6, ADR-036 §4).
type SecretExpiryEmail struct {
	To            string
	VaultID       uuid.UUID
	SecretID      uuid.UUID
	VaultName     string
	WorkspaceName string
	ExpiresAt     time.Time
}

// SecretExpiryMailer queues the email (the sealing outbox, ADR-040).
type SecretExpiryMailer interface {
	SendSecretExpiryEmail(ctx context.Context, e *SecretExpiryEmail) error
	// SendSecretRotationEmail says one was due to change at ExpiresAt.
	SendSecretRotationEmail(ctx context.Context, e *SecretExpiryEmail) error
}

// secretExpiryBatch bounds how many secrets one transaction expires: after the
// worker was off for long, there may be thousands.
const secretExpiryBatch = 500

// secretWarningBatch bounds how many secrets one claim takes.
const secretWarningBatch = 100

// SecretExpiryService runs the daily expiry check (Slice 1.6) and the
// warning of secrets about to expire (Slice 5.3). Expired secrets stay
// readable; only their status changes.
type SecretExpiryService struct {
	store    SecretExpiryStore
	tx       Transactor
	audit    AuditRecorder
	log      *zap.Logger
	warnings SecretExpiryWarningStore
	mailer   SecretExpiryMailer
	notify   *NotificationService
}

// NewSecretExpiryService returns a SecretExpiryService.
func NewSecretExpiryService(store SecretExpiryStore, tx Transactor, audit AuditRecorder, log *zap.Logger) *SecretExpiryService {
	return &SecretExpiryService{store: store, tx: tx, audit: audit, log: log}
}

// WithWarnings turns on the expiry warnings: the job also claims secrets
// expiring within a week and emails each recipient once per expiry date.
func (s *SecretExpiryService) WithWarnings(w SecretExpiryWarningStore, m SecretExpiryMailer) *SecretExpiryService {
	s.warnings, s.mailer = w, m
	return s
}

// WithNotifications also tells the recipients in the app, and leaves out
// the email of those who turned it off (Slice 10.1).
func (s *SecretExpiryService) WithNotifications(n *NotificationService) *SecretExpiryService {
	s.notify = n
	return s
}

// ExpireDueSecrets flips every due secret to expired and records a system
// secret.expired event for each, a batch at a time, in the same transaction: a
// status change never lands without its record (ADR-035). It is idempotent: a
// second run finds nothing to do.
func (s *SecretExpiryService) ExpireDueSecrets(ctx context.Context) error {
	var n int
	for {
		batch, err := s.expireBatch(ctx)
		if err != nil {
			return err
		}
		if batch == 0 {
			break
		}
		n += batch
	}
	if s.warnings == nil {
		s.log.Info("secret expiry check", zap.Int("expired", n))
		return nil
	}
	warned, warnErr := s.warn(ctx, &secretWarning{
		claim: s.warnings.ClaimWarnings, action: AuditSecretExpiryWarned, dateKey: metaExpiresAt,
		kind: NotifySecretExpiring, send: s.mailer.SendSecretExpiryEmail,
	})
	reminded, remindErr := s.warn(ctx, &secretWarning{
		claim: s.warnings.ClaimRotations, action: AuditSecretRotationDue, dateKey: "dueAt",
		kind: NotifySecretRotationDue, send: s.mailer.SendSecretRotationEmail,
	})
	s.log.Info("secret expiry check", zap.Int("expired", n), zap.Int("warned", warned), zap.Int("rotationsDue", reminded))
	return errors.Join(warnErr, remindErr)
}

// expireBatch expires some of the due secrets, and returns how many.
func (s *SecretExpiryService) expireBatch(ctx context.Context) (int, error) {
	n := 0
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		expired, err := s.store.ExpireDue(ctx, secretExpiryBatch)
		if err != nil {
			return err
		}
		for i := range expired {
			sec := &expired[i]
			if err := s.audit.Record(ctx, &AuditEvent{
				WorkspaceID: sec.WorkspaceID, Action: AuditSecretExpired,
				ResourceType: ResourceSecret, ResourceID: actor(sec.ID), ResourceLabel: sec.Label,
				Metadata: map[string]any{metaVaultID: sec.VaultID.String(), metaExpiresAt: sec.ExpiresAt.UTC().Format(time.RFC3339)},
			}); err != nil {
				return err
			}
		}
		n = len(expired)
		return nil
	})
	return n, err
}

// secretWarning is one thing to tell people about a secret: which, how it's
// recorded and what's sent.
type secretWarning struct {
	claim   func(ctx context.Context, limit int) ([]ExpiringSecret, error)
	action  string
	dateKey string // the date's name in the audit metadata
	kind    NotificationKind
	send    func(ctx context.Context, e *SecretExpiryEmail) error
}

// warn claims the secrets to tell of, a batch per
// transaction, and emails their recipients once each batch has committed. A
// claim is committed before its emails are queued, so a secret is never
// warned of twice; an email that fails to queue is logged and not retried.
func (s *SecretExpiryService) warn(ctx context.Context, w *secretWarning) (int, error) {
	total := 0
	for {
		var batch []ExpiringSecret
		var recipients [][]ExpiryRecipient
		err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
			var claimErr error
			if batch, claimErr = w.claim(ctx, secretWarningBatch); claimErr != nil {
				return claimErr
			}
			recipients = make([][]ExpiryRecipient, len(batch))
			for i := range batch {
				sec := &batch[i]
				to, rcptErr := s.warnings.Recipients(ctx, sec)
				if rcptErr != nil {
					return rcptErr
				}
				recipients[i] = to
				if recErr := s.audit.Record(ctx, &AuditEvent{
					WorkspaceID: sec.WorkspaceID, Action: w.action,
					ResourceType: ResourceSecret, ResourceID: actor(sec.ID), ResourceLabel: sec.Label,
					Metadata: map[string]any{
						metaVaultID: sec.VaultID.String(), w.dateKey: sec.ExpiresAt.UTC().Format(time.RFC3339),
						"recipients": len(to),
					},
				}); recErr != nil {
					return recErr
				}
				if notifyErr := s.notify.Notify(ctx, &NewNotification{
					Kind: w.kind, WorkspaceID: &sec.WorkspaceID, SubjectID: &sec.ID,
					Data: NotificationData{
						VaultID: &sec.VaultID, VaultName: sec.VaultName, SecretID: &sec.ID, ExpiresAt: &sec.ExpiresAt,
					},
				}, recipientIDs(to)...); notifyErr != nil {
					return notifyErr
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		for i := range batch {
			s.email(ctx, w, &batch[i], recipients[i])
		}
		total += len(batch)
		if len(batch) < secretWarningBatch {
			return total, nil
		}
	}
}

func recipientIDs(to []ExpiryRecipient) []uuid.UUID {
	ids := make([]uuid.UUID, len(to))
	for i := range to {
		ids[i] = to[i].UserID
	}
	return ids
}

func (s *SecretExpiryService) email(ctx context.Context, w *secretWarning, sec *ExpiringSecret, to []ExpiryRecipient) {
	muted := s.notify.MutedEmails(ctx, w.kind, recipientIDs(to)...)
	var errs error
	for i := range to {
		if muted[to[i].UserID] {
			continue
		}
		errs = errors.Join(errs, w.send(ctx, &SecretExpiryEmail{
			To: to[i].Email, VaultID: sec.VaultID, SecretID: sec.ID, VaultName: sec.VaultName,
			WorkspaceName: sec.WorkspaceName, ExpiresAt: sec.ExpiresAt,
		}))
	}
	if errs != nil {
		s.log.Warn("secret expiry: queue warning email", zap.String("secretId", sec.ID.String()), zap.Error(errs))
	}
}
