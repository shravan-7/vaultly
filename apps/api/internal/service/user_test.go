package service_test

import (
	"context"
	"errors"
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

// mailbox is the fake email pipeline behind a test UserService: it records
// every account email and lets tests end the per-account cooldown.
type mailbox struct {
	mailer   *mock.AccountMailer
	cooldown *mock.EmailCooldown
}

func newMailbox() *mailbox {
	return &mailbox{mailer: mock.NewAccountMailer(), cooldown: mock.NewEmailCooldown()}
}

func (m *mailbox) emails(tokens service.SingleUseTokenStore) *service.AccountEmails {
	return service.NewAccountEmails(tokens, m.mailer, m.cooldown, zap.NewNop())
}

// token returns the token in the newest email of kind sent to `to`.
func (m *mailbox) token(t *testing.T, kind service.AccountEmailKind, to string) string {
	t.Helper()
	email, ok := m.mailer.Last(kind, to)
	require.Truef(t, ok, "no %s email to %s", kind, to)
	return email.Token
}

// resetToken asks for a password reset for email (ending any cooldown
// first) and returns the emailed token.
func (m *mailbox) resetToken(ctx context.Context, t *testing.T, svc *service.UserService, email string) string {
	t.Helper()
	m.cooldown.Clear()
	require.NoError(t, svc.RequestPasswordReset(ctx, email))
	return m.token(t, service.AccountEmailPasswordReset, email)
}

func newTestUserService(users service.UserStore, tokens service.SingleUseTokenStore, sessions *service.SessionRevoker,
	tx service.Transactor, box *mailbox,
) *service.UserService {
	return service.NewUserService(users, tokens, sessions,
		service.NewLoginGuard(mock.NewLoginThrottle(), 5, 15*time.Minute, zap.NewNop()),
		password.NewHasher(password.DefaultParams()), tx, box.emails(tokens), zap.NewNop())
}

// newUserService wires UserService with the narrow stores, a real
// RefreshTokenService over an in-memory refresh store, and a fake mailbox.
// Callers that need to drive refresh tokens (e.g. the password-reset cascade
// test) use the returned refreshService; the rest ignore it.
func newUserService(t *testing.T) (*service.UserService, *service.RefreshTokenService, *mailbox) {
	t.Helper()
	tx := mock.NewTransactor()
	st := newSessionStack(mock.NewRefreshTokenStore(), tx)
	box := newMailbox()
	return newTestUserService(mock.NewUserStore(), mock.NewSingleUseTokenStore(), st.sessions, tx, box), st.refresh, box
}

// newUserServiceWithAccess is newUserService that also returns the access-token
// service, for tests asserting the reset cascade revokes access tokens.
func newUserServiceWithAccess(t *testing.T) (*service.UserService, *service.AccessTokenService, *mailbox) {
	t.Helper()
	tx := mock.NewTransactor()
	st := newSessionStack(mock.NewRefreshTokenStore(), tx)
	box := newMailbox()
	return newTestUserService(mock.NewUserStore(), mock.NewSingleUseTokenStore(), st.sessions, tx, box), st.access, box
}

// A password change revokes every access token already issued (#45): a
// token minted before the reset must be reported revoked even though its jti
// was never denylisted.
func TestUserService_ResetPassword_RevokesOutstandingAccessTokens(t *testing.T) {
	svc, accessSvc, box := newUserServiceWithAccess(t)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "access-reset@example.com", "OldPassword123!", "Access Reset")
	require.NoError(t, err)

	// An access token issued a few seconds before the reset (iat is whole seconds).
	issuedBefore := time.Now().Add(-5 * time.Second).Truncate(time.Second)
	jti := uuid.New()
	revoked, err := accessSvc.IsRevoked(ctx, jti, user.ID, issuedBefore, nil)
	require.NoError(t, err)
	require.False(t, revoked, "precondition: token is live before the reset")

	require.NoError(t, svc.ResetPassword(ctx, box.resetToken(ctx, t, svc, user.Email), "NewPassword456!"))

	revoked, err = accessSvc.IsRevoked(ctx, jti, user.ID, issuedBefore, nil)
	require.NoError(t, err)
	assert.True(t, revoked, "a pre-reset access token must be revoked by the password change")

	// Another user's tokens are untouched.
	revoked, err = accessSvc.IsRevoked(ctx, uuid.New(), uuid.New(), issuedBefore, nil)
	require.NoError(t, err)
	assert.False(t, revoked)
}

