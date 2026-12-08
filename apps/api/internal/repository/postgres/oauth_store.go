package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// Unique constraints the OAuth store maps to domain errors.
const (
	usersEmailUniqueIdx  = "users_email_unique_idx"
	oauthIdentityKey     = "oauth_accounts_identity_key"
	oauthUserProviderKey = "oauth_accounts_user_provider_key"
)

type oauthStore struct {
	pool *database.Pool
}

// NewOAuthStore returns the linked-identity store (Slice 4.6).
func NewOAuthStore(pool *database.Pool) service.OAuthAccountStore {
	return &oauthStore{pool: pool}
}

func (s *oauthStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

func toOAuthAccount(a *sqlc.OauthAccount) service.OAuthAccount {
	return service.OAuthAccount{
		UserID:    uuid.UUID(a.UserID.Bytes),
		Provider:  string(a.Provider),
		Email:     a.Email,
		CreatedAt: a.CreatedAt.Time,
	}
}

func (s *oauthStore) GetOAuthAccount(ctx context.Context, provider, subject string) (service.OAuthAccount, error) {
	a, err := s.queries(ctx).GetOAuthAccount(ctx, sqlc.GetOAuthAccountParams{Provider: sqlc.OauthProvider(provider), ProviderUserID: subject})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.OAuthAccount{}, service.ErrUserNotFound
	}
	if err != nil {
		return service.OAuthAccount{}, err
	}
	return toOAuthAccount(&a), nil
}

func (s *oauthStore) ListOAuthAccounts(ctx context.Context, userID uuid.UUID) ([]service.OAuthAccount, error) {
	rows, err := s.queries(ctx).ListOAuthAccounts(ctx, toPgUUID(userID))
	if err != nil {
		return nil, err
	}
	out := make([]service.OAuthAccount, 0, len(rows))
	for i := range rows {
		out = append(out, toOAuthAccount(&rows[i]))
	}
	return out, nil
}

func (s *oauthStore) CreateOAuthAccount(ctx context.Context, userID uuid.UUID, provider, subject, email string) error {
	_, err := s.queries(ctx).CreateOAuthAccount(ctx, sqlc.CreateOAuthAccountParams{
		UserID: toPgUUID(userID), Provider: sqlc.OauthProvider(provider), ProviderUserID: subject, Email: email,
	})
	switch constraint, _ := uniqueViolation(err); constraint {
	case oauthIdentityKey:
		return service.ErrOAuthIdentityTaken
	case oauthUserProviderKey:
		return service.ErrOAuthAlreadyLinked
	}
	return err
}

func (s *oauthStore) DeleteOAuthAccount(ctx context.Context, userID uuid.UUID, provider string) (bool, error) {
	n, err := s.queries(ctx).DeleteOAuthAccount(ctx, sqlc.DeleteOAuthAccountParams{UserID: toPgUUID(userID), Provider: sqlc.OauthProvider(provider)})
	return n > 0, err
}

func (s *oauthStore) CreateOAuthUser(ctx context.Context, email, fullName string) (service.User, error) {
	u, err := s.queries(ctx).CreateOAuthUser(ctx, sqlc.CreateOAuthUserParams{Email: email, FullName: fullName})
	if constraint, ok := uniqueViolation(err); ok && constraint == usersEmailUniqueIdx {
		return service.User{}, service.ErrUserAlreadyExists
	}
	if err != nil {
		return service.User{}, err
	}
	return toUser(&u), nil
}

func (s *oauthStore) LockUserSignIn(ctx context.Context, userID uuid.UUID) (bool, error) {
	hasPassword, err := s.queries(ctx).LockUserSignIn(ctx, toPgUUID(userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, service.ErrUserNotFound
	}
	return hasPassword, err
}
