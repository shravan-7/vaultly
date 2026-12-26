//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// A password reset ends every session. One being made or renewed at that
// moment must not outlive it, whichever of the two gets there first.
func TestPasswordReset_NoSessionOutlivesIt(t *testing.T) {
	ctx := t.Context()
	q := sqlc.New(testPool)
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	access := service.NewAccessTokenService(postgres.NewAccessTokenStore(testPool), zap.NewNop())
	sessions := service.NewSessionRevoker(store, access, tx)
	refresh := service.NewRefreshTokenService(store, tx, sessions, nil)

	const oldHash, newHash = "$2a$10$old", "$2a$10$new"
	newUser := func(t *testing.T) *service.User {
		t.Helper()
		u, err := q.CreateUser(ctx, sqlc.CreateUserParams{
			Email: "race-" + uuid.NewString() + "@example.com", FullName: "Racer",
			PasswordHash: pgtype.Text{String: oldHash, Valid: true},
		})
		require.NoError(t, err)
		return &service.User{ID: uuid.UUID(u.ID.Bytes), PasswordHash: oldHash}
	}
	reset := func(ctx context.Context, userID uuid.UUID) error {
		return tx.RunInTx(ctx, func(ctx context.Context) error {
			if _, err := postgres.NewUserStore(testPool).UpdateUserPassword(ctx, userID, newHash); err != nil {
				return err
			}
			return sessions.RevokeAllForUser(ctx, userID)
		})
	}
	live := func(t *testing.T, userID uuid.UUID) int {
		t.Helper()
		var n int
		require.NoError(t, testPool.QueryRow(ctx,
			"SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL", userID).Scan(&n))
		return n
	}
	// waits fails the test if done ends while the other side holds the lock.
	waits := func(t *testing.T, done chan error) {
		t.Helper()
		select {
		case err := <-done:
			t.Errorf("didn't wait for the other transaction: %v", err)
			done <- err // for the caller, who reads it next
		case <-time.After(200 * time.Millisecond):
		}
	}

	// Each makes or renews a session of user's.
	ways := map[string]func(t *testing.T, user *service.User) func(context.Context) error{
		"sign-in": func(_ *testing.T, user *service.User) func(context.Context) error {
			return func(ctx context.Context) error {
				_, err := refresh.Issue(ctx, user, time.Hour, "", "")
				return err
			}
		},
		"refresh": func(t *testing.T, user *service.User) func(context.Context) error {
			token, err := refresh.Issue(ctx, user, time.Hour, "", "")
			require.NoError(t, err)
			return func(ctx context.Context) error {
				_, _, err := refresh.Rotate(ctx, token.Token, time.Hour, "", "")
				return err
			}
		},
	}
	for name, prepare := range ways {
		t.Run(name+" during a reset", func(t *testing.T) {
			user := newUser(t)
			session := prepare(t, user)
			done := make(chan error, 1)
			require.NoError(t, tx.RunInTx(ctx, func(txCtx context.Context) error {
				if err := reset(txCtx, user.ID); err != nil {
					return err
				}
				go func() { done <- session(ctx) }()
				waits(t, done)
				return nil
			}))
			require.Error(t, <-done, "the password changed before the session was made")
			assert.Zero(t, live(t, user.ID))
		})
		t.Run("a reset during "+name, func(t *testing.T) {
			user := newUser(t)
			session := prepare(t, user)
			done := make(chan error, 1)
			require.NoError(t, tx.RunInTx(ctx, func(txCtx context.Context) error {
				if err := session(txCtx); err != nil {
					return err
				}
				go func() { done <- reset(ctx, user.ID) }()
				waits(t, done)
				return nil
			}))
			require.NoError(t, <-done)
			assert.Zero(t, live(t, user.ID), "the session made just before the reset is ended too")
		})
	}

	t.Run("sign-in after sessions were ended without a new password", func(t *testing.T) {
		user := newUser(t)
		require.NoError(t, sessions.RevokeAllForUser(ctx, user.ID))
		_, err := refresh.Issue(ctx, user, time.Hour, "", "")
		require.ErrorIs(t, err, service.ErrSignInSuperseded)

		now, err := postgres.NewUserStore(testPool).GetUserByID(ctx, user.ID)
		require.NoError(t, err)
		_, err = refresh.Issue(ctx, &now, time.Hour, "", "")
		require.NoError(t, err)
	})
	t.Run("an access token made late", func(t *testing.T) {
		user := newUser(t)
		first, err := refresh.Issue(ctx, user, time.Hour, "", "")
		require.NoError(t, err)
		_, second, err := refresh.Rotate(ctx, first.Token, time.Hour, "", "")
		require.NoError(t, err)
		refused := func(refreshTokenID uuid.UUID) bool {
			t.Helper()
			// Issued after the cutoff, as one made slowly could be.
			check, err := access.Check(ctx, uuid.New(), user.ID, time.Now().Add(time.Minute), &refreshTokenID)
			require.NoError(t, err)
			return check.Revoked
		}
		assert.False(t, refused(first.ID), "a rotated token's session goes on")
		assert.False(t, refused(second.ID))

		require.NoError(t, sessions.RevokeAllForUser(ctx, user.ID))
		assert.True(t, refused(first.ID))
		assert.True(t, refused(second.ID))
	})
	t.Run("an ended session tries to refresh while a new one is made", func(t *testing.T) {
		// Turning two-factor on: every session ends, and this browser gets a
		// new one a moment later. Meanwhile its page still has the old token.
		user := newUser(t)
		old, err := refresh.Issue(ctx, user, time.Hour, "", "")
		require.NoError(t, err)
		require.NoError(t, sessions.RevokeAllForUser(ctx, user.ID))
		now, err := postgres.NewUserStore(testPool).GetUserByID(ctx, user.ID)
		require.NoError(t, err)

		_, _, err = refresh.Rotate(ctx, old.Token, time.Hour, "", "")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken, "it's over, not stolen")
		_, err = refresh.Issue(ctx, &now, time.Hour, "", "")
		require.NoError(t, err)

		// Nor does another browser with an old token end the new session.
		_, _, err = refresh.Rotate(ctx, old.Token, time.Hour, "", "")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken)
		assert.Equal(t, 1, live(t, user.ID))
	})
	t.Run("a deleted account", func(t *testing.T) {
		user := newUser(t)
		token, err := refresh.Issue(ctx, user, time.Hour, "", "")
		require.NoError(t, err)
		_, err = testPool.Exec(ctx, "UPDATE users SET deleted_at = now() WHERE id = $1", user.ID)
		require.NoError(t, err)

		_, err = refresh.Issue(ctx, user, time.Hour, "", "")
		require.ErrorIs(t, err, service.ErrSignInSuperseded)
		_, _, err = refresh.Rotate(ctx, token.Token, time.Hour, "", "")
		require.ErrorIs(t, err, service.ErrInvalidRefreshToken)
	})
}
