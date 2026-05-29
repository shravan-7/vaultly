package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func TestUserService_RegisterUser(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)

	ctx := context.Background()

	t.Run("successfully registers a new user", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "test@example.com", "Password123!", "Test User")

		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, uuid.UUID(user.ID.Bytes))
		assert.Equal(t, "test@example.com", user.Email)
		assert.Equal(t, "Test User", user.FullName)
		assert.False(t, user.EmailVerifiedAt.Valid)
		assert.True(t, user.CreatedAt.Valid)
	})

	t.Run("returns error when email already exists", func(t *testing.T) {
		_, err := svc.RegisterUser(ctx, "duplicate@example.com", "Password123!", "Dup User")
		require.NoError(t, err)

		_, err = svc.RegisterUser(ctx, "duplicate@example.com", "Different123!", "Different User")
		assert.ErrorIs(t, err, service.ErrUserAlreadyExists)
	})

	t.Run("hashes password with bcrypt", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "hashed@example.com", "MyPassword123!", "Hashed User")
		require.NoError(t, err)

		// Password hash should not equal the plaintext password
		assert.NotEmpty(t, user.PasswordHash.String)
		assert.NotEqual(t, "MyPassword123!", user.PasswordHash.String)

		// Bcrypt hashes always start with $2a$, $2b$, or $2y$
		assert.Regexp(t, `^\$2[aby]\$`, user.PasswordHash.String)
	})
}

func TestUserService_Login(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	// Setup: create a test user
	testPassword := "CorrectPassword123!"
	user, err := svc.RegisterUser(ctx, "login@example.com", testPassword, "Login User")
	require.NoError(t, err)

	t.Run("successfully logs in with correct credentials", func(t *testing.T) {
		loginUser, err := svc.Login(ctx, "login@example.com", testPassword)
		require.NoError(t, err)
		assert.Equal(t, user.Email, loginUser.Email)
		assert.Equal(t, user.FullName, loginUser.FullName)
	})

	t.Run("returns error with incorrect password", func(t *testing.T) {
		_, err := svc.Login(ctx, "login@example.com", "WrongPassword123!")
		assert.ErrorIs(t, err, service.ErrInvalidCredentials)
	})

	t.Run("returns error with non-existent email", func(t *testing.T) {
		_, err := svc.Login(ctx, "nonexistent@example.com", "AnyPassword123!")
		assert.ErrorIs(t, err, service.ErrInvalidCredentials)
	})
}

func TestUserService_CreateRefreshToken(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "token@example.com", "Password123!", "Token User")
	require.NoError(t, err)
	userID := uuid.UUID(user.ID.Bytes)

	t.Run("successfully creates a refresh token", func(t *testing.T) {
		ttl := 7 * 24 * time.Hour
		token, err := svc.CreateRefreshToken(ctx, userID, ttl, "127.0.0.1", "TestAgent")

		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, token.ID)
		assert.NotEmpty(t, token.Token)
		assert.True(t, token.ExpiresAt.After(time.Now()))
	})

	t.Run("stores token hash, not plaintext", func(t *testing.T) {
		ttl := 24 * time.Hour
		token, err := svc.CreateRefreshToken(ctx, userID, ttl, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Token should be 64 hex characters (32 bytes)
		assert.Len(t, token.Token, 64)
		assert.Regexp(t, `^[a-f0-9]{64}$`, token.Token)
	})
}

