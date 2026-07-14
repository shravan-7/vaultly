package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/pkg/logger"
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

	// ErrInvalidPasswordResetToken is returned when a password reset token is invalid or expired
	ErrInvalidPasswordResetToken = errors.New("invalid or expired password reset token")

	// ErrInvalidEmailVerificationToken is returned when an email verification token is invalid or expired
	ErrInvalidEmailVerificationToken = errors.New("invalid or expired email verification token")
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

	// UpdateUserPassword updates a user's password hash.
	UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error)

	// CreatePasswordResetToken creates a new password reset token.
	CreatePasswordResetToken(ctx context.Context, arg sqlc.CreatePasswordResetTokenParams) (sqlc.PasswordReset, error)

	// GetPasswordResetTokenByHash retrieves a password reset token by its hash.
	// Returns ErrUserNotFound if token doesn't exist, is used, or is expired.
	GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (sqlc.PasswordReset, error)

	// MarkPasswordResetTokenUsed marks a password reset token as used.
	MarkPasswordResetTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.PasswordReset, error)

	// RevokeAllUserPasswordResetTokens marks all pending password reset tokens as used.
	RevokeAllUserPasswordResetTokens(ctx context.Context, userID pgtype.UUID) error

	// CreateEmailVerificationToken creates a new email verification token.
	CreateEmailVerificationToken(ctx context.Context, arg sqlc.CreateEmailVerificationTokenParams) (sqlc.EmailVerificationToken, error)

	// GetEmailVerificationTokenByHash retrieves an email verification token by its hash.
	// Returns ErrUserNotFound if token doesn't exist, is used, or is expired.
	GetEmailVerificationTokenByHash(ctx context.Context, tokenHash string) (sqlc.EmailVerificationToken, error)

	// MarkEmailVerificationTokenUsed marks an email verification token as used.
	MarkEmailVerificationTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.EmailVerificationToken, error)

	// VerifyUserEmail marks a user's email as verified.
	VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error)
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
	token, err := opaquetoken.Generate(ttl)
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

// RefreshAccessToken validates a refresh token by its plain value and issues a new access token.
// Looks up the token by hash, enabling silent refresh flows without requiring access token.
// Implements token rotation: the old token is revoked and a new one is issued.
// If a revoked token is presented (replay detection), returns ErrRefreshTokenReused.
func (s *UserService) RefreshAccessToken(ctx context.Context, plainToken string, ttl time.Duration, ipAddress, userAgent string) (uuid.UUID, *RefreshTokenData, error) {
	// Hash the plain token to look it up in the database.
	// A malformed (non-hex) token is treated as invalid, not a server error.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return uuid.Nil, nil, ErrInvalidRefreshToken
	}

	// Look up the refresh token by hash
	storedToken, err := s.repo.GetRefreshTokenByHash(ctx, tokenHash)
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

// PasswordResetTokenData contains the data needed to return a password reset token.
type PasswordResetTokenData struct {
	Token     string    // Plain token (sent via email)
	ExpiresAt time.Time // Token expiration time
}

// RequestPasswordReset initiates a password reset flow for a user.
// Generates a reset token that should be sent via email.
// Always succeeds (even if email doesn't exist) to prevent account enumeration.
func (s *UserService) RequestPasswordReset(ctx context.Context, email string, ttl time.Duration) (*PasswordResetTokenData, error) {
	// Check if user exists
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// Don't reveal if email exists - return success with no token
			// This prevents account enumeration
			return nil, nil
		}
		return nil, err
	}

	// Generate a password reset token
	token, err := s.CreatePasswordResetToken(ctx, uuid.UUID(user.ID.Bytes), ttl)
	if err != nil {
		return nil, err
	}

	return token, nil
}

// CreatePasswordResetToken creates a new password reset token for a user.
// Note: Structurally similar to CreateEmailVerificationToken but serves a different
// security purpose with different token type and repository method.
func (s *UserService) CreatePasswordResetToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (*PasswordResetTokenData, error) {
	// Generate the token
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	// Store the hash in the database
	_, err = s.repo.CreatePasswordResetToken(ctx, sqlc.CreatePasswordResetTokenParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		TokenHash: token.Hash,
		ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true},
	})
	if err != nil {
		return nil, err
	}

	return &PasswordResetTokenData{
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	}, nil
}

