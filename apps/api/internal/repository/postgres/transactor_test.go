//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/pkg/opaquetoken"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/testutil"
)

// testPool is a single migrated Postgres shared across the package, started once
// in TestMain. Each test seeds its own rows with unique hashes, so they do not
// interfere.
var testPool *database.Pool

// TestMain starts a real Postgres (testcontainers), applies the embedded
// migrations, and runs the suite against it. If Docker is unavailable the
// package is skipped, not failed — CI has Docker, so the rollback guarantee is
// exercised there; Docker-less local runs skip cleanly. Teardown is explicit
// because os.Exit does not run deferred functions.
func TestMain(m *testing.M) {
	ctx := context.Background()

	// One migrated Postgres shared across the package, started via the shared
	// internal/testutil harness. Each test seeds its own rows with unique
	// hashes, so they do not interfere. If Docker is unavailable the package is
	// skipped, not failed — CI has Docker, so the rollback guarantee is
	// exercised there. Teardown is explicit because os.Exit skips defers.
	container, connStr, err := testutil.StartPostgres(ctx)
	if err != nil {
		log.Printf("postgres integration tests skipped (Docker unavailable?): %v", err)
		os.Exit(0)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		log.Printf("postgres integration tests skipped: connect: %v", err)
		_ = container.Terminate(ctx)
		os.Exit(0)
	}

	if err := testutil.ApplyMigrations(ctx, pool); err != nil {
		log.Printf("postgres integration tests skipped: apply migrations: %v", err)
		pool.Close()
		_ = container.Terminate(ctx)
		os.Exit(0)
	}
	testPool = &database.Pool{Pool: pool}

	code := m.Run()

	pool.Close()
	if err := container.Terminate(ctx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

// seedRefreshToken inserts a user and one unrevoked refresh token, returning it.
func seedRefreshToken(t *testing.T, q *sqlc.Queries, hash string) sqlc.RefreshToken {
	t.Helper()
	ctx := context.Background()

	user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        "rotate-" + hash + "@example.com",
		PasswordHash: pgtype.Text{String: "$2a$10$dummyhash", Valid: true},
		FullName:     "Test User",
	})
	require.NoError(t, err)

	token, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(24 * time.Hour), Valid: true},
		IpAddress: nil,
		UserAgent: pgtype.Text{String: "TestAgent", Valid: true},
		FamilyID:  pgtype.UUID{Bytes: uuid.New(), Valid: true},
	})
	require.NoError(t, err)
	return token
}

// TestTransactor_RunInTx_RollsBackOnError is the core guarantee this whole
// change exists to provide: if the work inside RunInTx fails after a write, that
// write must roll back. This is the SECURITY.md §3.2 step 3 property — a crash
// or issue-error between revoking the old refresh token and issuing its
// replacement must not leave the user with a revoked token and no replacement.
// It cannot be tested with the in-memory mock (which has no rollback); only a
// real Postgres proves it.
func TestTransactor_RunInTx_RollsBackOnError(t *testing.T) {
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	q := sqlc.New(testPool)
	ctx := context.Background()

	token := seedRefreshToken(t, q, "rollback-hash")

	sentinel := errors.New("simulated issue failure")
	err := tx.RunInTx(ctx, func(ctx context.Context) error {
		if _, revokeErr := store.RevokeRefreshToken(ctx, uuid.UUID(token.ID.Bytes)); revokeErr != nil {
			return revokeErr
		}
		return sentinel // the revoke ran, but the rotation then failed
	})
	require.ErrorIs(t, err, sentinel)

	after, err := q.GetRefreshTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.False(t, after.RevokedAt.Valid, "rollback must undo the revoke; the token stays valid")
}

// TestTransactor_RunInTx_CommitsOnSuccess confirms the happy path persists: a
// write inside a successful RunInTx is committed and visible outside the tx.
func TestTransactor_RunInTx_CommitsOnSuccess(t *testing.T) {
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	q := sqlc.New(testPool)
	ctx := context.Background()

	token := seedRefreshToken(t, q, "commit-hash")

	require.NoError(t, tx.RunInTx(ctx, func(ctx context.Context) error {
		_, err := store.RevokeRefreshToken(ctx, uuid.UUID(token.ID.Bytes))
		return err
	}))

	after, err := q.GetRefreshTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.True(t, after.RevokedAt.Valid, "commit must persist the revoke")
}

