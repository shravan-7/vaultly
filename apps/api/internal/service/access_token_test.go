package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

func TestAccessTokenService_Revoke_DenylistsOnlyThatToken(t *testing.T) {
	ctx := context.Background()
	svc := service.NewAccessTokenService(mock.NewAccessTokenStore(), zap.NewNop())
	userID := uuid.New()
	iat := time.Now().Truncate(time.Second)
	loggedOut, otherDevice := uuid.New(), uuid.New()

	require.NoError(t, svc.Revoke(ctx, loggedOut, userID, time.Now().Add(15*time.Minute)))
	// Idempotent: a repeated logout is a no-op, not an error.
	require.NoError(t, svc.Revoke(ctx, loggedOut, userID, time.Now().Add(15*time.Minute)))

	revoked, err := svc.IsRevoked(ctx, loggedOut, userID, iat)
	require.NoError(t, err)
	assert.True(t, revoked, "the logged-out token is revoked")

	revoked, err = svc.IsRevoked(ctx, otherDevice, userID, iat)
	require.NoError(t, err)
	assert.False(t, revoked, "logout ends only its own session, not the user's other devices")
}

// Each revoke also purges denylist entries whose token has expired anyway, so
// the table stays bounded without a background job.
func TestAccessTokenService_Revoke_PurgesExpiredEntries(t *testing.T) {
	ctx := context.Background()
	store := mock.NewAccessTokenStore()
	svc := service.NewAccessTokenService(store, zap.NewNop())
	expired, live := uuid.New(), uuid.New()

	require.NoError(t, store.RevokeAccessToken(ctx, expired, uuid.New(), time.Now().Add(-time.Minute)))
	require.NoError(t, svc.Revoke(ctx, live, uuid.New(), time.Now().Add(15*time.Minute)))

	assert.False(t, store.Denylisted(expired), "an entry past its token's exp is purged")
	assert.True(t, store.Denylisted(live))
}

// The per-user cutoff compares against whole-second iat. A token issued in an
// earlier second is revoked. A token issued in a later second (a fresh login
// after the reset) is live. A token in the same second as the cutoff cannot be
// ordered against it and is treated as revoked (fail closed).
func TestAccessTokenService_RevokeAllForUser_CutoffSemantics(t *testing.T) {
	ctx := context.Background()
	svc := service.NewAccessTokenService(mock.NewAccessTokenStore(), zap.NewNop())
	userID := uuid.New()

	before := time.Now()
	require.NoError(t, svc.RevokeAllForUser(ctx, userID))

	cases := []struct {
		name    string
		iat     time.Time
		revoked bool
	}{
		{"issued an earlier second", before.Add(-2 * time.Second).Truncate(time.Second), true},
		{"issued the same second", before.Truncate(time.Second), true},
		{"issued a later second", before.Add(2 * time.Second).Truncate(time.Second), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			revoked, err := svc.IsRevoked(ctx, uuid.New(), userID, tc.iat)
			require.NoError(t, err)
			assert.Equal(t, tc.revoked, revoked)
		})
	}
}

func TestAccessTokenService_IsRevoked_PropagatesStoreError(t *testing.T) {
	store := mock.NewAccessTokenStore()
	store.Err = errors.New("db down")
	svc := service.NewAccessTokenService(store, zap.NewNop())

	_, err := svc.IsRevoked(context.Background(), uuid.New(), uuid.New(), time.Now())
	assert.Error(t, err, "an outage must surface, never read as 'not revoked'")
}
