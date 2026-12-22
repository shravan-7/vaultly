package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/export"
)

var (
	// ErrNoSchema means the database was never set up.
	ErrNoSchema = errors.New("this database holds no Vaultly schema")
	// ErrDirty means a migration failed half way: its data can't be trusted
	// to fit any schema.
	ErrDirty = errors.New("the database is marked dirty by a failed migration")
	// ErrChanged means a migration ran just as the backup began.
	ErrChanged = errors.New("the schema changed while the backup started: run it again")
)

const (
	versionTable   = "schema_migrations"
	exportsTable   = "vault_exports"
	versionsTable  = "secret_versions"
	usersTable     = "users"
	webhooksTable  = "webhooks"
	sealedVersion  = "fields_enc"
	sealedTOTP     = "totp_secret_enc"
	sealedPending  = "totp_pending_secret_enc"
	sealedWebhook  = "config_enc"
	sessionFormats = `SET LOCAL datestyle = 'ISO, YMD'; SET LOCAL intervalstyle = 'postgres';
		SET LOCAL extra_float_digits = 1; SET LOCAL statement_timeout = 0;
		SET LOCAL idle_in_transaction_session_timeout = 0`
)

// Source is what to back up.
type Source struct {
	Conn *pgx.Conn // as the database owner
	// Files holds the export files; nil when they're in a bucket.
	Files *export.LocalStorage
	// Ring seals the export files: a .env one is plain text, and the backup's
	// passphrase alone mustn't open a secret. Nil leaves the files out.
	Ring    *crypto.KeyRing
	Release string
	Now     time.Time
	// Warn hears of anything left out.
	Warn func(string)
}

