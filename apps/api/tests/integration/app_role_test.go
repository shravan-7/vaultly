//go:build integration

package integration

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The production role script (scripts/db/app-role.sql) gives the app what it
// needs and nothing that could rewrite history: as vaultly_app, the audit
// log takes inserts but no update, delete or truncate, its triggers can't be
// disabled, and the purge flag opens nothing.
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

	asApp := func(t *testing.T, sql string, args ...any) error {
		t.Helper()
		conn, err := app.pool.Acquire(ctx)
		require.NoError(t, err)
		defer conn.Release()
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SET LOCAL ROLE vaultly_app`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, sql, args...)
			return err
		})
	}

	// The everyday work is allowed.
	require.NoError(t, asApp(t, `SELECT count(*) FROM secrets`))
	require.NoError(t, asApp(t, `UPDATE vaults SET description = description WHERE workspace_id = $1`, e.ws))
	require.NoError(t, asApp(t, `INSERT INTO audit_logs (workspace_id, actor_email, action, resource_type)
		VALUES ($1, 'system', 'vault.updated', 'vault')`, e.ws))
	require.NoError(t, asApp(t, `SELECT count(*) FROM audit_logs`))

	// History can't be rewritten.
	for name, sql := range map[string]string{
		"update":           `UPDATE audit_logs SET action = 'tampered'`,
		"delete":           `DELETE FROM audit_logs`,
		"truncate":         `TRUNCATE audit_logs`,
		"disable triggers": `ALTER TABLE audit_logs DISABLE TRIGGER ALL`,
		"drop trigger":     `DROP TRIGGER audit_logs_no_update_delete ON audit_logs`,
		"purge door":       `SET LOCAL vaultly.audit_purge = 'on'; DELETE FROM audit_logs`,
		"schema change":    `ALTER TABLE secrets ADD COLUMN sneaky TEXT`,
		"migration table":  `DELETE FROM schema_migrations`,
	} {
		require.Errorf(t, asApp(t, sql), "%s must be refused for vaultly_app", name)
	}

	var n int
	require.NoError(t, app.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs`).Scan(&n))
	assert.Positive(t, n, "the history is intact")
}
