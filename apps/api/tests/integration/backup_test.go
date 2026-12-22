//go:build integration

package integration

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/backup"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/dbsetup"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/service"
)

// Backup and restore (Slice 11.2, ADR-079).

type backupKey struct {
	to  []age.Recipient
	ids []age.Identity
}

func newBackupKey(t *testing.T) backupKey {
	t.Helper()
	pair, err := age.GenerateHybridIdentity()
	require.NoError(t, err)
	return backupKey{to: []age.Recipient{pair.Recipient()}, ids: []age.Identity{pair}}
}

// newDatabase creates an empty database owned by a role that isn't a
// superuser, as on a managed Postgres, and returns its URL and a connection.
func newDatabase(t *testing.T) (string, *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("restore_%d", time.Now().UnixNano())
	for _, sql := range []string{
		"CREATE ROLE " + name + " LOGIN CREATEROLE PASSWORD 'owner'",
		"CREATE DATABASE " + name + " OWNER " + name,
		// The one thing the migrations (000047) need a superuser for.
		"GRANT SET ON PARAMETER vaultly.audit_purge TO " + name,
	} {
		_, err := app.pool.Exec(ctx, sql)
		require.NoError(t, err)
	}
	u, err := url.Parse(app.pool.Config().ConnString())
	require.NoError(t, err)
	u.Path, u.User = "/"+name, url.UserPassword(name, "owner")
	conn, err := pgx.Connect(ctx, u.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close(ctx)
		_, _ = app.pool.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		_, _ = app.pool.Exec(ctx, "DROP OWNED BY "+name)
		_, _ = app.pool.Exec(ctx, "DROP ROLE "+name)
	})
	return u.String(), conn
}

func ownerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), app.pool.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// withSchemaVersion records the version the suite's migrations left the
// database at: they run without golang-migrate.
func withSchemaVersion(t *testing.T) uint {
	t.Helper()
	latest, err := dbsetup.LatestVersion()
	require.NoError(t, err)
	ctx := context.Background()
	_, err = app.pool.Exec(ctx, `CREATE TABLE schema_migrations (version bigint PRIMARY KEY, dirty boolean NOT NULL)`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = app.pool.Exec(ctx, `DROP TABLE schema_migrations`) })
	_, err = app.pool.Exec(ctx, `INSERT INTO schema_migrations VALUES ($1, false)`, latest)
	require.NoError(t, err)
	return latest
}

func takeBackup(t *testing.T, conn *pgx.Conn, files *export.LocalStorage, to []age.Recipient) (*backup.Manifest, backup.Totals, []byte) {
	t.Helper()
	var out bytes.Buffer
	m, totals, err := backup.Create(t.Context(), &backup.Source{
		Conn: conn, Files: files, Ring: app.cipher, Release: "test", Now: time.Now(), Warn: func(s string) { t.Log(s) },
	}, to, &out)
	require.NoError(t, err)
	return m, totals, out.Bytes()
}

func targetFor(t *testing.T, databaseURL string, conn *pgx.Conn, ring *crypto.KeyRing) *backup.Target {
	t.Helper()
	latest, err := dbsetup.LatestVersion()
	require.NoError(t, err)
	return &backup.Target{
		Conn: conn, Latest: latest, Ring: ring, Warn: func(s string) { t.Log(s) },
		Migrate: func(v uint) error { return dbsetup.MigrateTo(databaseURL, v) },
	}
}

