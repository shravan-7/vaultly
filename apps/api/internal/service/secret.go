package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Secret errors.
var (
	// ErrSecretNotFound: no secret with this id in the vault (and workspace).
	ErrSecretNotFound = errors.New("secret not found")
	// ErrInvalidSecret wraps every SecretValidationError.
	ErrInvalidSecret = errors.New("invalid secret")
	// ErrSecretDecrypt: a stored value failed to decrypt (tampered, or the
	// master key changed). Never expected in normal operation.
	ErrSecretDecrypt = errors.New("secret could not be decrypted")
)

// SecretValidationError names the offending field. It matches
// ErrInvalidSecret under errors.Is.
type SecretValidationError struct {
	Field   string
	Message string
}

func (e *SecretValidationError) Error() string { return e.Field + ": " + e.Message }

// Is reports ErrInvalidSecret, so callers can match the category.
func (e *SecretValidationError) Is(target error) bool { return target == ErrInvalidSecret }

// invalidField is a field-level validation error, for secret and share-link
// input alike (both map to 400 validation_error with the field named).
func invalidField(field, format string, args ...any) error {
	return &SecretValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// Secret types, environment tags and statuses (the database enums).
const (
	SecretTypePassword     = "password"
	SecretTypeAPIKey       = "api_key"
	SecretTypeEnvFile      = "env_file"
	SecretTypeSSHKey       = "ssh_key"
	SecretTypeDBCredential = "db_credential"

	EnvProduction  = "production"
	EnvStaging     = "staging"
	EnvDevelopment = "development"
	EnvOther       = "other"

	SecretStatusActive  = "active"
	SecretStatusExpired = "expired"
	SecretStatusTrashed = "trashed"
)

// Secret metadata limits, mirrored by the table's CHECK constraints.
const (
	SecretLabelMaxLen       = 128
	SecretDescriptionMaxLen = 1000
	SecretMaxTags           = 20
	// SecretFieldMaxBytes bounds one value field: room for a large .env file
	// or a 16k-bit key, not for arbitrary blobs.
	SecretFieldMaxBytes = 64 << 10
)

// secretSchema is the shape of one secret type's encrypted fields
// (DATABASE_SCHEMA §4.10): every field it may carry, and those that must be
// non-empty.
type secretSchema struct {
	fields   []string
	required []string
}

// Field names shared by several secret types.
const (
	fieldUsername    = "username"
	fieldPassword    = "password"
	fieldNotes       = "notes"
	fieldHost        = "host"
	fieldEnvironment = "environment"
)

var secretSchemas = map[string]secretSchema{
	SecretTypePassword:     {fields: []string{fieldUsername, fieldPassword, "url", fieldNotes}, required: []string{fieldPassword}},
	SecretTypeAPIKey:       {fields: []string{"service", "key", fieldEnvironment, fieldNotes}, required: []string{"key"}},
	SecretTypeEnvFile:      {fields: []string{fieldEnvironment, "content"}, required: []string{"content"}},
	SecretTypeSSHKey:       {fields: []string{"privateKey", "publicKey", "passphrase", fieldHost, fieldUsername}, required: []string{"privateKey"}},
	SecretTypeDBCredential: {fields: []string{fieldHost, "port", "database", fieldUsername, fieldPassword, "sslMode", fieldNotes}, required: []string{fieldHost, fieldPassword}},
}

var environmentTags = []string{EnvProduction, EnvStaging, EnvDevelopment, EnvOther}

// Secret is a secret's metadata. Its values are never part of it: they are
// decrypted on explicit reveal only (SecretService.Reveal).
type Secret struct {
	ID             uuid.UUID
	VaultID        uuid.UUID
	WorkspaceID    uuid.UUID
	Type           string
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag string
	Status         string
	ExpiresAt      *time.Time
	CurrentVersion int
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SecretFields are a secret's decrypted values, keyed by field name.
type SecretFields map[string]string

// SecretVersion is one version row. Its values never change; only its label
// does. FieldsEnc is the sealed blob (empty in history listings, which never
// read ciphertext). CreatedByEmail is filled by history reads.
type SecretVersion struct {
	ID             uuid.UUID
	SecretID       uuid.UUID
	Number         int
	Label          *string
	FieldsEnc      string
	CreatedBy      uuid.UUID
	CreatedByEmail string
	CreatedAt      time.Time
}

// SecretFilter narrows a vault's secret listing. Empty fields don't filter;
// an empty Status means "not trashed".
type SecretFilter struct {
	Type           string
	EnvironmentTag string
	Status         string
	Tags           []string
	Search         string
}

// SecretPage is one page of a listing plus the filtered total.
type SecretPage struct {
	Secrets []Secret
	Total   int
}

// NewSecretRecord is everything the store writes when a secret is created:
// the secret row and its first version, with ids chosen by the service so the
// ciphertext can be bound to the secret id before the insert.
type NewSecretRecord struct {
	ID             uuid.UUID
	VaultID        uuid.UUID
	WorkspaceID    uuid.UUID
	Type           string
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag string
	ExpiresAt      *time.Time
	CreatedBy      uuid.UUID
	VersionID      uuid.UUID
	FieldsEnc      string
}

// LockedSecret is a live secret's row locked for an edit, with its current
// version.
type LockedSecret struct {
	Type             string
	CurrentVersionID uuid.UUID
	CurrentVersion   int
	CurrentFieldsEnc string
}

// SecretMetadataUpdate is a partial metadata update; nil fields are unchanged.
// SetExpiresAt replaces expires_at with ExpiresAt (nil clears it).
type SecretMetadataUpdate struct {
	Label            *string
	Description      *string
	Tags             []string // nil = unchanged
	EnvironmentTag   *string
	CurrentVersionID *uuid.UUID
	SetExpiresAt     bool
	ExpiresAt        *time.Time
}

// SecretStore is the persistence port for secrets and their versions. Every
// method is scoped by workspace and vault.
type SecretStore interface {
	// Create writes the secret and its first version together.
	Create(ctx context.Context, rec *NewSecretRecord) (Secret, error)
	List(ctx context.Context, workspaceID, vaultID uuid.UUID, f *SecretFilter, limit, offset int) (SecretPage, error)
	// Get returns a secret (trashed included), or ErrSecretNotFound.
	Get(ctx context.Context, workspaceID, vaultID, id uuid.UUID) (Secret, error)
	// CurrentVersion returns the secret's current version, or ErrSecretNotFound.
	CurrentVersion(ctx context.Context, workspaceID, vaultID, id uuid.UUID) (SecretVersion, error)
	// LockForUpdate locks a live secret for the rest of the transaction, or
	// ErrSecretNotFound (also when trashed).
	LockForUpdate(ctx context.Context, workspaceID, vaultID, id uuid.UUID) (LockedSecret, error)
	// AddVersion appends a version.
	AddVersion(ctx context.Context, workspaceID, secretID, versionID uuid.UUID, number int, fieldsEnc string, createdBy uuid.UUID) (SecretVersion, error)
	// Update applies a metadata update to a live secret, or ErrSecretNotFound.
	Update(ctx context.Context, workspaceID, vaultID, id uuid.UUID, u *SecretMetadataUpdate) error
	// Trash moves a live secret to the trash, or ErrSecretNotFound.
	// Trash moves a secret to the trash and revokes its share links,
	// returning how many it revoked.
	Trash(ctx context.Context, workspaceID, vaultID, id uuid.UUID) (int, error)
	// Restore takes a trashed secret out of the trash, or ErrSecretNotFound.
	Restore(ctx context.Context, workspaceID, vaultID, id uuid.UUID) error
	// ListVersions returns a secret's versions newest first, without
	// ciphertext.
	ListVersions(ctx context.Context, workspaceID, vaultID, secretID uuid.UUID) ([]SecretVersion, error)
	// GetVersion returns one version with its ciphertext, or
	// ErrSecretVersionNotFound.
	GetVersion(ctx context.Context, workspaceID, vaultID, secretID, versionID uuid.UUID) (SecretVersion, error)
	// SetVersionLabel sets (or, with nil, clears) a version's label, or
	// ErrSecretVersionNotFound.
	SetVersionLabel(ctx context.Context, workspaceID, vaultID, secretID, versionID uuid.UUID, label *string) error
	// Tags returns the workspace's tags in use (untrashed secrets in live
	// vaults), most used first.
	Tags(ctx context.Context, workspaceID uuid.UUID) ([]TagCount, error)
}

// TagCount is a tag and how many secrets carry it.
type TagCount struct {
	Tag   string
	Count int
}

// SecretCipher seals and opens secret values. *crypto.Cipher satisfies it.
type SecretCipher interface {
	Seal(plaintext, associatedData []byte) (string, error)
	Open(encoded string, associatedData []byte) ([]byte, error)
}

// VaultLookup confirms a vault is live in a workspace. VaultStore satisfies it.
type VaultLookup interface {
	Get(ctx context.Context, workspaceID, id uuid.UUID) (Vault, error)
}

// SecretService owns secrets: validation, encryption on save, decryption on
// explicit reveal, and version creation (ADR-032).
type SecretService struct {
	audit  AuditRecorder
	store  SecretStore
	vaults VaultLookup
	cipher SecretCipher
	tx     Transactor
	now    func() time.Time
	// acceptLegacy lets blobs sealed with the secret-only binding open
	// (ADR-038). Off unless ALLOW_LEGACY_SECRET_BINDING is set.
	acceptLegacy bool
}

// AcceptLegacyBinding lets blobs sealed before ADR-038 (bound to the secret
// only) open. Off by default: once `make reseal-secrets` has run there are
// none, and accepting them would let someone with database write access
// paste an old blob from a backup into any version of its secret.
func (s *SecretService) AcceptLegacyBinding(accept bool) { s.acceptLegacy = accept }

// NewSecretService returns a SecretService.
// Every change, and every decryption, is recorded through audit (ADR-035).
func NewSecretService(store SecretStore, vaults VaultLookup, cipher SecretCipher, tx Transactor, audit AuditRecorder) *SecretService {
	return &SecretService{store: store, vaults: vaults, cipher: cipher, tx: tx, audit: audit, now: time.Now}
}

// record appends a secret event. Called inside the change's transaction, or
// (for reveals) before any value is returned: a secret is never opened
// without its record.
func (s *SecretService) record(ctx context.Context, sec *Secret, userID uuid.UUID, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["vaultId"] = sec.VaultID.String()
	return s.audit.Record(ctx, &AuditEvent{
		WorkspaceID: sec.WorkspaceID, ActorID: actor(userID), Action: action,
		ResourceType: ResourceSecret, ResourceID: actor(sec.ID), ResourceLabel: sec.Label, Metadata: meta,
	})
}

// SecretInput is a new secret.
type SecretInput struct {
	Type           string
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag string
	ExpiresAt      *time.Time
	Fields         SecretFields
}

// SecretUpdate is a partial edit. Nil fields are unchanged; SetExpiresAt
// with a nil ExpiresAt clears the expiry. Fields, when given, replace the
// values and create a new version if they differ from the current one.
type SecretUpdate struct {
	Label          *string
	Description    *string
	Tags           []string
	TagsSet        bool
	EnvironmentTag *string
	SetExpiresAt   bool
	ExpiresAt      *time.Time
	Fields         SecretFields
}

// sealedV2Prefix marks a blob sealed with the version-bound associated data
// (secretAAD). Blobs without it are legacy: bound to the secret only
// (legacySecretAAD) and rewritten by `make reseal-secrets` (ADR-038).
const sealedV2Prefix = "v2:"

// secretAAD binds a ciphertext to its secret and version: GCM rejects it
// anywhere else, including another version of the same secret.
func secretAAD(secretID, versionID uuid.UUID) []byte {
	return []byte("vaultly/secret/v2:" + secretID.String() + ":" + versionID.String())
}

// legacySecretAAD is the pre-ADR-038 binding, to the secret only. Read-only.
func legacySecretAAD(secretID uuid.UUID) []byte {
	return []byte("vaultly/secret/v1:" + secretID.String())
}

// Create validates, encrypts and stores a new secret as version 1.
func (s *SecretService) Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *SecretInput) (Secret, error) {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return Secret{}, err
	}
	schema, ok := secretSchemas[in.Type]
	if !ok {
		return Secret{}, invalidField("type", "must be one of: password, api_key, env_file, ssh_key, db_credential")
	}
	label, err := normalizeSecretLabel(in.Label)
	if err != nil {
		return Secret{}, err
	}
	description, err := normalizeSecretDescription(in.Description)
	if err != nil {
		return Secret{}, err
	}
	tags, err := NormalizeTags(in.Tags)
	if err != nil {
		return Secret{}, err
	}
	env := in.EnvironmentTag
	if env == "" {
		env = EnvOther
	}
	if envErr := checkEnvironmentTag(env); envErr != nil {
		return Secret{}, envErr
	}
	if expiryErr := s.checkExpiry(in.ExpiresAt); expiryErr != nil {
		return Secret{}, expiryErr
	}
	fields, err := normalizeFields(schema, in.Fields)
	if err != nil {
		return Secret{}, err
	}

	rec := &NewSecretRecord{
		ID: uuid.New(), VaultID: vaultID, WorkspaceID: workspaceID, Type: in.Type,
		Label: label, Description: description, Tags: tags, EnvironmentTag: env,
		ExpiresAt: in.ExpiresAt, CreatedBy: userID, VersionID: uuid.New(),
	}
	if rec.FieldsEnc, err = s.seal(rec.ID, rec.VersionID, fields); err != nil {
		return Secret{}, err
	}
	var created Secret
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var createErr error
		if created, createErr = s.store.Create(ctx, rec); createErr != nil {
			return createErr
		}
		return s.record(ctx, &created, userID, AuditSecretCreated, map[string]any{
			"type": created.Type, metaVersion: created.CurrentVersion,
		})
	})
	return created, err
}

