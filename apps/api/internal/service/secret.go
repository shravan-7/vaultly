package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/crypto"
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
// InvalidFieldError is a validation error naming a field, for callers outside
// the service (a query parameter the handler can't read).
func InvalidFieldError(field, message string) error {
	return invalidField(field, "%s", message)
}

func invalidField(field, format string, args ...any) error {
	return &SecretValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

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
	// secret names the fields that have to change for someone to stop
	// knowing the secret (ADR-087). An SSH key's passphrase opens nothing
	// without the key.
	secret []string
	// plain names the fields that say what a secret is for and open nothing:
	// whoever may reveal it sees them without revealing it (ADR-103).
	plain []string
}

// Field names shared by several secret types.
const (
	fieldUsername    = "username"
	fieldPassword    = "password"
	fieldNotes       = "notes"
	fieldPort        = "port"
	fieldDatabase    = "database"
	fieldSSLMode     = "sslMode"
	fieldPublicKey   = "publicKey"
	fieldService     = "service"
	fieldHost        = "host"
	fieldURL         = "url"
	fieldEnvironment = "environment"
	fieldContent     = "content"
	fieldKey         = "key"
	fieldPrivateKey  = "privateKey"
	// fieldOneTimeKey makes a login's one-time codes. Knowing it opens nothing
	// without the password, so it isn't one of the type's secret fields.
	fieldOneTimeKey = "oneTimeKey"
)

var secretSchemas = map[SecretType]secretSchema{
	SecretTypePassword:     {fields: []string{fieldUsername, fieldPassword, fieldOneTimeKey, fieldURL, fieldNotes}, required: []string{fieldPassword}, secret: []string{fieldPassword}, plain: []string{fieldUsername, fieldURL}},
	SecretTypeAPIKey:       {fields: []string{fieldService, fieldKey, fieldEnvironment, fieldNotes}, required: []string{fieldKey}, secret: []string{fieldKey}, plain: []string{fieldService, fieldEnvironment}},
	SecretTypeEnvFile:      {fields: []string{fieldEnvironment, fieldContent}, required: []string{fieldContent}, secret: []string{fieldContent}, plain: []string{fieldEnvironment}},
	SecretTypeSSHKey:       {fields: []string{fieldPrivateKey, fieldPublicKey, "passphrase", fieldHost, fieldUsername}, required: []string{fieldPrivateKey}, secret: []string{fieldPrivateKey}, plain: []string{fieldPublicKey, fieldHost, fieldUsername}},
	SecretTypeDBCredential: {fields: []string{fieldHost, fieldPort, fieldDatabase, fieldUsername, fieldPassword, fieldSSLMode, fieldNotes}, required: []string{fieldHost, fieldPassword}, secret: []string{fieldPassword}, plain: []string{fieldHost, fieldPort, fieldDatabase, fieldUsername, fieldSSLMode}},
	SecretTypeSecureNote:   {fields: []string{fieldContent}, required: []string{fieldContent}, secret: []string{fieldContent}},
}

// Secret is a secret's metadata. Its values are never part of it: they are
// decrypted on explicit reveal (SecretService.Reveal), or, for what isn't
// secret, by SecretService.Outline.
type Secret struct {
	ID             uuid.UUID
	VaultID        uuid.UUID
	WorkspaceID    uuid.UUID
	Type           SecretType
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag EnvironmentTag
	Status         SecretStatus
	ExpiresAt      *time.Time
	CurrentVersion int
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time // when it was moved to the trash
	// OriginID is the secret a copy was first made from, else nil.
	OriginID *uuid.UUID
	// RotateEveryDays is how often its values should change, else nil;
	// RotatedAt is when one of them was last new (ADR-089).
	RotateEveryDays *int
	RotatedAt       time.Time
	// SearchRank is how well the secret matched the search: 3 label, 2
	// description, 1 tag; 0 when not searching. Listings only.
	SearchRank int
}

// SecretSearchMaxLen bounds a search: trigram matching a very long pattern is
// costly.
const SecretSearchMaxLen = 100

// SecretExpiryWarnWindow is how far ahead a secret counts as expiring soon,
// and when its warning goes out (Slice 5.3).
const SecretExpiryWarnWindow = 7 * 24 * time.Hour

// SecretExpiringDaysMax is the furthest a search for what expires can look.
const SecretExpiringDaysMax = 366

// ExpiringSoon reports whether the secret is active and expires within the
// next SecretExpiryWarnWindow.
func (s *Secret) ExpiringSoon(now time.Time) bool {
	return s.Status == SecretStatusActive && s.ExpiresAt != nil &&
		s.ExpiresAt.After(now) && !s.ExpiresAt.After(now.Add(SecretExpiryWarnWindow))
}

// SecretRotateMaxDays bounds how rarely a secret may be set to change.
const SecretRotateMaxDays = 3650

// RotationDueAt is when its values should have changed by, or nil when it has
// no interval.
func (s *Secret) RotationDueAt() *time.Time {
	if s.RotateEveryDays == nil {
		return nil
	}
	at := s.RotatedAt.Add(time.Duration(*s.RotateEveryDays) * 24 * time.Hour)
	return &at
}