// contents is a database's every row, and the constraints and triggers that
// guard them, as text.
func contents(t *testing.T, conn *pgx.Conn) map[string]string {
	t.Helper()
	ctx := t.Context()
	out := map[string]string{}
	rows, err := conn.Query(ctx, `SELECT relname::text FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r'`)
	require.NoError(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	queries := map[string]string{
		"constraints": `SELECT string_agg(conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid) || convalidated, E'\n' ORDER BY conrelid::regclass::text, conname)
			FROM pg_constraint WHERE connamespace = 'public'::regnamespace`,
		"triggers": `SELECT string_agg(pg_get_triggerdef(oid) || tgenabled::text, E'\n' ORDER BY tgrelid::regclass::text, tgname) FROM pg_trigger WHERE NOT tgisinternal`,
		"sequence": `SELECT last_value::text || is_called FROM audit_stream_queue_id_seq`,
	}
	for _, name := range tables {
		queries[name] = `SELECT coalesce(string_agg(x::text, E'\n' ORDER BY x::text), '') FROM ` + pgx.Identifier{name}.Sanitize() + ` x`
	}
	for name, sql := range queries {
		var v string
		require.NoError(t, conn.QueryRow(ctx, sql).Scan(&v), name)
		out[name] = v
	}
	return out
}

// An instance with a bit of everything comes back the same on an empty
// database: every row, the constraints and triggers, the export files. The
// keys aren't in the backup, not even once it's decrypted.
func TestBackup_RestoresEverything(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "\\N, \\t and \"quotes\" é", "fields": map[string]string{"key": "sk_1"}})
	res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": "sk_2"}})
	require.Equal(t, http.StatusOK, res.statusCode)
	e.share(t, s.ID, map[string]any{"ttl": "24h", "maxViews": 5})
	p := app.newPlainPerson(t)
	app.enableTOTP(t, &p)
	e.createWebhook(t, "https://hooks.example.com/T0/secret", service.AuditVaultCreated)
	version := withSchemaVersion(t)

	// An export file, and one whose file is already gone.
	files, err := export.NewLocalStorage(t.TempDir())
	require.NoError(t, err)
	for i, id := range []string{"0192aaaa-0000-7000-8000-000000000001", "0192aaaa-0000-7000-8000-000000000002"} {
		key := export.Key(id, "zip")
		_, err = app.pool.Exec(t.Context(), `
			INSERT INTO vault_exports (id, workspace_id, vault_id, requested_by, format, status, storage_key, ready_at)
			SELECT $1, v.workspace_id, v.id, v.created_by, 'zip', 'ready', $2, now() FROM vaults v LIMIT 1`, id, key)
		require.NoError(t, err)
		if i == 0 {
			require.NoError(t, files.Put(t.Context(), key, []byte("API_KEY=in-an-export")))
		}
	}

	key := newBackupKey(t)
	source := ownerConn(t)
	before := contents(t, source)
	m, totals, data := takeBackup(t, source, files, key.to)
	assert.Equal(t, version, m.Schema)
	assert.Equal(t, []int{1}, m.MasterKeys)
	assert.Equal(t, 1, totals.Files)
	noKeysIn(t, data, key)

	databaseURL, conn := newDatabase(t)
	to := targetFor(t, databaseURL, conn, app.cipher)
	dir := t.TempDir()
	to.Files, err = export.NewLocalStorage(dir)
	require.NoError(t, err)
	_, done, err := backup.Restore(t.Context(), bytes.NewReader(data), key.ids, to)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, done.Sealed, 4, "two versions, a TOTP secret, a webhook")
	after := contents(t, conn)
	for name := range before {
		assert.Equal(t, before[name], after[name], name)
	}
	file, err := os.ReadFile(filepath.Join(dir, "exports", "0192aaaa-0000-7000-8000-000000000001.zip")) //nolint:gosec // the test's own directory
	require.NoError(t, err)
	assert.Equal(t, "API_KEY=in-an-export", string(file))

	// The guards are back.
	_, err = conn.Exec(t.Context(), `DELETE FROM audit_logs`)
	require.Error(t, err)
	// And it won't do it twice.
	_, _, err = backup.Restore(t.Context(), bytes.NewReader(data), key.ids, to)
	require.ErrorIs(t, err, backup.ErrNotEmpty)
}

