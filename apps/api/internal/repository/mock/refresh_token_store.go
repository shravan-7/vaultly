package mock

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// RefreshTokenStore is an in-memory implementation of service.RefreshTokenStore
// for testing. It is pure CRUD: GetRefreshTokenByHash returns the raw row
// (including revoked/expired) so RefreshTokenService.Rotate can exercise replay
// detection. It does NOT encode active/revoked/expired policy — that is the
// service's job.
type RefreshTokenStore struct {
	mu     sync.RWMutex
	byHash map[string]*sqlc.RefreshToken
}

// NewRefreshTokenStore creates a new in-memory refresh-token store.
func NewRefreshTokenStore() *RefreshTokenStore {
	return &RefreshTokenStore{
		byHash: make(map[string]*sqlc.RefreshToken),
	}
}

func (s *RefreshTokenStore) CreateRefreshToken(_ context.Context, arg *sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	token := sqlc.RefreshToken{
		ID:        pgtype.UUID{Bytes: uuid.New(), Valid: true},
		UserID:    arg.UserID,
		TokenHash: arg.TokenHash,
		IpAddress: arg.IpAddress,
		UserAgent: arg.UserAgent,
		ExpiresAt: pgtype.Timestamptz{Time: arg.ExpiresAt.Time, Valid: true},
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		RevokedAt: pgtype.Timestamptz{Valid: false},
	}
	s.byHash[arg.TokenHash] = &token
	return token, nil
}

// GetRefreshTokenByHash returns the raw row, including revoked/expired tokens.
func (s *RefreshTokenStore) GetRefreshTokenByHash(_ context.Context, tokenHash string) (sqlc.RefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token, exists := s.byHash[tokenHash]
	if !exists {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}
	return *token, nil
}

func (s *RefreshTokenStore) RevokeRefreshToken(_ context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, token := range s.byHash {
		if uuid.UUID(token.ID.Bytes) == uuid.UUID(id.Bytes) {
			token.RevokedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
			return *token, nil
		}
	}
	return sqlc.RefreshToken{}, service.ErrUserNotFound
}

func (s *RefreshTokenStore) RevokeAllUserRefreshTokens(_ context.Context, userID pgtype.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	target := uuid.UUID(userID.Bytes)
	for _, token := range s.byHash {
		if uuid.UUID(token.UserID.Bytes) == target {
			token.RevokedAt = now
		}
	}
	return nil
}