// RotationOverdue reports whether its values are older than they should be.
func (s *Secret) RotationOverdue(now time.Time) bool {
	due := s.RotationDueAt()
	return due != nil && s.Status != SecretStatusTrashed && !due.After(now)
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
	// RestoredFromID and RestoredFromNumber name the version a restore
	// copied; nil for a version made by an edit (Slice 5.6).
	RestoredFromID     *uuid.UUID
	RestoredFromNumber *int
	// ValuesSince is when the oldest of its secret values was first used; nil
	// on a version from before that was kept.
	ValuesSince *time.Time
}

// SecretVersionFilter narrows a version history: labels containing Q, and
// versions created between From and To (either may be nil).
type SecretVersionFilter struct {
	Q        string
	From, To *time.Time
}

// SecretFilter narrows a vault's secret listing. Empty fields don't filter;
// an empty Status means "not trashed".
type SecretFilter struct {
	Type           SecretType
	EnvironmentTag EnvironmentTag
	Status         SecretStatus
	// ExpiringOnly keeps active secrets that expire within
	// SecretExpiryWarnWindow (the "expiring soon" filter, Slice 5.3).
	ExpiringOnly bool
	// ExpiringDays is a search's own window for ExpiringOnly, 1 to
	// SecretExpiringDaysMax; 0 is SecretExpiryWarnWindow.
	ExpiringDays int
	// Types, Environments and Statuses take several values each (ORed within
	// a filter, ANDed across); they add to Type, EnvironmentTag and Status.
	Types        []SecretType
	Environments []EnvironmentTag
	Statuses     []SecretStatus
	Tags         []string
	// TagAny matches secrets carrying at least one of Tags, not all of them.
	TagAny bool
	// VaultIDs and FavoritesOnly narrow a search across vaults: to those
	// vaults, and to what the caller marked as a favorite.
	VaultIDs      []uuid.UUID
	FavoritesOnly bool
	Search        string
	Sort          SecretSort
	// Keyset pages by After (nil: the first page) instead of by offset; the
	// page then carries NextCursor (Slice 5.4).
	Keyset bool
	After  *SecretCursor
}

// SecretSort is the order of a listing. Empty: the best search match first,
// then the last updated.
type SecretSort string

// The sorts a caller may ask for.
const (
	SecretSortUpdated SecretSort = "updated"
	SecretSortName    SecretSort = "name"
	// SecretSortExpiry: the next to expire first, those that never do last.
	SecretSortExpiry SecretSort = "expiry"
)

// ParseSecretSort reads ?sort=.
func ParseSecretSort(raw string) (SecretSort, error) {
	switch s := SecretSort(raw); s {
	case "", SecretSortUpdated, SecretSortName, SecretSortExpiry:
		return s, nil
	default:
		return "", invalidField("sort", "must be updated, name or expiry")
	}
}

// SecretCursor is where the previous page of a listing ended: the sort key
// of its last secret. Rank is the search rank (0 when not searching); Label
// is set when sorting by name, and ExpiresAt when sorting by expiry (nil: it
// never does).
type SecretCursor struct {
	Sort      SecretSort
	Rank      int
	UpdatedAt time.Time
	Label     string
	ExpiresAt *time.Time
	ID        uuid.UUID
}

// Encode renders the cursor as an opaque string.
func (c *SecretCursor) Encode() string {
	key := c.UpdatedAt.UTC().Format(time.RFC3339Nano)
	head := strconv.Itoa(c.Rank)
	switch c.Sort {
	case SecretSortName:
		head, key = string(c.Sort), c.Label
	case SecretSortExpiry:
		head, key = string(c.Sort), ""
		if c.ExpiresAt != nil {
			key = c.ExpiresAt.UTC().Format(time.RFC3339Nano)
		}
	case SecretSortUpdated:
		head = string(c.Sort)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(head + "|" + c.ID.String() + "|" + key))
}

// DecodeSecretCursor reverses Encode; anything else, or a cursor of another
// sort, is ErrInvalidAuditCursor.
func DecodeSecretCursor(raw string, sort SecretSort) (SecretCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return SecretCursor{}, ErrInvalidAuditCursor
	}
	// The label goes last: it may hold a "|" itself.
	parts := strings.SplitN(string(b), "|", 3)
	if len(parts) != 3 {
		return SecretCursor{}, ErrInvalidAuditCursor
	}
	c := SecretCursor{Sort: sort}
	if sort != "" && parts[0] != string(sort) {
		return SecretCursor{}, ErrInvalidAuditCursor
	}
	if sort == "" {
		rank, parseErr := strconv.ParseInt(parts[0], 10, 32)
		if parseErr != nil || rank < 0 || rank > 3 {
			return SecretCursor{}, ErrInvalidAuditCursor
		}
		c.Rank = int(rank)
	}
	if c.ID, err = uuid.Parse(parts[1]); err != nil {
		return SecretCursor{}, ErrInvalidAuditCursor
	}
	if !c.setKey(parts[2]) {
		return SecretCursor{}, ErrInvalidAuditCursor
	}
	return c, nil
}

// setKey reads what Encode wrote for the sort: a label, a time, or nothing
// for a secret that never expires. False: it isn't one.
func (c *SecretCursor) setKey(key string) bool {
	if c.Sort == SecretSortName {
		c.Label = key
		return utf8.ValidString(key) && !strings.ContainsRune(key, 0)
	}
	if c.Sort == SecretSortExpiry && key == "" {
		return true
	}
	at, err := time.Parse(time.RFC3339Nano, key)
	if c.Sort == SecretSortExpiry {
		c.ExpiresAt = &at
	} else {
		c.UpdatedAt = at
	}
	return err == nil
}

