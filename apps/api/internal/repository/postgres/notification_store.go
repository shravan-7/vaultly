package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type notificationStore struct {
	pool *database.Pool
}

// NewNotificationStore returns a service.NotificationStore backed by
// postgres.
func NewNotificationStore(pool *database.Pool) service.NotificationStore {
	return &notificationStore{pool: pool}
}

func (s *notificationStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toPgUUIDs(ids []uuid.UUID) []pgtype.UUID {
	out := make([]pgtype.UUID, len(ids))
	for i, id := range ids {
		out[i] = toPgUUID(id)
	}
	return out
}

func (s *notificationStore) Create(ctx context.Context, n *service.NewNotification, userIDs []uuid.UUID) error {
	stored := n.Data
	stored.PersonName, stored.PersonEmail = "", "" // read from the account
	data, err := json.Marshal(&stored)
	if err != nil {
		return fmt.Errorf("encode notification: %w", err)
	}
	return s.queries(ctx).CreateNotifications(ctx, sqlc.CreateNotificationsParams{
		WorkspaceID: optUUID(n.WorkspaceID), Kind: string(n.Kind), ActorID: optUUID(n.ActorID), SubjectID: optUUID(n.SubjectID),
		Data: data, UserIds: toPgUUIDs(userIDs),
	})
}

func (s *notificationStore) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit, offset int) (service.NotificationPage, error) {
	q := s.queries(ctx)
	counts, err := q.CountNotifications(ctx, toPgUUID(userID))
	if err != nil {
		return service.NotificationPage{}, err
	}
	rows, err := q.ListNotifications(ctx, sqlc.ListNotificationsParams{
		UserID: toPgUUID(userID), UnreadOnly: unreadOnly,
		RowLimit: clampInt32(limit), RowOffset: clampInt32(offset),
	})
	if err != nil {
		return service.NotificationPage{}, err
	}
	page := service.NotificationPage{
		Notifications: make([]service.Notification, len(rows)), Total: int(counts.Total), Unread: int(counts.Unread),
	}
	if unreadOnly {
		page.Total = page.Unread
	}
	for i := range rows {
		r := &rows[i]
		n := service.Notification{
			ID: uuid.UUID(r.ID.Bytes), Kind: service.NotificationKind(r.Kind), WorkspaceID: fromOptUUID(r.WorkspaceID),
			WorkspaceName: r.WorkspaceName, CreatedAt: r.CreatedAt.Time, ReadAt: optTime(r.ReadAt),
		}
		if err := json.Unmarshal(r.Data, &n.Data); err != nil {
			return service.NotificationPage{}, fmt.Errorf("decode notification %s: %w", n.ID, err)
		}
		n.Data.PersonName, n.Data.PersonEmail = r.ActorName, r.ActorEmail
		page.Notifications[i] = n
	}
	return page, nil
}

func (s *notificationStore) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	n, err := s.queries(ctx).MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{ID: toPgUUID(id), UserID: toPgUUID(userID)})
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrNotificationNotFound
	}
	return nil
}

func (s *notificationStore) MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).MarkAllNotificationsRead(ctx, toPgUUID(userID))
	return int(n), err
}

func (s *notificationStore) Settle(ctx context.Context, kind service.NotificationKind, subjectID uuid.UUID) ([]uuid.UUID, error) {
	return owners(s.queries(ctx).SettleNotifications(ctx, sqlc.SettleNotificationsParams{SubjectID: toPgUUID(subjectID), Kind: string(kind)}))
}

func (s *notificationStore) SettleStale(ctx context.Context, workspaceID uuid.UUID) ([]uuid.UUID, error) {
	return owners(s.queries(ctx).SettleStaleNotifications(ctx, toPgUUID(workspaceID)))
}

// owners are the people in rows, each once.
func owners(rows []pgtype.UUID, err error) ([]uuid.UUID, error) {
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, row := range rows {
		if id := uuid.UUID(row.Bytes); !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *notificationStore) DeleteAllFor(ctx context.Context, workspaceID, userID uuid.UUID) error {
	return s.queries(ctx).DeleteWorkspaceNotifications(ctx, sqlc.DeleteWorkspaceNotificationsParams{
		WorkspaceID: toPgUUID(workspaceID), UserID: toPgUUID(userID),
	})
}

func (s *notificationStore) Purge(ctx context.Context, before time.Time) (int64, error) {
	return s.queries(ctx).PurgeNotifications(ctx, pgtype.Timestamptz{Time: before, Valid: true})
}

func (s *notificationStore) Preferences(ctx context.Context, userID uuid.UUID) (map[service.NotificationKind]bool, error) {
	rows, err := s.queries(ctx).ListNotificationPreferences(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make(map[service.NotificationKind]bool, len(rows))
	for i := range rows {
		out[service.NotificationKind(rows[i].Kind)] = rows[i].Email
	}
	return out, nil
}

func (s *notificationStore) SetPreference(ctx context.Context, userID uuid.UUID, kind service.NotificationKind, email bool) error {
	return s.queries(ctx).SetNotificationPreference(ctx, sqlc.SetNotificationPreferenceParams{
		UserID: toPgUUID(userID), Kind: string(kind), Email: email,
	})
}

func (s *notificationStore) EmailMuted(ctx context.Context, kind service.NotificationKind, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.queries(ctx).ListEmailMuted(ctx, sqlc.ListEmailMutedParams{Kind: string(kind), UserIds: toPgUUIDs(userIDs)})
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, len(rows))
	for i, id := range rows {
		out[i] = uuid.UUID(id.Bytes)
	}
	return out, nil
}
