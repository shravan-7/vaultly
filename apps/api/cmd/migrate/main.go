// Command migrate prepares the database before the API and worker start
// (ADR-039, Slice 6.3). Run as the database owner, it:
//
//  1. waits for Postgres to accept connections;
//  2. applies the pending migrations (embedded in the binary);
//  3. creates the vaultly_app role if it's missing, applies its grants
//     (scripts/db/app-role.sql) and sets its password.
//
// Environment:
//
//	DATABASE_URL     the owner's postgres:// URL (never vaultly_app's)
//	APP_DB_PASSWORD  vaultly_app's password, distinct from the owner's
//
// It's idempotent: the Compose stack runs it on every start, and it exits 0
// once the database is current.
//
// `migrate rotate-keys` re-encrypts everything sealed with an old master key
// under the active one (Slice 6.4, ADR-058); see rotate.go. `migrate
// seal-key` makes a master key that a key provider keeps (Slice 12.1,
// ADR-081); see seal_key.go. `migrate reset-2fa -email ...` turns off a locked-out account's two-factor for
// the operator (Slice 7.4, ADR-064); see reset_2fa.go. `migrate make-admin
// -email ...` makes an account an instance admin (Slice 9.3, ADR-071); see
// make_admin.go. `migrate clear-ip-allowlist -workspace ...` lets a workspace
// be used from anywhere again (Slice 12.3, ADR-083); see ip_allowlist.go.
// `migrate transfer-workspace -workspace ... -to ...` hands a workspace whose
// owner is gone to one of its members (ADR-100); see transfer_workspace.go.
// `migrate backup` writes the database and export files to an
// encrypted file and `migrate restore` brings them back (Slice 11.2,
// ADR-079); see backup.go.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/dbsetup"
)

var (
	errNoDatabaseURL = errors.New("DATABASE_URL is not set: give the database owner's URL")
	errNoAppPassword = errors.New("APP_DB_PASSWORD is not set: the password the API and worker log in with as " + dbsetup.AppRole)
)

// commands are what migrate does besides migrating.
var commands = map[string]func(args []string) error{
	"rotate-keys":        rotateKeys,
	"seal-key":           sealKey,
	"make-admin":         makeAdmin,
	"reset-2fa":          reset2FA,
	"clear-ip-allowlist": clearIPAllowlist,
	"transfer-workspace": transferWorkspace,
	"backup":             createBackup,
	"backup-key":         newBackupKey,
	"restore":            restoreBackup,
}

func main() {
	if len(os.Args) > 1 {
		if command, ok := commands[os.Args[1]]; ok {
			if err := command(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "migrate %s: %v\n", os.Args[1], err)
				os.Exit(1)
			}
			return
		}
	}
	wait := flag.Duration("wait", 60*time.Second, "how long to wait for the database to accept connections")
	flag.Parse()
	// A mistyped command would otherwise migrate and look like it worked.
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "migrate: no command %q\n", flag.Arg(0))
		os.Exit(2)
	}
	if err := run(*wait); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(wait time.Duration) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errNoDatabaseURL
	}
	password := os.Getenv("APP_DB_PASSWORD")
	if password == "" {
		return errNoAppPassword
	}
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	err = dbsetup.ValidatePassword(password, cfg.Password)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), wait+5*time.Minute)
	defer cancel()
	conn, err := connect(ctx, cfg, wait)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background()) //nolint:errcheck // exiting anyway

	// Refuse before touching the schema.
	err = dbsetup.CheckOwner(ctx, conn)
	if err != nil {
		return err
	}
	version, err := dbsetup.Migrate(databaseURL)
	if err != nil {
		return err
	}
	err = dbsetup.SetupAppRole(ctx, conn, password)
	if err != nil {
		return err
	}
	fmt.Printf("migrate: database at version %d; %s is ready\n", version, dbsetup.AppRole)
	return nil
}

// connect retries until Postgres accepts a connection or wait runs out.
func connect(ctx context.Context, cfg *pgx.ConnConfig, wait time.Duration) (*pgx.Conn, error) {
	deadline := time.Now().Add(wait)
	for {
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("connect to the database: %w", err)
		}
		fmt.Fprintf(os.Stderr, "migrate: waiting for the database: %v\n", err)
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("connect to the database: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
