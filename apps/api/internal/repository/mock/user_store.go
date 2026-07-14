package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// UserStore is an in-memory implementation of service.UserStore for testing.
// It is safe for concurrent use.
type UserStore struct {
	mu           sync.RWMutex
	users        map[uuid.UUID]sqlc.User
	usersByEmail map[string]*sqlc.User
}

// NewUserStore creates a new in-memory user store.
func NewUserStore() *UserStore {
	return &UserStore{
		users:        make(map[uuid.UUID]sqlc.User),
		usersByEmail: make(map[string]*sqlc.User),
	}
}

func (s *UserStore) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.usersByEmail[email]; exists {
		return sqlc.User{}, service.ErrUserAlreadyExists
	}

	id := uuid.New()
	now := time.Now()
	user := sqlc.User{
		ID:           pgtype.UUID{Bytes: id, Valid: true},
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
		CreatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
	}

	s.users[id] = user
	s.usersByEmail[email] = &user
	return user, nil
}

func (s *UserStore) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.usersByEmail[email]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return *user, nil
}

func (s *UserStore) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.users[userID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return user, nil
}

func (s *UserStore) UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	user, exists := s.users[userIDUUID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}

	user.PasswordHash = pgtype.Text{String: passwordHash, Valid: true}
	user.UpdatedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}

	s.users[userIDUUID] = user
	if s.usersByEmail[user.Email] != nil {
		s.usersByEmail[user.Email].PasswordHash = user.PasswordHash
		s.usersByEmail[user.Email].UpdatedAt = user.UpdatedAt
	}
	return user, nil
}

func (s *UserStore) VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	user, exists := s.users[userIDUUID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}

	now := time.Now()
	user.EmailVerifiedAt = pgtype.Timestamptz{Time: now, Valid: true}
	user.UpdatedAt = pgtype.Timestamptz{Time: now, Valid: true}

	s.users[userIDUUID] = user
	if s.usersByEmail[user.Email] != nil {
		s.usersByEmail[user.Email].EmailVerifiedAt = user.EmailVerifiedAt
		s.usersByEmail[user.Email].UpdatedAt = user.UpdatedAt
	}
	return user, nil
}
