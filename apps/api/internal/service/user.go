package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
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
// narrow UserStore and SingleUseTokenStore, and on RefreshTokenService and
// AccessTokenService for the password-reset cascade that revokes all sessions
// and all outstanding access tokens.
//
// Refresh-token issuance/rotation lives in RefreshTokenService, not here.
type UserService struct {
	users        UserStore
	tokens       SingleUseTokenStore
	refresh      *RefreshTokenService
	accessTokens *AccessTokenService
	hasher       *password.Hasher
	tx           Transactor
	log          *zap.Logger
}

// NewUserService creates a UserService over the given stores, refresh service,
// access-token revocation service, and password hasher. tx runs the
// password-reset cascade atomically (see ADR-019); the hasher owns the Argon2id
// cost parameters used to hash and verify user passwords (see ADR-018). log
// receives non-fatal warnings (e.g. a verification token that could not be
// marked used after a successful verify).
func NewUserService(users UserStore, tokens SingleUseTokenStore, refresh *RefreshTokenService, accessTokens *AccessTokenService, hasher *password.Hasher, tx Transactor, log *zap.Logger) *UserService {
	return &UserService{
		users:        users,
		tokens:       tokens,
		refresh:      refresh,
		accessTokens: accessTokens,
		hasher:       hasher,
		tx:           tx,
		log:          log,
	}
}

// RegisterUser creates a new user account.
// The password is hashed before being stored in the database.
func (s *UserService) RegisterUser(ctx context.Context, email, plainPassword, fullName string) (User, error) {
	// Check if user already exists
	_, err := s.users.GetUserByEmail(ctx, email)
	if err == nil {
		return User{}, ErrUserAlreadyExists
	}
	if !errors.Is(err, ErrUserNotFound) {
		return User{}, err
	}

	hashedPassword, err := s.hasher.Hash(plainPassword)
	if err != nil {
		return User{}, err
	}

	return s.users.CreateUser(ctx, email, hashedPassword, fullName)
}

// Login authenticates a user with email and password.
// Returns the user if credentials are valid, or an error otherwise.
func (s *UserService) Login(ctx context.Context, email, plainPassword string) (User, error) {
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidCredentials
		}
		return User{}, err
	}

	if !s.hasher.Check(plainPassword, user.PasswordHash) {
		return User{}, ErrInvalidCredentials
	}

	return user, nil
}

// GetUser retrieves a user by email.
func (s *UserService) GetUser(ctx context.Context, email string) (User, error) {
	return s.users.GetUserByEmail(ctx, email)
}

// GetUserByID retrieves a user by ID.
func (s *UserService) GetUserByID(ctx context.Context, userID uuid.UUID) (User, error) {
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

	return s.CreatePasswordResetToken(ctx, user.ID, ttl)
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

// ResetPassword validates a reset token and updates the user's password, then
// invalidates the token and revokes every active session.
//
// The password change, the reset-token invalidation, and the session revocation
// are the same class of multi-write operation ADR-017 made atomic for rotation:
// they run inside one transaction so a crash or write error between them can
// never leave a changed password with a still-valid reset token or lingering
// sessions (SECURITY.md §3.5). Today the five writes — update the password, mark
// the token used, revoke its sibling reset tokens, set the access-token cutoff,
// revoke all refresh tokens — all enlist via the context-propagated tx, across
// userStore, singleUseTokenStore, accessTokenStore, and refreshTokenStore. A
// failure rolls back the whole cascade, including the password change. See
// ADR-019 and ADR-024.
//
// The token lookup and the (slow, memory-hard) Argon2id hash stay outside the
// transaction: they make no writes, and computing Argon2id while holding a tx
// open would needlessly pin a connection for tens of milliseconds.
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

	userID := storedToken.UserID

	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		// 1. Update the user's password.
		if _, err := s.users.UpdateUserPassword(ctx, userID, hashedPassword); err != nil {
			return err
		}

		// 2. Mark the consumed reset token used so it cannot be replayed.
		if err := s.tokens.MarkUsed(ctx, KindPasswordReset, storedToken.ID); err != nil {
			return err
		}

		// 3. Revoke this user's remaining pending reset tokens.
		if err := s.tokens.RevokeAllForUser(ctx, KindPasswordReset, storedToken.UserID); err != nil {
			return err
		}

		// 4. Revoke every access token already issued (ADR-024, #45). Without
		// this, a stolen access token would outlive the password change by up to
		// its TTL. Same tx, so the cutoff never commits without the password change.
		if err := s.accessTokens.RevokeAllForUser(ctx, storedToken.UserID); err != nil {
			return err
		}

		// 5. Revoke all refresh tokens — a password change ends every session
		// (SECURITY.md §3.5). RevokeAllForUser forwards the tx context to the
		// refresh store, so this enlists in the same transaction.
		if err := s.refresh.RevokeAllForUser(ctx, storedToken.UserID); err != nil {
			return err
		}

		return nil
	})
}

// RequestEmailVerification generates a new email verification token for a user.
// Like RequestPasswordReset it is enumeration-safe (#44): an unknown email
// returns (nil, nil), not ErrUserNotFound, so callers cannot distinguish it from
// a known one. It still succeeds if the email is already verified.
func (s *UserService) RequestEmailVerification(ctx context.Context, email string, ttl time.Duration) (*EmailVerificationTokenData, error) {
	user, err := s.users.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// Don't reveal if email exists - return success with no token.
			return nil, nil
		}
		return nil, err
	}

	return s.CreateEmailVerificationToken(ctx, user.ID, ttl)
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
func (s *UserService) VerifyEmail(ctx context.Context, plainToken string) (User, error) {
	// Hash the opaque token for lookup. A malformed token is treated the same as
	// an invalid/expired/used one — uniform handling avoids a token-format oracle.
	tokenHash, err := opaquetoken.Hash(plainToken)
	if err != nil {
		return User{}, ErrInvalidEmailVerificationToken
	}

	storedToken, err := s.tokens.GetActiveByHash(ctx, KindEmailVerification, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return User{}, ErrInvalidEmailVerificationToken
		}
		return User{}, err
	}

	// Mark the user's email as verified
	user, err := s.users.VerifyUserEmail(ctx, storedToken.UserID)
	if err != nil {
		return User{}, err
	}

	// Mark the verification token as used
	if markErr := s.tokens.MarkUsed(ctx, KindEmailVerification, storedToken.ID); markErr != nil {
		// Log warning but don't fail - email was already verified.
		s.log.Warn("failed to mark email verification token as used",
			zap.Error(markErr),
			zap.String("token_id", storedToken.ID.String()),
			zap.String("user_id", storedToken.UserID.String()))
	}

	return user, nil
}
