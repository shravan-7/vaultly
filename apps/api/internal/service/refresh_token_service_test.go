package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func newRefreshService(t *testing.T) *service.RefreshTokenService {
	t.Helper()
	return newSessionStack(mock.NewRefreshTokenStore(), mock.NewTransactor()).refresh
}

func TestRefreshTokenService_Issue(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("successfully issues a refresh token", func(t *testing.T) {
		token, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, token.ID)
		assert.NotEmpty(t, token.Token)
		assert.True(t, token.ExpiresAt.After(time.Now()))
	})

	t.Run("stores a hash, not plaintext (64 hex chars)", func(t *testing.T) {
		token, err := svc.Issue(ctx, &service.User{ID: userID}, 24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.Len(t, token.Token, 64)
		assert.Regexp(t, `^[a-f0-9]{64}$`, token.Token)
	})
}

// TestRefreshTokenService_Issue_PersistsClientIP covers the audit behavior
// added in P1 #6: the requesting client IP is parsed and handed to the store,
// and a malformed/empty IP is passed as nil rather than failing issuance (the
// IP is for audit, not auth). The domain StoredRefreshToken drops IpAddress as
// unused above the store (ADR-021), so the parsed IP is inspected at the
// adapter boundary via the mock's LastCreateIPAddress.
func TestRefreshTokenService_Issue_PersistsClientIP(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()

	t.Run("hands a valid client IP to the store", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := newSessionStack(store, mock.NewTransactor()).refresh

		_, err := svc.Issue(ctx, &service.User{ID: userID}, 24*time.Hour, "203.0.113.7", "TestAgent")
		require.NoError(t, err)

		ip := store.LastCreateIPAddress()
		require.NotNil(t, ip, "client IP must reach the store")
		assert.Equal(t, "203.0.113.7", ip.String())
	})

	t.Run("hands nil for a malformed IP without failing", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := newSessionStack(store, mock.NewTransactor()).refresh

		_, err := svc.Issue(ctx, &service.User{ID: userID}, 24*time.Hour, "not-an-ip", "TestAgent")
		require.NoError(t, err, "a malformed IP must not fail issuance")

		assert.Nil(t, store.LastCreateIPAddress(), "malformed IP must be passed as nil")
	})

	t.Run("hands nil for an empty IP", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := newSessionStack(store, mock.NewTransactor()).refresh

		_, err := svc.Issue(ctx, &service.User{ID: userID}, 24*time.Hour, "", "TestAgent")
		require.NoError(t, err)

		assert.Nil(t, store.LastCreateIPAddress(), "empty IP must be passed as nil")
	})
}