// The tag matching modes of a filter.
const (
	tagMatchAll = "all"
	tagMatchAny = "any"
)

// ParseTagMatch reads ?tagMatch=: "any" (at least one tag), "all" or empty
// (every tag).
func ParseTagMatch(raw string) (bool, error) {
	switch raw {
	case "", tagMatchAll:
		return false, nil
	case tagMatchAny:
		return true, nil
	default:
		return false, invalidField("tagMatch", "must be all or any")
	}
}

// SecretPage is one page of a listing plus the filtered total. In keyset
// mode Total is unknown (0) and NextCursor is empty on the last page.
type SecretPage struct {
	Secrets    []Secret
	Total      int
	NextCursor string
}

// SecretSearchResult is a secret found by workspace search, with its vault.
type SecretSearchResult struct {
	Secret    Secret
	VaultName string
}

// SecretSearchPage is one page of workspace search.
type SecretSearchPage struct {
	Results    []SecretSearchResult
	NextCursor string
}

// NewSecretRecord is everything the store writes when a secret is created:
// the secret row and its first version, with ids chosen by the service so the
// ciphertext can be bound to the secret id before the insert.
type NewSecretRecord struct {
	ID             uuid.UUID
	VaultID        uuid.UUID
	WorkspaceID    uuid.UUID
	Type           SecretType
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag EnvironmentTag
	ExpiresAt      *time.Time
	CreatedBy      uuid.UUID
	VersionID      uuid.UUID
	FieldsEnc      string
	// OriginID is the secret a copy was first made from, else nil.
	OriginID *uuid.UUID
	// ValuesSince is as in NewVersionRecord.
	ValuesSince *time.Time
	// RotateEveryDays and RotatedAt are as in Secret; a nil RotatedAt is now.
	RotateEveryDays *int
	RotatedAt       *time.Time
}

// NewVersionRecord is a version to append to a secret.
type NewVersionRecord struct {
	ID          uuid.UUID
	SecretID    uuid.UUID
	WorkspaceID uuid.UUID
	Number      int
	FieldsEnc   string
	CreatedBy   uuid.UUID
	// RestoredFrom is the version a restore copied, else nil.
	RestoredFrom *uuid.UUID
	// ValuesSince is when the oldest of its secret values was first used
	// here; nil when they're all new.
	ValuesSince *time.Time
}

// LockedSecret is a live secret's row locked for an edit, with its current
// version.
type LockedSecret struct {
	Type             SecretType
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
	EnvironmentTag   *EnvironmentTag
	CurrentVersionID *uuid.UUID
	SetExpiresAt     bool
	ExpiresAt        *time.Time
	// SetRotateEvery replaces RotateEveryDays (nil clears it). Rotated says
	// one of the values is new.
	SetRotateEvery  bool
	RotateEveryDays *int
	Rotated         bool
}

// SecretRef locates a secret: its workspace, its vault and its own id.
// Every secret operation is scoped by all three (tenant isolation, ADR-031),
// so they travel together.
type SecretRef struct {
	WorkspaceID uuid.UUID
	VaultID     uuid.UUID
	SecretID    uuid.UUID
}

