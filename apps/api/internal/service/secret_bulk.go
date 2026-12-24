package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// SecretBulkMax bounds how many secrets one bulk change takes.
const SecretBulkMax = 100

// SecretBulkAction is what a bulk change does to each secret.
type SecretBulkAction string

// The bulk actions.
const (
	SecretBulkMove    SecretBulkAction = "move"
	SecretBulkCopy    SecretBulkAction = "copy"
	SecretBulkTrash   SecretBulkAction = "trash"
	SecretBulkRestore SecretBulkAction = "restore"
	SecretBulkTag     SecretBulkAction = "tag"
	SecretBulkExtend  SecretBulkAction = "extend"
)

// SecretBulk is one change to several secrets of a vault.
type SecretBulk struct {
	Action    SecretBulkAction
	SecretIDs []uuid.UUID
	// ToVaultID is where to move or copy them. A copy may stay in its vault.
	ToVaultID uuid.UUID
	// AddTags and RemoveTags are for tag, Days (30, 90 or 365) for extend.
	AddTags    []string
	RemoveTags []string
	Days       int
}

// bulkPermissions is what each action needs in the vault the secrets are in.
// Moving one takes it out of the vault, as the trash does; copying one reads
// its values.
var bulkPermissions = map[SecretBulkAction]Permission{
	SecretBulkMove: PermTrashSecrets, SecretBulkCopy: PermRevealSecrets,
	SecretBulkTrash: PermTrashSecrets, SecretBulkRestore: PermTrashSecrets,
	SecretBulkTag: PermEditSecrets, SecretBulkExtend: PermEditSecrets,
}

// secretBulkError names the secret that stopped a bulk change.
type secretBulkError struct {
	label string
	err   *SecretValidationError
}

func (e *secretBulkError) Error() string { return e.label + ": " + e.err.Error() }

// Unwrap gives the same error with the secret's label in its message.
func (e *secretBulkError) Unwrap() error {
	return &SecretValidationError{Field: e.err.Field, Message: fmt.Sprintf("“%s”: %s", e.label, e.err.Message)}
}

