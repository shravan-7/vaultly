package service

import (
	"context"
	"errors"
	"slices"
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
func (s *SecretService) ListVersions(ctx context.Context, ref SecretRef, filter *SecretVersionFilter) ([]SecretVersionView, error) {
	if _, err := requirePermission(ctx, ref.WorkspaceID, PermView); err != nil {
		return nil, err
	}
	secret, err := s.Get(ctx, ref)
	if err != nil {
		return nil, err
	}
	f := *filter
	f.Q = strings.TrimSpace(f.Q)
	if utf8.RuneCountInString(f.Q) > SecretVersionLabelMaxLen {
		return nil, invalidField("q", "must be at most %d characters", SecretVersionLabelMaxLen)
	}
	versions, err := s.store.ListVersions(ctx, ref, &f)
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
func (s *SecretService) GetVersion(ctx context.Context, ref SecretRef, versionID, userID uuid.UUID, reveal bool) (SecretVersionView, SecretFields, error) {
	// A version's metadata is for every member; its values only for roles
	// that may reveal (a viewer sees values masked, PRD §3.1).
	perm := PermView
	if reveal {
		perm = PermRevealSecrets
	}
	if _, err := requirePermission(ctx, ref.WorkspaceID, perm); err != nil {
		return SecretVersionView{}, nil, err
	}
	secret, err := s.Get(ctx, ref)
	if err != nil {
		return SecretVersionView{}, nil, err
	}
	v, err := s.store.GetVersion(ctx, ref, versionID)
	if err != nil {
		return SecretVersionView{}, nil, err
	}
	view := SecretVersionView{SecretVersion: v, IsCurrent: v.Number == secret.CurrentVersion}
	view.FieldsEnc = ""
	if !reveal {
		return view, nil, nil
	}
	fields, err := s.open(ref.SecretID, v.ID, v.FieldsEnc)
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
func (s *SecretService) RestoreVersion(ctx context.Context, ref SecretRef, versionID, userID uuid.UUID) (Secret, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermEditSecrets); err != nil {
		return Secret{}, err
	}
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		locked, err := s.store.LockForUpdate(ctx, ref)
		if err != nil {
			return err
		}
		source, err := s.store.GetVersion(ctx, ref, versionID)
		if err != nil {
			return err
		}
		if source.Number == locked.CurrentVersion {
			return ErrVersionAlreadyCurrent
		}
		fields, err := s.open(ref.SecretID, source.ID, source.FieldsEnc)
		if err != nil {
			return err
		}
		newVersionID := uuid.New()
		enc, err := s.seal(ref.SecretID, newVersionID, fields)
		if err != nil {
			return err
		}
		since, _, err := s.valueAges(ctx, ref, locked.Type, fields)
		if err != nil {
			return err
		}
		created, err := s.store.AddVersion(ctx, &NewVersionRecord{
			ID: newVersionID, SecretID: ref.SecretID, WorkspaceID: ref.WorkspaceID,
			Number: locked.CurrentVersion + 1, FieldsEnc: enc, CreatedBy: userID,
			RestoredFrom: &source.ID, ValuesSince: since,
		})
		if err != nil {
			return err
		}
		if updErr := s.store.Update(ctx, ref, &SecretMetadataUpdate{CurrentVersionID: &created.ID}); updErr != nil {
			return updErr
		}
		sec, err := s.store.Get(ctx, ref)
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
	return s.store.Get(ctx, ref)
}

// SetVersionLabel names a version (e.g. "pre-rotation"); a blank label clears
// it. Labels are the one thing about a version that can change.
func (s *SecretService) SetVersionLabel(ctx context.Context, ref SecretRef, versionID, userID uuid.UUID, label string) (SecretVersionView, error) {
	if _, err := requirePermission(ctx, ref.WorkspaceID, PermEditSecrets); err != nil {
		return SecretVersionView{}, err
	}
	secret, err := s.Get(ctx, ref)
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
		if labelErr := s.store.SetVersionLabel(ctx, ref, versionID, stored); labelErr != nil {
			return labelErr
		}
		var getErr error
		if view, _, getErr = s.GetVersion(ctx, ref, versionID, userID, false); getErr != nil {
			return getErr
		}
		return s.record(ctx, &secret, userID, AuditSecretVersionLabeled, map[string]any{
			metaVersion: view.Number, "versionLabel": label,
		})
	})
	return view, err
}

// FieldStatus is how one field differs between two versions.
type FieldStatus string

