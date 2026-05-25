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

// UserRepository is an in-memory implementation of service.UserRepository for testing.
// It is safe for concurrent use.
type UserRepository struct {
	mu sync.RWMutex

	users                   map[uuid.UUID]sqlc.User
	usersByEmail            map[string]*sqlc.User
	refreshTokens           map[uuid.UUID]sqlc.RefreshToken
	refreshTokenByHash      map[string]*sqlc.RefreshToken
	passwordResets          map[uuid.UUID]sqlc.PasswordReset
	passwordResetByHash     map[string]*sqlc.PasswordReset
	emailVerifications      map[uuid.UUID]sqlc.EmailVerificationToken
	emailVerificationByHash map[string]*sqlc.EmailVerificationToken
}

// NewUserRepository creates a new in-memory user repository.
func NewUserRepository() *UserRepository {
	return &UserRepository{
		users:                   make(map[uuid.UUID]sqlc.User),
		usersByEmail:            make(map[string]*sqlc.User),
		refreshTokens:           make(map[uuid.UUID]sqlc.RefreshToken),
		refreshTokenByHash:      make(map[string]*sqlc.RefreshToken),
		passwordResets:          make(map[uuid.UUID]sqlc.PasswordReset),
		passwordResetByHash:     make(map[string]*sqlc.PasswordReset),
		emailVerifications:      make(map[uuid.UUID]sqlc.EmailVerificationToken),
		emailVerificationByHash: make(map[string]*sqlc.EmailVerificationToken),
	}
}

// CreateUser creates a new user in memory.
func (r *UserRepository) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if user already exists
	if _, exists := r.usersByEmail[email]; exists {
		return sqlc.User{}, service.ErrUserAlreadyExists
	}

	id := uuid.New()
	now := time.Now()

	user := sqlc.User{
		ID:           pgtype.UUID{Bytes: id, Valid: true},
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
		CreatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:    pgtype.Timestamptz{Time: now, Valid: true},
	}

	r.users[id] = user
	r.usersByEmail[email] = &user

	return user, nil
}

// GetUserByEmail retrieves a user by email.
func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	user, exists := r.usersByEmail[email]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return *user, nil
}

// GetUserByID retrieves a user by ID.
func (r *UserRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	user, exists := r.users[userID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}
	return user, nil
}

// CreateRefreshToken stores a new refresh token.
func (r *UserRepository) CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := uuid.New()
	now := time.Now()

	token := sqlc.RefreshToken{
		ID:        pgtype.UUID{Bytes: id, Valid: true},
		UserID:    arg.UserID,
		TokenHash: arg.TokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: arg.ExpiresAt.Time, Valid: true},
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		RevokedAt: pgtype.Timestamptz{Valid: false},
	}

	r.refreshTokens[id] = token
	r.refreshTokenByHash[arg.TokenHash] = &token

	return token, nil
}

// GetRefreshTokenByHash retrieves a refresh token by hash.
func (r *UserRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	token, exists := r.refreshTokenByHash[tokenHash]
	if !exists {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}

	// Check if revoked
	if token.RevokedAt.Valid {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}

	// Check if expired
	if token.ExpiresAt.Time.Before(time.Now()) {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}

	return *token, nil
}

// RevokeRefreshToken marks a refresh token as revoked.
func (r *UserRepository) RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	idUUID := uuid.UUID(id.Bytes)
	token, exists := r.refreshTokens[idUUID]
	if !exists {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}

	token.RevokedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	r.refreshTokens[idUUID] = token

	// Update the by-hash map too
	if existing, ok := r.refreshTokenByHash[token.TokenHash]; ok {
		existing.RevokedAt = token.RevokedAt
	}

	return token, nil
}

// RevokeAllUserRefreshTokens revokes all active refresh tokens for a user.
func (r *UserRepository) RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}

	for id, token := range r.refreshTokens {
		tokenUserID := uuid.UUID(token.UserID.Bytes)
		if tokenUserID == userIDUUID && !token.RevokedAt.Valid {
			token.RevokedAt = now
			r.refreshTokens[id] = token
			if existing, ok := r.refreshTokenByHash[token.TokenHash]; ok {
				existing.RevokedAt = now
			}
		}
	}

	return nil
}

// GetRefreshTokenByID retrieves a refresh token by ID.
func (r *UserRepository) GetRefreshTokenByID(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	idUUID := uuid.UUID(id.Bytes)
	token, exists := r.refreshTokens[idUUID]
	if !exists {
		return sqlc.RefreshToken{}, service.ErrUserNotFound
	}

	return token, nil
}

// UpdateUserPassword updates a user's password hash.
func (r *UserRepository) UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	user, exists := r.users[userIDUUID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}

	user.PasswordHash = pgtype.Text{String: passwordHash, Valid: true}
	user.UpdatedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}

	r.users[userIDUUID] = user
	if r.usersByEmail[user.Email] != nil {
		r.usersByEmail[user.Email].PasswordHash = user.PasswordHash
		r.usersByEmail[user.Email].UpdatedAt = user.UpdatedAt
	}

	return user, nil
}

// CreatePasswordResetToken creates a new password reset token.
func (r *UserRepository) CreatePasswordResetToken(ctx context.Context, arg sqlc.CreatePasswordResetTokenParams) (sqlc.PasswordReset, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := uuid.New()
	now := time.Now()

	token := sqlc.PasswordReset{
		ID:        pgtype.UUID{Bytes: id, Valid: true},
		UserID:    arg.UserID,
		TokenHash: arg.TokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: arg.ExpiresAt.Time, Valid: true},
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		UsedAt:    pgtype.Timestamptz{Valid: false},
	}

	r.passwordResets[id] = token
	r.passwordResetByHash[arg.TokenHash] = &token

	return token, nil
}