// List returns one page of a vault's secrets: metadata only.
func (s *SecretService) List(ctx context.Context, workspaceID, vaultID uuid.UUID, filter *SecretFilter, limit, offset int) (SecretPage, error) {
	f := *filter
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return SecretPage{}, err
	}
	if f.Type != "" {
		if _, ok := secretSchemas[f.Type]; !ok {
			return SecretPage{}, invalidField("type", "unknown secret type")
		}
	}
	if f.EnvironmentTag != "" && !slices.Contains(environmentTags, f.EnvironmentTag) {
		return SecretPage{}, invalidField("environmentTag", "unknown environment tag")
	}
	if f.Status != "" && !slices.Contains([]string{SecretStatusActive, SecretStatusExpired, SecretStatusTrashed}, f.Status) {
		return SecretPage{}, invalidField("status", "must be one of: active, expired, trashed")
	}
	tags, err := NormalizeTags(f.Tags)
	if err != nil {
		return SecretPage{}, err
	}
	f.Tags = tags
	f.Search = strings.TrimSpace(f.Search)
	return s.store.List(ctx, workspaceID, vaultID, &f, limit, offset)
}

// Get returns a secret's metadata.
func (s *SecretService) Get(ctx context.Context, workspaceID, vaultID, id uuid.UUID) (Secret, error) {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, workspaceID, vaultID, id)
}

