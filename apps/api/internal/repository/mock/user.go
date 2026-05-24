package mock

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// MockUserRepository is a fake implementation of UserRepository for testing.
// It stores users in memory rather than hitting a database.
type MockUserRepository struct {
	users   map[uuid.UUID]sqlc.User
	byEmail map[string]uuid.UUID
}

// NewMockUserRepository creates a new empty mock repository.
func NewMockUserRepository() *MockUserRepository {
	return &MockUserRepository{
		users:   make(map[uuid.UUID]sqlc.User),
		byEmail: make(map[string]uuid.UUID),
	}
}

// toPgUUID converts a google/uuid to pgtype.UUID for database compatibility.
func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

// CreateUser adds a user to the in-memory store.
func (m *MockUserRepository) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	id := uuid.New()
	user := sqlc.User{
		ID:       toPgUUID(id),
		Email:    email,
		FullName: fullName,
	}
	m.users[id] = user
	m.byEmail[email] = id
	return user, nil
}

// GetUserByEmail retrieves a user from the in-memory store.
func (m *MockUserRepository) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	userID, exists := m.byEmail[email]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	user, exists := m.users[userID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return user, nil
}

// GetUserByID retrieves a user by ID from the in-memory store.
func (m *MockUserRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	user, exists := m.users[userID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return user, nil
}
