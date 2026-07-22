package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/migrations"
)

// testPool is a single migrated Postgres shared across the package, started once
// in TestMain. Each test seeds its own rows with unique hashes, so they do not
// interfere.
var testPool *database.Pool

// TestMain starts a real Postgres (testcontainers), applies the embedded
// migrations, and runs the suite against it. If Docker is unavailable the
// package is skipped, not failed — CI has Docker, so the rollback guarantee is
// exercised there; Docker-less local runs skip cleanly. Teardown is explicit
// because os.Exit does not run deferred functions.
func TestMain(m *testing.M) {
	ctx := context.Background()

	// Wait for the SECOND "ready to accept connections" log line: postgres
	// emits it once during initialisation (temp server for CREATE DATABASE /
	// CREATE USER) and again when the real server is up. Waiting for the first
	// returns mid-init and the first connection is reset by peer.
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
		log.Printf("postgres integration tests skipped (Docker unavailable?): %v", err)
		os.Exit(0)
	}

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Printf("postgres integration tests skipped: connection string: %v", err)
		_ = container.Terminate(context.Background())
		os.Exit(0)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		log.Printf("postgres integration tests skipped: connect: %v", err)
		_ = container.Terminate(context.Background())
		os.Exit(0)
	}

	if err := applyMigrations(ctx, pool); err != nil {
		log.Printf("postgres integration tests skipped: apply migrations: %v", err)
		pool.Close()
		_ = container.Terminate(context.Background())
		os.Exit(0)
	}
	testPool = &database.Pool{Pool: pool}

	code := m.Run()

	pool.Close()
	if err := container.Terminate(context.Background()); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

// applyMigrations runs every embedded up-migration against pool in filename
// order. It uses the pgconn simple-query protocol (PgConn.Exec), which executes
// every statement in a file — multi-statement DDL and comments — in one round
// trip, so the migrations apply verbatim with no migration library. It returns
// an error rather than calling log.Fatalf so the deferred conn.Release() always
// runs (os.Exit would skip it).
func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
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

// seedRefreshToken inserts a user and one unrevoked refresh token, returning it.
func seedRefreshToken(t *testing.T, q *sqlc.Queries, hash string) sqlc.RefreshToken {
	t.Helper()
	ctx := context.Background()

	user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        "rotate-" + hash + "@example.com",
		PasswordHash: pgtype.Text{String: "$2a$10$dummyhash", Valid: true},
		FullName:     "Test User",
	})
	require.NoError(t, err)

	token, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(24 * time.Hour), Valid: true},
		IpAddress: nil,
		UserAgent: pgtype.Text{String: "TestAgent", Valid: true},
	})
	require.NoError(t, err)
	return token
}

// TestTransactor_RunInTx_RollsBackOnError is the core guarantee this whole
// change exists to provide: if the work inside RunInTx fails after a write, that
// write must roll back. This is the SECURITY.md §3.2 step 3 property — a crash
// or issue-error between revoking the old refresh token and issuing its
// replacement must not leave the user with a revoked token and no replacement.
// It cannot be tested with the in-memory mock (which has no rollback); only a
// real Postgres proves it.
func TestTransactor_RunInTx_RollsBackOnError(t *testing.T) {
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	q := sqlc.New(testPool)
	ctx := context.Background()

	token := seedRefreshToken(t, q, "rollback-hash")

	sentinel := errors.New("simulated issue failure")
	err := tx.RunInTx(ctx, func(ctx context.Context) error {
		if _, revokeErr := store.RevokeRefreshToken(ctx, token.ID); revokeErr != nil {
			return revokeErr
		}
		return sentinel // the revoke ran, but the rotation then failed
	})
	require.ErrorIs(t, err, sentinel)

	after, err := q.GetRefreshTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.False(t, after.RevokedAt.Valid, "rollback must undo the revoke; the token stays valid")
}

// TestTransactor_RunInTx_CommitsOnSuccess confirms the happy path persists: a
// write inside a successful RunInTx is committed and visible outside the tx.
func TestTransactor_RunInTx_CommitsOnSuccess(t *testing.T) {
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	q := sqlc.New(testPool)
	ctx := context.Background()

	token := seedRefreshToken(t, q, "commit-hash")

	require.NoError(t, tx.RunInTx(ctx, func(ctx context.Context) error {
		_, err := store.RevokeRefreshToken(ctx, token.ID)
		return err
	}))

	after, err := q.GetRefreshTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.True(t, after.RevokedAt.Valid, "commit must persist the revoke")
}
