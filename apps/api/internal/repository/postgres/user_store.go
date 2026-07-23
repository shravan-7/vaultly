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
	pool *database.Pool
}

// NewUserStore creates a UserStore backed by postgres/sqlc.
func NewUserStore(pool *database.Pool) service.UserStore {
	return &userStore{pool: pool}
}

// queries returns the sqlc Queries to run against: a transaction-bound Queries
// when the context carries one (i.e. inside RunInTx), otherwise the pool-bound
// Queries. This lets UserService.ResetPassword update the password as one write
// in a transaction that also spans the token stores, without the store interface
// knowing transactions exist — the same resolver refreshTokenStore uses.
func (s *userStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// toPgUUID converts a google/uuid to pgtype.UUID for database queries.
func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func (s *userStore) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	return s.queries(ctx).CreateUser(ctx, sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
	})
}

func (s *userStore) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	user, err := s.queries(ctx).GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

func (s *userStore) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	user, err := s.queries(ctx).GetUserByID(ctx, toPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

func (s *userStore) UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error) {
	user, err := s.queries(ctx).UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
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
	user, err := s.queries(ctx).VerifyUserEmail(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}
