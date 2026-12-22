package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/backup"
	"github.com/shravan-7/vaultly/internal/buildinfo"
	"github.com/shravan-7/vaultly/internal/dbsetup"
	"github.com/shravan-7/vaultly/internal/export"
)

var (
	errTerminal   = errors.New("a backup isn't text: redirect it to a file, or use -o FILE")
	errNoFile     = errors.New("give the backup's file, or - to read it from standard input")
	errNotBackup  = errors.New("unexpected arguments")
	errNoTerminal = errors.New("give the backup on standard input: restore - < FILE")
)

// connectWait is how long backup and restore wait for the database.
const connectWait = 30 * time.Second

// createBackup runs `migrate backup [-o FILE]`: as the database owner, write
// the database and the export files, as of now, to FILE or standard output,
// encrypted. The instance can stay up.
//
// Environment: DATABASE_URL (the owner's); BACKUP_PASSPHRASE, or
// BACKUP_RECIPIENT with an age public key; EXPORT_STORAGE and EXPORT_DIR, and
// the master key settings to seal the export files with.
func createBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	out := fs.String("o", "", "the file to write, or a directory to put one named after the time in (default: standard output)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%w: %v", errNotBackup, fs.Args())
	}
	databaseURL, cfg, err := ownerConfig()
	if err != nil {
		return err
	}
	to, err := backup.Recipients(os.Getenv("BACKUP_PASSPHRASE"), os.Getenv("BACKUP_RECIPIENT"), instanceSecrets(cfg)...)
	if err != nil {
		return err
	}
	if *out == "" && isTerminal(os.Stdout) {
		return errTerminal
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	src, err := backupSource(ctx)
	if err != nil {
		return err
	}
	if src.Conn, err = connectOwner(ctx, databaseURL); err != nil {
		return err
	}
	defer func() { _ = src.Conn.Close(context.WithoutCancel(ctx)) }() //nolint:errcheck // exiting anyway

	return writeOut(*out, func(w io.Writer) error {
		m, totals, err := backup.Create(ctx, src, to, w)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "backup: %d rows and %d export files, schema %d\n", totals.AllRows(), totals.Files, m.Schema)
		fmt.Fprintf(os.Stderr, "backup: %s\n", needsKeys(m))
		return nil
	})
}

// backupSource is everything about the backup but its connection.
func backupSource(ctx context.Context) (*backup.Source, error) {
	files, err := exportFiles()
	if err != nil {
		return nil, err
	}
	if files == nil {
		fmt.Fprintln(os.Stderr, "backup: no export files: they're in a bucket, or EXPORT_DIR isn't set")
	}
	src := &backup.Source{Files: files, Release: buildinfo.Version, Now: time.Now(), Warn: warn("backup")}
	// To seal the export files, and to check that what's sealed still opens.
	if os.Getenv("VAULT_MASTER_KEY") == "" && os.Getenv("VAULT_MASTER_KEYS") == "" {
		return src, nil
	}
	src.Ring, err = ringFromEnv(ctx)
	return src, err
}

func needsKeys(m *backup.Manifest) string {
	if len(m.MasterKeys) == 0 {
		return "it holds nothing sealed with a master key"
	}
	return fmt.Sprintf("restoring it needs the master keys with these ids (they aren't in it): %v", m.MasterKeys)
}

