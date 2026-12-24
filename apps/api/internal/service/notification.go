package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// The notification center (Slice 10.1, ADR-073). What someone should hear
// about is stored for them in the same transaction as the event itself, so
// neither exists without the other. Each kind's email is theirs to turn
// off; the notification in the app always comes.

// NotificationRetention is how long notifications are kept, read or not.
const NotificationRetention = 90 * 24 * time.Hour

// NotificationKind is what a notification is about, and what a person's
// email preference is per.
type NotificationKind string

// Notification kinds.
const (
	// NotifyAccessRequested: a request to review, to owners and admins.
	NotifyAccessRequested NotificationKind = "access_requested"
	// NotifyAccessDecided: the requester's request was approved or rejected.
	NotifyAccessDecided NotificationKind = "access_decided"
	// NotifyAccessExpiring: a grant ends within the hour, or has ended.
	NotifyAccessExpiring NotificationKind = "access_expiring"
	// NotifySecretExpiring: a secret expires within a week.
	NotifySecretExpiring NotificationKind = "secret_expiring"
	// NotifySecretRotationDue: a secret's values should have changed by now.
	NotifySecretRotationDue NotificationKind = "secret_rotation_due"
	// NotifySecretReceived: someone sent a secret the person asked for (ADR-092).
	NotifySecretReceived NotificationKind = "secret_received"
	// NotifyWorkspaceInvited: an invitation, to an account that exists.
	NotifyWorkspaceInvited NotificationKind = "workspace_invited"
	// NotifyRoleChanged: the person's role in a workspace changed.
	NotifyRoleChanged NotificationKind = "role_changed"
	// NotifyTwoFactorReset: the operator or an instance admin turned the
	// person's two-factor off.
	NotifyTwoFactorReset NotificationKind = "two_factor_reset"
	// NotifyWebhookDisabled: a webhook kept failing and was turned off, to
	// the owner and admins (Slice 10.2).
	NotifyWebhookDisabled NotificationKind = "webhook_disabled"
)

// NotificationKinds is every kind, in the order the settings list them.
func NotificationKinds() []NotificationKind {
	return []NotificationKind{
		NotifyAccessRequested, NotifyAccessDecided, NotifyAccessExpiring, NotifySecretExpiring,
		NotifySecretRotationDue, NotifySecretReceived, NotifyWorkspaceInvited, NotifyRoleChanged, NotifyWebhookDisabled, NotifyTwoFactorReset,
	}
}

// Valid reports whether k is a known kind.
func (k NotificationKind) Valid() bool { return slices.Contains(NotificationKinds(), k) }

// EmailRequired reports whether k's email can't be turned off. A two-factor
// reset signs the person out everywhere, so the app can't tell them, and
// the email is how someone who didn't ask for it finds out (ADR-064).
func (k NotificationKind) EmailRequired() bool { return k == NotifyTwoFactorReset }

var (
	// ErrNotificationNotFound: no such notification of the caller's.
	ErrNotificationNotFound = errors.New("notification not found")
	// ErrInvalidNotificationKind: an unknown kind.
	ErrInvalidNotificationKind = errors.New("invalid notification kind")
	// ErrNotificationEmailRequired: this kind's email can't be turned off.
	ErrNotificationEmailRequired = errors.New("this email can't be turned off")
)

// NotificationData is what the app shows and links to. Which fields are set
// depends on the kind. It never holds a secret's value or label (someone
// keeps their notifications after losing access to a vault), nor the
// message a requester wrote.
type NotificationData struct {
	VaultID   *uuid.UUID `json:"vaultId,omitempty"`
	VaultName string     `json:"vaultName,omitempty"`
	SecretID  *uuid.UUID `json:"secretId,omitempty"`
	RequestID *uuid.UUID `json:"requestId,omitempty"`
	InviteID  *uuid.UUID `json:"inviteId,omitempty"`
	// WebhookID and WebhookName are the webhook that was turned off.
	WebhookID   *uuid.UUID `json:"webhookId,omitempty"`
	WebhookName string     `json:"webhookName,omitempty"`
	// PersonName and PersonEmail are who did it: the requester, the
	// inviter, or whoever changed the role. They're never stored: List reads
	// them from the account NewNotification.ActorID named.
	PersonName  string `json:"personName,omitempty"`
	PersonEmail string `json:"personEmail,omitempty"`
	// Decision is "approved" or "rejected", with the reason for the latter.
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Role is the new or offered role; PreviousRole the one it replaced.
	Role         string `json:"role,omitempty"`
	PreviousRole string `json:"previousRole,omitempty"`
	// ExpiresAt is when the grant, secret or invite ends; Ended, that the
	// grant already has.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	Ended     bool       `json:"ended,omitempty"`
}