// Reveal returns a secret's metadata and its decrypted current values. This
// is the only path that decrypts (SECURITY.md §2.4).
func (s *SecretService) Reveal(ctx context.Context, workspaceID, vaultID, id, userID uuid.UUID) (Secret, SecretFields, error) {
	secret, err := s.Get(ctx, workspaceID, vaultID, id)
	if err != nil {
		return Secret{}, nil, err
	}
	version, err := s.store.CurrentVersion(ctx, workspaceID, vaultID, id)
	if err != nil {
		return Secret{}, nil, err
	}
	fields, err := s.open(id, version.ID, version.FieldsEnc)
	if err != nil {
		return Secret{}, nil, err
	}
	if err := s.record(ctx, &secret, userID, AuditSecretViewed, map[string]any{metaVersion: version.Number}); err != nil {
		return Secret{}, nil, err
	}
	return secret, fields, nil
}

// Update edits metadata and, when Fields are given and differ from the
// current values, appends a new version. The secret row is locked for the
// whole edit, so concurrent edits get consecutive version numbers.
func (s *SecretService) Update(ctx context.Context, workspaceID, vaultID, id, userID uuid.UUID, in *SecretUpdate) (Secret, error) {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return Secret{}, err
	}
	u, err := s.metadataUpdate(in)
	if err != nil {
		return Secret{}, err
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		locked, lockErr := s.store.LockForUpdate(ctx, workspaceID, vaultID, id)
		if lockErr != nil {
			return lockErr
		}
		before, getErr := s.store.Get(ctx, workspaceID, vaultID, id)
		if getErr != nil {
			return getErr
		}
		if in.Fields != nil {
			versionID, versionErr := s.versionIfChanged(ctx, workspaceID, id, userID, &locked, in.Fields)
			if versionErr != nil {
				return versionErr
			}
			u.CurrentVersionID = versionID
		}
		if updErr := s.store.Update(ctx, workspaceID, vaultID, id, u); updErr != nil {
			return updErr
		}
		after, getErr := s.store.Get(ctx, workspaceID, vaultID, id)
		if getErr != nil {
			return getErr
		}
		return s.record(ctx, &after, userID, AuditSecretUpdated, secretChanges(&before, &after))
	})
	if err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, workspaceID, vaultID, id)
}