// SecretStore is the persistence port for secrets and their versions. Every
// method is scoped by workspace and vault.
type SecretStore interface {
	// Create writes the secret and its first version together.
	Create(ctx context.Context, rec *NewSecretRecord) (Secret, error)
	// CreateMany is Create for many, sent together.
	CreateMany(ctx context.Context, recs []*NewSecretRecord) error
	List(ctx context.Context, workspaceID, vaultID uuid.UUID, f *SecretFilter, limit, offset int) (SecretPage, error)
	// Search lists secrets across the vaults viewerID can open, by keyset.
	Search(ctx context.Context, workspaceID, viewerID uuid.UUID, f *SecretFilter, limit int) ([]SecretSearchResult, error)
	// Get returns a secret (trashed included), or ErrSecretNotFound.
	Get(ctx context.Context, ref SecretRef) (Secret, error)
	// GetWithVersion is Get with the current version, from the same moment.
	GetWithVersion(ctx context.Context, ref SecretRef) (Secret, SecretVersion, error)
	// CurrentVersion returns the secret's current version, or ErrSecretNotFound.
	CurrentVersion(ctx context.Context, ref SecretRef) (SecretVersion, error)
	// LockForUpdate locks a live secret for the rest of the transaction, or
	// ErrSecretNotFound (also when trashed).
	LockForUpdate(ctx context.Context, ref SecretRef) (LockedSecret, error)
	// AddVersion appends a version.
	AddVersion(ctx context.Context, rec *NewVersionRecord) (SecretVersion, error)
	// VersionValues returns every version with its ciphertext, oldest first.
	VersionValues(ctx context.Context, ref SecretRef) ([]SecretVersion, error)
	// Update applies a metadata update to a live secret, or ErrSecretNotFound.
	Update(ctx context.Context, ref SecretRef, u *SecretMetadataUpdate) error
	// Trash moves a live secret to the trash and revokes its share links,
	// returning how many it revoked, or ErrSecretNotFound.
	Trash(ctx context.Context, ref SecretRef) (int, error)
	// Move puts a live secret in another vault and revokes its share links,
	// returning how many it revoked, or ErrSecretNotFound. ErrVaultNotFound
	// when the other vault isn't a live one of the workspace.
	Move(ctx context.Context, ref SecretRef, to uuid.UUID) (int, error)
	// VaultOf returns the vault a secret is in, or ErrSecretNotFound.
	VaultOf(ctx context.Context, workspaceID, secretID uuid.UUID) (uuid.UUID, error)
	// Restore takes a trashed secret out of the trash, or ErrSecretNotFound.
	Restore(ctx context.Context, ref SecretRef) error
	// ListVersions returns a secret's versions newest first, without
	// ciphertext.
	ListVersions(ctx context.Context, ref SecretRef, f *SecretVersionFilter) ([]SecretVersion, error)
	// GetVersion returns one version with its ciphertext, or
	// ErrSecretVersionNotFound.
	GetVersion(ctx context.Context, ref SecretRef, versionID uuid.UUID) (SecretVersion, error)
	// SetVersionLabel sets (or, with nil, clears) a version's label, or
	// ErrSecretVersionNotFound.
	SetVersionLabel(ctx context.Context, ref SecretRef, versionID uuid.UUID, label *string) error
	// IDsForHealth returns up to limit live secrets in the vaults viewerID can
	// open, longest unchanged first, and how many there are.
	IDsForHealth(ctx context.Context, workspaceID, viewerID uuid.UUID, limit int) ([]uuid.UUID, int, error)
	// ListForHealth returns those of ids that are still live, with their
	// ciphertext, longest unchanged first. It doesn't check who's asking.
	ListForHealth(ctx context.Context, workspaceID uuid.UUID, ids []uuid.UUID) ([]SealedSecret, error)
	// ListExpiring returns the next secrets to expire in the workspace, in
	// vaults viewerID can open (Slice 5.3).
	ListExpiring(ctx context.Context, workspaceID, viewerID uuid.UUID, limit int) ([]ExpiringSecretSummary, error)
	// Tags returns the workspace's tags in use (untrashed secrets in live
	// vaults), most used first.
	Tags(ctx context.Context, workspaceID, userID uuid.UUID) ([]TagCount, error)
}

// ExpiringSecretSummary is a secret that expires soon, as the dashboard
// lists it.
type ExpiringSecretSummary struct {
	ID        uuid.UUID
	VaultID   uuid.UUID
	VaultName string
	Type      SecretType
	Label     string
	ExpiresAt time.Time
}

// TagCount is a tag and how many secrets carry it.
type TagCount struct {
	Tag   string
	Count int
}

// SecretCipher seals and opens secret values. *crypto.KeyRing satisfies it.
type SecretCipher interface {
	Seal(plaintext, associatedData []byte) (string, error)
	Open(encoded string, associatedData []byte) ([]byte, error)
}

// SecretService owns secrets: validation, encryption on save, decryption on
// explicit reveal, and version creation (ADR-032).
type SecretService struct {
	audit  AuditRecorder
	store  SecretStore
	vaults VaultGate
	cipher SecretCipher
	tx     Transactor
	now    func() time.Time
}

// NewSecretService returns a SecretService.
// Every change, and every decryption, is recorded through audit (ADR-035).
func NewSecretService(store SecretStore, vaults VaultGate, cipher SecretCipher, tx Transactor, audit AuditRecorder) *SecretService {
	return &SecretService{store: store, vaults: vaults, cipher: cipher, tx: tx, audit: audit, now: time.Now}
}

// record appends a secret event. Called inside the change's transaction, or
// (for reveals) before any value is returned: a secret is never opened
// without its record.
func (s *SecretService) record(ctx context.Context, sec *Secret, userID uuid.UUID, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[metaVaultID] = sec.VaultID.String()
	return s.audit.Record(ctx, &AuditEvent{
		WorkspaceID: sec.WorkspaceID, ActorID: actor(userID), Action: action,
		ResourceType: ResourceSecret, ResourceID: actor(sec.ID), ResourceLabel: sec.Label, Metadata: meta,
	})
}

// SecretInput is a new secret.
type SecretInput struct {
	Type           SecretType
	Label          string
	Description    string
	Tags           []string
	EnvironmentTag EnvironmentTag
	ExpiresAt      *time.Time
	// RotateEveryDays is how often the values should change; nil: no reminder.
	RotateEveryDays *int
	Fields          SecretFields
	// CustomFields are named by the user, on any type (Slice 9.2).
	CustomFields []CustomField
}

// SecretUpdate is a partial edit. Nil fields are unchanged; SetExpiresAt
// with a nil ExpiresAt clears the expiry. Fields, when given, replace the
// values and create a new version if they differ from the current one.
// CustomFields, when not nil, replace the custom fields the same way (an
// empty list removes them); nil keeps them, so a client that doesn't know
// about custom fields can't drop them by editing.
type SecretUpdate struct {
	Label          *string
	Description    *string
	Tags           []string
	TagsSet        bool
	EnvironmentTag *EnvironmentTag
	SetExpiresAt   bool
	ExpiresAt      *time.Time
	// SetRotateEvery with a nil RotateEveryDays stops the reminders.
	SetRotateEvery  bool
	RotateEveryDays *int
	Fields          SecretFields
	CustomFields    *[]CustomField
	// SetFields changes these fields only, custom ones included, and keeps
	// the rest. Not together with Fields or CustomFields.
	SetFields SecretFields
}