// writeOut runs write on standard output, or on a file that only gets its
// name once it's whole.
func writeOut(path string, write func(io.Writer) error) error {
	if path == "" {
		return write(os.Stdout)
	}
	if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
		path = filepath.Join(path, "vaultly-"+time.Now().UTC().Format("2006-01-02T150405Z")+".backup")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".backup-*") // 0600
	if err != nil {
		return fmt.Errorf("backup file: %w", err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	defer tmp.Close()           //nolint:errcheck // closed below when it matters
	err = write(tmp)
	if err != nil {
		return err
	}
	err = tmp.Sync()
	if err != nil {
		return fmt.Errorf("write backup file: %w", err)
	}
	err = tmp.Close()
	if err != nil {
		return fmt.Errorf("write backup file: %w", err)
	}
	err = os.Rename(tmp.Name(), path)
	if err != nil {
		return fmt.Errorf("name backup file: %w", err)
	}
	return nil
}

// restoreBackup runs `migrate restore FILE` (- for standard input): put a
// backup into an empty database, check that the configured master keys open
// all of it (or, with -allow-unreadable, name what they don't), and bring it to
// this release's schema. With -check it only
// reads the file, without a database: whether it's whole, and what it needs.
//
// Environment: as for backup, with BACKUP_IDENTITY (the age private key) for
// one made with BACKUP_RECIPIENT; APP_DB_PASSWORD; and the master key
// settings.
func restoreBackup(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	allow := fs.Bool("allow-unreadable", false, "restore values the configured master keys don't open too, and name them")
	check := fs.Bool("check", false, "only read the backup: that it opens and is whole, and what it needs")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errNoFile
	}
	ids, err := backup.Identities(os.Getenv("BACKUP_PASSPHRASE"), os.Getenv("BACKUP_IDENTITY"))
	if err != nil {
		return err
	}
	in, err := openIn(fs.Arg(0))
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // only read
	if *check {
		return checkBackup(in, ids)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return restoreFrom(ctx, in, ids, *allow)
}

func openIn(path string) (*os.File, error) {
	if path == "-" {
		if isTerminal(os.Stdin) {
			return nil, errNoTerminal
		}
		return os.Stdin, nil
	}
	f, err := os.Open(path) //nolint:gosec // the operator names it
	if err != nil {
		return nil, fmt.Errorf("open the backup: %w", err)
	}
	return f, nil
}

func checkBackup(in io.Reader, ids []age.Identity) error {
	m, totals, err := backup.Inspect(in, ids)
	if err != nil {
		return err
	}
	fmt.Printf("restore: the backup is whole: %d rows and %d export files, taken %s by release %s at schema %d\n",
		totals.AllRows(), totals.Files, m.CreatedAt.Format(time.RFC3339), m.Release, m.Schema)
	fmt.Printf("restore: %s\n", needsKeys(m))
	return nil
}

func restoreFrom(ctx context.Context, in io.Reader, ids []age.Identity, allowUnreadable bool) error {
	databaseURL, cfg, err := ownerConfig()
	if err != nil {
		return err
	}
	// Everything that can be wrong with the settings, before any work.
	password := os.Getenv("APP_DB_PASSWORD")
	if password == "" {
		return errNoAppPassword
	}
	err = dbsetup.ValidatePassword(password, cfg.Password)
	if err != nil {
		return err
	}
	ring, err := ringFromEnv(ctx)
	if err != nil {
		return err
	}
	files, err := exportFiles()
	if err != nil {
		return err
	}
	latest, err := dbsetup.LatestVersion()
	if err != nil {
		return err
	}
	conn, err := connectOwner(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }() //nolint:errcheck // exiting anyway

	m, done, err := backup.Restore(ctx, in, ids, &backup.Target{
		Conn: conn, Latest: latest, Ring: ring, Files: files, Warn: warn("restore"),
		AllowUnreadable: allowUnreadable,
		Migrate:         func(version uint) error { return dbsetup.MigrateTo(databaseURL, version) },
	})
	if err != nil {
		return err
	}
	fmt.Printf("restore: %d rows and %d export files, taken %s by release %s; the configured keys open %d of %d sealed values\n",
		done.AllRows(), done.Files, m.CreatedAt.Format(time.RFC3339), m.Release, done.Sealed-done.Unreadable, done.Sealed)
	version, err := dbsetup.Migrate(databaseURL)
	if err != nil {
		return fmt.Errorf("the data is restored, but not brought up to date: %w", err)
	}
	err = dbsetup.SetupAppRole(ctx, conn, password)
	if err != nil {
		return fmt.Errorf("the data is restored, but %s isn't set up: %w", dbsetup.AppRole, err)
	}
	fmt.Printf("restore: done: database at version %d; %s is ready\n", version, dbsetup.AppRole)
	return nil
}

// newBackupKey runs `migrate backup-key`: print a new age key pair for
// backups. The public one goes in BACKUP_RECIPIENT; the private one is kept
// off this host.
func newBackupKey([]string) error {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return fmt.Errorf("generate a key: %w", err)
	}
	fmt.Fprintf(os.Stderr, "backup-key: in .env, on this host:   BACKUP_RECIPIENT=%s\n", id.Recipient())
	fmt.Fprintln(os.Stderr, "backup-key: the private key, below, opens the backups: keep it anywhere but here")
	fmt.Println(id)
	return nil
}

// ownerConfig is DATABASE_URL, and what it says.
func ownerConfig() (string, *pgx.ConnConfig, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return "", nil, errNoDatabaseURL
	}
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return "", nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	return databaseURL, cfg, nil
}

func connectOwner(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	conn, err := connect(ctx, cfg, connectWait)
	if err != nil {
		return nil, err
	}
	if err := dbsetup.CheckOwner(ctx, conn); err != nil {
		conn.Close(context.WithoutCancel(ctx)) //nolint:errcheck // already failing
		return nil, err
	}
	return conn, nil
}

// instanceSecrets are the ones a backup's passphrase mustn't repeat.
func instanceSecrets(cfg *pgx.ConnConfig) []string {
	more := strings.Split(os.Getenv("VAULT_MASTER_KEYS"), ",")
	secrets := make([]string, 0, len(more)+3)
	secrets = append(secrets, cfg.Password, os.Getenv("APP_DB_PASSWORD"), os.Getenv("VAULT_MASTER_KEY"))
	for _, k := range more {
		_, key, _ := strings.Cut(strings.TrimSpace(k), ":")
		secrets = append(secrets, strings.TrimSpace(key))
	}
	return secrets
}

// exportFiles is the export directory, or nil when exports aren't kept in
// one this command can see.
func exportFiles() (*export.LocalStorage, error) {
	dir := os.Getenv("EXPORT_DIR")
	if storage := os.Getenv("EXPORT_STORAGE"); dir == "" || (storage != "" && storage != "local") {
		return nil, nil
	}
	return export.NewLocalStorage(dir)
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func warn(command string) func(string) {
	return func(msg string) { fmt.Fprintf(os.Stderr, "%s: %s\n", command, msg) }
}