// noKeysIn decrypts a backup and looks for the master keys, in any form
// they're written in, and for a secret's plain text.
func noKeysIn(t *testing.T, data []byte, key backupKey) {
	t.Helper()
	dec, err := age.Decrypt(bytes.NewReader(data), key.ids...)
	require.NoError(t, err)
	gz, err := gzip.NewReader(dec)
	require.NoError(t, err)
	plain, err := io.ReadAll(gz)
	require.NoError(t, err)
	require.Contains(t, string(plain), "secret_versions")
	for _, k := range app.masterKeys {
		for _, form := range []string{string(k), hex.EncodeToString(k), base64.StdEncoding.EncodeToString(k)} {
			assert.False(t, bytes.Contains(plain, []byte(form)), "a master key is in the backup")
		}
	}
	assert.NotContains(t, string(plain), "sk_2")
	assert.NotContains(t, string(plain), "in-an-export", "an export file needs the master key too")
	assert.NotContains(t, string(plain), "PRIVATE KEY")
}

// With the wrong keys, or a file cut short, nothing is left behind, and the
// same database takes the right one afterwards.
func TestBackup_FailedRestoreLeavesNothing(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.create(t, map[string]any{"type": "api_key", "label": "Key", "fields": map[string]string{"key": "sk_1"}})
	withSchemaVersion(t)
	key := newBackupKey(t)
	_, _, data := takeBackup(t, ownerConn(t), nil, key.to)

	databaseURL, conn := newDatabase(t)
	restore := func(data []byte, ring *crypto.KeyRing) error {
		_, _, err := backup.Restore(t.Context(), bytes.NewReader(data), key.ids, targetFor(t, databaseURL, conn, ring))
		return err
	}
	onlyKey2, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{2: app.masterKeys[2]}, 2)
	require.NoError(t, err)
	err = restore(data, onlyKey2)
	require.ErrorIs(t, err, backup.ErrKeys)
	assert.Contains(t, err.Error(), "needs master keys [1]")

	// Another key under the right id is only noticed by opening the values.
	wrongKey1, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: app.masterKeys[2]}, 1)
	require.NoError(t, err)
	require.ErrorIs(t, restore(data, wrongKey1), backup.ErrKeys)
	for _, cut := range []int{len(data) - 1, len(data) - 200, len(data) / 2} {
		require.ErrorIs(t, restore(data[:cut], app.cipher), backup.ErrDamaged, "cut at %d", cut)
	}
	var users int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM users`).Scan(&users))
	assert.Zero(t, users)

	require.NoError(t, restore(data, app.cipher))
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM users`).Scan(&users))
	assert.Positive(t, users)
}

// A value that was damaged in the database is warned of when it's backed up,
// stops a restore, and doesn't stop one that's told to go on.
func TestBackup_UnreadableValue(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	for _, label := range []string{"One", "Two"} {
		e.create(t, map[string]any{"type": "api_key", "label": label, "fields": map[string]string{"key": "sk"}})
	}
	hook := e.createWebhook(t, "https://hooks.example.com/T0/secret", service.AuditVaultCreated)
	_, err := app.pool.Exec(t.Context(), `UPDATE webhooks SET config_enc = 'k7:AAAA' WHERE id = $1`, hook.ID)
	require.NoError(t, err)
	withSchemaVersion(t)

	key := newBackupKey(t)
	var out bytes.Buffer
	var warnings []string
	m, _, err := backup.Create(t.Context(), &backup.Source{
		Conn: ownerConn(t), Ring: app.cipher, Now: time.Now(), Warn: func(s string) { warnings = append(warnings, s) },
	}, key.to, &out)
	require.NoError(t, err)
	assert.Equal(t, []int{1, 7}, m.MasterKeys)
	require.Len(t, warnings, 2)
	assert.Contains(t, warnings[0], "webhooks "+hook.ID)

	databaseURL, conn := newDatabase(t)
	to := targetFor(t, databaseURL, conn, app.cipher)
	_, _, err = backup.Restore(t.Context(), bytes.NewReader(out.Bytes()), key.ids, to)
	require.ErrorIs(t, err, backup.ErrKeys)
	to.AllowUnreadable = true
	_, done, err := backup.Restore(t.Context(), bytes.NewReader(out.Bytes()), key.ids, to)
	require.NoError(t, err)
	assert.Equal(t, 1, done.Unreadable)
	assert.GreaterOrEqual(t, done.Sealed, 3)
}

