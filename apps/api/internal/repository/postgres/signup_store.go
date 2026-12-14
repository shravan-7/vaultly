package postgres

import (
	"context"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

type signupStore struct {
	pool *database.Pool
}

// NewSignupStore returns a service.SignupStore backed by postgres.
func NewSignupStore(pool *database.Pool) service.SignupStore {
	return &signupStore{pool: pool}
}

func (s *signupStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func (s *signupStore) LockSignups(ctx context.Context) error {
	return s.queries(ctx).LockSignups(ctx)
}

func (s *signupStore) AnyUserExists(ctx context.Context) (bool, error) {
	return s.queries(ctx).AnyUserExists(ctx)
}

func (s *signupStore) HasPendingInvite(ctx context.Context, email string) (bool, error) {
	return s.queries(ctx).HasPendingInvite(ctx, email)
}
