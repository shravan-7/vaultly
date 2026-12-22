package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// accountStore is the postgres adapter for service.AccountStore (Slice 7.2).
type accountStore struct {
	pool *database.Pool
}

// NewAccountStore creates an AccountStore backed by postgres.
func NewAccountStore(pool *database.Pool) service.AccountStore {
	return &accountStore{pool: pool}
}

func (s *accountStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *accountStore) SetFullName(ctx context.Context, userID uuid.UUID, name string) (service.User, error) {
	u, err := s.queries(ctx).SetUserFullName(ctx, sqlc.SetUserFullNameParams{ID: toPgUUID(userID), FullName: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrUserNotFound
	}
	if err != nil {
		return service.User{}, err
	}
	return toUser(&u), nil
}

func (s *accountStore) StartEmailChange(ctx context.Context, userID uuid.UUID, newEmail, tokenHash string, expiresAt time.Time) error {
	q := s.queries(ctx)
	if err := q.RevokeEmailChangeTokens(ctx, toPgUUID(userID)); err != nil {
		return err
	}
	return q.CreateEmailChangeToken(ctx, sqlc.CreateEmailChangeTokenParams{
		UserID:    toPgUUID(userID),
		NewEmail:  newEmail,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
}

func (s *accountStore) RevokeEmailChanges(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).RevokeEmailChangeTokens(ctx, toPgUUID(userID))
}

func (s *accountStore) LockOwnedWorkspaces(ctx context.Context, userID uuid.UUID) error {
	return s.queries(ctx).LockOwnedWorkspaces(ctx, toPgUUID(userID))
}

func (s *accountStore) ClaimEmailChange(ctx context.Context, tokenHash string) (service.EmailChange, error) {
	row, err := s.queries(ctx).ClaimEmailChangeToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return service.EmailChange{}, service.ErrInvalidEmailChangeToken
	}
	if err != nil {
		return service.EmailChange{}, err
	}
	return service.EmailChange{UserID: uuid.UUID(row.UserID.Bytes), NewEmail: row.NewEmail}, nil
}

func (s *accountStore) SetEmail(ctx context.Context, userID uuid.UUID, email string) (service.User, error) {
	u, err := s.queries(ctx).SetUserEmail(ctx, sqlc.SetUserEmailParams{ID: toPgUUID(userID), Email: email})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.User{}, service.ErrUserNotFound
	}
	if _, unique := uniqueViolation(err); unique {
		return service.User{}, service.ErrEmailTaken
	}
	if err != nil {
		return service.User{}, err
	}
	return toUser(&u), nil
}

func (s *accountStore) OwnedWorkspacesWithOthers(ctx context.Context, userID uuid.UUID) ([]service.OwnedWorkspace, error) {
	rows, err := s.queries(ctx).ListOwnedWorkspacesWithOthers(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]service.OwnedWorkspace, 0, len(rows))
	for i := range rows {
		out = append(out, service.OwnedWorkspace{ID: uuid.UUID(rows[i].ID.Bytes), Name: rows[i].Name})
	}
	return out, nil
}

func (s *accountStore) WithdrawAllRequests(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := s.queries(ctx).WithdrawAllAccessRequestsBy(ctx, toPgUUID(userID))
	return int(n), err
}

// Erase removes what lets anyone sign in as the user or tells who they were,
// then tombstones the row (ADR-062). Run it inside the deletion's
// transaction, after everything that still reads the user's email.
func (s *accountStore) Erase(ctx context.Context, userID uuid.UUID) error {
	q := s.queries(ctx)
	id := toPgUUID(userID)
	for _, step := range []func(context.Context, pgtype.UUID) error{
		q.DeleteUserBackupCodes,
		q.DeleteUserPasskeys,
		q.DeleteUserOAuthAccounts,
		q.DeleteAllSavedFiltersForUser,
		q.DeleteUserNotifications,
		q.DeleteUserNotificationPreferences,
		q.RevokeUserPasswordResets,
		q.RevokeUserEmailVerifications,
		q.RevokeEmailChangeTokens,
		q.DeleteUserRefreshTokens,
		q.DeleteUserDevices,
	} {
		if err := step(ctx, id); err != nil {
			return err
		}
	}
	n, err := q.TombstoneUser(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrUserNotFound
	}
	return nil
}
