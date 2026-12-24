package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Audit actions (Slice 1.7, ADR-035). Share-link actions are in share.go.
const (
	AuditWorkspaceCreated = "workspace.created"
	AuditWorkspaceRenamed = "workspace.renamed"
	AuditWorkspaceDeleted = "workspace.deleted"
	// AuditWorkspaceRestored: its owner brought it back within the trash's
	// retention (ADR-085).
	AuditWorkspaceRestored = "workspace.restored"

	AuditVaultCreated  = "vault.created"
	AuditVaultUpdated  = "vault.updated"
	AuditVaultDeleted  = "vault.deleted"
	AuditVaultRestored = "vault.restored"
	// AuditVaultPurged is the system event for a deleted vault gone for good
	// after TRASH_RETENTION_DAYS (ADR-085). Recorded by the database's
	// purge_deleted_vaults function.
	AuditVaultPurged = "vault.purged"
	// AuditVaultExported: someone asked for an export of the vault
	// (Slice 6.6); metadata names the format.
	AuditVaultExported = "vault.exported"
	// AuditVaultExportBuilt: the worker built its file, with the secrets as
	// they were then.
	AuditVaultExportBuilt = "vault.export_built"
	// AuditVaultImported: secrets were imported into the vault (Slice
	// 9.1), as one event with the format and how many were created and
	// skipped.
	AuditVaultImported = "vault.imported"

	AuditSecretCreated  = "secret.created"
	AuditSecretUpdated  = "secret.updated"
	AuditSecretViewed   = "secret.viewed"
	AuditSecretDeleted  = "secret.deleted"
	AuditSecretRestored = "secret.restored"
	AuditSecretExpired  = "secret.expired" // system: the daily expiry job
	// AuditSecretPurged is the system event for a secret deleted for good
	// after TRASH_RETENTION_DAYS in the trash (Slice 6.5). Recorded by the
	// database's purge_trashed_secrets function (migration 000034).
	AuditSecretPurged = "secret.purged"
	// AuditSecretExpiryWarned is the system event for the "expires within 7
	// days" warning (Slice 5.3); AuditSecretExpiryExtended an extend action.
	AuditSecretExpiryWarned   = "secret.expiry_warned"
	AuditSecretExpiryExtended = "secret.expiry_extended"
	// AuditSecretMoved: into another vault. AuditSecretCopied: its values
	// went into a new secret, which is on record as created (ADR-088).
	AuditSecretMoved = "secret.moved"
	// AuditSecretRotationDue: people were reminded to change it (ADR-089).
	AuditSecretRotationDue = "secret.rotation_due"
	// AuditSecretHealthChecked: someone asked which values are weak or reused.
	AuditSecretHealthChecked = "secret.health_checked"
	AuditSecretCopied        = "secret.copied"
	// AuditSecretMarkedChanged: someone took it off the list of what a person
	// knows (ADR-087), without a new value.
	AuditSecretMarkedChanged = "secret.marked_changed"
	AuditSecretVersionViewed = "secret.version_viewed"
	// AuditSecretVersionsCompared: two versions were compared (Slice 5.6).
	AuditSecretVersionsCompared = "secret.versions_compared"
	AuditSecretVersionRestored  = "secret.version_restored"
	AuditSecretVersionLabeled   = "secret.version_labeled"
)

// Audit resource types.
const (
	ResourceWorkspace = "workspace"
	ResourceVault     = "vault"
	ResourceSecret    = "secret"
	// ResourceVaultAccess filters the vault.access_* events (Slice 3.4); no
	// event is stored with it.
	ResourceVaultAccess = "vault_access"
)

// Metadata keys of what's deleted and restored.
const (
	metaSecretCount  = "secretCount"
	metaRevokedLinks = "revokedShareLinks"
	metaType         = "type"
)

// systemActor is the actor_email of what Vaultly does by itself.
const systemActor = "system"

