package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool wraps pgxpool.Pool for type safety
type Pool struct {
	*pgxpool.Pool
}

// NewPool creates a new database connection pool
func NewPool(ctx context.Context, databaseURL string, maxOpenConns, maxIdleConns int, connMaxLifetime time.Duration) (*Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database url: %w", err)
	}

	// Set pool configuration
	// Validate maxOpenConns is within safe bounds for int32 conversion
	const maxConnsLimit = 10000 // Practical upper limit for connection pools
	if maxOpenConns < 0 || maxOpenConns > maxConnsLimit {
		return nil, fmt.Errorf("invalid maxOpenConns: %d (must be between 0 and %d)", maxOpenConns, maxConnsLimit)
	}
	config.MaxConns = int32(maxOpenConns)
	config.MaxConnLifetime = connMaxLifetime
	config.HealthCheckPeriod = 1 * time.Minute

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
