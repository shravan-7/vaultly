package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// newUserService wires UserService with the three narrow stores and a real
// RefreshTokenService over an in-memory refresh store. Callers that need to
// drive refresh tokens (e.g. the password-reset cascade test) use the
// returned refreshService; the rest ignore it.
func newUserService(t *testing.T) (*service.UserService, *service.RefreshTokenService) {
	t.Helper()
	userStore := mock.NewUserStore()
	singleUseStore := mock.NewSingleUseTokenStore()
	refreshStore := mock.NewRefreshTokenStore()
	tx := mock.NewTransactor()
	refreshSvc := service.NewRefreshTokenService(refreshStore, tx)
	hasher := password.NewHasher(password.DefaultParams())
	return service.NewUserService(userStore, singleUseStore, refreshSvc, hasher, tx, zap.NewNop()), refreshSvc
}

func TestUserService_RegisterUser(t *testing.T) {
	svc, _ := newUserService(t)
	ctx := context.Background()

	t.Run("successfully registers a new user", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "test@example.com", "Password123!", "Test User")

		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, user.ID)
		assert.Equal(t, "test@example.com", user.Email)
		assert.Equal(t, "Test User", user.FullName)
		assert.False(t, user.EmailVerified)
		assert.False(t, user.CreatedAt.IsZero())
	})

	t.Run("returns error when email already exists", func(t *testing.T) {
		_, err := svc.RegisterUser(ctx, "duplicate@example.com", "Password123!", "Dup User")
		require.NoError(t, err)

		_, err = svc.RegisterUser(ctx, "duplicate@example.com", "Different123!", "Different User")
		assert.ErrorIs(t, err, service.ErrUserAlreadyExists)
	})

	t.Run("hashes password with argon2id", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "hashed@example.com", "MyPassword123!", "Hashed User")
		require.NoError(t, err)

		// Password hash should not equal the plaintext password
		assert.NotEmpty(t, user.PasswordHash)
		assert.NotEqual(t, "MyPassword123!", user.PasswordHash)

		// Argon2id hashes are PHC-encoded with the $argon2id$ marker.
		assert.True(t, strings.HasPrefix(user.PasswordHash, "$argon2id$"),
			"got %q", user.PasswordHash)
	})
}

func TestUserService_Login(t *testing.T) {
	svc, _ := newUserService(t)
	ctx := context.Background()

	// Setup: create a test user
	testPassword := "CorrectPassword123!"
	_, err := svc.RegisterUser(ctx, "login@example.com", testPassword, "Login User")
	require.NoError(t, err)

	t.Run("successfully logs in with correct credentials", func(t *testing.T) {
		loginUser, err := svc.Login(ctx, "login@example.com", testPassword)
		require.NoError(t, err)
		assert.Equal(t, "login@example.com", loginUser.Email)
		assert.Equal(t, "Login User", loginUser.FullName)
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

func TestUserService_PasswordReset(t *testing.T) {
	svc, refreshSvc := newUserService(t)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "reset@example.com", "OldPassword123!", "Reset User")
	require.NoError(t, err)
	userID := user.ID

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

		// Reset password
		newPassword := "NewPassword456!"
		err = svc.ResetPassword(ctx, resetData.Token, newPassword)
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

		// First reset should succeed
		err = svc.ResetPassword(ctx, resetData.Token, "Password789!")
		require.NoError(t, err)

		// Second reset with same token should fail (token already used)
		err = svc.ResetPassword(ctx, resetData.Token, "AnotherPassword!")
		assert.ErrorIs(t, err, service.ErrInvalidPasswordResetToken)
	})

	t.Run("revokes all refresh tokens when password is reset", func(t *testing.T) {
		// Issue two refresh tokens for the user.
		token1, err := refreshSvc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		token2, err := refreshSvc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Reset password — the cascade revokes all refresh tokens.
		resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
		require.NoError(t, err)
		err = svc.ResetPassword(ctx, resetData.Token, "PasswordReset123!")
		require.NoError(t, err)

		// Both refresh tokens are now revoked. Under the revived invariant,
		// using a revoked token returns ErrRefreshTokenReused (mass-revocation
		// fires again but is a no-op since all are already revoked).
		_, _, err = refreshSvc.Rotate(ctx, token1.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrRefreshTokenReused)
		_, _, err = refreshSvc.Rotate(ctx, token2.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrRefreshTokenReused)
	})
}