// versionIfChanged appends a version when fields differ from the locked
// secret's current values, returning its id (nil when unchanged).
func (s *SecretService) versionIfChanged(ctx context.Context, workspaceID, id, userID uuid.UUID, locked *LockedSecret, fields SecretFields) (*uuid.UUID, error) {
	next, err := normalizeFields(secretSchemas[locked.Type], fields)
	if err != nil {
		return nil, err
	}
	current, err := s.open(id, locked.CurrentVersionID, locked.CurrentFieldsEnc)
	if err != nil {
		return nil, err
	}
	if maps.Equal(current, next) {
		return nil, nil //nolint:nilnil // "no new version" is not an error
	}
	versionID := uuid.New()
	enc, err := s.seal(id, versionID, next)
	if err != nil {
		return nil, err
	}
	v, err := s.store.AddVersion(ctx, workspaceID, id, versionID, locked.CurrentVersion+1, enc, userID)
	if err != nil {
		return nil, err
	}
	return &v.ID, nil
}

// secretChanges describes an edit for the audit record: which metadata
// changed and whether the values (a new version) did. Never the values.
func secretChanges(before, after *Secret) map[string]any {
	changed := []string{}
	if before.Label != after.Label {
		changed = append(changed, "label")
	}
	if before.Description != after.Description {
		changed = append(changed, "description")
	}
	if !slices.Equal(before.Tags, after.Tags) {
		changed = append(changed, "tags")
	}
	if before.EnvironmentTag != after.EnvironmentTag {
		changed = append(changed, "environmentTag")
	}
	if (before.ExpiresAt == nil) != (after.ExpiresAt == nil) ||
		(before.ExpiresAt != nil && !before.ExpiresAt.Equal(*after.ExpiresAt)) {
		changed = append(changed, "expiresAt")
	}
	meta := map[string]any{"changed": changed, metaVersion: after.CurrentVersion}
	if after.CurrentVersion != before.CurrentVersion {
		meta["valuesChanged"] = true
		meta["previousVersion"] = before.CurrentVersion
	}
	return meta
}