// Create writes a backup of src to w, encrypted for the recipients. All of
// it is the database at one moment, whatever is written meanwhile. The
// database may be of any older schema.
func Create(ctx context.Context, src *Source, to []age.Recipient, w io.Writer) (*Manifest, Totals, error) {
	tx, locked, err := beginSnapshot(ctx, src.Conn)
	if err != nil {
		return nil, Totals{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // read only: nothing to undo
	m, files, err := describe(ctx, tx, src, locked)
	if err != nil {
		return nil, Totals{}, err
	}
	err = warnUnreadable(ctx, tx, m, src)
	if err != nil {
		return nil, Totals{}, err
	}
	totals, err := write(ctx, tx, src, m, files, to, w)
	return m, totals, err
}

// beginSnapshot starts the transaction that sees one moment, and returns the
// tables it holds. They're locked before the snapshot is taken, against a
// migration: LOCK TABLE takes none, but asking for the tables' names does.
func beginSnapshot(ctx context.Context, conn *pgx.Conn) (pgx.Tx, []Table, error) {
	tables, err := listTables(ctx, conn)
	if err != nil {
		return nil, nil, err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, fmt.Errorf("begin: %w", err)
	}
	setup := sessionFormats
	for i := range tables {
		setup += "; LOCK TABLE " + tableName(tables[i].Name) + " IN ACCESS SHARE MODE"
	}
	if _, err = tx.Exec(ctx, setup); err != nil {
		_ = tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // already failing
		return nil, nil, fmt.Errorf("lock the tables: %w", err)
	}
	return tx, tables, nil
}

// write writes the archive.
func write(ctx context.Context, tx pgx.Tx, src *Source, m *Manifest, files []string, to []age.Recipient, w io.Writer) (Totals, error) {
	a, err := newArchiveWriter(w, to, m.CreatedAt)
	if err != nil {
		return Totals{}, err
	}
	err = a.json(manifestName, m)
	if err != nil {
		return Totals{}, err
	}
	totals := Totals{Rows: make(map[string]int64, len(m.Tables))}
	for i := range m.Tables {
		t := &m.Tables[i]
		if totals.Rows[t.Name], err = dumpTable(ctx, tx, a, t); err != nil {
			return Totals{}, err
		}
	}
	if totals.Files, err = dumpFiles(a, files, src); err != nil {
		return Totals{}, err
	}
	err = a.json(endName, totals)
	if err != nil {
		return Totals{}, err
	}
	return totals, a.Close()
}

// describe reads the manifest and the export files to add. locked are the
// tables the transaction holds.
func describe(ctx context.Context, tx pgx.Tx, src *Source, locked []Table) (*Manifest, []string, error) {
	schema, err := schemaVersion(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if schema == 0 {
		return nil, nil, ErrNoSchema
	}
	m := &Manifest{Format: format, Release: src.Release, Schema: schema, CreatedAt: src.Now.UTC()}
	if m.Tables, err = listTables(ctx, tx); err != nil {
		return nil, nil, err
	}
	if !slices.EqualFunc(m.Tables, locked, func(a, b Table) bool { return a.Name == b.Name && slices.Equal(a.Columns, b.Columns) }) {
		return nil, nil, ErrChanged
	}
	if m.Sequences, err = listSequences(ctx, tx); err != nil {
		return nil, nil, err
	}
	files, err := listFiles(ctx, tx, m, src)
	if err != nil {
		return nil, nil, err
	}
	m.MasterKeys, err = listMasterKeys(ctx, tx, m)
	if err != nil {
		return nil, nil, err
	}
	if len(files) > 0 {
		m.MasterKeys = append(m.MasterKeys, int(src.Ring.Active()))
		slices.Sort(m.MasterKeys)
		m.MasterKeys = slices.Compact(m.MasterKeys)
	}
	return m, files, nil
}

// warnUnreadable says now, not on the day of a restore, that a value doesn't
// open with the configured master keys. It's backed up all the same.
func warnUnreadable(ctx context.Context, q querier, m *Manifest, src *Source) error {
	if src.Ring == nil {
		return nil
	}
	n, bad, err := checkSealed(ctx, q, m, src.Ring)
	if err != nil {
		return err
	}
	for _, e := range bad {
		src.Warn("WARNING: " + e.Error())
	}
	if len(bad) > 0 {
		src.Warn(fmt.Sprintf("WARNING: %d of %d sealed values don't open with the configured master keys: "+
			"restoring this backup will need the right keys, or -allow-unreadable", len(bad), n))
	}
	return nil
}

// querier is a connection or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// schemaVersion is the migration the database is at, 0 for none.
func schemaVersion(ctx context.Context, q querier) (uint, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT to_regclass('public.`+versionTable+`') IS NOT NULL`).Scan(&exists); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	if !exists {
		return 0, nil
	}
	var version uint
	var dirty bool
	err := q.QueryRow(ctx, `SELECT version, dirty FROM public.`+versionTable).Scan(&version, &dirty)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("read schema version: %w", err)
	case dirty:
		return 0, ErrDirty
	}
	return version, nil
}

// listTables is every table with the columns that hold data of their own.
// The schema version isn't one: a restore runs the migrations.
func listTables(ctx context.Context, q querier) ([]Table, error) {
	rows, err := q.Query(ctx, `
		SELECT c.relname::text, array_agg(a.attname::text ORDER BY a.attnum)
		FROM pg_class c
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r' AND c.relname <> $1
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
		GROUP BY c.relname ORDER BY c.relname`, versionTable)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Table])
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	return tables, nil
}

func listSequences(ctx context.Context, q querier) ([]Sequence, error) {
	rows, err := q.Query(ctx, `SELECT relname::text FROM pg_class
		WHERE relnamespace = 'public'::regnamespace AND relkind = 'S' ORDER BY relname`)
	if err != nil {
		return nil, fmt.Errorf("list sequences: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list sequences: %w", err)
	}
	out := make([]Sequence, len(names))
	for i, name := range names {
		out[i].Name = name
		if err := q.QueryRow(ctx, "SELECT last_value, is_called FROM "+tableName(name)).Scan(&out[i].Value, &out[i].Called); err != nil {
			return nil, fmt.Errorf("read sequence %s: %w", name, err)
		}
	}
	return out, nil
}

// listMasterKeys is the ids of the master keys the sealed values name. One
// that names none is key 1's (ADR-058).
func listMasterKeys(ctx context.Context, q querier, m *Manifest) ([]int, error) {
	ids := []int{}
	for i := range sealedColumns {
		c := &sealedColumns[i]
		if !m.has(c.table, c.column) {
			continue
		}
		rows, err := q.Query(ctx, fmt.Sprintf(
			`SELECT DISTINCT coalesce(substring(%s FROM '^(?:v2:)?k([0-9]+):')::int, 1) FROM public.%s WHERE %[1]s IS NOT NULL`,
			c.column, c.table,
		))
		if err != nil {
			return nil, fmt.Errorf("list master keys: %w", err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return nil, fmt.Errorf("list master keys: %w", err)
		}
		ids = append(ids, found...)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// sealedColumns are the values sealed with the master keys.
var sealedColumns = []struct{ table, column string }{
	{versionsTable, sealedVersion},
	{usersTable, sealedTOTP},
	{usersTable, sealedPending},
	{webhooksTable, sealedWebhook},
}

func (m *Manifest) has(table, column string) bool {
	return slices.ContainsFunc(m.Tables, func(t Table) bool {
		return t.Name == table && slices.Contains(t.Columns, column)
	})
}

func dumpTable(ctx context.Context, tx pgx.Tx, a *archiveWriter, t *Table) (int64, error) {
	p := &partWriter{a: a, name: t.Name}
	tag, err := tx.Conn().PgConn().CopyTo(ctx, p, "COPY "+tableName(t.Name)+" ("+columnList(t.Columns)+") TO STDOUT")
	if err != nil {
		return 0, fmt.Errorf("copy %s: %w", t.Name, err)
	}
	return tag.RowsAffected(), p.Close()
}

// exportFile is an export file in the snapshot.
type exportFile struct {
	key  string
	data []byte
}

// listFiles is the keys of the export files the snapshot's rows name and
// that haven't expired.
func listFiles(ctx context.Context, q querier, m *Manifest, src *Source) ([]string, error) {
	if src.Files == nil || !m.has(exportsTable, "storage_key") {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT storage_key FROM `+exportsTable+`
		WHERE storage_key IS NOT NULL AND expires_at > $1 ORDER BY storage_key`, src.Now)
	if err != nil {
		return nil, fmt.Errorf("list exports: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list exports: %w", err)
	}
	if len(keys) > 0 && src.Ring == nil {
		src.Warn(fmt.Sprintf("%d export files left out: sealing them needs the master key settings", len(keys)))
		return nil, nil
	}
	return keys, nil
}

// dumpFiles writes the export files, each sealed with the active master key.
// One can be gone already: the worker deletes them when they expire.
func dumpFiles(a *archiveWriter, keys []string, src *Source) (int, error) {
	n := 0
	for _, key := range keys {
		f := exportFile{key: key}
		err := f.read(src.Files)
		if errors.Is(err, os.ErrNotExist) {
			src.Warn("export file " + key + " is gone: left out")
			continue
		}
		if err != nil {
			return 0, err
		}
		sealed, err := src.Ring.Seal(f.data, fileAAD(key))
		if err != nil {
			return 0, fmt.Errorf("seal export file: %w", err)
		}
		if err := a.bytes(filePrefix+key, []byte(sealed)); err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

func (f *exportFile) read(files *export.LocalStorage) error {
	r, err := files.Open(f.key)
	if err != nil {
		return err
	}
	defer r.Close() //nolint:errcheck // only read
	if f.data, err = io.ReadAll(r); err != nil {
		return fmt.Errorf("read export file: %w", err)
	}
	return nil
}

// fileAAD binds a sealed export file to its name.
func fileAAD(key string) []byte { return []byte("vaultly/backup/file/v1/" + key) }

func tableName(name string) string { return pgx.Identifier{"public", name}.Sanitize() }

func columnList(columns []string) string {
	out := ""
	for i, c := range columns {
		if i > 0 {
			out += ", "
		}
		out += pgx.Identifier{c}.Sanitize()
	}
	return out
}
