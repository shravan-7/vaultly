//go:build integration

package integration

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/jobs"
)

// The nightly purge deletes share links that ended (expired or revoked) more
// than 30 days ago, through the real worker. Live links and recently ended
// ones stay, and the audit log keeps every link's history (ADR-036).
func TestShareLinkPurge_RemovesLongEndedLinksOnly(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	ctx := t.Context()
	s := e.create(t, map[string]any{"type": "password", "label": "P", "fields": map[string]string{"password": "p"}})
	live := e.share(t, s.ID, map[string]any{"ttl": "7d"})
	recentlyExpired := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	longExpired := e.share(t, s.ID, map[string]any{"ttl": "1h"})
	longRevoked := e.share(t, s.ID, map[string]any{"ttl": "7d"})

	for id, sql := range map[string]string{
		recentlyExpired.ID: `UPDATE share_links SET expires_at = now() - interval '2 days' WHERE id = $1`,
		longExpired.ID:     `UPDATE share_links SET expires_at = now() - interval '31 days' WHERE id = $1`,
		longRevoked.ID:     `UPDATE share_links SET revoked_at = now() - interval '31 days' WHERE id = $1`,
	} {
		_, err := app.pool.Exec(ctx, sql, id)
		require.NoError(t, err)
	}
	var auditBefore int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE resource_type = 'share_link'`).Scan(&auditBefore))

	client := startWorker(t)
	_, err := client.EnqueueContext(ctx, jobs.NewPurgeEndedShareLinksTask())
	require.NoError(t, err)

	exists := func(id string) bool {
		var n int
		require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM share_links WHERE id = $1`, id).Scan(&n))
		return n == 1
	}
	require.Eventually(t, func() bool { return !exists(longExpired.ID) && !exists(longRevoked.ID) },
		10*time.Second, 100*time.Millisecond, "long-ended links are purged")
	assert.True(t, exists(live.ID), "live links stay")
	assert.True(t, exists(recentlyExpired.ID), "recently ended links stay listed for a while")

	var auditAfter int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE resource_type = 'share_link'`).Scan(&auditAfter))
	assert.Equal(t, auditBefore, auditAfter, "the audit history is untouched")
}