// Trash soft-deletes a secret and revokes its share links: restoring it
// later doesn't bring them back (ADR-036).
func (s *SecretService) Trash(ctx context.Context, workspaceID, vaultID, id, userID uuid.UUID) error {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		sec, err := s.store.Get(ctx, workspaceID, vaultID, id)
		if err != nil {
			return err
		}
		revoked, err := s.store.Trash(ctx, workspaceID, vaultID, id)
		if err != nil {
			return err
		}
		var meta map[string]any
		if revoked > 0 {
			meta = map[string]any{"revokedShareLinks": revoked}
		}
		return s.record(ctx, &sec, userID, AuditSecretDeleted, meta)
	})
}

// Restore takes a secret out of the trash.
func (s *SecretService) Restore(ctx context.Context, workspaceID, vaultID, id, userID uuid.UUID) (Secret, error) {
	if _, err := s.vaults.Get(ctx, workspaceID, vaultID); err != nil {
		return Secret{}, err
	}
	var sec Secret
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Restore(ctx, workspaceID, vaultID, id); err != nil {
			return err
		}
		var err error
		if sec, err = s.store.Get(ctx, workspaceID, vaultID, id); err != nil {
			return err
		}
		return s.record(ctx, &sec, userID, AuditSecretRestored, map[string]any{"status": sec.Status})
	})
	return sec, err
}

