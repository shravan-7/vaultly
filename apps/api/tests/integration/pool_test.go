//go:build integration

package integration

import (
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
