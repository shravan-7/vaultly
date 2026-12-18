package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// sessionListStore is the postgres adapter for service.SessionListStore
// (Slice 7.3).
type sessionListStore struct {
	pool *database.Pool
}

// NewSessionListStore creates a SessionListStore backed by postgres.
func NewSessionListStore(pool *database.Pool) service.SessionListStore {
	return &sessionListStore{pool: pool}
}

func (s *sessionListStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *sessionListStore) ListSessions(ctx context.Context, userID uuid.UUID) ([]service.ActiveSession, error) {
	rows, err := s.queries(ctx).ListUserSessions(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]service.ActiveSession, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		session := service.ActiveSession{
			ID:         uuid.UUID(r.FamilyID.Bytes),
			StartedAt:  r.SessionStartedAt.Time,
			LastUsedAt: r.LastUsedAt.Time,
			UserAgent:  r.UserAgent.String,
		}
		if r.IpAddress != nil {
			session.IPAddress = r.IpAddress.String()
		}
		out = append(out, session)
	}
	return out, nil
}

// SignOutSession locks the family's live tokens first, so a refresh in
// flight finishes before the marking statement takes its snapshot. Run it
// inside a transaction (the service does).
func (s *sessionListStore) SignOutSession(ctx context.Context, userID, familyID uuid.UUID) (bool, error) {
	q := s.queries(ctx)
	if err := q.LockLiveSessionTokens(ctx, sqlc.LockLiveSessionTokensParams{UserID: toPgUUID(userID), FamilyID: toPgUUID(familyID)}); err != nil {
		return false, err
	}
	n, err := q.SignOutSession(ctx, sqlc.SignOutSessionParams{UserID: toPgUUID(userID), FamilyID: toPgUUID(familyID)})
	return n > 0, err
}

// SignOutOtherSessions locks every live token of the user's first, like
// SignOutSession. Run it inside a transaction.
func (s *sessionListStore) SignOutOtherSessions(ctx context.Context, userID, keep uuid.UUID) (int, error) {
	q := s.queries(ctx)
	if err := q.LockLiveSessionTokens(ctx, sqlc.LockLiveSessionTokensParams{UserID: toPgUUID(userID)}); err != nil {
		return 0, err
	}
	families, err := q.SignOutOtherSessions(ctx, sqlc.SignOutOtherSessionsParams{UserID: toPgUUID(userID), KeepFamily: toPgUUID(keep)})
	if err != nil {
		return 0, err
	}
	ended := map[uuid.UUID]struct{}{}
	for i := range families {
		ended[uuid.UUID(families[i].Bytes)] = struct{}{}
	}
	return len(ended), nil
}

func (s *sessionListStore) HasOtherDevice(ctx context.Context, userID uuid.UUID, deviceHash string) (bool, error) {
	return s.queries(ctx).HasOtherDevice(ctx, sqlc.HasOtherDeviceParams{UserID: toPgUUID(userID), DeviceHash: deviceHash})
}

func (s *sessionListStore) TouchDevice(ctx context.Context, userID uuid.UUID, deviceHash string) (bool, error) {
	return s.queries(ctx).TouchUserDevice(ctx, sqlc.TouchUserDeviceParams{UserID: toPgUUID(userID), DeviceHash: deviceHash})
}

func (s *sessionListStore) SetNotifyNewSignIn(ctx context.Context, userID uuid.UUID, on bool) (service.User, error) {
	u, err := s.queries(ctx).SetNotifyNewSignIn(ctx, sqlc.SetNotifyNewSignInParams{ID: toPgUUID(userID), Notify: on})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrUserNotFound
	}
	if err != nil {
		return service.User{}, err
	}
	return toUser(&u), nil
}
