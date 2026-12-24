package mock

import (
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/service"
)

// RefreshTokenStore is an in-memory implementation of service.RefreshTokenStore
// for testing. It is pure CRUD: GetRefreshTokenByHash returns the raw row
// (including revoked/expired) so RefreshTokenService.Rotate can exercise replay
// detection. It does NOT encode active/revoked/expired policy — that is the
// service's job.
type RefreshTokenStore struct {
	mu           sync.RWMutex
	byHash       map[string]*service.StoredRefreshToken
	users        *UserStore
	lastCreateIP *netip.Addr
}

// NewRefreshTokenStore creates a new in-memory refresh-token store.
func NewRefreshTokenStore() *RefreshTokenStore {
	return &RefreshTokenStore{
		byHash: make(map[string]*service.StoredRefreshToken),
	}
}

// WithUsers has LockUserForSession answer from users. Without it, nobody has
// a password.
func (s *RefreshTokenStore) WithUsers(users *UserStore) *RefreshTokenStore {
	s.users = users
	return s
}

// LockUserForSession returns the user's password hash; the users here have
// no time their sessions ended. There's nothing to
// lock here: the integration tests cover that.
func (s *RefreshTokenStore) LockUserForSession(ctx context.Context, userID uuid.UUID) (service.SessionBasis, error) {
	if s.users == nil {
		return service.SessionBasis{}, nil
	}
	u, err := s.users.GetUserByID(ctx, userID)
	return service.SessionBasis{PasswordHash: u.PasswordHash, SessionsEndedAt: u.SessionsEndedAt}, err
}

func (s *RefreshTokenStore) CreateRefreshToken(_ context.Context, userID, familyID uuid.UUID, tokenHash string, expiresAt time.Time, ipAddress *netip.Addr, _ string) (service.StoredRefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	token := service.StoredRefreshToken{
		ID:        uuid.New(),
		UserID:    userID,
		ExpiresAt: expiresAt,
		FamilyID:  familyID,
	}
	s.byHash[tokenHash] = &token
	s.lastCreateIP = ipAddress
	return token, nil
}

// LastCreateIPAddress returns the client IP passed to the most recent
// CreateRefreshToken call (nil if that call passed nil — a malformed or empty
// IP). The domain StoredRefreshToken drops IpAddress as unused above the store
// (ADR-021), so the service's IP-persistence behavior is inspected here at the
// adapter boundary rather than through the returned row.
func (s *RefreshTokenStore) LastCreateIPAddress() *netip.Addr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastCreateIP
}

// GetRefreshTokenByHash returns the raw row, including revoked/expired tokens.
func (s *RefreshTokenStore) GetRefreshTokenByHash(_ context.Context, tokenHash string) (service.StoredRefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token, exists := s.byHash[tokenHash]
	if !exists {
		return service.StoredRefreshToken{}, service.ErrUserNotFound
	}
	return *token, nil
}

func (s *RefreshTokenStore) RevokeRefreshToken(_ context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, token := range s.byHash {
		if token.ID == id {
			now := time.Now()
			token.RevokedAt = &now
			return *token, nil
		}
	}
	return service.StoredRefreshToken{}, service.ErrUserNotFound
}

func (s *RefreshTokenStore) RevokeAllUserRefreshTokens(_ context.Context, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for _, token := range s.byHash {
		if token.UserID != userID {
			continue
		}
		if token.RevokedAt == nil {
			token.RevokedAt = &now
		}
		token.RotatedAt = nil
		if token.SignedOutAt == nil {
			token.SignedOutAt = &now
		}
	}
	return nil
}

func (s *RefreshTokenStore) RotateOutRefreshToken(ctx context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	if _, err := s.RevokeRefreshToken(ctx, id); err != nil {
		return service.StoredRefreshToken{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, token := range s.byHash {
		if token.ID == id {
			token.RotatedAt = token.RevokedAt
			return *token, nil
		}
	}
	return service.StoredRefreshToken{}, service.ErrUserNotFound
}

// GetRefreshTokenByID returns the raw row, or ErrUserNotFound.
func (s *RefreshTokenStore) GetRefreshTokenByID(_ context.Context, id uuid.UUID) (service.StoredRefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, token := range s.byHash {
		if token.ID == id {
			return *token, nil
		}
	}
	return service.StoredRefreshToken{}, service.ErrUserNotFound
}
