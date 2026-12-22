package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"filippo.io/age"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/service"
)

var (
	// ErrNotEmpty means the database already holds something. A restore
	// never replaces data.
	ErrNotEmpty = errors.New("the database isn't empty: restore into a new one")
	// ErrNewerSchema means a later release wrote the backup.
	ErrNewerSchema = errors.New("the backup is from a newer release: restore it with that one")
	// ErrKeys means the configured master keys don't open the data.
	ErrKeys = errors.New("the configured master keys don't open this backup")
	// ErrHalfway means a migration stopped before the restore could load
	// anything.
	ErrHalfway = errors.New("setting up the schema stopped half way: nothing was restored. Delete this database, make a new one and run the restore again")
	// ErrMismatch means the backup doesn't fit the schema it says it has.
	ErrMismatch = errors.New("the backup doesn't match its schema")
)

// seededTables have a row from the migrations, which the backup's replaces.
var seededTables = []string{"audit_stream"}

// Target is where to restore.
type Target struct {
	Conn *pgx.Conn // as the database owner
	// Migrate brings the empty database to the backup's schema.
	Migrate func(version uint) error
	// Latest is the newest schema this release knows.
	Latest uint
	Ring   *crypto.KeyRing
	// Files is where export files go; nil leaves them out.
	Files *export.LocalStorage
	// AllowUnreadable restores values the configured master keys don't open,
	// and names them, instead of refusing.
	AllowUnreadable bool
	Warn            func(string)
}

// Restored is what a restore brought back.
type Restored struct {
	Totals
	// Sealed is how many sealed values there are, and Unreadable how many of
	// them the configured keys don't open: none, unless allowed.
	Sealed, Unreadable int
}

// Restore puts a backup into an empty database, at the backup's schema; the
// caller then migrates on. The data arrives in one transaction, committed
// only when the file was whole, the rows fit together and the configured
// master keys open every sealed value. After an error the database is still
// empty, and the restore can be run again.
func Restore(ctx context.Context, r io.Reader, ids []age.Identity, to *Target) (*Manifest, *Restored, error) {
	a, m, err := openArchive(r, ids)
	if err != nil {
		return nil, nil, err
	}
	if m.Schema > to.Latest {
		return nil, nil, fmt.Errorf("%w (%s, schema %d; this one knows %d)", ErrNewerSchema, m.Release, m.Schema, to.Latest)
	}
	if missing := missingKeys(m, to.Ring); len(missing) > 0 && !to.AllowUnreadable {
		return nil, nil, fmt.Errorf("%w: it needs master keys %v; %v aren't in VAULT_MASTER_KEY or VAULT_MASTER_KEYS", ErrKeys, m.MasterKeys, missing)
	}
	current, err := schemaVersion(ctx, to.Conn)
	if errors.Is(err, ErrDirty) {
		return nil, nil, fmt.Errorf("%w (%w)", ErrHalfway, err)
	}
	if err != nil {
		return nil, nil, err
	}
	if current > m.Schema {
		return nil, nil, fmt.Errorf("%w (it was set up at schema %d, the backup is at %d)", ErrNotEmpty, current, m.Schema)
	}
	err = checkEmpty(ctx, to.Conn, current > 0)
	if err != nil {
		return nil, nil, err
	}
	err = to.Migrate(m.Schema)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrHalfway, err)
	}
	l := &loader{a: a, m: m, to: to}
	done, err := l.run(ctx)
	if err != nil {
		l.removeFiles(context.WithoutCancel(ctx))
		return nil, nil, err
	}
	// The planner knows nothing about the new rows yet.
	if _, err = to.Conn.Exec(ctx, "ANALYZE"); err != nil {
		to.Warn("couldn't analyze the tables: " + err.Error())
	}
	return m, done, nil
}

func missingKeys(m *Manifest, ring *crypto.KeyRing) []int {
	have := ring.IDs()
	var missing []int
	for _, id := range m.MasterKeys {
		if !slices.ContainsFunc(have, func(k crypto.KeyID) bool { return int(k) == id }) {
			missing = append(missing, id)
		}
	}
	return missing
}