// sealedV2Prefix marks the blob format: sealed with the version-bound
// associated data (secretAAD). A blob without it is refused (ADR-038).
const sealedV2Prefix = "v2:"

// secretAAD binds a ciphertext to its secret and version: GCM rejects it
// anywhere else, including another version of the same secret.
func secretAAD(secretID, versionID uuid.UUID) []byte {
	return []byte("vaultly/secret/v2:" + secretID.String() + ":" + versionID.String())
}

// newSecretEnvironment checks a new secret's environment tag (defaulting to
// "other"), its expiry and its rotation, and returns the tag.
func (s *SecretService) newSecretEnvironment(in *SecretInput) (EnvironmentTag, error) {
	env := in.EnvironmentTag
	if env == "" {
		env = EnvOther
	}
	if err := checkEnvironmentTag(env); err != nil {
		return "", err
	}
	if err := s.checkExpiry(in.ExpiresAt); err != nil {
		return "", err
	}
	if err := checkRotateEvery(in.RotateEveryDays); err != nil {
		return "", err
	}
	return env, nil
}

// Create validates, encrypts and stores a new secret as version 1.
func (s *SecretService) Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in *SecretInput) (Secret, error) {
	if err := openVault(ctx, s.vaults, workspaceID, vaultID, PermEditSecrets); err != nil {
		return Secret{}, err
	}
	rec, err := s.prepare(workspaceID, vaultID, userID, in)
	if err != nil {
		return Secret{}, err
	}
	var created Secret
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var createErr error
		if created, createErr = s.store.Create(ctx, rec); createErr != nil {
			return createErr
		}
		return s.record(ctx, &created, userID, AuditSecretCreated, map[string]any{
			metaType: created.Type, metaVersion: created.CurrentVersion,
		})
	})
	return created, err
}

// prepare checks a new secret and seals its values: everything Create does
// short of storing it, so an import checks each row the same way.
func (s *SecretService) prepare(workspaceID, vaultID, userID uuid.UUID, in *SecretInput) (*NewSecretRecord, error) {
	schema, ok := secretSchemas[in.Type]
	if !ok {
		return nil, invalidField("type", "must be one of: %s", oneOf(SecretTypes))
	}
	label, err := normalizeSecretLabel(in.Label)
	if err != nil {
		return nil, err
	}
	description, err := normalizeSecretDescription(in.Description)
	if err != nil {
		return nil, err
	}
	tags, err := NormalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}
	env, err := s.newSecretEnvironment(in)
	if err != nil {
		return nil, err
	}
	fields, err := normalizeFields(&schema, in.Fields)
	if err != nil {
		return nil, err
	}
	custom, err := normalizeCustomFields(&schema, in.CustomFields)
	if err != nil {
		return nil, err
	}
	if fields, err = withCustom(fields, custom); err != nil {
		return nil, err
	}

	rec := &NewSecretRecord{
		ID: uuid.New(), VaultID: vaultID, WorkspaceID: workspaceID, Type: in.Type,
		Label: label, Description: description, Tags: tags, EnvironmentTag: env,
		ExpiresAt: in.ExpiresAt, CreatedBy: userID, VersionID: uuid.New(), RotateEveryDays: in.RotateEveryDays,
	}
	if rec.FieldsEnc, err = s.seal(rec.ID, rec.VersionID, fields); err != nil {
		return nil, err
	}
	return rec, nil
}

// List returns one page of a vault's secrets: metadata only.
func (s *SecretService) List(ctx context.Context, workspaceID, vaultID uuid.UUID, filter *SecretFilter, limit, offset int) (SecretPage, error) {
	if err := openVault(ctx, s.vaults, workspaceID, vaultID, PermView); err != nil {
		return SecretPage{}, err
	}
	f, err := normalizeFilter(filter)
	if err != nil {
		return SecretPage{}, err
	}
	if !f.Keyset {
		return s.store.List(ctx, workspaceID, vaultID, &f, limit, offset)
	}
	page, err := s.store.List(ctx, workspaceID, vaultID, &f, limit+1, 0)
	if err != nil {
		return SecretPage{}, err
	}
	if len(page.Secrets) > limit {
		page.Secrets = page.Secrets[:limit]
		page.NextCursor = cursorAfter(&page.Secrets[limit-1], f.Sort).Encode()
	}
	return page, nil
}

// Search lists secrets across every vault the caller can open, by keyset
// (Slice 5.4): metadata only, never values.
func (s *SecretService) Search(ctx context.Context, workspaceID uuid.UUID, filter *SecretFilter, limit int) (SecretSearchPage, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return SecretSearchPage{}, err
	}
	f, err := normalizeFilter(filter)
	if err != nil {
		return SecretSearchPage{}, err
	}
	rows, err := s.store.Search(ctx, workspaceID, a.UserID, &f, limit+1)
	if err != nil {
		return SecretSearchPage{}, err
	}
	page := SecretSearchPage{Results: rows}
	if len(rows) > limit {
		page.Results = rows[:limit]
		page.NextCursor = cursorAfter(&rows[limit-1].Secret, f.Sort).Encode()
	}
	return page, nil
}