// Notification is one of a person's notifications.
type Notification struct {
	ID   uuid.UUID
	Kind NotificationKind
	// WorkspaceID is nil, and WorkspaceName empty, for one about the account.
	WorkspaceID   *uuid.UUID
	WorkspaceName string
	Data          NotificationData
	CreatedAt     time.Time
	ReadAt        *time.Time
}

// NewNotification is a notification to store for some people.
type NewNotification struct {
	Kind        NotificationKind
	WorkspaceID *uuid.UUID
	// ActorID is who did it, for Data's PersonName and PersonEmail.
	ActorID *uuid.UUID
	// SubjectID is what it's about, so it can be settled (Settle) once
	// that's been dealt with.
	SubjectID *uuid.UUID
	Data      NotificationData
}

// NotificationPage is one page of notifications, with the total for the
// filter and how many are unread in all.
type NotificationPage struct {
	Notifications []Notification
	Total         int
	Unread        int
}

// NotificationPreference is whether a kind also comes by email.
type NotificationPreference struct {
	Kind  NotificationKind
	Email bool
	// Required: the email can't be turned off.
	Required bool
}

// NotificationStore is the persistence port for notifications. Writes
// enlist in the caller's transaction (RunInTx).
type NotificationStore interface {
	// Create stores n for each of userIDs who is a live person.
	Create(ctx context.Context, n *NewNotification, userIDs []uuid.UUID) error
	List(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit, offset int) (NotificationPage, error)
	// MarkRead is ErrNotificationNotFound for one that isn't userID's.
	MarkRead(ctx context.Context, userID, id uuid.UUID) error
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error)
	// Settle marks everyone's unread notifications of kind about subjectID
	// read, and returns whose they were.
	Settle(ctx context.Context, kind NotificationKind, subjectID uuid.UUID) ([]uuid.UUID, error)
	// SettleStale marks read what nobody in the workspace can act on any
	// more: requests that can't be reviewed and invitations that ended.
	SettleStale(ctx context.Context, workspaceID uuid.UUID) ([]uuid.UUID, error)
	DeleteAllFor(ctx context.Context, workspaceID, userID uuid.UUID) error
	Purge(ctx context.Context, before time.Time) (int64, error)
	// Preferences are the choices userID has made; a kind without one is on.
	Preferences(ctx context.Context, userID uuid.UUID) (map[NotificationKind]bool, error)
	SetPreference(ctx context.Context, userID uuid.UUID, kind NotificationKind, email bool) error
	// EmailMuted are the ones among userIDs who turned kind's email off.
	EmailMuted(ctx context.Context, kind NotificationKind, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// NotificationService stores, lists and settles notifications.
//
// The methods other services call (Notify, Settle, SettleStale, Forget,
// MutedEmails) do nothing on a nil service, so one built without notifications still works
// and emails as before.
type NotificationService struct {
	store NotificationStore
	log   *zap.Logger
	now   func() time.Time
	live  LivePublisher
}

// NewNotificationService returns a NotificationService over store.
func NewNotificationService(store NotificationStore, log *zap.Logger) *NotificationService {
	if log == nil {
		log = zap.NewNop()
	}
	return &NotificationService{store: store, log: log, now: time.Now}
}

// WithLive tells people's open pages at once (Slice 10.5).
func (s *NotificationService) WithLive(p LivePublisher) *NotificationService {
	s.live = p
	return s
}

// changed tells users' open pages that their notifications did.
func (s *NotificationService) changed(ctx context.Context, userIDs ...uuid.UUID) {
	publishAfterCommit(ctx, s.live, &LiveEvent{Users: userIDs, Topics: []string{LiveNotifications}})
}

// settled tells those whose notifications were marked read, if any.
func (s *NotificationService) settled(ctx context.Context) func([]uuid.UUID, error) error {
	return func(userIDs []uuid.UUID, err error) error {
		if err == nil && len(userIDs) > 0 {
			s.changed(ctx, userIDs...)
		}
		return err
	}
}

// Notify stores n for each of userIDs. Call it inside the event's
// transaction.
func (s *NotificationService) Notify(ctx context.Context, n *NewNotification, userIDs ...uuid.UUID) error {
	if s == nil || len(userIDs) == 0 {
		return nil
	}
	if err := s.store.Create(ctx, n, userIDs); err != nil {
		return err
	}
	s.changed(ctx, userIDs...)
	return nil
}

// Settle marks the notifications of kind about subjectID read for everyone:
// the request was decided, the invite accepted. Call it inside the event's
// transaction.
func (s *NotificationService) Settle(ctx context.Context, kind NotificationKind, subjectID uuid.UUID) error {
	if s == nil {
		return nil
	}
	return s.settled(ctx)(s.store.Settle(ctx, kind, subjectID))
}

// SettleStale marks read, for everyone, what can no longer be acted on in a
// workspace. Call it inside the transaction, after whatever may have ended
// requests or invitations as a side effect: a member leaving, a role
// changing, a vault being deleted.
func (s *NotificationService) SettleStale(ctx context.Context, workspaceID uuid.UUID) error {
	if s == nil {
		return nil
	}
	return s.settled(ctx)(s.store.SettleStale(ctx, workspaceID))
}

// Forget deletes userID's notifications about a workspace they're leaving.
func (s *NotificationService) Forget(ctx context.Context, workspaceID, userID uuid.UUID) error {
	if s == nil {
		return nil
	}
	if err := s.store.DeleteAllFor(ctx, workspaceID, userID); err != nil {
		return err
	}
	s.changed(ctx, userID)
	return nil
}

// MutedEmails are the ones among userIDs who turned kind's email off. If
// that can't be read nobody is: an unwanted email beats a missed one. Call
// it outside a transaction, where a failure can't spoil anything else.
func (s *NotificationService) MutedEmails(ctx context.Context, kind NotificationKind, userIDs ...uuid.UUID) map[uuid.UUID]bool {
	if s == nil || len(userIDs) == 0 || kind.EmailRequired() {
		return nil
	}
	ids, err := s.store.EmailMuted(ctx, kind, userIDs)
	if err != nil {
		s.log.Warn("notifications: read email preferences", zap.String("kind", string(kind)), zap.Error(err))
		return nil
	}
	muted := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		muted[id] = true
	}
	return muted
}