// TestUserService_ResetPassword_IsTransactional asserts the tier-1 wiring:
// ResetPassword wraps its cascade writes in RunInTx. The rollback guarantee
// itself is a postgres-adapter property covered by the integration test in
// package postgres (TestResetPassword_RollsBackAcrossStores) — the in-memory
// mock has no transaction semantics.
func TestUserService_ResetPassword_IsTransactional(t *testing.T) {
	ctx := context.Background()

	tx := &recordingTransactor{}
	refreshSvc := service.NewRefreshTokenService(mock.NewRefreshTokenStore(), tx)
	svc := service.NewUserService(
		mock.NewUserStore(), mock.NewSingleUseTokenStore(),
		refreshSvc, password.NewHasher(password.DefaultParams()), tx, zap.NewNop(),
	)

	user, err := svc.RegisterUser(ctx, "tx-reset@example.com", "OldPassword123!", "Tx Reset")
	require.NoError(t, err)
	userID := user.ID

	resetData, err := svc.CreatePasswordResetToken(ctx, userID, 1*time.Hour)
	require.NoError(t, err)

	require.NoError(t, svc.ResetPassword(ctx, resetData.Token, "NewPassword456!"))
	assert.True(t, tx.ran, "ResetPassword must wrap its cascade writes in RunInTx")

	// The password actually changed: the cascade writes ran inside the tx body.
	_, err = svc.Login(ctx, "tx-reset@example.com", "NewPassword456!")
	assert.NoError(t, err, "password must be updated after a successful reset")
}

func TestUserService_EmailVerification(t *testing.T) {
	svc, _ := newUserService(t)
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

	t.Run("returns no token and no error for non-existent email", func(t *testing.T) {
		// Enumeration-safe (#44): an unknown email is indistinguishable from a
		// known one at the service boundary, mirroring RequestPasswordReset.
		verifyData, err := svc.RequestEmailVerification(ctx, "nonexistent@example.com", 24*time.Hour)
		require.NoError(t, err)
		assert.Nil(t, verifyData)
	})

	t.Run("successfully verifies email with valid token", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify2@example.com", "Password123!", "Verify User 2")
		require.NoError(t, err)

		verifyData, err := svc.RequestEmailVerification(ctx, user.Email, 24*time.Hour)
		require.NoError(t, err)

		// User should not be verified yet
		assert.False(t, user.EmailVerified)

		// Verify email
		verifiedUser, err := svc.VerifyEmail(ctx, verifyData.Token)
		require.NoError(t, err)

		assert.True(t, verifiedUser.EmailVerified)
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

		// First verification should succeed
		_, err = svc.VerifyEmail(ctx, verifyData.Token)
		require.NoError(t, err)

		// Second verification with same token should fail
		_, err = svc.VerifyEmail(ctx, verifyData.Token)
		assert.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken)
	})
}

func TestUserService_GetUser(t *testing.T) {
	svc, _ := newUserService(t)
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

		userID := created.ID
		found, err := svc.GetUserByID(ctx, userID)
		require.NoError(t, err)
		assert.Equal(t, created.Email, found.Email)
		assert.Equal(t, userID.String(), found.ID.String())
	})

	t.Run("returns error for non-existent user", func(t *testing.T) {
		_, err := svc.GetUser(ctx, "nonexistent@example.com")
		require.ErrorIs(t, err, service.ErrUserNotFound)

		_, err = svc.GetUserByID(ctx, uuid.New())
		assert.ErrorIs(t, err, service.ErrUserNotFound)
	})
}

// TestGetUser tests the GetUser method specifically
func TestGetUser(t *testing.T) {
	svc, _ := newUserService(t)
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