// Field statuses.
const (
	FieldAdded     FieldStatus = "added"
	FieldRemoved   FieldStatus = "removed"
	FieldChanged   FieldStatus = "changed"
	FieldUnchanged FieldStatus = "unchanged"
)

// FieldDiff is one field's difference. From and To hold the values only when
// the comparison was asked to reveal them (and only for a side that has the
// field).
type FieldDiff struct {
	Name     string
	Status   FieldStatus
	From, To *string
	// Custom marks a field the user named (Slice 9.2); Hidden is whether
	// it's masked, as of the later version that has it. A custom field
	// whose value is the same but is now hidden, or shown, has changed.
	Custom, Hidden bool
}

// VersionComparison is two versions of a secret, field by field.
type VersionComparison struct {
	From, To SecretVersionView
	Fields   []FieldDiff
	Revealed bool
}

// diffNames lists the fields either version holds a value for, in the secret
// type's field order. An empty value is an absent field: a secret keeps every
// field of its type, empty or not, so "added" and "removed" mean it gained or
// lost a value.
func diffNames(secretType SecretType, from, to SecretFields) []string {
	names := slices.Clone(secretSchemas[secretType].fields)
	names = slices.DeleteFunc(names, func(n string) bool { return from[n] == "" && to[n] == "" })
	var extra []string
	for _, m := range []SecretFields{from, to} {
		for n, v := range m {
			if v != "" && !slices.Contains(names, n) && !slices.Contains(extra, n) {
				extra = append(extra, n)
			}
		}
	}
	slices.Sort(extra)
	return append(names, extra...)
}

// diffField is one field's difference; values are copied in only if withValues.
func diffField(name string, from, to SecretFields, withValues bool) FieldDiff {
	fromVal, toVal := from[name], to[name]
	inFrom, inTo := fromVal != "", toVal != ""
	d := FieldDiff{Name: name}
	switch {
	case inFrom && !inTo:
		d.Status = FieldRemoved
	case !inFrom && inTo:
		d.Status = FieldAdded
	case fromVal != toVal:
		d.Status = FieldChanged
	default:
		d.Status = FieldUnchanged
	}
	if withValues {
		if inFrom {
			d.From = &fromVal
		}
		if inTo {
			d.To = &toVal
		}
	}
	return d
}

// diffFields compares two versions' values, field by field: the type's
// own fields, then the custom ones. A version from before custom fields
// has none.
func diffFields(secretType SecretType, from, to SecretFields, withValues bool) ([]FieldDiff, error) {
	fromStd, fromCustom, err := SplitSecretFields(from)
	if err != nil {
		return nil, err
	}
	toStd, toCustom, err := SplitSecretFields(to)
	if err != nil {
		return nil, err
	}
	names := diffNames(secretType, fromStd, toStd)
	out := make([]FieldDiff, len(names), len(names)+len(fromCustom)+len(toCustom))
	for i, n := range names {
		out[i] = diffField(n, fromStd, toStd, withValues)
	}
	return append(out, diffCustom(fromCustom, toCustom, withValues)...), nil
}

// diffCustom compares custom fields by name, in the earlier version's
// order, then the later one's new names.
func diffCustom(from, to []CustomField, withValues bool) []FieldDiff {
	find := func(list []CustomField, name string) (CustomField, bool) {
		i := slices.IndexFunc(list, func(c CustomField) bool { return c.Name == name })
		if i < 0 {
			return CustomField{}, false
		}
		return list[i], true
	}
	var names []string
	for _, list := range [][]CustomField{from, to} {
		for i := range list {
			if !slices.Contains(names, list[i].Name) {
				names = append(names, list[i].Name)
			}
		}
	}
	out := make([]FieldDiff, 0, len(names))
	for _, name := range names {
		f, inFrom := find(from, name)
		t, inTo := find(to, name)
		d := FieldDiff{Name: name, Custom: true, Hidden: t.Hidden, Status: customStatus(&f, &t, inFrom, inTo)}
		if !inTo {
			d.Hidden = f.Hidden
		}
		if withValues && inFrom {
			d.From = &f.Value
		}
		if withValues && inTo {
			d.To = &t.Value
		}
		out = append(out, d)
	}
	return out
}

// customStatus is how one custom field changed; showing or hiding it is a
// change too.
func customStatus(f, t *CustomField, inFrom, inTo bool) FieldStatus {
	switch {
	case inFrom && !inTo:
		return FieldRemoved
	case !inFrom && inTo:
		return FieldAdded
	case f.Value != t.Value || f.Hidden != t.Hidden:
		return FieldChanged
	}
	return FieldUnchanged
}