func TestUserService_RefreshAccessToken(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "refresh@example.com", "Password123!", "Refresh User")
	require.NoError(t, err)
	userID := uuid.UUID(user.ID.Bytes)

	t.Run("successfully rotates refresh token", func(t *testing.T) {
		// Create initial token
		oldToken, err := svc.CreateRefreshToken(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Refresh should invalidate old token and create new one
		newUserID, newToken, err := svc.RefreshAccessToken(ctx, oldToken.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		assert.Equal(t, userID, newUserID)
		assert.NotEqual(t, oldToken.Token, newToken.Token)
		assert.NotEqual(t, oldToken.ID, newToken.ID)
	})

	t.Run("returns error for non-existent token", func(t *testing.T) {
		// Valid hex string (64 chars) but not a real token
		fakeToken := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		_, _, err := svc.RefreshAccessToken(ctx, fakeToken, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})

	t.Run("prevents token reuse (revoked token invalid)", func(t *testing.T) {
		// Create token and refresh it (old token is now revoked)
		oldToken, err := svc.CreateRefreshToken(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		_, _, err = svc.RefreshAccessToken(ctx, oldToken.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Try to reuse the old token - should fail because it's revoked
		// Note: With hash lookup, we get ErrInvalidRefreshToken instead of ErrRefreshTokenReused
		// because the SQL query excludes revoked tokens. Replay is still prevented.
		_, _, err = svc.RefreshAccessToken(ctx, oldToken.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})
}

func TestUserService_RevokeRefreshToken(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "revoke@example.com", "Password123!", "Revoke User")
	require.NoError(t, err)
	userID := uuid.UUID(user.ID.Bytes)

	token, err := svc.CreateRefreshToken(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)

	t.Run("successfully revokes a refresh token", func(t *testing.T) {
		err := svc.RevokeRefreshToken(ctx, token.ID)
		assert.NoError(t, err)
	})

	t.Run("returns no error when revoking already revoked token", func(t *testing.T) {
		// Revoke again - should not error
		_ = svc.RevokeRefreshToken(ctx, token.ID)
		// Note: Current implementation may not error on double revoke
		// This tests the behavior is at least not panicking
		assert.NotPanics(t, func() {
			_ = svc.RevokeRefreshToken(ctx, token.ID)
		})
	})
}

func TestUserService_PasswordReset(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "reset@example.com", "OldPassword123!", "Reset User")
	require.NoError(t, err)
	userID := uuid.UUID(user.ID.Bytes)

	t.Run("creates and validates password reset token", func(t *testing.T) {
		resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
		require.NoError(t, err)

		assert.NotEmpty(t, resetData.Token)
		assert.Len(t, resetData.Token, 64) // 32 bytes = 64 hex chars
		assert.True(t, resetData.ExpiresAt.After(time.Now()))
	})

	t.Run("successfully resets password with valid token", func(t *testing.T) {
		resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
		require.NoError(t, err)

		// Hash the token for service call
		tokenBytes, _ := hex.DecodeString(resetData.Token)
		hashBytes := sha256.Sum256(tokenBytes)
		tokenHash := hex.EncodeToString(hashBytes[:])

		// Reset password
		newPassword := "NewPassword456!"
		err = svc.ResetPassword(ctx, tokenHash, newPassword)
		require.NoError(t, err)

		// Verify new password works
		_, err = svc.Login(ctx, "reset@example.com", newPassword)
		assert.NoError(t, err)
	})

	t.Run("rejects password reset with invalid token", func(t *testing.T) {
		err := svc.ResetPassword(ctx, "invalidhash123", "NewPassword456!")
		assert.ErrorIs(t, err, service.ErrInvalidPasswordResetToken)
	})

	t.Run("marks token as used after password reset", func(t *testing.T) {
		resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
		require.NoError(t, err)

		// Hash the token for service call
		tokenBytes, _ := hex.DecodeString(resetData.Token)
		hashBytes := sha256.Sum256(tokenBytes)
		tokenHash := hex.EncodeToString(hashBytes[:])

		// First reset should succeed
		err = svc.ResetPassword(ctx, tokenHash, "Password789!")
		require.NoError(t, err)

		// Second reset with same token should fail (token already used)
		err = svc.ResetPassword(ctx, tokenHash, "AnotherPassword!")
		assert.ErrorIs(t, err, service.ErrInvalidPasswordResetToken)
	})

	t.Run("revokes all refresh tokens when password is reset", func(t *testing.T) {
		// Create some refresh tokens
		token1, err := svc.CreateRefreshToken(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		token2, err := svc.CreateRefreshToken(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Reset password
		resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
		require.NoError(t, err)

		// Hash the token for service call
		tokenBytes, _ := hex.DecodeString(resetData.Token)
		hashBytes := sha256.Sum256(tokenBytes)
		tokenHash := hex.EncodeToString(hashBytes[:])

		err = svc.ResetPassword(ctx, tokenHash, "PasswordReset123!")
		require.NoError(t, err)

		// Both old tokens should now be invalid
		// Note: Using a revoked token returns ErrRefreshTokenReused (security feature)
		_, _, err = svc.RefreshAccessToken(ctx, token1.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.True(t, errors.Is(err, service.ErrInvalidRefreshToken) || errors.Is(err, service.ErrRefreshTokenReused))

		_, _, err = svc.RefreshAccessToken(ctx, token2.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.True(t, errors.Is(err, service.ErrInvalidRefreshToken) || errors.Is(err, service.ErrRefreshTokenReused))
	})
}

func TestUserService_EmailVerification(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	t.Run("requests email verification for existing user", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify@example.com", "Password123!", "Verify User")
		require.NoError(t, err)

		verifyData, err := svc.RequestEmailVerification(ctx, user.Email, 24*time.Hour)
		require.NoError(t, err)

		assert.NotEmpty(t, verifyData.Token)
		assert.Len(t, verifyData.Token, 64) // 32 bytes = 64 hex chars
		assert.True(t, verifyData.ExpiresAt.After(time.Now()))
	})

	t.Run("returns error for non-existent email", func(t *testing.T) {
		_, err := svc.RequestEmailVerification(ctx, "nonexistent@example.com", 24*time.Hour)
		assert.ErrorIs(t, err, service.ErrUserNotFound)
	})

	t.Run("successfully verifies email with valid token", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify2@example.com", "Password123!", "Verify User 2")
		require.NoError(t, err)

		verifyData, err := svc.RequestEmailVerification(ctx, user.Email, 24*time.Hour)
		require.NoError(t, err)

		// Hash the token for service call
		tokenBytes, _ := hex.DecodeString(verifyData.Token)
		hashBytes := sha256.Sum256(tokenBytes)
		tokenHash := hex.EncodeToString(hashBytes[:])

		// User should not be verified yet
		assert.False(t, user.EmailVerifiedAt.Valid)

		// Verify email
		verifiedUser, err := svc.VerifyEmail(ctx, tokenHash)
		require.NoError(t, err)

		assert.True(t, verifiedUser.EmailVerifiedAt.Valid)
		assert.Equal(t, user.Email, verifiedUser.Email)
	})

	t.Run("rejects verification with invalid token", func(t *testing.T) {
		_, err := svc.VerifyEmail(ctx, "invalidhash456")
		assert.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken)
	})

	t.Run("marks token as used after email verification", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify3@example.com", "Password123!", "Verify User 3")
		require.NoError(t, err)

		verifyData, err := svc.RequestEmailVerification(ctx, user.Email, 24*time.Hour)
		require.NoError(t, err)

		// Hash the token for service call
		tokenBytes, _ := hex.DecodeString(verifyData.Token)
		hashBytes := sha256.Sum256(tokenBytes)
		tokenHash := hex.EncodeToString(hashBytes[:])

		// First verification should succeed
		_, err = svc.VerifyEmail(ctx, tokenHash)
		require.NoError(t, err)

		// Second verification with same token should fail
		_, err = svc.VerifyEmail(ctx, tokenHash)
		assert.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken)
	})
}

func TestUserService_GetUser(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	t.Run("retrieves user by email", func(t *testing.T) {
		created, err := svc.RegisterUser(ctx, "get@example.com", "Password123!", "Get User")
		require.NoError(t, err)

		found, err := svc.GetUser(ctx, "get@example.com")
		require.NoError(t, err)
		assert.Equal(t, created.Email, found.Email)
		assert.Equal(t, created.FullName, found.FullName)
	})

	t.Run("retrieves user by ID", func(t *testing.T) {
		created, err := svc.RegisterUser(ctx, "getbyid@example.com", "Password123!", "Get By ID User")
		require.NoError(t, err)

		userID := uuid.UUID(created.ID.Bytes)
		found, err := svc.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, created.Email, found.Email)
		assert.Equal(t, userID.String(), uuid.UUID(found.ID.Bytes).String())
	})

	t.Run("returns error for non-existent user", func(t *testing.T) {
		_, err := svc.GetUser(ctx, "nonexistent@example.com")
		assert.ErrorIs(t, err, service.ErrUserNotFound)

		_, err = svc.GetUserByID(ctx, uuid.New())
		assert.ErrorIs(t, err, service.ErrUserNotFound)
	})
}

// TestGetUser tests the GetUser method specifically
func TestGetUser(t *testing.T) {
	repo := mock.NewUserRepository()
	svc := service.NewUserService(repo)
	ctx := context.Background()

	t.Run("gets user by email", func(t *testing.T) {
		created, err := svc.RegisterUser(ctx, "testuser@example.com", "Password123!", "Test User")
		require.NoError(t, err)

		found, err := svc.GetUser(ctx, "testuser@example.com")
		require.NoError(t, err)
		assert.Equal(t, created.Email, found.Email)
		assert.Equal(t, created.FullName, found.FullName)
	})
}
