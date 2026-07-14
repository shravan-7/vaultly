package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type userStore struct {
	q *sqlc.Queries
}

// NewUserStore creates a UserStore backed by postgres/sqlc.
func NewUserStore(pool *database.Pool) service.UserStore {
	return &userStore{q: sqlc.New(pool)}
}

// toPgUUID converts a google/uuid to pgtype.UUID for database queries.
func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func (s *userStore) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	return s.q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
	})
}

func (s *userStore) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

func (s *userStore) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	user, err := s.q.GetUserByID(ctx, toPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

func (s *userStore) UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error) {
	user, err := s.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

func (s *userStore) VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error) {
	user, err := s.q.VerifyUserEmail(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}