func cursorAfter(sec *Secret, sort SecretSort) *SecretCursor {
	return &SecretCursor{
		Sort: sort, Rank: sec.SearchRank, UpdatedAt: sec.UpdatedAt, Label: sec.Label, ExpiresAt: sec.ExpiresAt, ID: sec.ID,
	}
}

// normalizeFilter validates a listing filter and returns a copy with single
// and multiple values merged.
func normalizeFilter(filter *SecretFilter) (SecretFilter, error) {
	f := *filter
	if f.Type != "" {
		f.Types = append(slices.Clone(f.Types), f.Type)
	}
	if f.EnvironmentTag != "" {
		f.Environments = append(slices.Clone(f.Environments), f.EnvironmentTag)
	}
	if f.Status != "" {
		f.Statuses = append(slices.Clone(f.Statuses), f.Status)
	}
	f.Type, f.EnvironmentTag, f.Status = "", "", ""
	for _, t := range f.Types {
		if !t.Valid() {
			return SecretFilter{}, invalidField("type", "unknown secret type")
		}
	}
	for _, e := range f.Environments {
		if !e.Valid() {
			return SecretFilter{}, invalidField("environmentTag", "unknown environment tag")
		}
	}
	for _, st := range f.Statuses {
		if !st.Valid() {
			return SecretFilter{}, invalidField("status", "must be one of: %s", oneOf(SecretStatuses))
		}
	}
	tags, err := NormalizeTags(f.Tags)
	if err != nil {
		return SecretFilter{}, err
	}
	f.Tags = tags
	f.Search = strings.TrimSpace(f.Search)
	if utf8.RuneCountInString(f.Search) > SecretSearchMaxLen {
		return SecretFilter{}, invalidField("q", "must be at most %d characters", SecretSearchMaxLen)
	}
	return f, nil
}

// ExpiringSoon lists the next secrets to expire in the workspace, across the
// vaults the caller can open (the dashboard's card).
func (s *SecretService) ExpiringSoon(ctx context.Context, workspaceID uuid.UUID, limit int) ([]ExpiringSecretSummary, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return nil, err
	}
	return s.store.ListExpiring(ctx, workspaceID, a.UserID, min(max(limit, 1), 50))
}

// SecretExtendDays are the extensions the extend action offers.
var SecretExtendDays = []int{30, 90, 365}

// Extend moves a secret's expiry forward by days (30, 90 or 365), counted
// from now or from the current expiry, whichever is later. It reactivates an
// expired secret and re-arms the warning, as any change of date does
// (Slice 5.3). A specific date goes through Update.
func (s *SecretService) Extend(ctx context.Context, ref SecretRef, userID uuid.UUID, days int) (Secret, error) {
	if !slices.Contains(SecretExtendDays, days) {
		return Secret{}, invalidField("days", "must be one of: 30, 90, 365")
	}
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermEditSecrets); err != nil {
		return Secret{}, err
	}
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if _, lockErr := s.store.LockForUpdate(ctx, ref); lockErr != nil {
			return lockErr
		}
		before, getErr := s.store.Get(ctx, ref)
		if getErr != nil {
			return getErr
		}
		base := s.now()
		if before.ExpiresAt != nil && before.ExpiresAt.After(base) {
			base = *before.ExpiresAt
		}
		to := base.AddDate(0, 0, days)
		if updErr := s.store.Update(ctx, ref, &SecretMetadataUpdate{SetExpiresAt: true, ExpiresAt: &to}); updErr != nil {
			return updErr
		}
		after, getErr := s.store.Get(ctx, ref)
		if getErr != nil {
			return getErr
		}
		meta := map[string]any{"days": days, metaExpiresAt: to.UTC().Format(time.RFC3339), "reactivated": before.Status == SecretStatusExpired}
		if before.ExpiresAt != nil {
			meta["previousExpiresAt"] = before.ExpiresAt.UTC().Format(time.RFC3339)
		}
		return s.record(ctx, &after, userID, AuditSecretExpiryExtended, meta)
	})
	if err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, ref)
}

// Get returns a secret's metadata.
func (s *SecretService) Get(ctx context.Context, ref SecretRef) (Secret, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermView); err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, ref)
}

func (s *SecretService) getWithVersion(ctx context.Context, ref SecretRef) (Secret, SecretVersion, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermView); err != nil {
		return Secret{}, SecretVersion{}, err
	}
	return s.store.GetWithVersion(ctx, ref)
}

// Reveal returns a secret's metadata and its decrypted current values. This
// is the only path that decrypts (SECURITY.md §2.4).
func (s *SecretService) Reveal(ctx context.Context, ref SecretRef, userID uuid.UUID) (Secret, SecretFields, error) {
	return s.reveal(ctx, ref, userID, "")
}

// ErrSecretFieldNotFound: the secret has no field by that name (Slice 8.1).
var ErrSecretFieldNotFound = errors.New("secret field not found")

// metaField is the one field a reveal returned.
const metaField = "field"