// CompareVersions compares two versions of a secret, field by field (Slice
// 5.6). It decrypts both on the server, so it needs reveal_secrets even when
// no values come back: which fields changed is itself learned from the
// values. Without reveal the result names fields and statuses only. Each
// comparison is audited once, as secret.versions_compared.
func (s *SecretService) CompareVersions(ctx context.Context, ref SecretRef, fromID, toID, userID uuid.UUID, reveal bool) (VersionComparison, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermRevealSecrets); err != nil {
		return VersionComparison{}, err
	}
	secret, err := s.Get(ctx, ref)
	if err != nil {
		return VersionComparison{}, err
	}
	from, fromFields, err := s.openVersion(ctx, ref, fromID)
	if err != nil {
		return VersionComparison{}, err
	}
	to, toFields, err := s.openVersion(ctx, ref, toID)
	if err != nil {
		return VersionComparison{}, err
	}
	diffs, err := diffFields(secret.Type, fromFields, toFields, reveal)
	if err != nil {
		return VersionComparison{}, err
	}
	cmp := VersionComparison{
		From:     SecretVersionView{SecretVersion: from, IsCurrent: from.Number == secret.CurrentVersion},
		To:       SecretVersionView{SecretVersion: to, IsCurrent: to.Number == secret.CurrentVersion},
		Fields:   diffs,
		Revealed: reveal,
	}
	cmp.From.FieldsEnc, cmp.To.FieldsEnc = "", ""
	err = s.record(ctx, &secret, userID, AuditSecretVersionsCompared, map[string]any{
		"fromVersion": from.Number, "toVersion": to.Number, "revealed": reveal,
	})
	return cmp, err
}

// openVersion loads one of the secret's versions and decrypts it.
func (s *SecretService) openVersion(ctx context.Context, ref SecretRef, id uuid.UUID) (SecretVersion, SecretFields, error) {
	v, err := s.store.GetVersion(ctx, ref, id)
	if err != nil {
		return SecretVersion{}, nil, err
	}
	fields, err := s.open(ref.SecretID, v.ID, v.FieldsEnc)
	return v, fields, err
}

// RestoreChange is a field a restore would change.
type RestoreChange struct {
	Name   string
	Status FieldStatus
	Custom bool
}

// RestorePreview is what restoring a version would change against the
// current one: field names only, never values.
type RestorePreview struct {
	Source, Current SecretVersionView
	Changes         []RestoreChange
}

// PreviewRestore lists the fields a restore of versionID would change
// against the current version. It needs edit_secrets, like restore itself,
// and decrypts both versions on the server but returns names only.
func (s *SecretService) PreviewRestore(ctx context.Context, ref SecretRef, versionID uuid.UUID) (RestorePreview, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermEditSecrets); err != nil {
		return RestorePreview{}, err
	}
	secret, err := s.Get(ctx, ref)
	if err != nil {
		return RestorePreview{}, err
	}
	if secret.Status == SecretStatusTrashed {
		return RestorePreview{}, ErrSecretNotFound
	}
	current, err := s.store.CurrentVersion(ctx, ref)
	if err != nil {
		return RestorePreview{}, err
	}
	source, sourceFields, err := s.openVersion(ctx, ref, versionID)
	if err != nil {
		return RestorePreview{}, err
	}
	if source.ID == current.ID {
		return RestorePreview{}, ErrVersionAlreadyCurrent
	}
	currentFields, err := s.open(ref.SecretID, current.ID, current.FieldsEnc)
	if err != nil {
		return RestorePreview{}, err
	}
	preview := RestorePreview{
		Source:  SecretVersionView{SecretVersion: source},
		Current: SecretVersionView{SecretVersion: current, IsCurrent: true},
		Changes: []RestoreChange{},
	}
	preview.Source.FieldsEnc, preview.Current.FieldsEnc = "", ""
	// Restoring turns the current values into the source's: a field only the
	// source has is added, one only the current has is removed.
	diffs, err := diffFields(secret.Type, currentFields, sourceFields, false)
	if err != nil {
		return RestorePreview{}, err
	}
	for i := range diffs {
		if d := &diffs[i]; d.Status != FieldUnchanged {
			preview.Changes = append(preview.Changes, RestoreChange{Name: d.Name, Status: d.Status, Custom: d.Custom})
		}
	}
	return preview, nil
}