// Bulk makes one change to several secrets of a vault: all of them or, when
// one can't be changed, none (ADR-088). Each is checked and recorded as if
// changed by itself. It returns the secrets changed; for a copy, the new ones.
func (s *SecretService) Bulk(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *SecretBulk) ([]uuid.UUID, error) {
	perm, ok := bulkPermissions[in.Action]
	if !ok {
		return nil, errBulkAction()
	}
	if err := openVault(ctx, s.vaults, workspaceID, vaultID, perm); err != nil {
		return nil, err
	}
	// In one order, so two changes to the same secrets don't wait on each other.
	ids := slices.Clone(in.SecretIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	ids = slices.Compact(ids)
	if len(ids) == 0 || len(ids) > SecretBulkMax {
		return nil, invalidField("secretIds", "must name 1 to %d secrets", SecretBulkMax)
	}
	change, err := s.bulkChange(ctx, workspaceID, vaultID, userID, in)
	if err != nil {
		return nil, err
	}
	changed := make([]uuid.UUID, 0, len(ids))
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			ref := SecretRef{WorkspaceID: workspaceID, VaultID: vaultID, SecretID: id}
			result, changeErr := change(ctx, ref)
			var invalid *SecretValidationError
			if errors.As(changeErr, &invalid) {
				if sec, getErr := s.store.Get(ctx, ref); getErr == nil {
					return &secretBulkError{label: sec.Label, err: invalid}
				}
			}
			if changeErr != nil {
				return changeErr
			}
			changed = append(changed, result)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

// secretChange makes a bulk change to one secret and returns the secret it
// leaves: the same one or, for a copy, the new one.
type secretChange func(ctx context.Context, ref SecretRef) (uuid.UUID, error)

// bulkChange checks the rest of the change and returns what it does to one
// secret. The caller may open the vault they're in.
func (s *SecretService) bulkChange(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *SecretBulk) (secretChange, error) {
	same := func(change func(context.Context, SecretRef) error) secretChange {
		return func(ctx context.Context, ref SecretRef) (uuid.UUID, error) { return ref.SecretID, change(ctx, ref) }
	}
	switch in.Action {
	case SecretBulkTrash:
		return same(func(ctx context.Context, ref SecretRef) error { return s.Trash(ctx, ref, userID) }), nil
	case SecretBulkRestore:
		return same(func(ctx context.Context, ref SecretRef) error {
			_, err := s.Restore(ctx, ref, userID)
			return err
		}), nil
	case SecretBulkExtend:
		if !slices.Contains(SecretExtendDays, in.Days) {
			return nil, invalidField("days", "must be one of: 30, 90, 365")
		}
		return same(func(ctx context.Context, ref SecretRef) error {
			_, err := s.Extend(ctx, ref, userID, in.Days)
			return err
		}), nil
	case SecretBulkTag:
		add, remove, err := bulkTags(in)
		if err != nil {
			return nil, err
		}
		return same(func(ctx context.Context, ref SecretRef) error { return s.retag(ctx, ref, userID, add, remove) }), nil
	case SecretBulkMove, SecretBulkCopy:
		return s.bulkPlace(ctx, workspaceID, vaultID, userID, in)
	}
	return nil, errBulkAction()
}

// bulkPlace is a move or a copy: it puts a secret in a vault, so it needs what
// creating one there does.
func (s *SecretService) bulkPlace(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *SecretBulk) (secretChange, error) {
	if in.Action == SecretBulkMove && in.ToVaultID == vaultID {
		return nil, invalidField("toVaultId", "is the vault they're in")
	}
	if err := openVault(ctx, s.vaults, workspaceID, in.ToVaultID, PermEditSecrets); err != nil {
		return nil, err
	}
	return func(ctx context.Context, ref SecretRef) (uuid.UUID, error) {
		if in.Action == SecretBulkCopy {
			return s.copyTo(ctx, ref, userID, in.ToVaultID)
		}
		return ref.SecretID, s.moveTo(ctx, ref, userID, in.ToVaultID)
	}, nil
}

func errBulkAction() error {
	return invalidField("action", "must be one of: move, copy, trash, restore, tag, extend")
}

// bulkTags are the tags to add and to remove, at least one in all.
func bulkTags(in *SecretBulk) (add, remove []string, err error) {
	if add, err = NormalizeTags(in.AddTags); err != nil {
		return nil, nil, err
	}
	if remove, err = NormalizeTags(in.RemoveTags); err != nil {
		return nil, nil, err
	}
	if len(add)+len(remove) == 0 {
		return nil, nil, invalidField("addTags", "name a tag to add or remove")
	}
	return add, remove, nil
}

// moveTo puts a secret in vault to, history and all, and ends its share links:
// they were made for those who could open the vault it leaves.
func (s *SecretService) moveTo(ctx context.Context, ref SecretRef, userID, to uuid.UUID) error {
	// Locked in a statement of its own, so the next one sees every link made
	// until now: making one takes the same lock.
	if _, err := s.store.LockForUpdate(ctx, ref); err != nil {
		return err
	}
	revoked, err := s.store.Move(ctx, ref, to)
	if err != nil {
		return err
	}
	sec, err := s.store.Get(ctx, SecretRef{WorkspaceID: ref.WorkspaceID, VaultID: to, SecretID: ref.SecretID})
	if err != nil {
		return err
	}
	meta := map[string]any{"fromVaultId": ref.VaultID.String()}
	if revoked > 0 {
		meta[metaRevokedLinks] = revoked
	}
	return s.record(ctx, &sec, userID, AuditSecretMoved, meta)
}

// copyTo makes a new secret in vault to with ref's current values and
// metadata. The history stays behind.
func (s *SecretService) copyTo(ctx context.Context, ref SecretRef, userID, to uuid.UUID) (uuid.UUID, error) {
	if _, err := s.store.LockForUpdate(ctx, ref); err != nil {
		return uuid.Nil, err
	}
	sec, err := s.store.Get(ctx, ref)
	if err != nil {
		return uuid.Nil, err
	}
	version, err := s.store.CurrentVersion(ctx, ref)
	if err != nil {
		return uuid.Nil, err
	}
	fields, err := s.open(ref.SecretID, version.ID, version.FieldsEnc)
	if err != nil {
		return uuid.Nil, err
	}
	rec := &NewSecretRecord{
		ID: uuid.New(), VaultID: to, WorkspaceID: ref.WorkspaceID, Type: sec.Type,
		Label: sec.Label, Description: sec.Description, Tags: sec.Tags, EnvironmentTag: sec.EnvironmentTag,
		ExpiresAt: sec.ExpiresAt, CreatedBy: userID, VersionID: uuid.New(),
		OriginID: sec.OriginID, ValuesSince: version.ValuesSince,
		RotateEveryDays: sec.RotateEveryDays, RotatedAt: &sec.RotatedAt,
	}
	if rec.OriginID == nil {
		rec.OriginID = &ref.SecretID
	}
	if rec.ValuesSince == nil {
		rec.ValuesSince = &sec.CreatedAt
	}
	if rec.FieldsEnc, err = s.seal(rec.ID, rec.VersionID, fields); err != nil {
		return uuid.Nil, err
	}
	created, err := s.store.Create(ctx, rec)
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.record(ctx, &sec, userID, AuditSecretCopied, map[string]any{
		"toVaultId": to.String(), "copyId": created.ID.String(), metaVersion: version.Number,
		// Who wrote the value, which outlives the version (ADR-087).
		"valueBy": version.CreatedBy.String(),
	}); err != nil {
		return uuid.Nil, err
	}
	return created.ID, s.record(ctx, &created, userID, AuditSecretCreated, map[string]any{
		metaType: created.Type, metaVersion: created.CurrentVersion, "copiedFrom": ref.SecretID.String(), "originId": rec.OriginID.String(),
	})
}

// retag adds and removes tags, leaving a secret that already fits alone.
func (s *SecretService) retag(ctx context.Context, ref SecretRef, userID uuid.UUID, add, remove []string) error {
	// Locked first, so a tag added meanwhile isn't lost.
	if _, err := s.store.LockForUpdate(ctx, ref); err != nil {
		return err
	}
	sec, err := s.store.Get(ctx, ref)
	if err != nil {
		return err
	}
	tags := slices.DeleteFunc(slices.Clone(sec.Tags), func(t string) bool { return slices.Contains(remove, t) })
	for _, t := range add {
		if !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	if slices.Equal(tags, sec.Tags) {
		return nil
	}
	_, err = s.Update(ctx, ref, userID, &SecretUpdate{Tags: tags, TagsSet: true})
	return err
}

// Find returns a secret wherever it is now, for a link from before it was
// moved. One in a vault the caller can't open isn't found.
func (s *SecretService) Find(ctx context.Context, workspaceID, secretID uuid.UUID) (Secret, error) {
	vaultID, err := s.store.VaultOf(ctx, workspaceID, secretID)
	if err != nil {
		return Secret{}, err
	}
	sec, err := s.Get(ctx, SecretRef{WorkspaceID: workspaceID, VaultID: vaultID, SecretID: secretID})
	if errors.Is(err, ErrVaultAccessDenied) {
		return Secret{}, ErrSecretNotFound
	}
	return sec, err
}
