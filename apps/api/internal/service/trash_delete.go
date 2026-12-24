package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrTrashNotReady means something named can't be deleted for good yet, or
// isn't in the trash.
var ErrTrashNotReady = errors.New("not everything can be deleted for good yet")

// TrashDeleteStore deletes from the trash for good. It counts what it deleted:
// only what has been there for MinTrashRetention, and no vault with an export.
type TrashDeleteStore interface {
	DeleteFromTrash(ctx context.Context, workspaceID, userID uuid.UUID, secretIDs, vaultIDs []uuid.UUID) (int, error)
}

// TrashService deletes from the trash before the nightly purge does (ADR-098).
type TrashService struct {
	store TrashDeleteStore
	tx    Transactor
}

// NewTrashService returns a TrashService.
func NewTrashService(store TrashDeleteStore, tx Transactor) *TrashService {
	return &TrashService{store: store, tx: tx}
}

// Delete deletes the secrets and vaults for good, all or none. The database
// records each in the audit log.
func (s *TrashService) Delete(ctx context.Context, workspaceID uuid.UUID, secretIDs, vaultIDs []uuid.UUID) (int, error) {
	a, err := requirePermission(ctx, workspaceID, PermTrashSecrets)
	if err != nil {
		return 0, err
	}
	if _, err = requirePermission(ctx, workspaceID, PermManageVaults); err != nil {
		return 0, err
	}
	secretIDs, vaultIDs = sortedOnce(secretIDs), sortedOnce(vaultIDs)
	want := len(secretIDs) + len(vaultIDs)
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		n, deleteErr := s.store.DeleteFromTrash(ctx, workspaceID, a.UserID, secretIDs, vaultIDs)
		if deleteErr != nil {
			return deleteErr
		}
		if n != want {
			return ErrTrashNotReady
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return want, nil
}
