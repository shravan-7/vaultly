package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shravan-7/vaultly/internal/tracing"
)

// errInvalidMaxOpenConns is the static base for the maxOpenConns validation
// error; the offending value and limit are attached as context via %w wrapping.
var errInvalidMaxOpenConns = errors.New("invalid maxOpenConns")

// Pool wraps pgxpool.Pool for type safety
type Pool struct {
	*pgxpool.Pool
}

// NewPool creates a new database connection pool.
func NewPool(ctx context.Context, databaseURL string, maxOpenConns int, connMaxLifetime time.Duration) (*Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database url: %w", err)
	}

	// Set pool configuration
	// Validate maxOpenConns is within safe bounds for int32 conversion
	const maxConnsLimit = 10000 // Practical upper limit for connection pools
	if maxOpenConns < 0 || maxOpenConns > maxConnsLimit {
		return nil, fmt.Errorf("%w: %d (must be between 0 and %d)", errInvalidMaxOpenConns, maxOpenConns, maxConnsLimit)
	}
	config.MaxConns = int32(maxOpenConns)
	config.MaxConnLifetime = connMaxLifetime
	config.HealthCheckPeriod = 1 * time.Minute
	if _, set := config.ConnConfig.RuntimeParams["jit"]; !set {
		config.AfterConnect = withoutJIT
	}
	// Queries show in traces, when tracing is on (Slice 11.1).
	config.ConnConfig.Tracer = tracing.Queries{}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Verify connection
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Pool{Pool: pool}, nil
}

// withoutJIT stops Postgres from compiling queries it thinks are costly. Its
// guess is far too high for our larger ones: compiling one took a second, and
// running it a fifth of that. A jit in DATABASE_URL wins. It's set here and not on
// connecting, as a pooler in between (PgBouncer) refuses settings it doesn't know.
func withoutJIT(ctx context.Context, conn *pgx.Conn) error {
	_, err := conn.Exec(ctx, "SET jit = off")
	return err
}

// Close closes the database connection pool
func (p *Pool) Close() {
	p.Pool.Close()
}