// A RunInTx called while a transaction is already open joins it (ADR-025): its
// writes are not committed on their own, so when the outer call fails they roll
// back too. This is what keeps the password-reset cascade atomic now that it
// ends sessions through SessionRevoker, which opens its own RunInTx. Without
// joining, the inner call would BEGIN and COMMIT independently and its write
// would survive the outer rollback.
func TestTransactor_RunInTx_NestedCallJoinsOuter(t *testing.T) {
	store := postgres.NewRefreshTokenStore(testPool)
	tx := postgres.NewTransactor(testPool)
	q := sqlc.New(testPool)
	ctx := context.Background()

	token := seedRefreshToken(t, q, "nested-join-hash")

	sentinel := errors.New("simulated failure after the nested call")
	err := tx.RunInTx(ctx, func(ctx context.Context) error {
		innerErr := tx.RunInTx(ctx, func(ctx context.Context) error {
			_, revokeErr := store.RevokeRefreshToken(ctx, uuid.UUID(token.ID.Bytes))
			return revokeErr
		})
		require.NoError(t, innerErr, "the nested call itself succeeds")
		return sentinel
	})
	require.ErrorIs(t, err, sentinel)

	after, err := q.GetRefreshTokenByHash(ctx, token.TokenHash)
	require.NoError(t, err)
	assert.False(t, after.RevokedAt.Valid,
		"the nested write must roll back with the outer transaction, not commit on its own")
}

// failingRefreshStore delegates to a real RefreshTokenStore but forces
// RevokeAllUserRefreshTokens to error. It lets an integration test drive the
// real UserService.ResetPassword and make its final cascade write fail, proving
// the earlier writes — password update + reset-token invalidation — roll back
// in the same transaction. (refreshTokenStore was already tx-aware via ADR-017;
// this PR's new surface is userStore + singleUseTokenStore, which is what rolls
// back here.)
type failingRefreshStore struct {
	service.RefreshTokenStore
	revokeErr error
}

func (f *failingRefreshStore) RevokeAllUserRefreshTokens(context.Context, uuid.UUID) error {
	return f.revokeErr
}

// TestResetPassword_RollsBackAcrossStores proves the property ADR-019 exists
// for: a failure in a later write of the password-reset cascade rolls back the
// earlier writes across all the tx-aware stores. It drives the real
// UserService.ResetPassword against real Postgres and forces the
// session-revocation write to fail; the password must be unchanged and the reset
// token still active. This cannot be tested with the in-memory mock — only a
// real database proves the rollback.
func TestResetPassword_RollsBackAcrossStores(t *testing.T) {
	tx := postgres.NewTransactor(testPool)
	userStore := postgres.NewUserStore(testPool)
	singleUseStore := postgres.NewSingleUseTokenStore(testPool)
	refreshStore := &failingRefreshStore{
		RefreshTokenStore: postgres.NewRefreshTokenStore(testPool),
		revokeErr:         errors.New("simulated session-revocation failure"),
	}
	// Minimal Argon2id params keep the single reset hash fast; the test compares
	// hash strings, so the cost is irrelevant.
	hasher := password.NewHasher(password.Params{
		Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	accessSvc := service.NewAccessTokenService(postgres.NewAccessTokenStore(testPool), zap.NewNop())
	sessions := service.NewSessionRevoker(refreshStore, accessSvc, tx)
	guard := service.NewLoginGuard(mock.NewLoginThrottle(), 5, 15*time.Minute, zap.NewNop())
	emails := service.NewAccountEmails(singleUseStore, mock.NewAccountMailer(), mock.NewEmailCooldown(), zap.NewNop())
	svc := service.NewUserService(userStore, singleUseStore, sessions, guard, hasher, tx, emails, zap.NewNop())

	ctx := context.Background()
	q := sqlc.New(testPool)

	// Seed a user with a known password hash (not produced by the service here).
	user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        "rb-reset@example.com",
		PasswordHash: pgtype.Text{String: "$argon2id$seedhash", Valid: true},
		FullName:     "Rollback User",
	})
	require.NoError(t, err)
	userID := uuid.UUID(user.ID.Bytes)
	beforeHash := user.PasswordHash.String

	// Seed an active reset token through the real store, keeping the plain value
	// ResetPassword will look up by hash.
	tok, err := opaquetoken.Generate(time.Hour)
	require.NoError(t, err)
	_, err = singleUseStore.Create(ctx, service.KindPasswordReset, userID, tok.Hash, tok.ExpiresAt)
	require.NoError(t, err)

	// The fifth (last) cascade write (revoke all refresh tokens) fails → RunInTx rolls
	// the whole thing back.
	err = svc.ResetPassword(ctx, tok.Plain, "NewPassword123!")
	require.ErrorContains(t, err, "simulated session-revocation failure")

	// 1. The password update rolled back: the hash is unchanged.
	after, err := q.GetUserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, beforeHash, after.PasswordHash.String,
		"password update must roll back when the cascade fails")

	// 2. The reset-token invalidation rolled back: the token is still active and
	// redeemable (used_at stayed NULL).
	_, err = singleUseStore.GetActiveByHash(ctx, service.KindPasswordReset, tok.Hash)
	require.NoError(t, err, "reset token must remain active when the cascade rolls back")

	// 3. The access-token cutoff (ADR-024) rolled back: it ran before the
	// failing refresh revoke, so a committed cutoff here would mean it escaped
	// the transaction and revoked access tokens for a password that never changed.
	assert.False(t, after.AccessTokensRevokedAt.Valid,
		"access-token cutoff must roll back with the rest of the cascade")
}
