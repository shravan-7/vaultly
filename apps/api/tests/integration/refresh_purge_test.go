//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

func runTokenPurge(t *testing.T) {
	t.Helper()
	svc := service.NewTokenCleanupService(postgres.NewTokenCleanupStore(&database.Pool{Pool: app.pool}), zap.NewNop())
	require.NoError(t, svc.PurgeExpiredTokens(t.Context()))
}

// The security property the refresh purge must not break (ADR-029): an
// attacker steals refresh token T1 and rotates it, so their session lives on.
// When the real user later presents T1, reuse detection must still fire and
// end every session (the attacker's included), even if T1 has expired and the
// purge has run in between.
func TestTokenPurge_KeepsReuseDetectionWhileSessionsAreLive(t *testing.T) {
	app.resetTables(t)
	email := uniqueEmail()
	app.register(t, email)
	_, stolen := app.login(t, email, testPassword)

	// The attacker rotates the stolen token; their session continues.
	res := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(stolen))
	require.Equalf(t, http.StatusOK, res.statusCode, "attacker rotates: %s", res.body)
	attackers := res.refreshCookie().Value

	// Time passes: T1 expires, and the scheduled purge runs.
	app.expireRefreshToken(t, stolen)
	app.pastReuseGrace(t, stolen)
	runTokenPurge(t)

	// The real user presents T1: reuse is still detected...
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(stolen))
	require.Equalf(t, http.StatusUnauthorized, res.statusCode, "replay of T1: %s", res.body)
	// ...so the attacker's session is ended too.
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(attackers))
	assert.Equalf(t, http.StatusUnauthorized, res.statusCode,
		"the attacker's rotated session must die with the replay: %s", res.body)
}

// Retention rules for expired refresh tokens: purged once the user has no
// live session (nothing left to protect), kept while one is live (for reuse
// detection), and purged regardless after the 90-day cap.
func TestTokenPurge_RefreshTokenRetention(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	idle := uuid.MustParse(app.register(t, uniqueEmail()).ID)
	active := uuid.MustParse(app.register(t, uniqueEmail()).ID)

	insertRefresh := func(userID uuid.UUID, expiresAt time.Time, revoked bool) uuid.UUID {
		t.Helper()
		id := uuid.New()
		var revokedAt *time.Time
		if revoked {
			now := time.Now()
			revokedAt = &now
		}
		_, err := app.pool.Exec(ctx,
			`INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, revoked_at) VALUES ($1,$2,$3,$4,$5)`,
			id, userID, "hash-"+id.String(), expiresAt, revokedAt)
		require.NoError(t, err)
		return id
	}
	exists := func(id uuid.UUID) bool {
		var n int
		require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM refresh_tokens WHERE id = $1`, id).Scan(&n))
		return n == 1
	}

	idleExpired := insertRefresh(idle, time.Now().Add(-time.Hour), true)
	activeExpired := insertRefresh(active, time.Now().Add(-time.Hour), true)
	activeAncient := insertRefresh(active, time.Now().Add(-91*24*time.Hour), true)
	activeLive := insertRefresh(active, time.Now().Add(time.Hour), false)

	runTokenPurge(t)

	assert.False(t, exists(idleExpired), "no live session left: nothing to protect, so it is purged")
	assert.True(t, exists(activeExpired), "kept while the user has a live session, for reuse detection")
	assert.False(t, exists(activeAncient), "purged after the 90-day cap even with a live session")
	assert.True(t, exists(activeLive), "a live token is never purged")
}