func (s *SecretService) metadataUpdate(in *SecretUpdate) (*SecretMetadataUpdate, error) {
	u := &SecretMetadataUpdate{SetExpiresAt: in.SetExpiresAt, ExpiresAt: in.ExpiresAt}
	if in.Label != nil {
		label, err := normalizeSecretLabel(*in.Label)
		if err != nil {
			return nil, err
		}
		u.Label = &label
	}
	if in.Description != nil {
		description, err := normalizeSecretDescription(*in.Description)
		if err != nil {
			return nil, err
		}
		u.Description = &description
	}
	if in.TagsSet {
		tags, err := NormalizeTags(in.Tags)
		if err != nil {
			return nil, err
		}
		u.Tags = tags
	}
	if in.EnvironmentTag != nil {
		if err := checkEnvironmentTag(*in.EnvironmentTag); err != nil {
			return nil, err
		}
		u.EnvironmentTag = in.EnvironmentTag
	}
	if in.SetExpiresAt {
		if err := s.checkExpiry(in.ExpiresAt); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (s *SecretService) checkExpiry(at *time.Time) error {
	if at != nil && !at.After(s.now()) {
		return invalidField("expiresAt", "must be in the future")
	}
	return nil
}

func (s *SecretService) seal(secretID, versionID uuid.UUID, fields SecretFields) (string, error) {
	return sealSecretFields(s.cipher, secretID, versionID, fields)
}

func (s *SecretService) open(secretID, versionID uuid.UUID, enc string) (SecretFields, error) {
	return openSecretFields(s.cipher, secretID, versionID, enc, s.acceptLegacy)
}

// sealSecretFields seals a version's values, bound to its secret and version.
func sealSecretFields(c SecretCipher, secretID, versionID uuid.UUID, fields SecretFields) (string, error) {
	plaintext, err := json.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("encode secret fields: %w", err)
	}
	enc, err := c.Seal(plaintext, secretAAD(secretID, versionID))
	if err != nil {
		return "", fmt.Errorf("encrypt secret: %w", err)
	}
	return sealedV2Prefix + enc, nil
}

// openSecretFields decrypts a version's blob, bound to its secret and
// version. A legacy blob (no prefix, bound to the secret only) opens only
// when acceptLegacy is set; otherwise it fails closed like any blob that
// doesn't belong where it was found. Shared by the secret, share-link and
// reseal services.
func openSecretFields(c SecretCipher, secretID, versionID uuid.UUID, enc string, acceptLegacy bool) (SecretFields, error) {
	aad := secretAAD(secretID, versionID)
	if body, ok := strings.CutPrefix(enc, sealedV2Prefix); ok {
		enc = body
	} else {
		if !acceptLegacy {
			return nil, fmt.Errorf("%w: secret %s: legacy binding not accepted (run make reseal-secrets)", ErrSecretDecrypt, secretID)
		}
		aad = legacySecretAAD(secretID)
	}
	plaintext, err := c.Open(enc, aad)
	if err != nil {
		return nil, fmt.Errorf("%w: secret %s", ErrSecretDecrypt, secretID)
	}
	var fields SecretFields
	if err := json.Unmarshal(plaintext, &fields); err != nil {
		return nil, fmt.Errorf("%w: secret %s: malformed payload", ErrSecretDecrypt, secretID)
	}
	return fields, nil
}

// normalizeFields checks values against the type's schema and returns the
// full field set (absent optional fields as ""), so every version of a type
// has the same shape.
func normalizeFields(schema secretSchema, in SecretFields) (SecretFields, error) {
	if in == nil {
		return nil, invalidField("fields", "are required")
	}
	for name := range in {
		if !slices.Contains(schema.fields, name) {
			return nil, invalidField("fields."+name, "is not a field of this secret type")
		}
	}
	out := make(SecretFields, len(schema.fields))
	for _, name := range schema.fields {
		v := in[name]
		if len(v) > SecretFieldMaxBytes {
			return nil, invalidField("fields."+name, "must be at most %d bytes", SecretFieldMaxBytes)
		}
		if !utf8.ValidString(v) {
			return nil, invalidField("fields."+name, "must be valid UTF-8")
		}
		out[name] = v
	}
	for _, name := range schema.required {
		if strings.TrimSpace(out[name]) == "" {
			return nil, invalidField("fields."+name, "is required")
		}
	}
	return out, nil
}

func normalizeSecretLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" || utf8.RuneCountInString(label) > SecretLabelMaxLen || hasControl(label) {
		return "", invalidField("label", "must be 1 to %d characters on one line", SecretLabelMaxLen)
	}
	return label, nil
}

func normalizeSecretDescription(description string) (string, error) {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > SecretDescriptionMaxLen {
		return "", invalidField("description", "must be at most %d characters", SecretDescriptionMaxLen)
	}
	return description, nil
}

var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

// NormalizeTags trims and lowercases tags, drops duplicates (keeping first
// occurrence order) and checks each against the tag pattern: a letter or
// digit, then up to 31 of letters, digits, '.', '_' and '-'.
func NormalizeTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if !tagPattern.MatchString(t) {
			return nil, invalidField("tags", "%q is not a valid tag: use up to 32 letters, digits, '.', '_' or '-'", t)
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if len(out) > SecretMaxTags {
		return nil, invalidField("tags", "at most %d tags", SecretMaxTags)
	}
	return out, nil
}

// Tags lists the workspace's tags for autocomplete.
func (s *SecretService) Tags(ctx context.Context, workspaceID uuid.UUID) ([]TagCount, error) {
	return s.store.Tags(ctx, workspaceID)
}

func checkEnvironmentTag(tag string) error {
	if !slices.Contains(environmentTags, tag) {
		return invalidField("environmentTag", "must be one of: %s", strings.Join(environmentTags, ", "))
	}
	return nil
}
