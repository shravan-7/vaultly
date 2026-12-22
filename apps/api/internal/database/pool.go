package database

import (
	"context"
	"errors"
	"fmt"
	"time"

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
//
// maxIdleConns is accepted to preserve a stable call signature but is not
// applied: pgxpool models idle connections via MinConns rather than the
// database/sql SetMaxIdleConns knob, and wiring it would change pool sizing
// behavior. It is intentionally left unused (named _).
func NewPool(ctx context.Context, databaseURL string, maxOpenConns, _ int, connMaxLifetime time.Duration) (*Pool, error) {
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

// Close closes the database connection pool
func (p *Pool) Close() {
	p.Pool.Close()
}
