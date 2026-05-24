package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/password"
)

var (
	// ErrUserNotFound is returned when a user cannot be found by email or ID
	ErrUserNotFound = errors.New("user not found")

	// ErrUserAlreadyExists is returned when attempting to create a user with an existing email
	ErrUserAlreadyExists = errors.New("user already exists")

	// ErrInvalidCredentials is returned when login credentials are incorrect
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// UserRepository defines the interface for user data operations.
// Services depend on this interface, not the concrete implementation.
// This enables mocking for tests and swapping implementations.
type UserRepository interface {
	// CreateUser creates a new user with the given email, password hash, and full name.
	// Returns the created user or an error.
	CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error)

	// GetUserByEmail retrieves a user by their email address.
	// Returns ErrUserNotFound if no active user exists with the given email.
	GetUserByEmail(ctx context.Context, email string) (sqlc.User, error)

	// GetUserByID retrieves a user by their ID.
	// Returns ErrUserNotFound if no user exists with the given ID.
	GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error)
}

// UserService handles business logic related to users.
// It depends on the UserRepository interface, not a concrete implementation.
type UserService struct {
	repo UserRepository
}

// NewUserService creates a new UserService with the given repository.
func NewUserService(repo UserRepository) *UserService {
	return &UserService{
		repo: repo,
	}
}

// RegisterUser creates a new user account.
// The password is hashed before being stored in the database.
func (s *UserService) RegisterUser(ctx context.Context, email, plainPassword, fullName string) (sqlc.User, error) {
	// Check if user already exists
	_, err := s.repo.GetUserByEmail(ctx, email)
	if err == nil {
		return sqlc.User{}, ErrUserAlreadyExists
	}
	if !errors.Is(err, ErrUserNotFound) {
		return sqlc.User{}, err
	}

	// Hash the password before storing
	hashedPassword, err := password.HashPassword(plainPassword)
	if err != nil {
		return sqlc.User{}, err
	}

	// Create the user with hashed password
	return s.repo.CreateUser(ctx, email, hashedPassword, fullName)
}

// Login authenticates a user with email and password.
// Returns the user if credentials are valid, or an error otherwise.
func (s *UserService) Login(ctx context.Context, email, plainPassword string) (sqlc.User, error) {
	// Get the user by email
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return sqlc.User{}, ErrInvalidCredentials
		}
		return sqlc.User{}, err
	}

	// Verify password
	if !password.CheckPassword(plainPassword, user.PasswordHash.String) {
		return sqlc.User{}, ErrInvalidCredentials
	}

	return user, nil
}

// GetUser retrieves a user by email.
func (s *UserService) GetUser(ctx context.Context, email string) (sqlc.User, error) {
	return s.repo.GetUserByEmail(ctx, email)
}