// AuditActions lists every action, for the viewer's filter.
var AuditActions = []string{
	AuditSecretCreated, AuditSecretUpdated, AuditSecretViewed, AuditSecretDeleted, AuditSecretRestored, AuditSecretExpired, AuditSecretPurged, AuditSecretExpiryWarned, AuditSecretExpiryExtended, AuditSecretMarkedChanged, AuditSecretMoved, AuditSecretCopied, AuditSecretRotationDue, AuditSecretHealthChecked,
	AuditSecretVersionViewed, AuditSecretVersionsCompared, AuditSecretVersionRestored, AuditSecretVersionLabeled,
	AuditVaultCreated, AuditVaultUpdated, AuditVaultDeleted, AuditVaultRestored, AuditVaultPurged, AuditVaultExported, AuditVaultExportBuilt, AuditVaultImported, AuditVaultAccessGranted, AuditVaultAccessChanged,
	AuditVaultAccessRevoked, AuditVaultAccessExpired, AuditVaultAccessExported,
	AuditWorkspaceCreated, AuditWorkspaceRenamed, AuditWorkspaceDeleted, AuditWorkspaceRestored, AuditWorkspaceIPAllowlistChanged,
	AuditSecretRequestCreated, AuditSecretRequestAnswered, AuditSecretRequestWithdrawn,
	AuditShareLinkCreated, AuditShareLinkViewed, AuditShareLinkRevoked, AuditShareLinkUnlocked, AuditShareLinkUnlockFailed,
	AuditMemberInvited, AuditMemberInviteResent, AuditMemberInviteCanceled, AuditMemberJoined,
	AuditMemberRoleChanged, AuditMemberRemoved, AuditMemberLeft, AuditOwnershipTransferred,
	AuditAccessRequested, AuditAccessApproved, AuditAccessRejected, AuditAccessWithdrawn,
	AuditUserPasswordChanged, AuditUserNameChanged, AuditUserEmailChanged, AuditUserDeleted, AuditUserTwoFactorReset,
	AuditServiceAccountCreated, AuditServiceAccountRenamed, AuditServiceAccountRoleChanged, AuditServiceAccountDeleted,
	AuditServiceAccountTokenCreated, AuditServiceAccountTokenRevoked,
	AuditGroupCreated, AuditGroupRenamed, AuditGroupDeleted, AuditGroupMemberAdded, AuditGroupMemberRemoved, AuditGroupVaultAdded, AuditGroupVaultRemoved,
	AuditWebhookCreated, AuditWebhookUpdated, AuditWebhookDeleted, AuditWebhookSecretRotated, AuditWebhookDisabled,
}

// ErrInvalidAuditCursor: the pagination cursor isn't one this API issued.
var ErrInvalidAuditCursor = errors.New("invalid audit log cursor")

// AuditEvent is one thing that happened, as a service records it. The actor's
// email, the client IP and the user agent are filled in by the recorder.
type AuditEvent struct {
	WorkspaceID uuid.UUID
	ActorID     *uuid.UUID // nil for system and anonymous events
	// ActorLabel names an actor without an account (ActorID nil), e.g. a
	// share link's recipient; empty means "system".
	ActorLabel    string
	Action        string
	ResourceType  string
	ResourceID    *uuid.UUID
	ResourceLabel string
	Metadata      map[string]any
}

// AuditRecorder appends events. Implementations must enlist in the caller's
// transaction (RunInTx) so a change and its record commit together.
type AuditRecorder interface {
	Record(ctx context.Context, e *AuditEvent) error
}

// AuditEntry is a stored event as the viewer reads it.
type AuditEntry struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	ActorID       *uuid.UUID
	ActorEmail    string
	Action        string
	ResourceType  string
	ResourceID    *uuid.UUID
	ResourceLabel string
	IPAddress     string
	UserAgent     string
	Metadata      []byte // JSON object
	CreatedAt     time.Time
}

