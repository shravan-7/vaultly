package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Version errors (Slice 1.5).
var (
	// ErrSecretVersionNotFound: no such version of this secret.
	ErrSecretVersionNotFound = errors.New("secret version not found")
	// ErrVersionAlreadyCurrent: restoring the current version would only
	// duplicate it.
	ErrVersionAlreadyCurrent = errors.New("version is already current")
)

// SecretVersionLabelMaxLen bounds a version's label.
const SecretVersionLabelMaxLen = 64

// SecretVersionView is a version as the history shows it.
type SecretVersionView struct {
	SecretVersion
	IsCurrent bool
}

// ListVersions returns a secret's full history, newest first. Trashed
// secrets keep theirs readable.
func (s *SecretService) ListVersions(ctx context.Context, workspaceID, vaultID, secretID uuid.UUID) ([]SecretVersionView, error) {
	secret, err := s.Get(ctx, workspaceID, vaultID, secretID)
	if err != nil {
		return nil, err
	}
	versions, err := s.store.ListVersions(ctx, workspaceID, vaultID, secretID)
	if err != nil {
		return nil, err
	}
	out := make([]SecretVersionView, len(versions))
	for i := range versions {
		out[i] = SecretVersionView{SecretVersion: versions[i], IsCurrent: versions[i].Number == secret.CurrentVersion}
		out[i].FieldsEnc = ""
	}
	return out, nil
}

// GetVersion returns one version and, when reveal is set, its decrypted
// values. Viewing an old version never changes the secret.
func (s *SecretService) GetVersion(ctx context.Context, workspaceID, vaultID, secretID, versionID, userID uuid.UUID, reveal bool) (SecretVersionView, SecretFields, error) {
	secret, err := s.Get(ctx, workspaceID, vaultID, secretID)
	if err != nil {
		return SecretVersionView{}, nil, err
	}
	v, err := s.store.GetVersion(ctx, workspaceID, vaultID, secretID, versionID)
	if err != nil {
		return SecretVersionView{}, nil, err
	}
	view := SecretVersionView{SecretVersion: v, IsCurrent: v.Number == secret.CurrentVersion}
	view.FieldsEnc = ""
	if !reveal {
		return view, nil, nil
	}
	fields, err := s.open(secretID, v.ID, v.FieldsEnc)
	if err != nil {
		return SecretVersionView{}, nil, err
	}
	if err := s.record(ctx, &secret, userID, AuditSecretVersionViewed, map[string]any{metaVersion: v.Number}); err != nil {
		return SecretVersionView{}, nil, err
	}
	return view, fields, nil
}

// RestoreVersion makes an old version's values current again by appending
// them as a new version: copy-on-restore, so history is never rewritten. The
// values are re-sealed for the new version (fresh nonce, the new version's
// id in the associated data) rather than copied byte for byte. It runs under the same row lock as
// edits, so restores and edits get consecutive numbers.
func (s *SecretService) RestoreVersion(ctx context.Context, workspaceID, vaultID, secretID, versionID, userID uuid.UUID) (Secret, error) {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return Secret{}, err
	}
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		locked, err := s.store.LockForUpdate(ctx, workspaceID, vaultID, secretID)
		if err != nil {
			return err
		}
		source, err := s.store.GetVersion(ctx, workspaceID, vaultID, secretID, versionID)
		if err != nil {
			return err
		}
		if source.Number == locked.CurrentVersion {
			return ErrVersionAlreadyCurrent
		}
		fields, err := s.open(secretID, source.ID, source.FieldsEnc)
		if err != nil {
			return err
		}
		newVersionID := uuid.New()
		enc, err := s.seal(secretID, newVersionID, fields)
		if err != nil {
			return err
		}
		created, err := s.store.AddVersion(ctx, workspaceID, secretID, newVersionID, locked.CurrentVersion+1, enc, userID)
		if err != nil {
			return err
		}
		if updErr := s.store.Update(ctx, workspaceID, vaultID, secretID, &SecretMetadataUpdate{CurrentVersionID: &created.ID}); updErr != nil {
			return updErr
		}
		sec, err := s.store.Get(ctx, workspaceID, vaultID, secretID)
		if err != nil {
			return err
		}
		return s.record(ctx, &sec, userID, AuditSecretVersionRestored, map[string]any{
			"restoredVersion": source.Number, metaVersion: created.Number,
		})
	})
	if err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, workspaceID, vaultID, secretID)
}

// SetVersionLabel names a version (e.g. "pre-rotation"); a blank label clears
// it. Labels are the one thing about a version that can change.
func (s *SecretService) SetVersionLabel(ctx context.Context, workspaceID, vaultID, secretID, versionID, userID uuid.UUID, label string) (SecretVersionView, error) {
	secret, err := s.Get(ctx, workspaceID, vaultID, secretID)
	if err != nil {
		return SecretVersionView{}, err
	}
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > SecretVersionLabelMaxLen || hasControl(label) {
		return SecretVersionView{}, invalidField("versionLabel", "must be at most %d characters on one line", SecretVersionLabelMaxLen)
	}
	var stored *string
	if label != "" {
		stored = &label
	}
	var view SecretVersionView
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if labelErr := s.store.SetVersionLabel(ctx, workspaceID, vaultID, secretID, versionID, stored); labelErr != nil {
			return labelErr
		}
		var getErr error
		if view, _, getErr = s.GetVersion(ctx, workspaceID, vaultID, secretID, versionID, userID, false); getErr != nil {
			return getErr
		}
		return s.record(ctx, &secret, userID, AuditSecretVersionLabeled, map[string]any{
			metaVersion: view.Number, "versionLabel": label,
		})
	})
	return view, err
}
