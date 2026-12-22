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

	"github.com/shravan-7/vaultly/internal/export"
)

var (
	// ErrNoSchema means the database was never set up.
	ErrNoSchema = errors.New("this database holds no Vaultly schema")
	// ErrDirty means a migration failed half way: its data can't be trusted
	// to fit any schema.
	ErrDirty = errors.New("the database is marked dirty by a failed migration: fix that first")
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
	Files   *export.LocalStorage
	Release string
	Now     time.Time
	// Warn hears of anything left out.
	Warn func(string)
}

// Create writes a backup of src to w, encrypted for the recipients. All of
// it is the database at one moment, whatever is written meanwhile. The
// database may be of any older schema.
func Create(ctx context.Context, src *Source, to []age.Recipient, w io.Writer) (*Manifest, Totals, error) {
	tx, err := src.Conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, Totals{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // read only: nothing to undo
	if _, err = tx.Exec(ctx, sessionFormats); err != nil {
		return nil, Totals{}, fmt.Errorf("set formats: %w", err)
	}
	m, err := describe(ctx, tx, src)
	if err != nil {
		return nil, Totals{}, err
	}
	a, err := newArchiveWriter(w, to, m.CreatedAt)
	if err != nil {
		return nil, Totals{}, err
	}
	err = a.json(manifestName, m)
	if err != nil {
		return nil, Totals{}, err
	}
	totals := Totals{Rows: make(map[string]int64, len(m.Tables))}
	for i := range m.Tables {
		t := &m.Tables[i]
		if totals.Rows[t.Name], err = dumpTable(ctx, tx, a, t); err != nil {
			return nil, Totals{}, err
		}
	}
	if totals.Files, err = dumpFiles(ctx, tx, a, m, src); err != nil {
		return nil, Totals{}, err
	}
	err = a.json(endName, totals)
	if err != nil {
		return nil, Totals{}, err
	}
	return m, totals, a.Close()
}

// describe reads the manifest, and locks the tables against a migration.
func describe(ctx context.Context, tx pgx.Tx, src *Source) (*Manifest, error) {
	schema, err := schemaVersion(ctx, tx)
	if err != nil {
		return nil, err
	}
	if schema == 0 {
		return nil, ErrNoSchema
	}
	m := &Manifest{Format: format, Release: src.Release, Schema: schema, CreatedAt: src.Now.UTC()}
	if m.Tables, err = listTables(ctx, tx); err != nil {
		return nil, err
	}
	for i := range m.Tables {
		t := &m.Tables[i]
		if _, err = tx.Exec(ctx, "LOCK TABLE "+tableName(t.Name)+" IN ACCESS SHARE MODE"); err != nil {
			return nil, fmt.Errorf("lock %s: %w", t.Name, err)
		}
	}
	if m.Sequences, err = listSequences(ctx, tx); err != nil {
		return nil, err
	}
	m.MasterKeys, err = listMasterKeys(ctx, tx, m)
	return m, err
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

// dumpFiles writes the export files the snapshot's rows name. One can be
// gone already: the worker deletes them when they expire.
func dumpFiles(ctx context.Context, tx pgx.Tx, a *archiveWriter, m *Manifest, src *Source) (int, error) {
	if src.Files == nil || !m.has(exportsTable, "storage_key") {
		return 0, nil
	}
	rows, err := tx.Query(ctx, `SELECT storage_key FROM `+exportsTable+` WHERE storage_key IS NOT NULL ORDER BY storage_key`)
	if err != nil {
		return 0, fmt.Errorf("list exports: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("list exports: %w", err)
	}
	n := 0
	for _, key := range keys {
		err := dumpFile(a, src.Files, key)
		if errors.Is(err, os.ErrNotExist) {
			src.Warn("export file " + key + " is gone: left out")
			continue
		}
		if err != nil {
			return 0, err
		}
		n++
	}
	return n, nil
}

func dumpFile(a *archiveWriter, files *export.LocalStorage, key string) error {
	f, err := files.Open(key)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // only read
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("read export file: %w", err)
	}
	return a.file(filePrefix+key, info.Size(), f)
}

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