// RevealField is Reveal returning one field only (Slice 8.1): the blob is
// opened server-side (ADR-002) and the rest of it never leaves. The audit
// entry names the field.
func (s *SecretService) RevealField(ctx context.Context, ref SecretRef, userID uuid.UUID, field string) (Secret, SecretFields, error) {
	if field == "" {
		return Secret{}, nil, ErrSecretFieldNotFound
	}
	return s.reveal(ctx, ref, userID, field)
}

func (s *SecretService) reveal(ctx context.Context, ref SecretRef, userID uuid.UUID, field string) (Secret, SecretFields, error) {
	if _, err := requirePermission(ctx, ref.WorkspaceID, PermRevealSecrets); err != nil {
		return Secret{}, nil, err
	}
	secret, version, err := s.getWithVersion(ctx, ref)
	if err != nil {
		return Secret{}, nil, err
	}
	fields, err := s.open(ref.SecretID, version.ID, version.FieldsEnc)
	if err != nil {
		return Secret{}, nil, err
	}
	meta := map[string]any{metaVersion: version.Number}
	if field != "" {
		value, ok, lookupErr := lookupField(fields, field)
		if lookupErr != nil {
			return Secret{}, nil, lookupErr
		}
		if !ok {
			return Secret{}, nil, ErrSecretFieldNotFound
		}
		fields = SecretFields{field: value}
		meta[metaField] = field
	}
	if err := s.record(ctx, &secret, userID, AuditSecretViewed, meta); err != nil {
		return Secret{}, nil, err
	}
	return secret, fields, nil
}

// Update edits metadata and, when Fields are given and differ from the
// current values, appends a new version. The secret row is locked for the
// whole edit, so concurrent edits get consecutive version numbers.
func (s *SecretService) Update(ctx context.Context, ref SecretRef, userID uuid.UUID, in *SecretUpdate) (Secret, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermEditSecrets); err != nil {
		return Secret{}, err
	}
	u, err := s.metadataUpdate(in)
	if err != nil {
		return Secret{}, err
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		locked, lockErr := s.store.LockForUpdate(ctx, ref)
		if lockErr != nil {
			return lockErr
		}
		before, getErr := s.store.Get(ctx, ref)
		if getErr != nil {
			return getErr
		}
		if in.Fields != nil || in.CustomFields != nil || len(in.SetFields) > 0 {
			versionID, rotated, versionErr := s.versionIfChanged(ctx, ref, userID, &locked, in)
			if versionErr != nil {
				return versionErr
			}
			u.CurrentVersionID, u.Rotated = versionID, rotated
		}
		if updErr := s.store.Update(ctx, ref, u); updErr != nil {
			return updErr
		}
		after, getErr := s.store.Get(ctx, ref)
		if getErr != nil {
			return getErr
		}
		return s.record(ctx, &after, userID, AuditSecretUpdated, secretChanges(&before, &after))
	})
	if err != nil {
		return Secret{}, err
	}
	return s.store.Get(ctx, ref)
}

// versionIfChanged appends a version when the values differ from the
// locked secret's current ones, returning its id (nil when unchanged) and
// whether it has a value the secret never had. What `in` doesn't give keeps
// its current value.
func (s *SecretService) versionIfChanged(
	ctx context.Context, ref SecretRef, userID uuid.UUID, locked *LockedSecret, in *SecretUpdate,
) (id *uuid.UUID, rotated bool, err error) {
	current, err := s.open(ref.SecretID, locked.CurrentVersionID, locked.CurrentFieldsEnc)
	if err != nil {
		return nil, false, err
	}
	schema, fields, custom := secretSchemas[locked.Type], in.Fields, in.CustomFields
	if len(in.SetFields) > 0 {
		if fields, custom, err = setFields(&schema, current, in.SetFields); err != nil {
			return nil, false, err
		}
	}
	next, err := nextValues(&schema, current, fields, custom)
	if err != nil {
		return nil, false, err
	}
	if maps.Equal(current, next) {
		return nil, false, nil
	}
	versionID := uuid.New()
	enc, err := s.seal(ref.SecretID, versionID, next)
	if err != nil {
		return nil, false, err
	}
	since, rotated, err := s.valueAges(ctx, ref, locked.Type, next)
	if err != nil {
		return nil, false, err
	}
	v, err := s.store.AddVersion(ctx, &NewVersionRecord{
		ID: versionID, SecretID: ref.SecretID, WorkspaceID: ref.WorkspaceID,
		Number: locked.CurrentVersion + 1, FieldsEnc: enc, CreatedBy: userID, ValuesSince: since,
	})
	if err != nil {
		return nil, false, err
	}
	return &v.ID, rotated, nil
}

// setFields is current with the values in set. A name is the type's own field
// or else a custom one's, as when one field is revealed (lookupField); a field
// the secret doesn't have is ErrSecretFieldNotFound.
func setFields(schema *secretSchema, current, set SecretFields) (SecretFields, *[]CustomField, error) {
	fields := maps.Clone(current.Standard())
	custom, err := current.Custom()
	if err != nil {
		return nil, nil, err
	}
	for name, value := range set {
		if slices.Contains(schema.fields, name) {
			fields[name] = value
			continue
		}
		i := slices.IndexFunc(custom, func(c CustomField) bool { return c.Name == name })
		if i < 0 {
			return nil, nil, ErrSecretFieldNotFound
		}
		custom[i].Value = value
	}
	return fields, &custom, nil
}