// checkEmpty refuses a database with rows in it, or with tables that aren't
// Vaultly's when it was never set up.
func checkEmpty(ctx context.Context, q querier, setUp bool) error {
	tables, err := listTables(ctx, q)
	if err != nil {
		return err
	}
	if !setUp && len(tables) > 0 {
		return fmt.Errorf("%w (it has a table %s)", ErrNotEmpty, tables[0].Name)
	}
	for i := range tables {
		t := &tables[i]
		if slices.Contains(seededTables, t.Name) {
			continue
		}
		var has bool
		if err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM "+tableName(t.Name)+")").Scan(&has); err != nil {
			return fmt.Errorf("check %s: %w", t.Name, err)
		}
		if has {
			return fmt.Errorf("%w (%s has rows)", ErrNotEmpty, t.Name)
		}
	}
	return nil
}

// loader is one restore's transaction.
type loader struct {
	a      *archiveReader
	m      *Manifest
	to     *Target
	stored []string
}

func (l *loader) run(ctx context.Context) (*Restored, error) {
	tx, err := l.to.Conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // a no-op once committed
	if _, err = tx.Exec(ctx, sessionFormats); err != nil {
		return nil, fmt.Errorf("set formats: %w", err)
	}
	known, err := listTables(ctx, tx)
	if err != nil {
		return nil, err
	}
	err = matchTables(l.m, known)
	if err != nil {
		return nil, err
	}
	keys, err := openTables(ctx, tx, known)
	if err != nil {
		return nil, err
	}
	// Again, now that the tables are locked.
	err = checkEmpty(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	done := &Restored{}
	if done.Totals, err = l.load(ctx, tx, known); err != nil {
		return nil, err
	}
	err = closeTables(ctx, tx, known, keys)
	if err != nil {
		return nil, err
	}
	err = l.checkKeys(ctx, tx, done)
	if err != nil {
		return nil, err
	}
	// Its answer can get lost after it's done: the files stay from here on.
	l.stored = nil
	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return done, nil
}

// matchTables refuses a backup without one of the schema's tables or
// columns: what it lacks would be missing without a word.
func matchTables(m *Manifest, known []Table) error {
	for k := range known {
		t := &known[k]
		i := slices.IndexFunc(m.Tables, func(b Table) bool { return b.Name == t.Name })
		if i < 0 {
			return fmt.Errorf("%w: it has no table %s", ErrMismatch, t.Name)
		}
		if missing := without(t.Columns, m.Tables[i].Columns); len(missing) > 0 {
			return fmt.Errorf("%w: table %s has no %v", ErrMismatch, t.Name, missing)
		}
	}
	return nil
}

// without is the names in a that aren't in b.
func without(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(name string) bool { return slices.Contains(b, name) })
}

// foreignKey is a constraint taken off while the rows load.
type foreignKey struct{ Table, Name, Definition string }