// AuditFilter narrows a listing; zero values don't filter. To is exclusive.
type AuditFilter struct {
	ActorID    *uuid.UUID
	ResourceID *uuid.UUID
	// ResourceType is a stored resource type, or ResourceVaultAccess for
	// the grant events (recorded on their vault).
	ResourceType string
	Action       string
	// VaultID: events about the vault, or naming it in their metadata.
	VaultID *uuid.UUID
	// SubjectID: events about a person (their membership, grants and
	// requests), whoever did them.
	SubjectID *uuid.UUID
	From      *time.Time
	To        *time.Time
}

// AuditCursor is the position after the last row of a page.
type AuditCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// AuditActor is someone who appears in a workspace's log.
type AuditActor struct {
	ID    uuid.UUID
	Email string
}

// AuditStore persists and reads events. There is no update or delete.
type AuditStore interface {
	AuditRecorder
	List(ctx context.Context, workspaceID uuid.UUID, f *AuditFilter, after *AuditCursor, limit int) ([]AuditEntry, error)
	Actors(ctx context.Context, workspaceID uuid.UUID) ([]AuditActor, error)
	// KnownSecrets returns a page of the secrets whose values actorID has had.
	KnownSecrets(ctx context.Context, workspaceID, actorID uuid.UUID, limit, offset int) (KnownSecretPage, error)
	// KnownSecret returns one of them, or ErrSecretNotFound.
	KnownSecret(ctx context.Context, workspaceID, actorID, secretID uuid.UUID) (KnownSecret, error)
}

// KnownSecret is a secret whose value someone has had (ADR-087).
type KnownSecret struct {
	ID        uuid.UUID
	VaultID   uuid.UUID
	VaultName string
	Label     string
	Type      SecretType
	// Trashed: it can still be restored, and may still work where it's used.
	Trashed bool
	// KnownAt is the last time they opened, wrote or exported it.
	KnownAt time.Time
	// Changed: every secret value in it was first used after that.
	Changed bool
	// VaultTrashed: its whole vault is in the trash.
	VaultTrashed bool
	// MarkedDone: someone said there is nothing left to change.
	MarkedDone bool
}

// KnownSecretPage is one page of them, those still to change first.
type KnownSecretPage struct {
	Secrets []KnownSecret
	Total   int
	// ToChange is how many haven't changed, over all pages.
	ToChange int
}

// AuditPage is one page of the log.
type AuditPage struct {
	Entries    []AuditEntry
	NextCursor string
	HasMore    bool
}

// Audit page sizes.
const (
	AuditDefaultLimit = 50
	AuditMaxLimit     = 100
)

// AuditService reads the log (recording goes through each service's
// AuditRecorder).
type AuditService struct {
	store AuditStore
}

// NewAuditService returns an AuditService.
func NewAuditService(store AuditStore) *AuditService {
	return &AuditService{store: store}
}