// nextValues is a new version's values: the given fields and custom fields,
// or the current ones where none are given.
func nextValues(schema *secretSchema, current, fields SecretFields, custom *[]CustomField) (SecretFields, error) {
	if fields == nil {
		fields = current.Standard()
	}
	next, err := normalizeFields(schema, fields)
	if err != nil {
		return nil, err
	}
	var customs []CustomField
	if custom != nil {
		customs = *custom
	} else if customs, err = current.Custom(); err != nil {
		return nil, err
	}
	if customs, err = normalizeCustomFields(schema, customs); err != nil {
		return nil, err
	}
	return withCustom(next, customs)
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
	if !equalPtr(before.RotateEveryDays, after.RotateEveryDays) {
		changed = append(changed, "rotateEveryDays")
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
func (s *SecretService) Trash(ctx context.Context, ref SecretRef, userID uuid.UUID) error {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermTrashSecrets); err != nil {
		return err
	}
	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		sec, err := s.store.Get(ctx, ref)
		if err != nil {
			return err
		}
		// A lock of its own first, so a link made meanwhile is revoked too.
		if _, lockErr := s.store.LockForUpdate(ctx, ref); lockErr != nil {
			return lockErr
		}
		revoked, err := s.store.Trash(ctx, ref)
		if err != nil {
			return err
		}
		var meta map[string]any
		if revoked > 0 {
			meta = map[string]any{metaRevokedLinks: revoked}
		}
		return s.record(ctx, &sec, userID, AuditSecretDeleted, meta)
	})
}

// Restore takes a secret out of the trash.
func (s *SecretService) Restore(ctx context.Context, ref SecretRef, userID uuid.UUID) (Secret, error) {
	if err := openVault(ctx, s.vaults, ref.WorkspaceID, ref.VaultID, PermTrashSecrets); err != nil {
		return Secret{}, err
	}
	var sec Secret
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.store.Restore(ctx, ref); err != nil {
			return err
		}
		var err error
		if sec, err = s.store.Get(ctx, ref); err != nil {
			return err
		}
		return s.record(ctx, &sec, userID, AuditSecretRestored, map[string]any{"status": sec.Status})
	})
	return sec, err
}

func (s *SecretService) metadataUpdate(in *SecretUpdate) (*SecretMetadataUpdate, error) {
	u := &SecretMetadataUpdate{
		SetExpiresAt: in.SetExpiresAt, ExpiresAt: in.ExpiresAt,
		SetRotateEvery: in.SetRotateEvery, RotateEveryDays: in.RotateEveryDays,
	}
	if err := checkRotateEvery(in.RotateEveryDays); err != nil {
		return nil, err
	}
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

func checkRotateEvery(days *int) error {
	if days != nil && (*days < 1 || *days > SecretRotateMaxDays) {
		return invalidField("rotateEveryDays", "must be 1 to %d days", SecretRotateMaxDays)
	}
	return nil
}

func equalPtr[T comparable](a, b *T) bool {
	return a == b || (a != nil && b != nil && *a == *b)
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
	return openSecretFields(s.cipher, secretID, versionID, enc)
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
// version. A blob in any other format fails closed, like one that doesn't
// belong where it was found. Shared by the secret and share-link services.
func openSecretFields(c SecretCipher, secretID, versionID uuid.UUID, enc string) (SecretFields, error) {
	body, ok := strings.CutPrefix(enc, sealedV2Prefix)
	if !ok {
		return nil, fmt.Errorf("%w: secret %s: unknown blob format", ErrSecretDecrypt, secretID)
	}
	plaintext, err := c.Open(body, secretAAD(secretID, versionID))
	if errors.Is(err, crypto.ErrUnknownKey) {
		// Name the missing key for the operator's log (ADR-058).
		return nil, fmt.Errorf("%w: secret %s: %w", ErrSecretDecrypt, secretID, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: secret %s", ErrSecretDecrypt, secretID)
	}
	var fields SecretFields
	if err := json.Unmarshal(plaintext, &fields); err != nil {
		return nil, fmt.Errorf("%w: secret %s: malformed payload", ErrSecretDecrypt, secretID)
	}
	// Checked here, so every reader after can split the blob without an
	// error path.
	if _, err := fields.Custom(); err != nil {
		return nil, fmt.Errorf("%w: secret %s", err, secretID)
	}
	return fields, nil
}

// normalizeFields checks values against the type's schema and returns the
// full field set (absent optional fields as ""), so every version of a type
// has the same shape.
func normalizeFields(schema *secretSchema, in SecretFields) (SecretFields, error) {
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
	if key, ok := out[fieldOneTimeKey]; ok {
		clean, err := NormalizeOneTimeKey(key)
		if err != nil {
			return nil, invalidField("fields."+fieldOneTimeKey, "must be the key for an authenticator app, or its otpauth:// address")
		}
		out[fieldOneTimeKey] = clean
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
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return nil, err
	}
	return s.store.Tags(ctx, workspaceID, a.UserID)
}

func checkEnvironmentTag(tag EnvironmentTag) error {
	if !tag.Valid() {
		return invalidField("environmentTag", "must be one of: %s", oneOf(EnvironmentTags))
	}
	return nil
}
