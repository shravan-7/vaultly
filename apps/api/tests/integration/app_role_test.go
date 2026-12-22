//go:build integration

package integration

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The production role script (scripts/db/app-role.sql) gives the app what it
// needs and nothing that could rewrite history. Logged in as vaultly_app (a
// real login, so session_user is the app role as it is in production), the
// audit log takes inserts but no update, delete or truncate, its triggers
// can't be disabled, and the purge flag opens nothing, not even through a
// workspace delete's FK cascade.
func TestAppRole_CanWorkButCantRewriteHistory(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t) // some audit rows to aim at
	ctx := t.Context()

	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	for range 2 { // idempotent
		_, err = app.pool.Exec(ctx, string(script))
		require.NoError(t, err)
	}
	_, err = app.pool.Exec(ctx, `ALTER ROLE vaultly_app PASSWORD 'integration-test-only'`)
	require.NoError(t, err)

	cfg := app.pool.Config().ConnConfig.Copy()
	cfg.User, cfg.Password = "vaultly_app", "integration-test-only"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	var sessionUser string
	require.NoError(t, conn.QueryRow(ctx, `SELECT session_user`).Scan(&sessionUser))
	require.Equal(t, "vaultly_app", sessionUser)

	asApp := func(sql string, args ...any) error {
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, sql, args...)
			return execErr
		})
	}

	// The everyday work is allowed.
	require.NoError(t, asApp(`SELECT count(*) FROM secrets`))
	require.NoError(t, asApp(`UPDATE vaults SET description = description WHERE workspace_id = $1`, e.ws))
	require.NoError(t, asApp(`INSERT INTO audit_logs (workspace_id, actor_email, action, resource_type)
		VALUES ($1, 'system', 'vault.updated', 'vault')`, e.ws))
	require.NoError(t, asApp(`SELECT count(*) FROM audit_logs`))
	// The instance audit log is readable (Slice 9.3 shows it), no more.
	require.NoError(t, asApp(`SELECT count(*) FROM instance_audit_logs`))
	// It writes it only through the owner's function, as a live instance
	// admin (Slice 9.3, ADR-071); anyone else is refused.
	var adminID, otherID string
	app.register(t, uniqueEmail()) // someone who isn't the admin
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE kind = 'person' ORDER BY created_at LIMIT 1`).Scan(&adminID))
	_, err = app.pool.Exec(ctx, `UPDATE users SET is_instance_admin = (id = $1) WHERE kind = 'person'`, adminID)
	require.NoError(t, err)
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT id::text FROM users WHERE kind = 'person' AND id <> $1 LIMIT 1`, adminID).Scan(&otherID))
	require.NoError(t, asApp(`SELECT record_instance_admin_action($1, 'user.enabled', $1, '{}')`, adminID))
	require.Error(t, asApp(`SELECT record_instance_admin_action($1, 'user.enabled', $1, '{}')`, otherID), "not an admin")
	require.NoError(t, asApp(`DELETE FROM revoked_access_tokens WHERE expires_at < now() - interval '1 day'`),
		"the worker's token purge still works")
	require.NoError(t, asApp(`DELETE FROM share_links WHERE expires_at < now() - interval '30 days'`),
		"so does its share-link purge")
	// A view's history is pruned in its own transaction (Slice 5.1).
	require.NoError(t, asApp(`DELETE FROM share_link_views WHERE viewed_at < now() - interval '30 days'`),
		"the share link view history can be pruned")

	var before int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE workspace_id = $1`, e.ws).Scan(&before))
	require.Positive(t, before)

	// History can't be rewritten.
	for name, sql := range map[string]string{
		"update":           `UPDATE audit_logs SET action = 'tampered'`,
		"delete":           `DELETE FROM audit_logs`,
		"truncate":         `TRUNCATE audit_logs`,
		"disable triggers": `ALTER TABLE audit_logs DISABLE TRIGGER ALL`,
		"drop trigger":     `DROP TRIGGER audit_logs_no_update_delete ON audit_logs`,
		"purge door":       `SET LOCAL vaultly.audit_purge = 'on'; DELETE FROM audit_logs`,
		// The operator's log (Slice 7.4, ADR-064): the app can't write it,
		// let alone change it.
		"instance log insert":   `INSERT INTO instance_audit_logs (actor_label, action) VALUES ('app', 'forged')`,
		"instance log update":   `UPDATE instance_audit_logs SET action = 'tampered'`,
		"instance log delete":   `DELETE FROM instance_audit_logs`,
		"instance log truncate": `TRUNCATE instance_audit_logs`,
		"instance log triggers": `ALTER TABLE instance_audit_logs DISABLE TRIGGER ALL`,
		"instance log drop":     `DROP TRIGGER instance_audit_logs_no_change ON instance_audit_logs`,
		"schema change":         `ALTER TABLE secrets ADD COLUMN sneaky TEXT`,
		"migration table":       `DELETE FROM schema_migrations`,
		// Nothing the app keeps a record of can be hard-deleted (ADR-039).
		"delete version":   `DELETE FROM secret_versions`,
		"delete secret":    `DELETE FROM secrets`,
		"delete workspace": `DELETE FROM workspaces`,
		// Memberships are removed by setting removed_at, never deleted (ADR-041).
		"delete membership": `DELETE FROM workspace_memberships`,
		// No temp tables, so no self-made triggers to fake a cascade.
		"temp table":   `CREATE TEMP TABLE sneaky (id int)`,
		"own function": `CREATE FUNCTION sneaky() RETURNS int LANGUAGE sql AS 'SELECT 1'`,
		// The FK cascade runs as the table owner; the door must still stay
		// shut because the session is the app's.
		"purge via workspace cascade": `SET LOCAL vaultly.audit_purge = 'on'; DELETE FROM workspaces WHERE id = '` + e.ws + `'`,
	} {
		require.Errorf(t, asApp(sql), "%s must be refused for vaultly_app", name)
	}

	var after int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE workspace_id = $1`, e.ws).Scan(&after))
	assert.Equal(t, before, after, "the history is intact")
}

// Every table the app deletes from (a DELETE in sqlc/queries) is one
// app-role.sql grants DELETE on. Found by the upgrade test (Slice 6.7):
// the other suites connect as the owner, so a missing grant only shows in
// production, where the app connects as vaultly_app.
func TestAppRole_GrantsEveryDeleteTheAppMakes(t *testing.T) {
	ctx := t.Context()
	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, string(script))
	require.NoError(t, err)

	files, err := filepath.Glob("../../sqlc/queries/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	deleteFrom := regexp.MustCompile(`(?i)DELETE\s+FROM\s+([a-z_]+)`)
	tables := map[string]bool{}
	for _, f := range files {
		sql, readErr := os.ReadFile(f) //nolint:gosec // G304: the repo's own query files
		require.NoError(t, readErr)
		for _, m := range deleteFrom.FindAllStringSubmatch(string(sql), -1) {
			tables[m[1]] = true
		}
	}
	require.NotEmpty(t, tables)
	for table := range tables {
		var can bool
		require.NoError(t, app.pool.QueryRow(ctx, `SELECT has_table_privilege('vaultly_app', $1, 'DELETE')`, table).Scan(&can))
		assert.Truef(t, can, "the app deletes from %s, but app-role.sql doesn't grant it DELETE", table)
	}
}
