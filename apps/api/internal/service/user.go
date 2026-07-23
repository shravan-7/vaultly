package service

import (
	"context"
	"errors"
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
	// ErrUserNotFound is returned when a user (or, generically, a stored row)
	// cannot be found by its lookup key. Stores return it; services translate
	// it into domain-specific errors.
	ErrUserNotFound = errors.New("user not found")

	// ErrUserAlreadyExists is returned when attempting to create a user with an existing email.
	ErrUserAlreadyExists = errors.New("user already exists")

	// ErrInvalidCredentials is returned when login credentials are incorrect.
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrInvalidPasswordResetToken is returned when a password reset token is invalid or expired.
	ErrInvalidPasswordResetToken = errors.New("invalid or expired password reset token")

	// ErrInvalidEmailVerificationToken is returned when an email verification token is invalid or expired.
	ErrInvalidEmailVerificationToken = errors.New("invalid or expired email verification token")
)

// PasswordResetTokenData contains the data needed to return a password reset token.
type PasswordResetTokenData struct {
	Token     string    // Plain token (sent via email)
	ExpiresAt time.Time // Token expiration time
}

// EmailVerificationTokenData contains the data needed to return an email verification token.
type EmailVerificationTokenData struct {
	Token     string    // Plain token (sent via email)
	ExpiresAt time.Time // Token expiration time
}

// UserService handles business logic related to users and the cross-facet
// auth orchestrations (password reset, email verification). It depends on a
// narrow UserStore and SingleUseTokenStore, and on RefreshTokenService for the
// password-reset cascade that revokes all sessions.
//
// Refresh-token issuance/rotation lives in RefreshTokenService, not here.
type UserService struct {
	users   UserStore
	tokens  SingleUseTokenStore
	refresh *RefreshTokenService
	hasher  *password.Hasher
}

// NewUserService creates a UserService over the given stores, refresh service,
// and password hasher. The hasher owns the Argon2id cost parameters used to
// hash and verify user passwords (see ADR-018).
func NewUserService(users UserStore, tokens SingleUseTokenStore, refresh *RefreshTokenService, hasher *password.Hasher) *UserService {
	return &UserService{
		users:   users,
		tokens:  tokens,
		refresh: refresh,
		hasher:  hasher,
	}
}

// RegisterUser creates a new user account.
// The password is hashed before being stored in the database.
func (s *UserService) RegisterUser(ctx context.Context, email, plainPassword, fullName string) (sqlc.User, error) {
	// Check if user already exists
	_, err := s.users.GetUserByEmail(ctx, email)
	if err == nil {
		return sqlc.User{}, ErrUserAlreadyExists
	}
	if !errors.Is(err, ErrUserNotFound) {
		return sqlc.User{}, err
	}

	hashedPassword, err := s.hasher.Hash(plainPassword)
	if err != nil {
		return sqlc.User{}, err
	}

	return s.users.CreateUser(ctx, email, hashedPassword, fullName)
}

// Login authenticates a user with email and password.
// Returns the user if credentials are valid, or an error otherwise.
func (s *UserService) Login(ctx context.Context, email, plainPassword string) (sqlc.User, error) {
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return sqlc.User{}, ErrInvalidCredentials
		}
		return sqlc.User{}, err
	}

	if !s.hasher.Check(plainPassword, user.PasswordHash.String) {
		return sqlc.User{}, ErrInvalidCredentials
	}

	return user, nil
}

// GetUser retrieves a user by email.
func (s *UserService) GetUser(ctx context.Context, email string) (sqlc.User, error) {
	return s.users.GetUserByEmail(ctx, email)
}

// GetUserByID retrieves a user by ID.
func (s *UserService) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	return s.users.GetUserByID(ctx, userID)
}

