package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notificationStoreStub answers what the tests need; anything else panics
// on the nil embedded interface.
type notificationStoreStub struct {
	NotificationStore
	created []uuid.UUID
	chosen  map[NotificationKind]bool
	muted   []uuid.UUID
	err     error
	before  time.Time
}

func (s *notificationStoreStub) Create(_ context.Context, _ *NewNotification, ids []uuid.UUID) error {
	s.created = append(s.created, ids...)
	return s.err
}

func (s *notificationStoreStub) Preferences(context.Context, uuid.UUID) (map[NotificationKind]bool, error) {
	return s.chosen, s.err
}

func (s *notificationStoreStub) SetPreference(_ context.Context, _ uuid.UUID, k NotificationKind, email bool) error {
	s.chosen[k] = email
	return s.err
}

func (s *notificationStoreStub) EmailMuted(context.Context, NotificationKind, []uuid.UUID) ([]uuid.UUID, error) {
	return s.muted, s.err
}

func (s *notificationStoreStub) Purge(_ context.Context, before time.Time) (int64, error) {
	s.before = before
	return 1, s.err
}

// A service built without notifications carries on without them.
func TestNotifications_NilServiceDoesNothing(t *testing.T) {
	var s *NotificationService
	ctx, id := t.Context(), uuid.New()
	require.NoError(t, s.Notify(ctx, &NewNotification{Kind: NotifyRoleChanged}, id))
	require.NoError(t, s.Settle(ctx, NotifyRoleChanged, id))
	require.NoError(t, s.Forget(ctx, id, id))
	assert.Empty(t, s.MutedEmails(ctx, NotifyRoleChanged, id))
}

func TestNotifications_NotifyNobodyStoresNothing(t *testing.T) {
	store := &notificationStoreStub{err: errors.New("must not be called")}
	require.NoError(t, NewNotificationService(store, nil).Notify(t.Context(), &NewNotification{Kind: NotifyRoleChanged}))
	assert.Empty(t, store.created)
}

func TestNotifications_MutedEmails(t *testing.T) {
	quiet, loud := uuid.New(), uuid.New()
	store := &notificationStoreStub{muted: []uuid.UUID{quiet}}
	s := NewNotificationService(store, nil)

	muted := s.MutedEmails(t.Context(), NotifyRoleChanged, quiet, loud)
	assert.True(t, muted[quiet])
	assert.False(t, muted[loud])
	assert.Empty(t, s.MutedEmails(t.Context(), NotifyTwoFactorReset, quiet), "a required email is never muted")

	store.err = errors.New("db down")
	assert.Empty(t, s.MutedEmails(t.Context(), NotifyRoleChanged, quiet), "an unwanted email beats a missed one")
}

func TestNotifications_Preferences(t *testing.T) {
	store := &notificationStoreStub{chosen: map[NotificationKind]bool{NotifyRoleChanged: false, NotifyTwoFactorReset: false}}
	s := NewNotificationService(store, nil)
	prefs, err := s.Preferences(t.Context(), uuid.New())
	require.NoError(t, err)
	require.Len(t, prefs, len(NotificationKinds()))
	for i, p := range prefs {
		assert.Equal(t, NotificationKinds()[i], p.Kind)
		assert.Equal(t, p.Kind != NotifyRoleChanged, p.Email, p.Kind)
		assert.Equal(t, p.Kind == NotifyTwoFactorReset, p.Required, p.Kind)
	}

	require.ErrorIs(t, s.SetPreference(t.Context(), uuid.New(), "made_up", true), ErrInvalidNotificationKind)
	require.ErrorIs(t, s.SetPreference(t.Context(), uuid.New(), NotifyTwoFactorReset, false), ErrNotificationEmailRequired)
	require.NoError(t, s.SetPreference(t.Context(), uuid.New(), NotifyRoleChanged, true))
	assert.True(t, store.chosen[NotifyRoleChanged])
}

func TestNotifications_PurgeKeepsNinetyDays(t *testing.T) {
	store := &notificationStoreStub{}
	s := NewNotificationService(store, nil)
	now := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	require.NoError(t, s.PurgeNotifications(t.Context()))
	assert.Equal(t, now.AddDate(0, 0, -90), store.before)
	store.err = errors.New("db down")
	require.Error(t, s.PurgeNotifications(t.Context()), "so the task is retried")
}