func TestRefreshTokenService_Rotate(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("rotates a valid token", func(t *testing.T) {
		old, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		returnedID, fresh, err := svc.Rotate(ctx, old.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.Equal(t, userID, returnedID)
		assert.NotEqual(t, old.Token, fresh.Token)
		assert.NotEqual(t, old.ID, fresh.ID)
	})

	t.Run("rejects a non-existent token", func(t *testing.T) {
		fake := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		_, _, err := svc.Rotate(ctx, fake, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})

	t.Run("rejects a malformed (non-hex) token as invalid", func(t *testing.T) {
		_, _, err := svc.Rotate(ctx, "not-valid-hex", 7*24*time.Hour, "127.0.0.1", "TestAgent")
		assert.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})

	t.Run("detects replay of a revoked token and mass-revokes (SECURITY.md)", func(t *testing.T) {
		// Two live tokens for the same user.
		tokenA, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		tokenB, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Redeem tokenA — it is now revoked.
		_, _, err = svc.Rotate(ctx, tokenA.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)

		// Reuse tokenA → replay detected. This is the sharp assertion: the
		// revived invariant returns ErrRefreshTokenReused specifically. Before
		// the fix, the store filtered revoked tokens, so this branch was dead
		// and a reuse returned ErrInvalidRefreshToken.
		_, _, err = svc.Rotate(ctx, tokenA.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrRefreshTokenReused)

		// Mass-revocation: tokenB was never redeemed, but replay of tokenA
		// must have revoked ALL the user's refresh tokens. tokenB is now dead.
		_, _, err = svc.Rotate(ctx, tokenB.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})
}

func TestRefreshTokenService_Revoke(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("revokes a token by ID", func(t *testing.T) {
		token, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.NoError(t, svc.Revoke(ctx, token.ID))
	})

	t.Run("revoking an unknown ID returns ErrInvalidRefreshToken", func(t *testing.T) {
		err := svc.Revoke(ctx, uuid.New())
		assert.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})
}

// recordingTransactor wraps the no-op mock.Transactor and records that RunInTx
// was invoked, so a test can assert a service method wrapped its writes in a
// transaction. It cannot verify rollback semantics — that is a postgres-adapter
// property covered by the integration tests in package postgres.
type recordingTransactor struct {
	mock.Transactor
	ran bool
}

func (r *recordingTransactor) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	r.ran = true
	return r.Transactor.RunInTx(ctx, fn)
}

func TestRefreshTokenService_Rotate_IsTransactional(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()

	tx := &recordingTransactor{}
	svc := newSessionStack(mock.NewRefreshTokenStore(), tx).refresh

	old, err := svc.Issue(ctx, &service.User{ID: userID}, 7*24*time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)

	returnedID, fresh, err := svc.Rotate(ctx, old.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
	assert.Equal(t, userID, returnedID)
	assert.True(t, tx.ran, "Rotate must wrap its rotation writes in RunInTx")
	assert.NotEqual(t, old.Token, fresh.Token, "a fresh token must be issued")

	// The old token was revoked inside the transaction: replaying it now trips
	// replay detection (the store sees RevokedAt set) and mass-revokes. This
	// proves the revoke write ran inside the tx body — not just that RunInTx
	// was called.
	_, _, err = svc.Rotate(ctx, old.Token, 7*24*time.Hour, "127.0.0.1", "TestAgent")
	assert.ErrorIs(t, err, service.ErrRefreshTokenReused)
}

// Two tabs refreshing with the same cookie: the second presents a token the
// first just rotated. Inside the grace window that is a concurrent refresh,
// not theft: it's refused without issuing anything and without ending any
// session. After the window, the same reuse is theft (ADR-037).
func TestRefreshTokenService_ReuseGrace(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	store := mock.NewRefreshTokenStore()
	svc := newSessionStack(store, mock.NewTransactor()).refresh
	now := time.Now()
	service.SetRefreshClockForTest(svc, func() time.Time { return now })

	old, err := svc.Issue(ctx, &service.User{ID: userID}, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
	_, winner, err := svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)

	_, issued, err := svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrRefreshTokenSuperseded)
	assert.Nil(t, issued, "the loser gets nothing to use")

	_, next, err := svc.Rotate(ctx, winner.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err, "the winning tab's session is untouched")

	now = now.Add(service.RefreshReuseGrace + time.Second)
	_, _, err = svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrRefreshTokenReused, "after the window, reuse is theft")
	_, _, err = svc.Rotate(ctx, next.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrInvalidRefreshToken, "and it ends every session")
}

// With a successor store, a reuse inside the grace window gets the very
// token the rotation issued: an aborted response or a second tab ends up
// with a working cookie instead of being asked to retry (ADR-037 §5). What's
// kept can only be opened with the old token.
func TestRefreshTokenService_ReuseGraceReissuesTheSuccessor(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	store := mock.NewRefreshTokenStore()
	sessions := newSessionStack(store, mock.NewTransactor()).sessions
	successors := mock.NewRefreshSuccessorStore()
	svc := service.NewRefreshTokenService(store, mock.NewTransactor(), sessions, successors)
	now := time.Now()
	service.SetRefreshClockForTest(svc, func() time.Time { return now })

	old, err := svc.Issue(ctx, &service.User{ID: userID}, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
	_, first, err := svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)

	oldHash, err := opaquetoken.Hash(old.Token)
	require.NoError(t, err)
	assert.NotContains(t, successors.Sealed(oldHash), first.Token, "kept sealed, never in the clear")

	gotUser, again, err := svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err, "inside the window the successor is handed back")
	assert.Equal(t, userID, gotUser)
	assert.Equal(t, first.Token, again.Token)
	assert.Equal(t, first.ID, again.ID)

	// Handed back once only: a second reuse in the window gets the retry.
	_, _, err = svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrRefreshTokenSuperseded)

	// A successor signed out since isn't handed back either.
	other, err := svc.Issue(ctx, &service.User{ID: userID}, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
	_, otherNext, err := svc.Rotate(ctx, other.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
	require.NoError(t, svc.Revoke(ctx, otherNext.ID))
	_, _, err = svc.Rotate(ctx, other.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrRefreshTokenSuperseded)

	// After the window, reuse is theft as always.
	now = now.Add(service.RefreshReuseGrace + time.Second)
	_, _, err = svc.Rotate(ctx, old.Token, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrRefreshTokenReused)
}

// A password change ends every session, the one being made included.
func TestRefreshTokenService_Issue_RefusesAnOldPassword(t *testing.T) {
	users := mock.NewUserStore()
	svc := newSessionStack(mock.NewRefreshTokenStore().WithUsers(users), mock.NewTransactor()).refresh
	signingIn, err := users.CreateUser(t.Context(), "ada@example.com", "old hash", "Ada")
	require.NoError(t, err)

	_, err = users.UpdateUserPassword(t.Context(), signingIn.ID, "new hash")
	require.NoError(t, err)
	_, err = svc.Issue(t.Context(), &signingIn, time.Hour, "127.0.0.1", "TestAgent")
	require.ErrorIs(t, err, service.ErrSignInSuperseded)

	now, err := users.GetUserByID(t.Context(), signingIn.ID)
	require.NoError(t, err)
	_, err = svc.Issue(t.Context(), &now, time.Hour, "127.0.0.1", "TestAgent")
	require.NoError(t, err)
}
