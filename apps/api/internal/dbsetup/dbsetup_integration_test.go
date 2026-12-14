//go:build integration

package dbsetup_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/dbsetup"
	"github.com/shravan-7/vaultly/internal/testutil"
)

// A fresh database, set up the way the Compose stack's migrate service does
// it: migrated by its owner, with vaultly_app able to log in with its own
// password and unable to pass for the owner.
func TestSetup_FreshDatabase(t *testing.T) {
	ctx := t.Context()
	container, ownerURL, err := testutil.StartPostgres(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	version, err := dbsetup.Migrate(ownerURL)
	require.NoError(t, err)
	require.Positive(t, version)
	again, err := dbsetup.Migrate(ownerURL)
	require.NoError(t, err, "nothing pending is not an error")
	assert.Equal(t, version, again)

	owner, err := pgx.Connect(ctx, ownerURL)
	require.NoError(t, err)
	t.Cleanup(func() { _ = owner.Close(context.Background()) })

	// The CLI's bookkeeping, so `make migrate-up` and this agree.
	var current uint
	var dirty bool
	require.NoError(t, owner.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations`).Scan(&current, &dirty))
	assert.Equal(t, version, current)
	assert.False(t, dirty)

	const password = "app-role-password-0123"
	for range 2 { // idempotent, as it runs on every start
		require.NoError(t, dbsetup.SetupAppRole(ctx, owner, password))
	}

	cfg, err := pgx.ParseConfig(ownerURL)
	require.NoError(t, err)
	cfg.User, cfg.Password = dbsetup.AppRole, password
	app, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err, "vaultly_app logs in with the SCRAM verifier we set")
	t.Cleanup(func() { _ = app.Close(context.Background()) })

	require.ErrorIs(t, dbsetup.CheckOwner(ctx, app), dbsetup.ErrRunAsAppRole)
	require.ErrorIs(t, dbsetup.SetupAppRole(ctx, app, password), dbsetup.ErrRunAsAppRole)
	_, err = app.Exec(ctx, `SELECT count(*) FROM secrets`)
	require.NoError(t, err, "the app role has its grants")
	_, err = app.Exec(ctx, `DELETE FROM secrets`)
	require.Error(t, err, "and no more")

	cfg.Password = "not-the-password-000"
	_, err = pgx.ConnectConfig(ctx, cfg)
	require.Error(t, err)
}