// ResetPassword validates a reset token and updates the user's password.
// Also revokes all refresh tokens for security (per security spec).
func (s *UserService) ResetPassword(ctx context.Context, plainToken, newPassword string) error {
	// Hash the opaque token for lookup. A malformed token is treated the same as
	// an invalid/expired/used one — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return ErrInvalidPasswordResetToken
	}

	// Look up the reset token
	storedToken, err := s.repo.GetPasswordResetTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidPasswordResetToken
		}
		return err
	}

	// Hash the new password
	hashedPassword, err := password.HashPassword(newPassword)
	if err != nil {
		return err
	}

	// Update the user's password
	_, err = s.repo.UpdateUserPassword(ctx, storedToken.UserID, hashedPassword)
	if err != nil {
		return err
	}

	// Mark the reset token as used
	_, markErr := s.repo.MarkPasswordResetTokenUsed(ctx, storedToken.ID)
	if markErr != nil {
		// Log warning but don't fail - password was already updated
		// The token will expire naturally
		logger.Warn("failed to mark password reset token as used",
			zap.Error(markErr),
			zap.String("token_id", uuid.UUID(storedToken.ID.Bytes).String()))
	}

	// Revoke all pending password reset tokens for this user
	revokeErr := s.repo.RevokeAllUserPasswordResetTokens(ctx, storedToken.UserID)
	if revokeErr != nil {
		// Log warning but don't fail - password was already updated
		// Tokens will expire naturally
		logger.Warn("failed to revoke pending password reset tokens",
			zap.Error(revokeErr),
			zap.String("user_id", uuid.UUID(storedToken.UserID.Bytes).String()))
	}

	// Revoke all refresh tokens for security (per security spec 3.5)
	revokeTokensErr := s.repo.RevokeAllUserRefreshTokens(ctx, storedToken.UserID)
	if revokeTokensErr != nil {
		// Log warning but don't fail - password was already updated
		// Tokens will expire naturally or be invalidated on next use
		logger.Warn("failed to revoke refresh tokens after password reset",
			zap.Error(revokeTokensErr),
			zap.String("user_id", uuid.UUID(storedToken.UserID.Bytes).String()))
	}

	return nil
}

// EmailVerificationTokenData contains the data needed to return an email verification token.
type EmailVerificationTokenData struct {
	Token     string    // Plain token (sent via email)
	ExpiresAt time.Time // Token expiration time
}

// RequestEmailVerification generates a new email verification token for a user.
// Returns an error if the user is not found, but still succeeds if email is already verified.
func (s *UserService) RequestEmailVerification(ctx context.Context, email string, ttl time.Duration) (*EmailVerificationTokenData, error) {
	// Check if user exists
	user, err := s.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	// Check if already verified - if so, still allow re-requesting (idempotent)
	// Generate a token regardless

	// Generate an email verification token
	token, err := s.CreateEmailVerificationToken(ctx, uuid.UUID(user.ID.Bytes), ttl)
	if err != nil {
		return nil, err
	}

	return token, nil
}

// CreateEmailVerificationToken creates a new email verification token for a user.
// Note: Structurally similar to CreatePasswordResetToken but serves a different
// security purpose with different token type and repository method.
func (s *UserService) CreateEmailVerificationToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (*EmailVerificationTokenData, error) {
	// Generate the token
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	// Store the hash in the database
	_, err = s.repo.CreateEmailVerificationToken(ctx, sqlc.CreateEmailVerificationTokenParams{
		UserID:    pgtype.UUID{Bytes: userID, Valid: true},
		TokenHash: token.Hash,
		ExpiresAt: pgtype.Timestamptz{Time: token.ExpiresAt, Valid: true},
	})
	if err != nil {
		return nil, err
	}

	return &EmailVerificationTokenData{
		Token:     token.Plain,
		ExpiresAt: token.ExpiresAt,
	}, nil
}

// VerifyEmail validates an email verification token and marks the user's email as verified.
func (s *UserService) VerifyEmail(ctx context.Context, plainToken string) (sqlc.User, error) {
	// Hash the opaque token for lookup. A malformed token is treated the same as
	// an invalid/expired/used one — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return sqlc.User{}, ErrInvalidEmailVerificationToken
	}

	// Look up the verification token
	storedToken, err := s.repo.GetEmailVerificationTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return sqlc.User{}, ErrInvalidEmailVerificationToken
		}
		return sqlc.User{}, err
	}

	// Mark the user's email as verified
	user, err := s.repo.VerifyUserEmail(ctx, storedToken.UserID)
	if err != nil {
		return sqlc.User{}, err
	}

	// Mark the verification token as used
	_, markErr := s.repo.MarkEmailVerificationTokenUsed(ctx, storedToken.ID)
	if markErr != nil {
		// Log warning but don't fail - email was already verified
		logger.Warn("failed to mark email verification token as used",
			zap.Error(markErr),
			zap.String("token_id", uuid.UUID(storedToken.ID.Bytes).String()),
			zap.String("user_id", uuid.UUID(storedToken.UserID.Bytes).String()))
	}

	return user, nil
}
