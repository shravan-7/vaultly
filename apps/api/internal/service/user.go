package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/pkg/refreshtoken"
)

var (
	// ErrUserNotFound is returned when a user cannot be found by email or ID
	ErrUserNotFound = errors.New("user not found")

	// ErrUserAlreadyExists is returned when attempting to create a user with an existing email
	ErrUserAlreadyExists = errors.New("user already exists")

	// ErrInvalidCredentials is returned when login credentials are incorrect
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrInvalidRefreshToken is returned when a refresh token is invalid or expired
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")

	// ErrRefreshTokenReused is returned when a revoked refresh token is reused (potential theft)
	ErrRefreshTokenReused = errors.New("refresh token was revoked - possible theft")
)

// RefreshTokenData contains the data needed to return a refresh token
type RefreshTokenData struct {
	ID        uuid.UUID
	Token     string
	ExpiresAt time.Time
}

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

	// CreateRefreshToken stores a new refresh token hash in the database.
	CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error)

	// GetRefreshTokenByHash retrieves a refresh token by its hash.
	// Returns ErrUserNotFound if token doesn't exist, is revoked, or is expired.
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error)

	// RevokeRefreshToken marks a refresh token as revoked.
	RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error)

	// RevokeAllUserRefreshTokens revokes all active refresh tokens for a user.
	RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error

	// GetRefreshTokenByID retrieves a refresh token by its ID.
	GetRefreshTokenByID(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error)
}

// UserService handles business logic related to users and authentication.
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

// CreateRefreshToken generates and stores a new refresh token for a user.
func (s *UserService) CreateRefreshToken(ctx context.Context, userID uuid.UUID, ttl time.Duration, ipAddress, userAgent string) (*RefreshTokenData, error) {
	// Generate the token
	token, err := refreshtoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	// Store the hash in the database
	// Note: ipAddress is omitted for now - requires netip.Addr conversion
	createdToken, err := s.repo.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		TokenHash: token.Hash,
		ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true},
		IpAddress: nil,
		UserAgent: pgtype.Text{String: userAgent, Valid: userAgent != ""},
	})
	if err != nil {
		return nil, err
	}

	return &RefreshTokenData{
		ID:        uuid.UUID(createdToken.ID.Bytes),
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	}, nil
}

// RefreshAccessToken validates a refresh token and issues a new access token.
// Implements token rotation: the old token is revoked and a new one is issued.
// If a revoked token is presented (replay detection), returns ErrRefreshTokenReused.
func (s *UserService) RefreshAccessToken(ctx context.Context, tokenID uuid.UUID, plainToken string, ttl time.Duration, ipAddress, userAgent string) (uuid.UUID, *RefreshTokenData, error) {
	// Look up the refresh token by ID
	storedToken, err := s.repo.GetRefreshTokenByID(ctx, pgtype.UUID{Bytes: tokenID, Valid: true})
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return uuid.Nil, nil, ErrInvalidRefreshToken
		}
		return uuid.Nil, nil, err
	}

	// Check if token is already revoked (replay attack detection)
	if storedToken.RevokedAt.Valid {
		// Token was already used - potential theft, revoke all tokens for this user
		if revokeErr := s.repo.RevokeAllUserRefreshTokens(ctx, storedToken.UserID); revokeErr != nil {
			// Return wrapped error - revocation failed but replay was still detected
			return uuid.Nil, nil, fmt.Errorf("%w: failed to revoke all tokens: %w", ErrRefreshTokenReused, revokeErr)
		}
		return uuid.Nil, nil, ErrRefreshTokenReused
	}

	// Check if token is expired
	if storedToken.ExpiresAt.Time.Before(time.Now()) {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	// Validate the plain token against the stored hash
	if !refreshtoken.Validate(plainToken, storedToken.TokenHash) {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	// Revoke the old token
	_, err = s.repo.RevokeRefreshToken(ctx, storedToken.ID)
	if err != nil {
		return uuid.Nil, nil, err
	}

	// Create a new refresh token
	userID := uuid.UUID(storedToken.UserID.Bytes)
	newToken, err := s.CreateRefreshToken(ctx, userID, ttl, ipAddress, userAgent)
	if err != nil {
		return uuid.Nil, nil, err
	}

	return userID, newToken, nil
}

// GetUser retrieves a user by email.
func (s *UserService) GetUser(ctx context.Context, email string) (sqlc.User, error) {
	return s.repo.GetUserByEmail(ctx, email)
}

// GetUserByID retrieves a user by ID.
func (s *UserService) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

// RevokeRefreshToken revokes a specific refresh token by ID.
func (s *UserService) RevokeRefreshToken(ctx context.Context, tokenID uuid.UUID) error {
	_, err := s.repo.RevokeRefreshToken(ctx, pgtype.UUID{Bytes: tokenID, Valid: true})
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidRefreshToken
		}
		return err
	}
	return nil
}
