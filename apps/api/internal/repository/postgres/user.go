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

// userRepository implements service.UserRepository using sqlc-generated code.
type userRepository struct {
	q *sqlc.Queries
}

// NewUserRepository creates a new UserRepository backed by postgres/sqlc.
func NewUserRepository(pool *database.Pool) service.UserRepository {
	return &userRepository{
		q: sqlc.New(pool),
	}
}

// toPgUUID converts a google/uuid to pgtype.UUID for database queries.
func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

// CreateUser creates a new user in the database.
func (r *userRepository) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	params := sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
	}
	return r.q.CreateUser(ctx, params)
}

// GetUserByEmail retrieves a user by email.
// Returns service.ErrUserNotFound if no active user exists.
func (r *userRepository) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	user, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

// GetUserByID retrieves a user by ID.
func (r *userRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	user, err := r.q.GetUserByID(ctx, toPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}
