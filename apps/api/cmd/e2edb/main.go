// Command e2edb prepares a throwaway database for the web E2E suite (#56).
//
// It reads DATABASE_URL (from the environment, or apps/api/.env like the API
// does), drops and recreates a sibling database named "<db>_e2e" on the same
// server, applies every embedded up-migration to it, and prints the new
// database's URL on stdout. The E2E API process is then started against that
// URL, so the suite never touches the developer's own database and always
// runs on the current schema:
//
//	DATABASE_URL="$(go run ./cmd/e2edb)" go run ./cmd/api
//
// Not used in production. It refuses to run unless the target name ends in
// "_e2e", so it can never drop a real database.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/shravan-7/vaultly/migrations"
)

const e2eSuffix = "_e2e"

var (
	errNoDatabaseURL = errors.New("DATABASE_URL is not set (env or .env)")
	errNotE2EName    = errors.New("refusing to recreate a database whose name does not end in " + e2eSuffix)
)

func main() {
	os.Exit(realMain())
}

// realMain holds the program so its deferred cleanup runs before main exits.
func realMain() int {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	e2eURL, err := run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2edb: %v\n", err)
		return 1
	}
	fmt.Println(e2eURL)
	return 0
}

// closeConn closes conn, reporting (not failing on) a close error: by then the
// work has either succeeded or already returned its own error.
func closeConn(ctx context.Context, conn *pgx.Conn) {
	if err := conn.Close(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "e2edb: close connection: %v\n", err)
	}
}

func run(ctx context.Context) (string, error) {
	// Like config.Load: a missing .env is fine, the environment may carry it.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("load .env: %w", err)
	}
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		return "", errNoDatabaseURL
	}

	baseURL, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	baseName := strings.TrimPrefix(baseURL.Path, "/")
	e2eName := strings.TrimSuffix(baseName, e2eSuffix) + e2eSuffix

	if err := recreate(ctx, baseURL, e2eName); err != nil {
		return "", err
	}

	e2eURL := *baseURL
	e2eURL.Path = "/" + e2eName
	if err := migrate(ctx, e2eURL.String()); err != nil {
		return "", err
	}
	return e2eURL.String(), nil
}

// recreate drops and creates the e2e database through a maintenance
// connection to the base database (DDL on a database can't run inside it).
func recreate(ctx context.Context, baseURL *url.URL, e2eName string) error {
	if !strings.HasSuffix(e2eName, e2eSuffix) {
		return fmt.Errorf("%w: %q", errNotE2EName, e2eName)
	}
	conn, err := pgx.Connect(ctx, baseURL.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer closeConn(ctx, conn)

	ident := pgx.Identifier{e2eName}.Sanitize()
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("drop %s: %w", e2eName, err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		return fmt.Errorf("create %s: %w", e2eName, err)
	}
	return nil
}

// migrate applies every embedded up-migration in filename order, using the
// simple-query protocol so multi-statement DDL runs verbatim (the same
// approach as internal/testutil.ApplyMigrations, without its testcontainers
// dependency).
func migrate(ctx context.Context, dbURL string) error {
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect e2e database: %w", err)
	}
	defer closeConn(ctx, conn)

	for _, e := range entries {
		sqlBytes, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", e.Name(), err)
		}
		if _, err := conn.PgConn().Exec(ctx, string(sqlBytes)).ReadAll(); err != nil {
			return fmt.Errorf("apply migration %s: %w", e.Name(), err)
		}
	}
	return nil
}
