package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// UserStore is an in-memory implementation of service.UserStore for testing.
// It is safe for concurrent use.
type UserStore struct {
	mu           sync.RWMutex
	users        map[uuid.UUID]service.User
	usersByEmail map[string]*service.User
}

// NewUserStore creates a new in-memory user store.
func NewUserStore() *UserStore {
	return &UserStore{
		users:        make(map[uuid.UUID]service.User),
		usersByEmail: make(map[string]*service.User),
	}
}

func (s *UserStore) CreateUser(_ context.Context, email, passwordHash, fullName string) (service.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.usersByEmail[email]; exists {
		return service.User{}, service.ErrUserAlreadyExists
	}

	id := uuid.New()
	user := service.User{
		ID:           id,
		Email:        email,
		PasswordHash: passwordHash,
		FullName:     fullName,
		CreatedAt:    time.Now(),
	}

	s.users[id] = user
	s.usersByEmail[email] = &user
	return user, nil
}

func (s *UserStore) GetUserByEmail(_ context.Context, email string) (service.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.usersByEmail[email]
	if !exists {
		return service.User{}, service.ErrUserNotFound
	}
	return *user, nil
}

func (s *UserStore) GetUserByID(_ context.Context, userID uuid.UUID) (service.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.users[userID]
	if !exists {
		return service.User{}, service.ErrUserNotFound
	}
	return user, nil
}

func (s *UserStore) UpdateUserPassword(_ context.Context, userID uuid.UUID, passwordHash string) (service.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[userID]
	if !exists {
		return service.User{}, service.ErrUserNotFound
	}

	user.PasswordHash = passwordHash
	s.users[userID] = user
	if byEmail := s.usersByEmail[user.Email]; byEmail != nil {
		byEmail.PasswordHash = passwordHash
	}
	return user, nil
}

func (s *UserStore) VerifyUserEmail(_ context.Context, userID uuid.UUID) (service.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[userID]
	if !exists {
		return service.User{}, service.ErrUserNotFound
	}

	user.EmailVerified = true
	s.users[userID] = user
	if byEmail := s.usersByEmail[user.Email]; byEmail != nil {
		byEmail.EmailVerified = true
	}
	return user, nil
}
