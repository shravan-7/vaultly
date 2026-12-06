package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// LegacySealedVersion is a secret version still sealed with the secret-only
// binding (ADR-038).
type LegacySealedVersion struct {
	ID        uuid.UUID
	SecretID  uuid.UUID
	FieldsEnc string
}

// SecretResealStore finds and rewrites legacy-sealed versions.
type SecretResealStore interface {
	ListLegacySealedVersions(ctx context.Context, limit int) ([]LegacySealedVersion, error)
	CountLegacySealedVersions(ctx context.Context) (int64, error)
	// ReplaceVersionCiphertext swaps oldEnc for newEnc, only if the row
	// still holds oldEnc, and reports whether it did.
	ReplaceVersionCiphertext(ctx context.Context, id uuid.UUID, oldEnc, newEnc string) (bool, error)
}

// SecretResealService moves legacy blobs to the version-bound binding
// (ADR-038). The values never change and never leave the process: each blob
// is opened and sealed again for its own version.
type SecretResealService struct {
	store  SecretResealStore
	cipher SecretCipher
	log    *zap.Logger
}

// NewSecretResealService returns a SecretResealService.
func NewSecretResealService(store SecretResealStore, cipher SecretCipher, log *zap.Logger) *SecretResealService {
	return &SecretResealService{store: store, cipher: cipher, log: log}
}

const resealBatch = 200

// ResealLegacy rewrites every legacy-sealed version and returns how many it
// rewrote. It is idempotent and safe to run alongside the API: each rewrite
// is conditional on the blob it read. A blob that won't open is an error,
// with nothing after it touched, rather than skipped.
func (s *SecretResealService) ResealLegacy(ctx context.Context) (int, error) {
	total := 0
	for {
		batch, err := s.store.ListLegacySealedVersions(ctx, resealBatch)
		if err != nil {
			return total, err
		}
		if len(batch) == 0 {
			return total, nil
		}
		for i := range batch {
			v := &batch[i]
			// The reseal is the one reader that always accepts the legacy
			// binding: converting it is its whole job.
			fields, err := openSecretFields(s.cipher, v.SecretID, v.ID, v.FieldsEnc, true)
			if err != nil {
				return total, fmt.Errorf("reseal version %s: %w", v.ID, err)
			}
			sealed, err := sealSecretFields(s.cipher, v.SecretID, v.ID, fields)
			if err != nil {
				return total, fmt.Errorf("reseal version %s: %w", v.ID, err)
			}
			replaced, err := s.store.ReplaceVersionCiphertext(ctx, v.ID, v.FieldsEnc, sealed)
			if err != nil {
				return total, err
			}
			if replaced {
				total++
			}
		}
		s.log.Info("resealed secret versions", zap.Int("so_far", total))
	}
}

// CountLegacy reports how many versions still use the legacy binding.
func (s *SecretResealService) CountLegacy(ctx context.Context) (int64, error) {
	return s.store.CountLegacySealedVersions(ctx)
}