// List returns one page, newest first, after the given cursor ("" = first).
func (s *AuditService) List(ctx context.Context, workspaceID uuid.UUID, f *AuditFilter, cursor string, limit int) (AuditPage, error) {
	if _, err := requirePermission(ctx, workspaceID, PermViewAudit); err != nil {
		return AuditPage{}, err
	}
	if limit <= 0 {
		limit = AuditDefaultLimit
	}
	limit = min(limit, AuditMaxLimit)
	var after *AuditCursor
	if cursor != "" {
		c, err := DecodeAuditCursor(cursor)
		if err != nil {
			return AuditPage{}, err
		}
		after = &c
	}
	// One extra row tells whether there is another page.
	rows, err := s.store.List(ctx, workspaceID, f, after, limit+1)
	if err != nil {
		return AuditPage{}, err
	}
	page := AuditPage{Entries: rows}
	if len(rows) > limit {
		page.Entries, page.HasMore = rows[:limit], true
		last := page.Entries[limit-1]
		page.NextCursor = EncodeAuditCursor(AuditCursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

// Actors lists who appears in the workspace's log.
func (s *AuditService) Actors(ctx context.Context, workspaceID uuid.UUID) ([]AuditActor, error) {
	if _, err := requirePermission(ctx, workspaceID, PermViewAudit); err != nil {
		return nil, err
	}
	return s.store.Actors(ctx, workspaceID)
}

// KnownSecrets lists every secret whose value someone has had, for changing
// them when that person leaves (ADR-087). They needn't be a member any more.
func (s *AuditService) KnownSecrets(ctx context.Context, workspaceID, actorID uuid.UUID, limit, offset int) (KnownSecretPage, error) {
	if _, err := requirePermission(ctx, workspaceID, PermViewAudit); err != nil {
		return KnownSecretPage{}, err
	}
	return s.store.KnownSecrets(ctx, workspaceID, actorID, limit, offset)
}

// ErrOwnKnownSecrets: people don't sign off the list of what they know.
var ErrOwnKnownSecrets = errors.New("someone else has to mark your own secrets as done")

// MarkChanged takes a secret off the list of what personID knows, for when
// there's nothing left to change: what remains isn't secret, or it's no
// longer used. It's for whoever manages members, but not for that person
// themselves. The audit log keeps who said so, and having the value again
// puts it back.
func (s *AuditService) MarkChanged(ctx context.Context, workspaceID, personID, secretID, userID uuid.UUID) error {
	if _, err := requirePermission(ctx, workspaceID, PermManageMembers); err != nil {
		return err
	}
	if personID == userID {
		return ErrOwnKnownSecrets
	}
	known, err := s.store.KnownSecret(ctx, workspaceID, personID, secretID)
	if err != nil {
		return err
	}
	if known.Changed || known.MarkedDone {
		return nil
	}
	actors, err := s.store.Actors(ctx, workspaceID)
	if err != nil {
		return err
	}
	meta := map[string]any{metaVaultID: known.VaultID.String(), "personId": personID.String()}
	for i := range actors {
		if actors[i].ID == personID {
			meta["email"] = actors[i].Email
		}
	}
	return s.store.Record(ctx, &AuditEvent{
		WorkspaceID: workspaceID, ActorID: actor(userID), Action: AuditSecretMarkedChanged,
		ResourceType: ResourceSecret, ResourceID: &secretID, ResourceLabel: known.Label, Metadata: meta,
	})
}

// EncodeAuditCursor renders an opaque cursor: base64url of the row's
// timestamp (nanoseconds) and id.
func EncodeAuditCursor(c AuditCursor) string {
	raw := c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeAuditCursor reverses EncodeAuditCursor.
func DecodeAuditCursor(s string) (AuditCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return AuditCursor{}, ErrInvalidAuditCursor
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return AuditCursor{}, ErrInvalidAuditCursor
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return AuditCursor{}, ErrInvalidAuditCursor
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return AuditCursor{}, ErrInvalidAuditCursor
	}
	return AuditCursor{CreatedAt: t, ID: u}, nil
}

// RequestInfo is where a request came from, for the audit record.
type RequestInfo struct {
	IP        string
	UserAgent string
}

type requestInfoKey struct{}

// WithRequestInfo returns ctx carrying the request's origin. The HTTP layer
// sets it once per request; recorders read it.
func WithRequestInfo(ctx context.Context, info RequestInfo) context.Context {
	return context.WithValue(ctx, requestInfoKey{}, info)
}

// RequestInfoFrom returns the request's origin, or zero values outside a
// request (system events).
func RequestInfoFrom(ctx context.Context) RequestInfo {
	if info, ok := ctx.Value(requestInfoKey{}).(RequestInfo); ok {
		return info
	}
	return RequestInfo{}
}

// metaVersion is the metadata key for a version number.
const metaVersion = "version"

// actor returns a pointer to a copy of id, for AuditEvent.ActorID.
func actor(id uuid.UUID) *uuid.UUID { return &id }
