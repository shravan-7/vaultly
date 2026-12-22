//go:build integration

package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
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

// Audit streaming and retention (Slice 10.4, ADR-076).

// collector keeps what it's sent, unless it's down.
type collector struct {
	mu   sync.Mutex
	down bool
	got  []service.AuditStreamEntry
}

var errCollectorDown = errors.New("collector down")

func (c *collector) Send(_ context.Context, entries []service.AuditStreamEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errCollectorDown
	}
	c.got = append(c.got, entries...)
	return nil
}

func (c *collector) actions() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.got))
	for i := range c.got {
		out[i] = c.got[i].Action
	}
	return out
}

// newStreamer returns a started streamer on pool, and turns streaming off
// again after the test.
func newStreamer(t *testing.T, pool *pgxpool.Pool, sink service.AuditSink) *service.AuditStreamer {
	t.Helper()
	db := &database.Pool{Pool: pool}
	s := service.NewAuditStreamer(postgres.NewAuditStreamStore(db), postgres.NewTransactor(db), sink, zap.NewNop())
	_, err := s.Start(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := app.pool.Exec(context.Background(), `SELECT set_audit_stream(false)`)
		assert.NoError(t, err)
		_, err = app.pool.Exec(context.Background(), `DELETE FROM audit_stream_queue`)
		assert.NoError(t, err)
	})
	return s
}

func queued(t *testing.T) int {
	t.Helper()
	return countWhere(t, `SELECT count(*) FROM audit_stream_queue`)
}

// asAppRole is a pool that connects as vaultly_app, as production does.
func asAppRole(t *testing.T) *pgxpool.Pool {
	t.Helper()
	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), string(script))
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `ALTER ROLE vaultly_app PASSWORD 'integration-test-only'`)
	require.NoError(t, err)
	cfg := app.pool.Config().Copy()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "vaultly_app", "integration-test-only"
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

// Every entry, the instance log's too, reaches the collector in order; one
// that's down gets them later, and nothing is queued while streaming is off.
func TestAuditStream(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	assert.Zero(t, queued(t), "off: nothing is queued")

	pool := asAppRole(t)
	c := &collector{down: true}
	s := newStreamer(t, pool, c)
	secret := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_live_hidden"}})
	_, err := app.pool.Exec(t.Context(), `INSERT INTO instance_audit_logs (actor_label, action, target_email) VALUES ('operator', 'user.disabled', 'ada@example.com')`)
	require.NoError(t, err)
	_, err = s.SendNext(t.Context())
	require.ErrorIs(t, err, errCollectorDown)
	assert.Equal(t, 3, queued(t), "kept for later")

	c.down = false
	n, err := s.SendNext(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, []string{"audit_stream.enabled", service.AuditSecretCreated, "user.disabled"}, c.actions())
	assert.Zero(t, queued(t))
	created := c.got[1]
	assert.Equal(t, e.ws, created.Workspace.ID)
	assert.Equal(t, secret.ID, created.Resource.ID)
	assert.Equal(t, "Stripe", created.Resource.Label)
	assert.NotEmpty(t, created.Actor.ID)
	assert.NotContains(t, string(created.Metadata), "sk_live_hidden")
	assert.Equal(t, service.AuditSourceInstance, c.got[2].Source)
	assert.Equal(t, "ada@example.com", c.got[2].Resource.Label)

	// Turned off: recorded, and what was queued is forgotten.
	e.create(t, map[string]any{"type": "api_key", "label": "Other", "fields": map[string]string{"key": "k"}})
	assert.Equal(t, 1, queued(t))
	newStreamer(t, pool, nil)
	assert.Equal(t, 1, queued(t), "only the record of that")
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM instance_audit_logs WHERE action = 'audit_stream.disabled'`))
	for i := range 2 {
		changed, startErr := s.Start(t.Context())
		require.NoError(t, startErr)
		assert.Equal(t, i == 0, changed)
	}
	c.got = nil
	_, err = s.SendNext(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"audit_stream.disabled", "audit_stream.enabled"}, c.actions(), "the collector learns of the gap")
	assert.Equal(t, 2, countWhere(t, `SELECT count(*) FROM instance_audit_logs WHERE action = 'audit_stream.enabled'`), "only when it changes")
}

// While one worker sends, another sends nothing, so entries stay in order.
func TestAuditStream_OneWorkerAtATime(t *testing.T) {
	app.resetTables(t)
	c := &collector{}
	s := newStreamer(t, app.pool, c)
	tx, err := app.pool.Begin(t.Context())
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('vaultly:audit-stream', 0))`)
	require.NoError(t, err)
	n, err := s.SendNext(t.Context())
	require.NoError(t, err)
	assert.Zero(t, n)
	require.NoError(t, tx.Rollback(t.Context()))
	n, err = s.SendNext(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
}