func TestUserService_RegisterUser(t *testing.T) {
	svc, _, _ := newUserService(t)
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
	svc, _, _ := newUserService(t)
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
	svc, refreshSvc, box := newUserService(t)
	ctx := context.Background()

	user, err := svc.RegisterUser(ctx, "reset@example.com", "OldPassword123!", "Reset User")
	require.NoError(t, err)
	userID := user.ID

	t.Run("emails a password reset token", func(t *testing.T) {
		box.cooldown.Clear()
		require.NoError(t, svc.RequestPasswordReset(ctx, user.Email))
		email, ok := box.mailer.Last(service.AccountEmailPasswordReset, user.Email)
		require.True(t, ok)

		assert.Len(t, email.Token, 64) // 32 bytes = 64 hex chars
		assert.WithinDuration(t, time.Now().Add(service.PasswordResetTTL), email.ExpiresAt, time.Minute)
	})

	t.Run("an unknown email gets no email and no error", func(t *testing.T) {
		before := len(box.mailer.Sent())
		require.NoError(t, svc.RequestPasswordReset(ctx, "nobody@example.com"))
		assert.Len(t, box.mailer.Sent(), before)
	})

	t.Run("a second request within the cooldown sends nothing and still succeeds", func(t *testing.T) {
		box.cooldown.Clear()
		require.NoError(t, svc.RequestPasswordReset(ctx, user.Email))
		before := len(box.mailer.Sent())
		require.NoError(t, svc.RequestPasswordReset(ctx, user.Email))
		assert.Len(t, box.mailer.Sent(), before)
	})

	t.Run("successfully resets password with valid token", func(t *testing.T) {
		// Reset password
		newPassword := "NewPassword456!"
		err = svc.ResetPassword(ctx, box.resetToken(ctx, t, svc, user.Email), newPassword)
		require.NoError(t, err)

		// Verify new password works
		_, err = svc.Login(ctx, "reset@example.com", newPassword)
		assert.NoError(t, err)
	})

	t.Run("a successful reset tells the owner, without a token", func(t *testing.T) {
		token := box.resetToken(ctx, t, svc, user.Email)
		require.NoError(t, svc.ResetPassword(ctx, token, "NoticePassword123!"))
		notice, ok := box.mailer.Last(service.AccountEmailPasswordChanged, user.Email)
		require.True(t, ok, "the password-changed notice must be sent")
		assert.Empty(t, notice.Token)
	})

	t.Run("a reset still succeeds when the notice can't be queued", func(t *testing.T) {
		token := box.resetToken(ctx, t, svc, user.Email)
		box.mailer.Err = errors.New("redis down")
		defer func() { box.mailer.Err = nil }()
		require.NoError(t, svc.ResetPassword(ctx, token, "NoticePassword456!"))
	})

	t.Run("a failed reset sends no notice", func(t *testing.T) {
		before := len(box.mailer.Sent())
		require.Error(t, svc.ResetPassword(ctx, "not-a-token", "NoticePassword789!"))
		assert.Len(t, box.mailer.Sent(), before)
	})

	t.Run("rejects password reset with invalid token", func(t *testing.T) {
		err := svc.ResetPassword(ctx, "invalidhash123", "NewPassword456!")
		assert.ErrorIs(t, err, service.ErrInvalidPasswordResetToken)
	})

	t.Run("marks token as used after password reset", func(t *testing.T) {
		token := box.resetToken(ctx, t, svc, user.Email)

		// First reset should succeed
		err := svc.ResetPassword(ctx, token, "Password789!")
		require.NoError(t, err)

		// Second reset with same token should fail (token already used)
		err = svc.ResetPassword(ctx, token, "AnotherPassword!")
		assert.ErrorIs(t, err, service.ErrInvalidPasswordResetToken)
	})

	t.Run("revokes all refresh tokens when password is reset", func(t *testing.T) {
		// Issue two refresh tokens for the user.
		token1, err := refreshSvc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		token2, err := refreshSvc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Reset password — the cascade revokes all refresh tokens.
		err = svc.ResetPassword(ctx, box.resetToken(ctx, t, svc, user.Email), "PasswordReset123!")
		require.NoError(t, err)

		// Both refresh tokens are now revoked. Under the revived invariant,
		// using a revoked token returns ErrRefreshTokenReused (mass-revocation
		// fires again but is a no-op since all are already revoked).
		_, _, err = refreshSvc.Rotate(ctx, token1.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken)
		_, _, err = refreshSvc.Rotate(ctx, token2.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken)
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
	box := newMailbox()
	svc := newTestUserService(mock.NewUserStore(), mock.NewSingleUseTokenStore(),
		newSessionStack(mock.NewRefreshTokenStore(), tx).sessions, tx, box)

	user, err := svc.RegisterUser(ctx, "tx-reset@example.com", "OldPassword123!", "Tx Reset")
	require.NoError(t, err)

	require.NoError(t, svc.ResetPassword(ctx, box.resetToken(ctx, t, svc, user.Email), "NewPassword456!"))
	assert.True(t, tx.ran, "ResetPassword must wrap its cascade writes in RunInTx")

	// The password actually changed: the cascade writes ran inside the tx body.
	_, err = svc.Login(ctx, "tx-reset@example.com", "NewPassword456!")
	assert.NoError(t, err, "password must be updated after a successful reset")
}

func TestUserService_EmailVerification(t *testing.T) {
	svc, _, box := newUserService(t)
	ctx := context.Background()

	t.Run("registration emails a verification token", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify@example.com", "Password123!", "Verify User")
		require.NoError(t, err)

		email, ok := box.mailer.Last(service.AccountEmailVerify, user.Email)
		require.True(t, ok, "registering must send the verification email")
		assert.Len(t, email.Token, 64) // 32 bytes = 64 hex chars
		assert.WithinDuration(t, time.Now().Add(service.EmailVerificationTTL), email.ExpiresAt, time.Minute)
	})

	t.Run("registration still succeeds when the email can't be queued", func(t *testing.T) {
		box.mailer.Err = errors.New("redis down")
		defer func() { box.mailer.Err = nil }()
		_, err := svc.RegisterUser(ctx, "verify-down@example.com", "Password123!", "Verify Down")
		require.NoError(t, err)
	})

	t.Run("the public request sends nothing for an unknown email", func(t *testing.T) {
		// Enumeration-safe (#44): an unknown email is indistinguishable from a
		// known one at the service boundary, mirroring RequestPasswordReset.
		before := len(box.mailer.Sent())
		require.NoError(t, svc.RequestEmailVerification(ctx, "nonexistent@example.com"))
		assert.Len(t, box.mailer.Sent(), before)
	})

	t.Run("the public request hides queue failures", func(t *testing.T) {
		_, err := svc.RegisterUser(ctx, "verify-hide@example.com", "Password123!", "Verify Hide")
		require.NoError(t, err)
		box.cooldown.Clear()
		box.mailer.Err = errors.New("redis down")
		defer func() { box.mailer.Err = nil }()
		require.NoError(t, svc.RequestEmailVerification(ctx, "verify-hide@example.com"),
			"a failure only a real account can hit must not show")
	})

	t.Run("successfully verifies email with the emailed token", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify2@example.com", "Password123!", "Verify User 2")
		require.NoError(t, err)
		assert.False(t, user.EmailVerified)

		verifiedUser, err := svc.VerifyEmail(ctx, box.token(t, service.AccountEmailVerify, user.Email))
		require.NoError(t, err)
		assert.True(t, verifiedUser.EmailVerified)
		assert.Equal(t, user.Email, verifiedUser.Email)

		t.Run("then the public request sends nothing", func(t *testing.T) {
			box.cooldown.Clear()
			before := len(box.mailer.Sent())
			require.NoError(t, svc.RequestEmailVerification(ctx, user.Email))
			assert.Len(t, box.mailer.Sent(), before)
		})

		t.Run("and resend reports it", func(t *testing.T) {
			box.cooldown.Clear()
			assert.ErrorIs(t, svc.ResendEmailVerification(ctx, user.ID), service.ErrEmailAlreadyVerified)
		})
	})

	t.Run("rejects verification with invalid token", func(t *testing.T) {
		_, err := svc.VerifyEmail(ctx, "invalidhash456")
		assert.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken)
	})

	t.Run("marks token as used after email verification", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify3@example.com", "Password123!", "Verify User 3")
		require.NoError(t, err)
		token := box.token(t, service.AccountEmailVerify, user.Email)

		_, err = svc.VerifyEmail(ctx, token)
		require.NoError(t, err)

		_, err = svc.VerifyEmail(ctx, token)
		assert.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken)
	})

	t.Run("resend is paced per account", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify4@example.com", "Password123!", "Verify User 4")
		require.NoError(t, err)

		// Registration started the cooldown, so an immediate resend waits.
		var cooldown *service.EmailCooldownError
		require.ErrorAs(t, svc.ResendEmailVerification(ctx, user.ID), &cooldown)
		assert.Positive(t, cooldown.RetryAfter)

		box.cooldown.Clear()
		require.NoError(t, svc.ResendEmailVerification(ctx, user.ID))
		assert.Equal(t, 2, sentTo(box, user.Email), "registration's email plus exactly one resend")
	})

	t.Run("a failed send releases the cooldown", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify6@example.com", "Password123!", "Verify User 6")
		require.NoError(t, err)
		box.cooldown.Clear()

		box.mailer.Err = errors.New("redis down")
		require.Error(t, svc.ResendEmailVerification(ctx, user.ID))
		box.mailer.Err = nil

		require.NoError(t, svc.ResendEmailVerification(ctx, user.ID),
			"an email that never went out must not make the user wait")
	})

	t.Run("a new link retires the older ones", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify7@example.com", "Password123!", "Verify User 7")
		require.NoError(t, err)
		first := box.token(t, service.AccountEmailVerify, user.Email)

		box.cooldown.Clear()
		require.NoError(t, svc.ResendEmailVerification(ctx, user.ID))
		second := box.token(t, service.AccountEmailVerify, user.Email)
		require.NotEqual(t, first, second)

		_, err = svc.VerifyEmail(ctx, first)
		require.ErrorIs(t, err, service.ErrInvalidEmailVerificationToken, "only the newest link works")
		_, err = svc.VerifyEmail(ctx, second)
		require.NoError(t, err)
	})

	t.Run("a cooldown outage doesn't block resend", func(t *testing.T) {
		user, err := svc.RegisterUser(ctx, "verify5@example.com", "Password123!", "Verify User 5")
		require.NoError(t, err)
		box.cooldown.Err = errors.New("redis down")
		defer func() { box.cooldown.Err = nil }()
		require.NoError(t, svc.ResendEmailVerification(ctx, user.ID))
	})
}

// sentTo counts the recorded emails addressed to `to`.
func sentTo(box *mailbox, to string) int {
	n := 0
	sent := box.mailer.Sent()
	for i := range sent {
		if sent[i].To == to {
			n++
		}
	}
	return n
}

func TestUserService_GetUser(t *testing.T) {
	svc, _, _ := newUserService(t)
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
	svc, _, _ := newUserService(t)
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