// A migration that stops half way, before the load, says how to go on.
func TestBackup_MigrationStopsHalfway(t *testing.T) {
	ctx := t.Context()
	oldURL, old := newDatabase(t)
	require.NoError(t, dbsetup.MigrateTo(oldURL, 44))
	key := newBackupKey(t)
	_, _, data := takeBackup(t, old, nil, key.to)

	databaseURL, conn := newDatabase(t)
	to := targetFor(t, databaseURL, conn, app.cipher)
	to.Migrate = func(uint) error {
		require.NoError(t, dbsetup.MigrateTo(databaseURL, 20))
		_, err := conn.Exec(ctx, `UPDATE schema_migrations SET dirty = true`)
		require.NoError(t, err)
		return io.ErrUnexpectedEOF
	}
	for range 2 { // the first time, and when it's run again
		_, _, err := backup.Restore(ctx, bytes.NewReader(data), key.ids, to)
		require.ErrorIs(t, err, backup.ErrHalfway)
	}
	// Taking a backup of that is refused too.
	_, _, err := backup.Create(ctx, &backup.Source{Conn: conn, Now: time.Now()}, key.to, io.Discard)
	require.ErrorIs(t, err, backup.ErrDirty)
}

// A backup from an older schema, before webhooks, restores and migrates on.
func TestBackup_OlderSchema(t *testing.T) {
	ctx := t.Context()
	oldURL, old := newDatabase(t)
	require.NoError(t, dbsetup.MigrateTo(oldURL, 44))
	_, err := old.Exec(ctx, `INSERT INTO users (email, full_name) VALUES ('ann@example.com', 'Ann')`)
	require.NoError(t, err)
	// Someone's own table and column don't stop either.
	_, err = old.Exec(ctx, `CREATE TABLE our_notes (note text); INSERT INTO our_notes VALUES ('hi');
		ALTER TABLE users ADD COLUMN "Our Badge" int[]; UPDATE users SET "Our Badge" = '{1,2}'`)
	require.NoError(t, err)
	key := newBackupKey(t)
	m, _, data := takeBackup(t, old, nil, key.to)
	assert.Equal(t, uint(44), m.Schema)
	assert.Empty(t, m.MasterKeys)

	databaseURL, conn := newDatabase(t)
	to := targetFor(t, databaseURL, conn, app.cipher)
	var warnings []string
	to.Warn = func(s string) { warnings = append(warnings, s) }
	_, _, err = backup.Restore(ctx, bytes.NewReader(data), key.ids, to)
	require.NoError(t, err)
	assert.Equal(t, []string{"table our_notes isn't Vaultly's: left out", "column users.Our Badge isn't Vaultly's: left out"}, warnings)
	version, err := dbsetup.Migrate(databaseURL)
	require.NoError(t, err)
	assert.Equal(t, to.Latest, version)
	var name string
	require.NoError(t, conn.QueryRow(ctx, `SELECT full_name FROM users WHERE email = 'ann@example.com'`).Scan(&name))
	assert.Equal(t, "Ann", name)

	// The other way round is refused, before anything is touched.
	emptyURL, empty := newDatabase(t)
	older := targetFor(t, emptyURL, empty, app.cipher)
	older.Latest = 43
	_, _, err = backup.Restore(ctx, bytes.NewReader(data), key.ids, older)
	require.ErrorIs(t, err, backup.ErrNewerSchema)
	// So is a database that isn't Vaultly's.
	_, err = empty.Exec(ctx, `CREATE TABLE something (id int)`)
	require.NoError(t, err)
	_, _, err = backup.Restore(ctx, bytes.NewReader(data), key.ids, targetFor(t, emptyURL, empty, app.cipher))
	require.ErrorIs(t, err, backup.ErrNotEmpty)
	_, _, err = backup.Create(ctx, &backup.Source{Conn: empty, Now: time.Now()}, key.to, io.Discard)
	require.ErrorIs(t, err, backup.ErrNoSchema)
}
