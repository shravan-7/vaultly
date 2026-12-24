//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

const thirtyDays = 30 * 24 * time.Hour

func newTrashPurge(t *testing.T, pool *pgxpool.Pool) *service.TrashPurgeService {
	t.Helper()
	svc, err := service.NewTrashPurgeService(postgres.NewTrashPurgeStore(&database.Pool{Pool: pool}), thirtyDays, zap.NewNop())
	require.NoError(t, err)
	return svc
}

// trashAt trashes a secret through the API, then backdates when.
func (e secretEnv) trashAt(t *testing.T, id string, ago time.Duration) {
	t.Helper()
	res := e.do(t, http.MethodDelete, "/"+id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET deleted_at = now() - make_interval(secs => $2) WHERE id = $1`,
		id, ago.Seconds())
	require.NoError(t, err)
}

func secretExists(t *testing.T, id string) bool {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM secrets WHERE id = $1`, id).Scan(&n))
	return n == 1
}

func countWhere(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}

// Slice 6.5: past the retention a trashed secret goes, with its versions
// and share links; inside it, or not trashed, it stays. The audit log keeps
// its history and records the purge.
func TestTrashPurge_Boundary(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	mk := func(label string) string {
		return e.create(t, map[string]any{"type": "api_key", "label": label, "fields": map[string]string{"key": "k"}}).ID
	}
	due, recent, active := mk("Due"), mk("Recent"), mk("Active")
	res := e.do(t, http.MethodPatch, "/"+due, map[string]any{"fields": map[string]string{"key": "k2"}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	e.share(t, due, map[string]any{"ttl": "24h"})
	e.trashAt(t, due, thirtyDays+time.Hour)
	e.trashAt(t, recent, thirtyDays-time.Hour)
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET created_at = now() - interval '400 days' WHERE id = $1`, active)
	require.NoError(t, err)
	historyBefore := countWhere(t, `SELECT count(*) FROM audit_logs WHERE resource_id = $1`, due)
	require.Positive(t, historyBefore)

	require.NoError(t, newTrashPurge(t, app.pool).PurgeTrashedSecrets(t.Context()))

	assert.False(t, secretExists(t, due), "past the retention: purged")
	assert.True(t, secretExists(t, recent), "inside the retention: kept")
	assert.True(t, secretExists(t, active), "not in the trash: kept, however old")
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM secret_versions WHERE secret_id = $1`, due))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM share_links WHERE secret_id = $1`, due))
	assert.Equal(t, historyBefore+1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE resource_id = $1`, due),
		"its history stays, and the purge is recorded")
	var actor, label string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT actor_email, resource_label FROM audit_logs WHERE resource_id = $1 AND action = 'secret.purged'`, due).
		Scan(&actor, &label))
	assert.Equal(t, "system", actor)
	assert.Equal(t, "Due", label)

	// Nothing left to do: a second run purges nothing more.
	require.NoError(t, newTrashPurge(t, app.pool).PurgeTrashedSecrets(t.Context()))
	assert.True(t, secretExists(t, recent))
}

// The purge goes through one owner function the app role may execute but
// not outflank: it can't delete a secret itself, nor ask the function for
// a retention under a day. Nobody else may execute it.
func TestTrashPurge_FunctionIsTheOnlyDoor(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)
	young := e.create(t, map[string]any{"type": "api_key", "label": "Young", "fields": map[string]string{"key": "k"}}).ID
	e.trashAt(t, young, 2*time.Hour)

	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, string(script))
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `ALTER ROLE vaultly_app PASSWORD 'integration-test-only'`)
	require.NoError(t, err)
	cfg := app.pool.Config().Copy()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "vaultly_app", "integration-test-only"
	appPool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(appPool.Close)

	_, err = appPool.Exec(ctx, `DELETE FROM secrets WHERE id = $1`, young)
	require.ErrorContains(t, err, "permission denied", "the app role can't delete a secret")
	for name, sql := range map[string]string{
		"an hour":      `SELECT purge_trashed_secrets(interval '1 hour', 10)`,
		"zero":         `SELECT purge_trashed_secrets(interval '0', 10)`,
		"negative":     `SELECT purge_trashed_secrets(interval '-30 days', 10)`,
		"null":         `SELECT purge_trashed_secrets(NULL, 10)`,
		"a huge batch": `SELECT purge_trashed_secrets(interval '30 days', 100000)`,
		"an empty one": `SELECT purge_trashed_secrets(interval '30 days', 0)`,
		// Mixed units that compare as >= 1 day but land under a day ago, in
		// any month: no month is longer than 31 days.
		"a month less 31 days": `SELECT purge_trashed_secrets(interval '1 month -31 days', 10)`,
		"a day less 23 hours":  `SELECT purge_trashed_secrets(interval '1 day -23 hours', 10)`,
	} {
		_, err = appPool.Exec(ctx, sql)
		require.Errorf(t, err, "%s must be refused", name)
	}
	// Named one by one, it takes a day in the trash too (ADR-098).
	var gone int
	const byName = `SELECT delete_from_trash(workspace_id, ARRAY[id], '{}', created_by, NULL, NULL) FROM secrets WHERE id = $1`
	require.NoError(t, appPool.QueryRow(ctx, byName, young).Scan(&gone))
	assert.Zero(t, gone)
	assert.True(t, secretExists(t, young))

	// The trash time is the database's, not the app's: the app role can't
	// backdate a trashed secret, nor trash one with an old date.
	trashedAt := func(id string) time.Time {
		var at time.Time
		require.NoError(t, app.pool.QueryRow(ctx, `SELECT deleted_at FROM secrets WHERE id = $1`, id).Scan(&at))
		return at
	}
	before := trashedAt(young)
	_, err = appPool.Exec(ctx, `UPDATE secrets SET deleted_at = now() - interval '400 days' WHERE id = $1`, young)
	require.NoError(t, err)
	assert.WithinDuration(t, before, trashedAt(young), time.Second, "a trashed secret keeps its stamp")
	victim := e.create(t, map[string]any{"type": "api_key", "label": "Victim", "fields": map[string]string{"key": "k"}}).ID
	_, err = appPool.Exec(ctx, `UPDATE secrets SET status = 'trashed', deleted_at = now() - interval '400 days' WHERE id = $1`, victim)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), trashedAt(victim), time.Minute, "trashing stamps now(), whatever the app says")
	// Stamped when written, not when the transaction began: holding a
	// transaction open can't backdate a trash either.
	held := e.create(t, map[string]any{"type": "api_key", "label": "Held", "fields": map[string]string{"key": "k"}}).ID
	heldTx, err := appPool.Begin(ctx)
	require.NoError(t, err)
	var txStart time.Time
	require.NoError(t, heldTx.QueryRow(ctx, `SELECT now()`).Scan(&txStart))
	time.Sleep(1500 * time.Millisecond)
	_, err = heldTx.Exec(ctx, `UPDATE secrets SET status = 'trashed', deleted_at = now() WHERE id = $1`, held)
	require.NoError(t, err)
	require.NoError(t, heldTx.Commit(ctx))
	assert.Greater(t, trashedAt(held).Sub(txStart), time.Second, "the write's time, not the transaction's")

	var purgedNow int
	require.NoError(t, appPool.QueryRow(ctx, `SELECT purge_trashed_secrets(interval '1 day', 10)`).Scan(&purgedNow))
	assert.Zero(t, purgedNow, "so the purge can't be pointed at it")
	assert.True(t, secretExists(t, victim))

	// Through the function, with a real retention, the app role can purge.
	var n int
	require.NoError(t, appPool.QueryRow(ctx, `SELECT purge_trashed_secrets(interval '1 day', 10)`).Scan(&n))
	assert.Zero(t, n, "trashed two hours ago: not due")
	require.NoError(t, newTrashPurge(t, appPool).PurgeTrashedSecrets(ctx), "the worker's path, as vaultly_app")

	// SECURITY DEFINER, a fixed search_path, and no EXECUTE for PUBLIC.
	var definer, publicExec bool
	var config []string
	require.NoError(t, app.pool.QueryRow(ctx, `
		SELECT p.prosecdef, coalesce(p.proconfig, '{}'),
		       EXISTS (SELECT 1 FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		               WHERE a.grantee = 0 AND a.privilege_type = 'EXECUTE')
		FROM pg_proc p WHERE p.proname = 'purge_trashed_secrets'`).Scan(&definer, &config, &publicExec))
	assert.True(t, definer)
	assert.Contains(t, config, "search_path=pg_catalog, public, pg_temp")
	assert.False(t, publicExec, "PUBLIC can't execute it")
}

// A restore and the purge racing for the same secret: whichever locks it
// first wins, and the secret ends whole either way.
func TestTrashPurge_RestoreRacingThePurge(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)

	// The restore holds the row: the purge skips it, and it's restored.
	restored := e.create(t, map[string]any{"type": "api_key", "label": "Restored", "fields": map[string]string{"key": "k"}}).ID
	e.trashAt(t, restored, thirtyDays+time.Hour)
	tx, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT id FROM secrets WHERE id = $1 FOR UPDATE`, restored)
	require.NoError(t, err)
	purger := newTrashPurge(t, app.pool)
	purgeDone := make(chan error, 1)
	go func() { purgeDone <- purger.PurgeTrashedSecrets(context.Background()) }()
	select {
	case err = <-purgeDone:
		require.NoError(t, err, "the purge doesn't wait on a locked row")
	case <-time.After(10 * time.Second):
		t.Fatal("the purge blocked on a row being restored")
	}
	_, err = tx.Exec(ctx, `UPDATE secrets SET status = 'active', deleted_at = NULL WHERE id = $1`, restored)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	revealed, _ := e.reveal(t, restored)
	assert.Equal(t, "k", revealed.Fields["key"], "restored whole")

	// The purge holds the row: the restore waits, then finds nothing.
	purged := e.create(t, map[string]any{"type": "api_key", "label": "Purged", "fields": map[string]string{"key": "k"}}).ID
	e.trashAt(t, purged, thirtyDays+time.Hour)
	purgeTx, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	var n int
	require.NoError(t, purgeTx.QueryRow(ctx, `SELECT purge_trashed_secrets(interval '30 days', 10)`).Scan(&n))
	require.Equal(t, 1, n)
	// A plain request: assertions can't run off the test's goroutine.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		app.server.URL+e.path("/"+purged+"/restore"), http.NoBody)
	require.NoError(t, err)
	withBearer(e.token)(req)
	withWorkspace(e.ws)(req)
	restoreDone := make(chan int, 1)
	go func() {
		resp, doErr := app.client.Do(req)
		if doErr != nil {
			restoreDone <- 0
			return
		}
		_ = resp.Body.Close()
		restoreDone <- resp.StatusCode
	}()
	select {
	case code := <-restoreDone:
		t.Fatalf("the restore didn't wait for the purge: %d", code)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, purgeTx.Commit(ctx))
	select {
	case code := <-restoreDone:
		assert.Equal(t, http.StatusNotFound, code, "nothing left to restore")
	case <-time.After(10 * time.Second):
		t.Fatal("the restore never finished")
	}
	assert.False(t, secretExists(t, purged))
}

// A day is counted in the session's time zone, which any role may set. In one
// whose clock jumped 20 hours ahead an hour ago, a day ago is 4 hours ago.
func TestTrashPurge_TimeZone(t *testing.T) {
	app.resetTables(t)
	conn, err := asAppRole(t).Acquire(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, resetErr := conn.Exec(context.Background(), `RESET TimeZone`)
		assert.NoError(t, resetErr)
		conn.Release()
	})
	jump := time.Now().UTC().Add(-11 * time.Hour) // on the clock before it, 10 hours behind UTC
	day := jump.YearDay() - 1
	_, err = conn.Exec(t.Context(), fmt.Sprintf(`SET TimeZone = 'AAA-10BBB+10,%d,%d/%d'`, (day+60)%365, day, jump.Hour()))
	require.NoError(t, err)
	var hours float64
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT extract(epoch FROM now() - (now() - interval '1 day')) / 3600`).Scan(&hours))
	require.Less(t, hours, 5.0, "the zone must shorten the day for this test to mean anything")
	_, err = conn.Exec(t.Context(), `SELECT purge_trashed_secrets(interval '1 day', 10)`)
	require.ErrorContains(t, err, "at least 1 day")
}
