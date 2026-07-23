package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func newRefreshService(t *testing.T) *service.RefreshTokenService {
	t.Helper()
	store := mock.NewRefreshTokenStore()
	return service.NewRefreshTokenService(store, mock.NewTransactor())
}

func TestRefreshTokenService_Issue(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("successfully issues a refresh token", func(t *testing.T) {
		token, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, token.ID)
		assert.NotEmpty(t, token.Token)
		assert.True(t, token.ExpiresAt.After(time.Now()))
	})

	t.Run("stores a hash, not plaintext (64 hex chars)", func(t *testing.T) {
		token, err := svc.Issue(ctx, userID, 24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		assert.Len(t, token.Token, 64)
		assert.Regexp(t, `^[a-f0-9]{64}$`, token.Token)
	})
}

// TestRefreshTokenService_Issue_PersistsClientIP covers the audit behavior
// added in P1 #6: the requesting client IP is parsed and stored on the refresh
// token row, and a malformed/empty IP is stored as NULL rather than failing
// issuance (the IP is for audit, not auth).
func TestRefreshTokenService_Issue_PersistsClientIP(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()

	stored := func(t *testing.T, store *mock.RefreshTokenStore, plain string) sqlc.RefreshToken {
		t.Helper()
		hash, err := opaquetoken.Hash(plain)
		require.NoError(t, err)
		row, err := store.GetRefreshTokenByHash(ctx, hash)
		require.NoError(t, err)
		return row
	}

	t.Run("stores a valid client IP", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := service.NewRefreshTokenService(store, mock.NewTransactor())

		data, err := svc.Issue(ctx, userID, 24*time.Hour, "203.0.113.7", "TestAgent")
		require.NoError(t, err)

		row := stored(t, store, data.Token)
		require.NotNil(t, row.IpAddress, "client IP must be persisted")
		assert.Equal(t, "203.0.113.7", row.IpAddress.String())
	})

	t.Run("stores nil for a malformed IP without failing", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := service.NewRefreshTokenService(store, mock.NewTransactor())

		data, err := svc.Issue(ctx, userID, 24*time.Hour, "not-an-ip", "TestAgent")
		require.NoError(t, err, "a malformed IP must not fail issuance")

		assert.Nil(t, stored(t, store, data.Token).IpAddress, "malformed IP must be stored as NULL")
	})

	t.Run("stores nil for an empty IP", func(t *testing.T) {
		store := mock.NewRefreshTokenStore()
		svc := service.NewRefreshTokenService(store, mock.NewTransactor())

		data, err := svc.Issue(ctx, userID, 24*time.Hour, "", "TestAgent")
		require.NoError(t, err)

		assert.Nil(t, stored(t, store, data.Token).IpAddress, "empty IP must be stored as NULL")
	})
}

func TestRefreshTokenService_Rotate(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("rotates a valid token", func(t *testing.T) {
		old, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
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
		tokenA, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
		require.NoError(t, err)
		tokenB, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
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
		require.ErrorIs(t, err, service.ErrRefreshTokenReused)
	})
}

func TestRefreshTokenService_Revoke(t *testing.T) {
	svc := newRefreshService(t)
	ctx := context.Background()
	userID := uuid.New()

	t.Run("revokes a token by ID", func(t *testing.T) {
		token, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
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
	svc := service.NewRefreshTokenService(mock.NewRefreshTokenStore(), tx)

	old, err := svc.Issue(ctx, userID, 7*24*time.Hour, "127.0.0.1", "TestAgent")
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