// RequestPasswordReset initiates a password reset flow for a user.
// Generates a reset token that should be sent via email.
// Always succeeds (even if email doesn't exist) to prevent account enumeration.
func (s *UserService) RequestPasswordReset(ctx context.Context, email string, ttl time.Duration) (*PasswordResetTokenData, error) {
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// Don't reveal if email exists - return success with no token.
			// This prevents account enumeration.
			return nil, nil
		}
		return nil, err
	}

	return s.CreatePasswordResetToken(ctx, uuid.UUID(user.ID.Bytes), ttl)
}

// CreatePasswordResetToken creates a new password reset token for a user.
func (s *UserService) CreatePasswordResetToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (*PasswordResetTokenData, error) {
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	if _, err := s.tokens.Create(ctx, KindPasswordReset, userID, token.Hash, token.ExpiresAt); err != nil {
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

	storedToken, err := s.tokens.GetActiveByHash(ctx, KindPasswordReset, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return ErrInvalidPasswordResetToken
		}
		return err
	}

	hashedPassword, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}

	// Update the user's password
	if _, err := s.users.UpdateUserPassword(ctx, pgtype.UUID{Bytes: storedToken.UserID, Valid: true}, hashedPassword); err != nil {
		return err
	}

	// Mark the reset token as used
	if markErr := s.tokens.MarkUsed(ctx, KindPasswordReset, storedToken.ID); markErr != nil {
		// Log warning but don't fail - password was already updated.
		// The token will expire naturally.
		logger.Warn("failed to mark password reset token as used",
			zap.Error(markErr),
			zap.String("token_id", storedToken.ID.String()))
	}

	// Revoke all pending password reset tokens for this user
	if revokeErr := s.tokens.RevokeAllForUser(ctx, KindPasswordReset, storedToken.UserID); revokeErr != nil {
		// Log warning but don't fail - password was already updated.
		// Tokens will expire naturally.
		logger.Warn("failed to revoke pending password reset tokens",
			zap.Error(revokeErr),
			zap.String("user_id", storedToken.UserID.String()))
	}

	// Revoke all refresh tokens for security (per security spec 3.5)
	if revokeErr := s.refresh.RevokeAllForUser(ctx, storedToken.UserID); revokeErr != nil {
		// Log warning but don't fail - password was already updated.
		// Tokens will expire naturally or be invalidated on next use.
		logger.Warn("failed to revoke refresh tokens after password reset",
			zap.Error(revokeErr),
			zap.String("user_id", storedToken.UserID.String()))
	}

	return nil
}

// RequestEmailVerification generates a new email verification token for a user.
// Returns an error if the user is not found, but still succeeds if email is already verified.
func (s *UserService) RequestEmailVerification(ctx context.Context, email string, ttl time.Duration) (*EmailVerificationTokenData, error) {
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return s.CreateEmailVerificationToken(ctx, uuid.UUID(user.ID.Bytes), ttl)
}

// CreateEmailVerificationToken creates a new email verification token for a user.
func (s *UserService) CreateEmailVerificationToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (*EmailVerificationTokenData, error) {
	token, err := opaquetoken.Generate(ttl)
	if err != nil {
		return nil, err
	}

	if _, err := s.tokens.Create(ctx, KindEmailVerification, userID, token.Hash, token.ExpiresAt); err != nil {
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

	storedToken, err := s.tokens.GetActiveByHash(ctx, KindEmailVerification, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return sqlc.User{}, ErrInvalidEmailVerificationToken
		}
		return sqlc.User{}, err
	}

	// Mark the user's email as verified
	user, err := s.users.VerifyUserEmail(ctx, pgtype.UUID{Bytes: storedToken.UserID, Valid: true})
	if err != nil {
		return sqlc.User{}, err
	}

	// Mark the verification token as used
	if markErr := s.tokens.MarkUsed(ctx, KindEmailVerification, storedToken.ID); markErr != nil {
		// Log warning but don't fail - email was already verified.
		logger.Warn("failed to mark email verification token as used",
			zap.Error(markErr),
			zap.String("token_id", storedToken.ID.String()),
			zap.String("user_id", storedToken.UserID.String()))
	}

	return user, nil
}