// oldEntry inserts an entry of that age and returns its id.
func (e secretEnv) oldEntry(t *testing.T, age time.Duration) string {
	t.Helper()
	var id string
	require.NoError(t, app.pool.QueryRow(t.Context(), `INSERT INTO audit_logs (workspace_id, actor_email, action, resource_type, created_at)
		VALUES ($1, 'system', 'vault.updated', 'vault', now() - make_interval(secs => $2)) RETURNING id`, e.ws, age.Seconds()).Scan(&id))
	return id
}

func entryExists(t *testing.T, id string) bool {
	t.Helper()
	return countWhere(t, `SELECT count(*) FROM audit_logs WHERE id = $1`, id) == 1
}

// Past the retention an entry goes, inside it it stays; the purge is
// recorded; and one the collector doesn't have yet waits.
func TestAuditRetention_Boundary(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	pool := asAppRole(t)
	const ninety = 90 * 24 * time.Hour
	purge, err := service.NewAuditPurgeService(postgres.NewAuditStreamStore(&database.Pool{Pool: pool}), ninety, zap.NewNop())
	require.NoError(t, err)

	due, recent := e.oldEntry(t, ninety+time.Hour), e.oldEntry(t, ninety-time.Hour)
	require.NoError(t, purge.PurgeAuditLogs(t.Context()))
	assert.False(t, entryExists(t, due))
	assert.True(t, entryExists(t, recent))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM instance_audit_logs WHERE action = 'audit_log.purged' AND metadata->>'entries' = '1'`))
	require.NoError(t, purge.PurgeAuditLogs(t.Context()))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM instance_audit_logs WHERE action = 'audit_log.purged'`), "nothing to purge, nothing to record")

	c := &collector{}
	s := newStreamer(t, pool, c)
	waiting := e.oldEntry(t, ninety+time.Hour)
	require.NoError(t, purge.PurgeAuditLogs(t.Context()))
	assert.True(t, entryExists(t, waiting), "not streamed yet")
	_, err = s.SendNext(t.Context())
	require.NoError(t, err)
	require.NoError(t, purge.PurgeAuditLogs(t.Context()))
	assert.False(t, entryExists(t, waiting))
}

// refusedToApp runs sql as the app's role with the purge flag set, in a
// transaction of its own, and expects the refusal.
func refusedToApp(t *testing.T, pool *pgxpool.Pool, refusal, sql string, args ...any) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	require.NoError(t, err)
	defer func() { assert.NoError(t, tx.Rollback(context.Background())) }()
	_, err = tx.Exec(t.Context(), `SET LOCAL vaultly.audit_purge = 'on'`)
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), sql, args...)
	require.ErrorContains(t, err, refusal, sql)
}

