package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// tokenCleanupStore is the postgres adapter for service.TokenCleanupStore.
type tokenCleanupStore struct {
	queries *sqlc.Queries
}

// NewTokenCleanupStore creates a TokenCleanupStore backed by postgres/sqlc.
func NewTokenCleanupStore(pool *database.Pool) service.TokenCleanupStore {
	return &tokenCleanupStore{queries: sqlc.New(pool)}
}

// PurgeExpiredTokens deletes expired rows from each token table. The deletes
// are independent (each is atomic on its own, and none depends on another),
// so they are not wrapped in a transaction: a failure part-way just leaves the
// remaining tables for the next run.
func (s *tokenCleanupStore) PurgeExpiredTokens(ctx context.Context) (service.PurgeCounts, error) {
	var c service.PurgeCounts
	var err error
	if c.RefreshTokens, err = s.queries.PurgeExpiredRefreshTokens(ctx); err != nil {
		return c, fmt.Errorf("purge refresh tokens: %w", err)
	}
	if c.RevokedAccessTokens, err = s.queries.PurgeExpiredRevokedAccessTokens(ctx); err != nil {
		return c, fmt.Errorf("purge revoked access tokens: %w", err)
	}
	if c.PasswordResets, err = s.queries.PurgeExpiredPasswordResets(ctx); err != nil {
		return c, fmt.Errorf("purge password resets: %w", err)
	}
	if c.EmailVerifications, err = s.queries.PurgeExpiredEmailVerificationTokens(ctx); err != nil {
		return c, fmt.Errorf("purge email verification tokens: %w", err)
	}
	if c.EmailChanges, err = s.queries.PurgeExpiredEmailChangeTokens(ctx); err != nil {
		return c, fmt.Errorf("purge email change tokens: %w", err)
	}
	return c, nil
}

// shareLinkPurgeStore is the postgres adapter for service.ShareLinkPurgeStore.
type shareLinkPurgeStore struct {
	queries *sqlc.Queries
}

// NewShareLinkPurgeStore creates a ShareLinkPurgeStore backed by postgres.
func NewShareLinkPurgeStore(pool *database.Pool) service.ShareLinkPurgeStore {
	return &shareLinkPurgeStore{queries: sqlc.New(pool)}
}

func (s *shareLinkPurgeStore) PurgeEndedShareLinks(ctx context.Context, endedBefore time.Time) (int64, error) {
	before := pgtype.Timestamptz{Time: endedBefore, Valid: true}
	links, err := s.queries.PurgeEndedShareLinks(ctx, before)
	if err != nil {
		return 0, err
	}
	requests, err := s.queries.PurgeEndedSecretRequests(ctx, before)
	return links + requests, err
}
