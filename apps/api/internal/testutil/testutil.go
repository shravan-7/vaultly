// Package testutil holds the testcontainers Postgres harness shared by the
// store-level and HTTP-level integration suites
// (internal/repository/postgres and tests/integration). Previously each suite
// copied the container bring-up and the migration applier verbatim — a
// migration-loading change would force parallel edits, and a third suite would
// copy a third time. The shared surface stays tiny (start a migrated Postgres,
// nothing more) so each suite owns its own stack wiring above it.
package testutil

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/shravan-7/vaultly/migrations"
)

// StartPostgres brings up a postgres:17-alpine container and returns it with a
// connection string (sslmode=disable). It waits for the SECOND "ready to accept
// connections" log line because Postgres emits the first during its own init.
// The caller owns Terminate (typically in TestMain's teardown).
func StartPostgres(ctx context.Context) (testcontainers.Container, string, error) {
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("vaultly"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return nil, "", fmt.Errorf("start postgres container: %w", err)
	}
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(ctx) //nolint:errcheck // best-effort cleanup of a half-started container
		return nil, "", fmt.Errorf("connection string: %w", err)
	}
	return container, connStr, nil
}

// StartRedis brings up a redis:7.4-alpine container (the docker-compose
// version) and returns it with a redis:// URL. The caller owns Terminate.
func StartRedis(ctx context.Context) (testcontainers.Container, string, error) {
	container, err := testcontainers.Run(ctx, "redis:7.4-alpine",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("Ready to accept connections").WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return nil, "", fmt.Errorf("start redis container: %w", err)
	}
	endpoint, err := container.PortEndpoint(ctx, "6379/tcp", "redis")
	if err != nil {
		_ = container.Terminate(ctx) //nolint:errcheck // best-effort cleanup of a half-started container
		return nil, "", fmt.Errorf("redis endpoint: %w", err)
	}
	return container, endpoint, nil
}

// ApplyMigrations runs every embedded up-migration against pool in filename
// order, using the simple-query protocol so multi-statement DDL applies
// verbatim with no migration library.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection for migrations: %w", err)
	}
	defer conn.Release()

	for _, e := range entries {
		sqlBytes, err := migrations.FS.ReadFile(e.Name())
		if err != nil {
			return fmt.Errorf("read migration %s: %w", e.Name(), err)
		}
		if _, err := conn.Conn().PgConn().Exec(ctx, string(sqlBytes)).ReadAll(); err != nil {
			return fmt.Errorf("apply migration %s: %w", e.Name(), err)
		}
	}
	return nil
}