// The app's role can neither change nor delete an entry itself, whatever it
// sets, nor through a cascade; the one function it may call refuses less
// than 30 days; and it can't stop the stream without a record.
func TestAuditRetention_FunctionIsTheOnlyDoor(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	e := newSecretEnv(t)
	pool := asAppRole(t)
	old := e.oldEntry(t, 400*24*time.Hour)

	for _, sql := range []string{
		`DELETE FROM audit_logs`,
		`UPDATE audit_logs SET actor_email = 'someone@example.com'`,
		`TRUNCATE audit_logs CASCADE`,
		`DELETE FROM workspaces`,
		`DELETE FROM instance_audit_logs`,
		`INSERT INTO instance_audit_logs (actor_label, action) VALUES ('system', 'audit_log.purged')`,
		`UPDATE audit_stream SET enabled = false`,
		`INSERT INTO audit_stream_queue (audit_log_id) SELECT id FROM audit_logs`,
		`UPDATE audit_stream_queue SET audit_log_id = NULL`,
	} {
		refusedToApp(t, pool, "permission denied", sql)
	}

	// Even with DELETE granted by mistake, the trigger holds: directly, and
	// through a workspace's cascade, which runs as the owner.
	_, err := app.pool.Exec(ctx, `GRANT DELETE ON audit_logs, workspaces TO vaultly_app`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, revokeErr := app.pool.Exec(context.Background(), `REVOKE DELETE ON audit_logs, workspaces FROM vaultly_app`)
		assert.NoError(t, revokeErr)
	})
	for _, sql := range []string{`DELETE FROM audit_logs WHERE created_at < now() - interval '300 days'`, `DELETE FROM workspaces`} {
		refusedToApp(t, pool, "append-only", sql)
	}

	// All its entries old enough to purge: only being a cascade refuses it.
	tx, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SET LOCAL vaultly.audit_purge = 'on'`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `DELETE FROM audit_logs WHERE created_at > now() - interval '40 days' AND workspace_id = $1`, e.ws)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	refusedToApp(t, pool, "append-only", `DELETE FROM workspaces WHERE id = $1`, e.ws)
	assert.True(t, entryExists(t, old))
	young := e.oldEntry(t, 29*24*time.Hour)

	// Even a function of the owner's can't delete a young entry for it.
	_, err = app.pool.Exec(ctx, `CREATE FUNCTION test_careless_purge() RETURNS void LANGUAGE sql SECURITY DEFINER
		SET vaultly.audit_purge = 'on' AS $$DELETE FROM public.audit_logs WHERE created_at > now() - interval '720 hours'$$`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := app.pool.Exec(context.Background(), `DROP FUNCTION test_careless_purge()`)
		assert.NoError(t, dropErr)
	})
	_, err = pool.Exec(ctx, `SELECT test_careless_purge()`)
	require.ErrorContains(t, err, "append-only")

	for name, sql := range map[string]string{
		"29 days":               `SELECT purge_audit_logs(interval '29 days', 10)`,
		"zero":                  `SELECT purge_audit_logs(interval '0', 10)`,
		"negative":              `SELECT purge_audit_logs(interval '-90 days', 10)`,
		"null":                  `SELECT purge_audit_logs(NULL, 10)`,
		"two months less 40":    `SELECT purge_audit_logs(interval '2 months -40 days', 10)`,
		"a huge batch":          `SELECT purge_audit_logs(interval '90 days', 100001)`,
		"an empty one":          `SELECT purge_audit_logs(interval '90 days', 0)`,
		"neither on nor off":    `SELECT set_audit_stream(NULL)`,
		"infinitely long ahead": `SELECT purge_audit_logs(interval '-infinity', 10)`,
	} {
		_, err = pool.Exec(ctx, sql)
		require.Errorf(t, err, "%s must be refused", name)
	}
	assert.True(t, entryExists(t, old))
	assert.Equal(t, 1, countWhere(t, `SELECT purge_audit_logs(interval '30 days', 10)`))
	assert.False(t, entryExists(t, old))
	assert.True(t, entryExists(t, young))

	for _, fn := range []string{"purge_audit_logs", "set_audit_stream", "queue_audit_stream"} {
		var definer, publicExec bool
		var config []string
		require.NoError(t, app.pool.QueryRow(ctx, `
			SELECT p.prosecdef, coalesce(p.proconfig, '{}'),
			       EXISTS (SELECT 1 FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
			               WHERE a.grantee = 0 AND a.privilege_type = 'EXECUTE')
			FROM pg_proc p WHERE p.proname = $1`, fn).Scan(&definer, &config, &publicExec))
		assert.True(t, definer, fn)
		assert.Contains(t, config, "search_path=pg_catalog, public, pg_temp", fn)
		if fn != "queue_audit_stream" { // a trigger function can't be called
			assert.False(t, publicExec, fn)
		}
	}
}

// bentDays sets a zone whose clock jumped two weeks ahead lately, which any
// role may: days are counted in the session's zone, and 30 there are 16.
func bentDays(t *testing.T, conn *pgxpool.Conn) {
	t.Helper()
	jump := time.Now().UTC().AddDate(0, 0, -10).YearDay() - 1
	_, err := conn.Exec(t.Context(), fmt.Sprintf(`SET TimeZone = 'AAA-167BBB+167,%d,%d'`, (jump+60)%365, jump))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, resetErr := conn.Exec(context.Background(), `RESET TimeZone`)
		assert.NoError(t, resetErr)
		conn.Release()
	})
}

func TestAuditRetention_TimeZone(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	young := e.oldEntry(t, 20*24*time.Hour)
	conn, err := asAppRole(t).Acquire(t.Context())
	require.NoError(t, err)
	bentDays(t, conn)
	var hours float64
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT extract(epoch FROM now() - (now() - interval '30 days')) / 3600`).Scan(&hours))
	require.Less(t, hours, 480.0, "the zone must shorten the days for this test to mean anything")
	_, err = conn.Exec(t.Context(), `SELECT purge_audit_logs(interval '30 days', 100)`)
	require.ErrorContains(t, err, "at least 30 days")
	assert.True(t, entryExists(t, young))
}

// The worker puts the switch back if something else flips it, and says so.
func TestAuditStream_SwitchedOffBehindItsBack(t *testing.T) {
	app.resetTables(t)
	pool := asAppRole(t)
	s := newStreamer(t, pool, &collector{})
	_, err := pool.Exec(t.Context(), `SELECT set_audit_stream(false)`)
	require.NoError(t, err)
	changed, err := s.Start(t.Context())
	require.NoError(t, err)
	assert.True(t, changed)
	since, err := postgres.NewAuditStreamStore(&database.Pool{Pool: pool}).WaitingSince(t.Context())
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), since, time.Minute)
}
