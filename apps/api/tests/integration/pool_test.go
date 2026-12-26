//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/database"
)

// Postgres doesn't compile our queries, unless DATABASE_URL asks it to.
func TestPool_JIT(t *testing.T) {
	dsn := app.pool.Config().ConnString()
	with := dsn + "?jit=on"
	if strings.Contains(dsn, "?") {
		with = dsn + "&jit=on"
	}
	for url, want := range map[string]string{dsn: "off", with: "on"} {
		pool, err := database.NewPool(t.Context(), url, 1, time.Minute)
		require.NoError(t, err)
		var got string
		require.NoError(t, pool.QueryRow(t.Context(), "SHOW jit").Scan(&got))
		pool.Close()
		assert.Equal(t, want, got)
	}
}

// When a request's time is up (middleware.Deadline), Postgres stops too.
func TestPool_AQueryEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	_, err := app.pool.Exec(ctx, "SELECT pg_sleep(60) /* ends with its context */")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Eventually(t, func() bool {
		var running int
		assert.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE state = 'active' AND pid <> pg_backend_pid() AND query LIKE '%ends with its context%'`).Scan(&running))
		return running == 0
	}, 5*time.Second, 50*time.Millisecond)
}