// GetPasswordResetTokenByHash retrieves a password reset token by hash.
func (r *UserRepository) GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (sqlc.PasswordReset, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	token, exists := r.passwordResetByHash[tokenHash]
	if !exists {
		return sqlc.PasswordReset{}, service.ErrUserNotFound
	}

	// Check if already used
	if token.UsedAt.Valid {
		return sqlc.PasswordReset{}, service.ErrUserNotFound
	}

	// Check if expired
	if token.ExpiresAt.Time.Before(time.Now()) {
		return sqlc.PasswordReset{}, service.ErrUserNotFound
	}

	return *token, nil
}

// MarkPasswordResetTokenUsed marks a password reset token as used.
func (r *UserRepository) MarkPasswordResetTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.PasswordReset, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	idUUID := uuid.UUID(id.Bytes)
	token, exists := r.passwordResets[idUUID]
	if !exists {
		return sqlc.PasswordReset{}, service.ErrUserNotFound
	}

	token.UsedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	r.passwordResets[idUUID] = token

	if existing, ok := r.passwordResetByHash[token.TokenHash]; ok {
		existing.UsedAt = token.UsedAt
	}

	return token, nil
}

// RevokeAllUserPasswordResetTokens marks all pending password reset tokens as used.
func (r *UserRepository) RevokeAllUserPasswordResetTokens(ctx context.Context, userID pgtype.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}

	for id, token := range r.passwordResets {
		tokenUserID := uuid.UUID(token.UserID.Bytes)
		if tokenUserID == userIDUUID && !token.UsedAt.Valid {
			token.UsedAt = now
			r.passwordResets[id] = token
			if existing, ok := r.passwordResetByHash[token.TokenHash]; ok {
				existing.UsedAt = now
			}
		}
	}

	return nil
}

// CreateEmailVerificationToken creates a new email verification token.
func (r *UserRepository) CreateEmailVerificationToken(ctx context.Context, arg sqlc.CreateEmailVerificationTokenParams) (sqlc.EmailVerificationToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := uuid.New()
	now := time.Now()

	token := sqlc.EmailVerificationToken{
		ID:        pgtype.UUID{Bytes: id, Valid: true},
		UserID:    arg.UserID,
		TokenHash: arg.TokenHash,
		ExpiresAt: pgtype.Timestamptz{Time: arg.ExpiresAt.Time, Valid: true},
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		UsedAt:    pgtype.Timestamptz{Valid: false},
	}

	r.emailVerifications[id] = token
	r.emailVerificationByHash[arg.TokenHash] = &token

	return token, nil
}

// GetEmailVerificationTokenByHash retrieves an email verification token by hash.
func (r *UserRepository) GetEmailVerificationTokenByHash(ctx context.Context, tokenHash string) (sqlc.EmailVerificationToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	token, exists := r.emailVerificationByHash[tokenHash]
	if !exists {
		return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
	}

	// Check if already used
	if token.UsedAt.Valid {
		return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
	}

	// Check if expired
	if token.ExpiresAt.Time.Before(time.Now()) {
		return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
	}

	return *token, nil
}

// MarkEmailVerificationTokenUsed marks an email verification token as used.
func (r *UserRepository) MarkEmailVerificationTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.EmailVerificationToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	idUUID := uuid.UUID(id.Bytes)
	token, exists := r.emailVerifications[idUUID]
	if !exists {
		return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
	}

	token.UsedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	r.emailVerifications[idUUID] = token

	if existing, ok := r.emailVerificationByHash[token.TokenHash]; ok {
		existing.UsedAt = token.UsedAt
	}

	return token, nil
}

// VerifyUserEmail marks a user's email as verified.
func (r *UserRepository) VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	userIDUUID := uuid.UUID(userID.Bytes)
	user, exists := r.users[userIDUUID]
	if !exists {
		return sqlc.User{}, service.ErrUserNotFound
	}

	now := time.Now()
	user.EmailVerifiedAt = pgtype.Timestamptz{Time: now, Valid: true}
	user.UpdatedAt = pgtype.Timestamptz{Time: now, Valid: true}

	r.users[userIDUUID] = user
	if r.usersByEmail[user.Email] != nil {
		r.usersByEmail[user.Email].EmailVerifiedAt = user.EmailVerifiedAt
		r.usersByEmail[user.Email].UpdatedAt = user.UpdatedAt
	}

	return user, nil
}

// AddUser directly adds a user to the repository (useful for test setup).
func (r *UserRepository) AddUser(user sqlc.User) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id := uuid.UUID(user.ID.Bytes)
	r.users[id] = user
	r.usersByEmail[user.Email] = &user
}

// Clear removes all data from the repository (useful for test isolation).
func (r *UserRepository) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.users = make(map[uuid.UUID]sqlc.User)
	r.usersByEmail = make(map[string]*sqlc.User)
	r.refreshTokens = make(map[uuid.UUID]sqlc.RefreshToken)
	r.refreshTokenByHash = make(map[string]*sqlc.RefreshToken)
	r.passwordResets = make(map[uuid.UUID]sqlc.PasswordReset)
	r.passwordResetByHash = make(map[string]*sqlc.PasswordReset)
	r.emailVerifications = make(map[uuid.UUID]sqlc.EmailVerificationToken)
	r.emailVerificationByHash = make(map[string]*sqlc.EmailVerificationToken)
}