// openTables takes off what stands in the way of loading rows as they were:
// the triggers, which guard and react to changes made by people, and the
// foreign keys, which some tables have on each other. As the owner, not a
// superuser, so a managed Postgres works too.
func openTables(ctx context.Context, tx pgx.Tx, tables []Table) ([]foreignKey, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.relname::text, k.conname::text, pg_get_constraintdef(k.oid)
		FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid
		WHERE k.contype = 'f' AND c.relnamespace = 'public'::regnamespace
		ORDER BY c.relname, k.conname`)
	if err != nil {
		return nil, fmt.Errorf("list foreign keys: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowToStructByPos[foreignKey])
	if err != nil {
		return nil, fmt.Errorf("list foreign keys: %w", err)
	}
	for i := range keys {
		k := &keys[i]
		if _, err := tx.Exec(ctx, "ALTER TABLE "+tableName(k.Table)+" DROP CONSTRAINT "+pgx.Identifier{k.Name}.Sanitize()); err != nil {
			return nil, fmt.Errorf("take off %s: %w", k.Name, err)
		}
	}
	for i := range tables {
		t := &tables[i]
		if _, err := tx.Exec(ctx, "ALTER TABLE "+tableName(t.Name)+" DISABLE TRIGGER USER"); err != nil {
			return nil, fmt.Errorf("hold %s's triggers: %w", t.Name, err)
		}
	}
	return keys, nil
}

// closeTables puts them back. Each foreign key checks every row.
func closeTables(ctx context.Context, tx pgx.Tx, tables []Table, keys []foreignKey) error {
	for i := range keys {
		k := &keys[i]
		_, err := tx.Exec(ctx, "ALTER TABLE "+tableName(k.Table)+" ADD CONSTRAINT "+pgx.Identifier{k.Name}.Sanitize()+" "+k.Definition)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrMismatch, k.Name, err)
		}
	}
	for i := range tables {
		t := &tables[i]
		if _, err := tx.Exec(ctx, "ALTER TABLE "+tableName(t.Name)+" ENABLE TRIGGER USER"); err != nil {
			return fmt.Errorf("restore %s's triggers: %w", t.Name, err)
		}
	}
	return nil
}

// load reads the archive's tables and files, and checks it got them all.
func (l *loader) load(ctx context.Context, tx pgx.Tx, known []Table) (Totals, error) {
	for _, name := range seededTables {
		if l.m.has(name, "only_row") {
			if _, err := tx.Exec(ctx, "DELETE FROM "+tableName(name)); err != nil {
				return Totals{}, fmt.Errorf("clear %s: %w", name, err)
			}
		}
	}
	got := Totals{Rows: map[string]int64{}}
	for {
		name, ok := l.a.atTable()
		if !ok {
			break
		}
		n, err := l.loadTable(ctx, tx, name, known)
		if err != nil {
			return Totals{}, err
		}
		got.Rows[name] += n
	}
	files, err := l.loadFiles(ctx)
	if err != nil {
		return Totals{}, err
	}
	got.Files = files
	want, err := l.a.finish()
	if err != nil {
		return Totals{}, err
	}
	for i := range known {
		t := &known[i]
		if got.Rows[t.Name] != want.Rows[t.Name] {
			return Totals{}, fmt.Errorf("%w: %s has %d rows, not %d", ErrDamaged, t.Name, got.Rows[t.Name], want.Rows[t.Name])
		}
	}
	if got.Files != want.Files {
		return Totals{}, fmt.Errorf("%w: %d files, not %d", ErrDamaged, got.Files, want.Files)
	}
	return got, l.setSequences(ctx, tx)
}

// loadTable copies one table in. A table or column Vaultly doesn't have
// (someone added it to the database) is left out, and said so.
func (l *loader) loadTable(ctx context.Context, tx pgx.Tx, name string, known []Table) (int64, error) {
	rows := l.a.table(name)
	k := slices.IndexFunc(known, func(t Table) bool { return t.Name == name })
	if k < 0 {
		l.to.Warn("table " + name + " isn't Vaultly's: left out")
		_, err := io.Copy(io.Discard, rows)
		return 0, err
	}
	i := slices.IndexFunc(l.m.Tables, func(t Table) bool { return t.Name == name }) // matchTables: there is one
	extra := without(l.m.Tables[i].Columns, known[k].Columns)
	// COPY can't skip a column: it's there while the rows load.
	for _, c := range extra {
		l.to.Warn("column " + name + "." + c + " isn't Vaultly's: left out")
		if _, err := tx.Exec(ctx, "ALTER TABLE "+tableName(name)+" ADD COLUMN "+pgx.Identifier{c}.Sanitize()+" text"); err != nil {
			return 0, fmt.Errorf("load %s: %w", name, err)
		}
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, rows, "COPY "+tableName(name)+" ("+columnList(l.m.Tables[i].Columns)+") FROM STDIN")
	if rows.err != nil {
		return 0, rows.err
	}
	if err != nil {
		return 0, fmt.Errorf("load %s: %w", name, err)
	}
	for _, c := range extra {
		if _, err := tx.Exec(ctx, "ALTER TABLE "+tableName(name)+" DROP COLUMN "+pgx.Identifier{c}.Sanitize()); err != nil {
			return 0, fmt.Errorf("load %s: %w", name, err)
		}
	}
	return tag.RowsAffected(), nil
}

func (l *loader) loadFiles(ctx context.Context) (int, error) {
	n := 0
	for {
		key, ok := l.a.atFile()
		if !ok {
			return n, nil
		}
		n++
		if l.to.Files == nil {
			l.to.Warn("export file " + key + ": exports aren't kept on disk here: left out")
		} else {
			data, err := io.ReadAll(l.a.tar)
			if err != nil {
				return 0, fmt.Errorf("%w: %w", ErrDamaged, err)
			}
			plain, err := l.to.Ring.Open(string(data), fileAAD(key))
			if err != nil && !l.to.AllowUnreadable {
				return 0, fmt.Errorf("%w: export file %s: %w", ErrKeys, key, err)
			}
			if err != nil {
				l.to.Warn("export file " + key + " doesn't open: left out")
				if err := l.a.next(); err != nil {
					return 0, err
				}
				continue
			}
			if err := l.to.Files.Put(ctx, key, plain); err != nil {
				return 0, err
			}
			l.stored = append(l.stored, key)
		}
		if err := l.a.next(); err != nil {
			return 0, err
		}
	}
}

// removeFiles undoes loadFiles after a failure.
func (l *loader) removeFiles(ctx context.Context) {
	for _, key := range l.stored {
		if err := l.to.Files.Delete(ctx, key); err != nil {
			l.to.Warn("couldn't remove export file " + key + ": " + err.Error())
		}
	}
}

func (l *loader) setSequences(ctx context.Context, tx pgx.Tx) error {
	for i := range l.m.Sequences {
		s := &l.m.Sequences[i]
		// None by that name (someone's own table's): nothing to set.
		_, err := tx.Exec(ctx, `SELECT setval(to_regclass($1), $2, $3) WHERE to_regclass($1) IS NOT NULL`, tableName(s.Name), s.Value, s.Called)
		if err != nil {
			return fmt.Errorf("set sequence %s: %w", s.Name, err)
		}
	}
	return nil
}

// checkKeys opens every sealed value with the configured keys, and refuses if
// one doesn't, unless that's allowed.
func (l *loader) checkKeys(ctx context.Context, tx pgx.Tx, done *Restored) error {
	n, bad, err := checkSealed(ctx, tx, l.m, l.to.Ring)
	if err != nil {
		return err
	}
	done.Sealed, done.Unreadable = n, len(bad)
	if len(bad) == 0 {
		return nil
	}
	if !l.to.AllowUnreadable {
		return fmt.Errorf("%w: %d of %d values, the first: %w", ErrKeys, len(bad), n, bad[0])
	}
	for _, e := range bad {
		l.to.Warn(e.Error())
	}
	return nil
}

// checkSealed opens every sealed value with ring. It returns how many there
// are, and an error naming each that doesn't open.
func checkSealed(ctx context.Context, q querier, m *Manifest, ring *crypto.KeyRing) (n int, bad []error, err error) {
	for i := range sealedColumns {
		c := &sealedColumns[i]
		if !m.has(c.table, c.column) {
			continue
		}
		// What a value is sealed for: its row, and a version's secret too.
		parent := "id"
		if c.table == versionsTable {
			parent = "secret_id"
		}
		rows, err := q.Query(ctx, fmt.Sprintf(`SELECT id, %s, %s FROM public.%s WHERE %[2]s IS NOT NULL ORDER BY id`, parent, c.column, c.table))
		if err != nil {
			return 0, nil, fmt.Errorf("check %s: %w", c.table, err)
		}
		var id, parentID uuid.UUID
		var sealed string
		_, err = pgx.ForEachRow(rows, []any{&id, &parentID, &sealed}, func() error {
			n++
			if openErr := opens(ring, c.table, id, parentID, sealed); openErr != nil {
				bad = append(bad, fmt.Errorf("%s %s: %s: %w", c.table, id, c.column, openErr))
			}
			return nil
		})
		if err != nil {
			return 0, nil, fmt.Errorf("check %s: %w", c.table, err)
		}
	}
	return n, bad, nil
}

func opens(ring *crypto.KeyRing, table string, id, parentID uuid.UUID, sealed string) error {
	switch table {
	case versionsTable:
		return service.CheckSealedVersion(ring, parentID, id, sealed)
	case usersTable:
		return service.CheckSealedTOTP(ring, id, sealed)
	default:
		return service.CheckSealedWebhook(ring, id, sealed)
	}
}
