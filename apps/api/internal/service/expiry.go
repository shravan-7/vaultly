package service

import (
	"context"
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
// expires_at as expired and returns them. It must enlist in the caller's
// transaction (RunInTx).
type SecretExpiryStore interface {
	ExpireDue(ctx context.Context) ([]ExpiredSecret, error)
}

// SecretExpiryService runs the daily expiry check (Slice 1.6). Expired
// secrets stay readable; only their status changes.
type SecretExpiryService struct {
	store SecretExpiryStore
	tx    Transactor
	audit AuditRecorder
	log   *zap.Logger
}

// NewSecretExpiryService returns a SecretExpiryService.
func NewSecretExpiryService(store SecretExpiryStore, tx Transactor, audit AuditRecorder, log *zap.Logger) *SecretExpiryService {
	return &SecretExpiryService{store: store, tx: tx, audit: audit, log: log}
}

// ExpireDueSecrets flips every due secret to expired and records a system
// secret.expired event for each, in the same transaction: a status change
// never lands without its record (ADR-035). It is idempotent: a second run
// finds nothing to do.
func (s *SecretExpiryService) ExpireDueSecrets(ctx context.Context) error {
	var n int
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		expired, err := s.store.ExpireDue(ctx)
		if err != nil {
			return err
		}
		for i := range expired {
			sec := &expired[i]
			if err := s.audit.Record(ctx, &AuditEvent{
				WorkspaceID: sec.WorkspaceID, Action: AuditSecretExpired,
				ResourceType: ResourceSecret, ResourceID: actor(sec.ID), ResourceLabel: sec.Label,
				Metadata: map[string]any{"vaultId": sec.VaultID.String(), "expiresAt": sec.ExpiresAt.UTC().Format(time.RFC3339)},
			}); err != nil {
				return err
			}
		}
		n = len(expired)
		return nil
	})
	if err != nil {
		return err
	}
	s.log.Info("secret expiry check", zap.Int("expired", n))
	return nil
}
