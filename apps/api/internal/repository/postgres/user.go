package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// userRepository implements service.UserRepository using sqlc-generated code.
type userRepository struct {
	q *sqlc.Queries
}

// NewUserRepository creates a new UserRepository backed by postgres/sqlc.
func NewUserRepository(pool *database.Pool) service.UserRepository {
	return &userRepository{
		q: sqlc.New(pool),
	}
}

// toPgUUID converts a google/uuid to pgtype.UUID for database queries.
func toPgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

// CreateUser creates a new user in the database.
func (r *userRepository) CreateUser(ctx context.Context, email, passwordHash, fullName string) (sqlc.User, error) {
	params := sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
		FullName:     fullName,
	}
	return r.q.CreateUser(ctx, params)
}

// GetUserByEmail retrieves a user by email.
// Returns service.ErrUserNotFound if no active user exists.
func (r *userRepository) GetUserByEmail(ctx context.Context, email string) (sqlc.User, error) {
	user, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

// GetUserByID retrieves a user by ID.
// Returns service.ErrUserNotFound if no user exists with the given ID.
func (r *userRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (sqlc.User, error) {
	user, err := r.q.GetUserByID(ctx, toPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

// CreateRefreshToken stores a new refresh token hash in the database.
func (r *userRepository) CreateRefreshToken(ctx context.Context, arg sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	return r.q.CreateRefreshToken(ctx, arg)
}

// GetRefreshTokenByHash retrieves a refresh token by its hash.
// Returns service.ErrUserNotFound if token doesn't exist, is revoked, or is expired.
func (r *userRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (sqlc.RefreshToken, error) {
	token, err := r.q.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

// RevokeRefreshToken marks a refresh token as revoked.
func (r *userRepository) RevokeRefreshToken(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	token, err := r.q.RevokeRefreshToken(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

// RevokeAllUserRefreshTokens revokes all active refresh tokens for a user.
func (r *userRepository) RevokeAllUserRefreshTokens(ctx context.Context, userID pgtype.UUID) error {
	return r.q.RevokeAllUserRefreshTokens(ctx, userID)
}

// GetRefreshTokenByID retrieves a refresh token by its ID.
func (r *userRepository) GetRefreshTokenByID(ctx context.Context, id pgtype.UUID) (sqlc.RefreshToken, error) {
	token, err := r.q.GetRefreshTokenByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.RefreshToken{}, service.ErrUserNotFound
		}
		return sqlc.RefreshToken{}, err
	}
	return token, nil
}

// UpdateUserPassword updates a user's password hash.
func (r *userRepository) UpdateUserPassword(ctx context.Context, userID pgtype.UUID, passwordHash string) (sqlc.User, error) {
	user, err := r.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: pgtype.Text{String: passwordHash, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}

// CreatePasswordResetToken creates a new password reset token.
func (r *userRepository) CreatePasswordResetToken(ctx context.Context, arg sqlc.CreatePasswordResetTokenParams) (sqlc.PasswordReset, error) {
	return r.q.CreatePasswordResetToken(ctx, arg)
}

// GetPasswordResetTokenByHash retrieves a password reset token by its hash.
// Returns service.ErrUserNotFound if token doesn't exist, is used, or is expired.
func (r *userRepository) GetPasswordResetTokenByHash(ctx context.Context, tokenHash string) (sqlc.PasswordReset, error) {
	token, err := r.q.GetPasswordResetTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.PasswordReset{}, service.ErrUserNotFound
		}
		return sqlc.PasswordReset{}, err
	}
	return token, nil
}

// MarkPasswordResetTokenUsed marks a password reset token as used.
func (r *userRepository) MarkPasswordResetTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.PasswordReset, error) {
	token, err := r.q.MarkPasswordResetTokenUsed(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.PasswordReset{}, service.ErrUserNotFound
		}
		return sqlc.PasswordReset{}, err
	}
	return token, nil
}

// RevokeAllUserPasswordResetTokens marks all pending password reset tokens as used.
func (r *userRepository) RevokeAllUserPasswordResetTokens(ctx context.Context, userID pgtype.UUID) error {
	return r.q.RevokeAllUserPasswordResetTokens(ctx, userID)
}

// CreateEmailVerificationToken creates a new email verification token.
func (r *userRepository) CreateEmailVerificationToken(ctx context.Context, arg sqlc.CreateEmailVerificationTokenParams) (sqlc.EmailVerificationToken, error) {
	return r.q.CreateEmailVerificationToken(ctx, arg)
}

// GetEmailVerificationTokenByHash retrieves an email verification token by its hash.
// Returns service.ErrUserNotFound if token doesn't exist, is used, or is expired.
func (r *userRepository) GetEmailVerificationTokenByHash(ctx context.Context, tokenHash string) (sqlc.EmailVerificationToken, error) {
	token, err := r.q.GetEmailVerificationTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
		}
		return sqlc.EmailVerificationToken{}, err
	}
	return token, nil
}

// MarkEmailVerificationTokenUsed marks an email verification token as used.
func (r *userRepository) MarkEmailVerificationTokenUsed(ctx context.Context, id pgtype.UUID) (sqlc.EmailVerificationToken, error) {
	token, err := r.q.MarkEmailVerificationTokenUsed(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.EmailVerificationToken{}, service.ErrUserNotFound
		}
		return sqlc.EmailVerificationToken{}, err
	}
	return token, nil
}

// VerifyUserEmail marks a user's email as verified.
func (r *userRepository) VerifyUserEmail(ctx context.Context, userID pgtype.UUID) (sqlc.User, error) {
	user, err := r.q.VerifyUserEmail(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, service.ErrUserNotFound
		}
		return sqlc.User{}, err
	}
	return user, nil
}