// List pages userID's notifications, newest first.
func (s *NotificationService) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit, offset int) (NotificationPage, error) {
	return s.store.List(ctx, userID, unreadOnly, limit, offset)
}

// MarkRead marks one of userID's notifications read. Again is fine.
func (s *NotificationService) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	if err := s.store.MarkRead(ctx, userID, id); err != nil {
		return err
	}
	s.changed(ctx, userID)
	return nil
}

// MarkAllRead marks all of userID's notifications read and returns how many
// were unread.
func (s *NotificationService) MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := s.store.MarkAllRead(ctx, userID)
	if err == nil && n > 0 {
		s.changed(ctx, userID)
	}
	return n, err
}

// Preferences are userID's choices, one per kind.
func (s *NotificationService) Preferences(ctx context.Context, userID uuid.UUID) ([]NotificationPreference, error) {
	chosen, err := s.store.Preferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	kinds := NotificationKinds()
	out := make([]NotificationPreference, len(kinds))
	for i, k := range kinds {
		email, ok := chosen[k]
		out[i] = NotificationPreference{Kind: k, Email: !ok || email || k.EmailRequired(), Required: k.EmailRequired()}
	}
	return out, nil
}

// SetPreference turns kind's email on or off for userID.
func (s *NotificationService) SetPreference(ctx context.Context, userID uuid.UUID, kind NotificationKind, email bool) error {
	if !kind.Valid() {
		return ErrInvalidNotificationKind
	}
	if kind.EmailRequired() && !email {
		return ErrNotificationEmailRequired
	}
	return s.store.SetPreference(ctx, userID, kind, email)
}

// PurgeNotifications deletes the notifications older than
// NotificationRetention (the worker's maintenance job).
func (s *NotificationService) PurgeNotifications(ctx context.Context) error {
	n, err := s.store.Purge(ctx, s.now().Add(-NotificationRetention))
	if err != nil {
		return err
	}
	s.log.Info("purged old notifications", zap.Int64("notifications", n))
	return nil
}
