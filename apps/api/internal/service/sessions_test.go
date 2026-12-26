package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// sessionStack is the refresh service and session revoker wired over shared
// in-memory stores, the same shape main.go builds.
type sessionStack struct {
	refresh  *service.RefreshTokenService
	access   *service.AccessTokenService
	sessions *service.SessionRevoker
}

func newSessionStack(store *mock.RefreshTokenStore, tx service.Transactor) sessionStack {
	access := service.NewAccessTokenService(mock.NewAccessTokenStore(), zap.NewNop())
	sessions := service.NewSessionRevoker(store, access, tx)
	refresh := service.NewRefreshTokenService(store, tx, sessions, nil)
	// Replays in these tests happen right after rotation; run the refresh
	// clock past the reuse grace window so they count as replays. The grace
	// window itself is tested with a real clock (TestRefreshTokenService_ReuseGrace).
	service.SetRefreshClockForTest(refresh, func() time.Time {
		return time.Now().Add(service.RefreshReuseGrace + time.Second)
	})
	return sessionStack{
		refresh:  refresh,
		access:   access,
		sessions: sessions,
	}
}

// RevokeAllForUser ends both halves of every session: refresh tokens can no
// longer rotate, and access tokens already issued are rejected (ADR-025).
func TestSessionRevoker_RevokeAllForUser_EndsRefreshAndAccess(t *testing.T) {
	ctx := context.Background()
	st := newSessionStack(mock.NewRefreshTokenStore(), mock.NewTransactor())
	userID, other := uuid.New(), uuid.New()

	refreshTok, err := st.refresh.Issue(ctx, &service.User{ID: userID}, time.Hour, "127.0.0.1", "ua")
	require.NoError(t, err)
	otherTok, err := st.refresh.Issue(ctx, &service.User{ID: other}, time.Hour, "127.0.0.1", "ua")
	require.NoError(t, err)
	issuedBefore := time.Now().Add(-2 * time.Second).Truncate(time.Second)

	require.NoError(t, st.sessions.RevokeAllForUser(ctx, userID))

	check, err := st.access.Check(ctx, uuid.New(), userID, issuedBefore, nil)
	require.NoError(t, err)
	assert.True(t, check.Revoked, "an access token issued before must be rejected")

	_, _, err = st.refresh.Rotate(ctx, refreshTok.Token, time.Hour, "127.0.0.1", "ua")
	require.ErrorIs(t, err, service.ErrInvalidRefreshToken, "the refresh token must be revoked")

	// Another user is untouched.
	_, _, err = st.refresh.Rotate(ctx, otherTok.Token, time.Hour, "127.0.0.1", "ua")
	require.NoError(t, err)
}

// The revoker wraps its two writes in RunInTx (which joins a caller's
// transaction, e.g. the reset cascade).
func TestSessionRevoker_RevokeAllForUser_IsTransactional(t *testing.T) {
	tx := &recordingTransactor{}
	st := newSessionStack(mock.NewRefreshTokenStore(), tx)

	require.NoError(t, st.sessions.RevokeAllForUser(context.Background(), uuid.New()))
	assert.True(t, tx.ran)
}

// Item 1 of the ADR-024 follow-ups: replay detection now ends the user's
// access tokens too, not just their refresh tokens. A thief who stole both a
// refresh token and an access token loses the access token the moment the
// replay is detected, instead of keeping it for up to its TTL.
func TestRefreshTokenService_Replay_AlsoRevokesAccessTokens(t *testing.T) {
	ctx := context.Background()
	st := newSessionStack(mock.NewRefreshTokenStore(), mock.NewTransactor())
	userID := uuid.New()

	tok, err := st.refresh.Issue(ctx, &service.User{ID: userID}, time.Hour, "127.0.0.1", "ua")
	require.NoError(t, err)
	issuedBefore := time.Now().Add(-2 * time.Second).Truncate(time.Second)

	_, _, err = st.refresh.Rotate(ctx, tok.Token, time.Hour, "127.0.0.1", "ua")
	require.NoError(t, err)
	_, _, err = st.refresh.Rotate(ctx, tok.Token, time.Hour, "127.0.0.1", "ua") // replay
	require.ErrorIs(t, err, service.ErrRefreshTokenReused)

	check, err := st.access.Check(ctx, uuid.New(), userID, issuedBefore, nil)
	require.NoError(t, err)
	assert.True(t, check.Revoked, "replay detection must cut off already-issued access tokens")
}
