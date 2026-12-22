//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// The scheduled token purge (ADR-029) end to end: a purge task enqueued into
// real Redis is picked up by a real asynq server running the worker's
// handlers, which delete every expired row in the four token tables from real
// Postgres and leave live rows alone.
func TestTokenPurgeJob_DeletesExpiredTokensOnly(t *testing.T) {
	app.resetTables(t)
	ctx := t.Context()
	user := app.register(t, uniqueEmail())
	userID := uuid.MustParse(user.ID)

	expired := time.Now().Add(-time.Hour)
	live := time.Now().Add(time.Hour)
	seeded := map[string]map[bool]uuid.UUID{} // table -> isExpired -> id
	insert := func(table, sql string, args func(id uuid.UUID, exp time.Time) []any) {
		seeded[table] = map[bool]uuid.UUID{}
		for _, isExpired := range []bool{true, false} {
			id := uuid.New()
			exp := live
			if isExpired {
				exp = expired
			}
			_, err := app.pool.Exec(ctx, sql, args(id, exp)...)
			require.NoError(t, err, table)
			seeded[table][isExpired] = id
		}
	}
	tokenRow := func(id uuid.UUID, exp time.Time) []any { return []any{id, userID, "hash-" + id.String(), exp} }
	// Refresh tokens have their own retention rule (kept while the user has a
	// live session); see TestTokenPurge_RefreshTokenRetention.
	insert("password_resets", `INSERT INTO password_resets (id, user_id, token_hash, expires_at) VALUES ($1,$2,$3,$4)`, tokenRow)
	insert("email_verification_tokens", `INSERT INTO email_verification_tokens (id, user_id, token_hash, expires_at) VALUES ($1,$2,$3,$4)`, tokenRow)
	insert("revoked_access_tokens", `INSERT INTO revoked_access_tokens (jti, user_id, expires_at) VALUES ($1,$2,$3)`,
		func(id uuid.UUID, exp time.Time) []any { return []any{id, userID, exp} })

	client := startWorker(t)
	_, err := client.EnqueueContext(ctx, jobs.NewPurgeExpiredTokensTask())
	require.NoError(t, err)

	idCol := map[string]string{"revoked_access_tokens": "jti"}
	count := func(table string, id uuid.UUID) int {
		col := idCol[table]
		if col == "" {
			col = "id"
		}
		var n int
		require.NoError(t, app.pool.QueryRow(context.Background(),
			"SELECT count(*) FROM "+table+" WHERE "+col+" = $1", id).Scan(&n))
		return n
	}

	require.Eventually(t, func() bool {
		for table, ids := range seeded {
			if count(table, ids[true]) != 0 {
				return false
			}
		}
		return true
	}, 10*time.Second, 100*time.Millisecond, "the job must delete every expired row")

	for table, ids := range seeded {
		require.Equalf(t, 1, count(table, ids[false]), "%s: a live row must survive the purge", table)
	}
}

// startWorker runs the worker's real task handlers on a real asynq server
// over the suite's Redis and Postgres, and returns a client to enqueue with.
func startWorker(t *testing.T) *asynq.Client {
	t.Helper()
	// Stray emails (a pipeline test's leftovers) are delivered nowhere.
	return startWorkerWith(t, mail.NewDispatcher(&inbox{}, app.cipher, zap.NewNop()))
}

// startWorkerWith is startWorker whose email:send tasks go to email.
func startWorkerWith(t *testing.T, email jobs.EmailSender) *asynq.Client {
	t.Helper()
	redisOpt, err := asynq.ParseRedisURI(app.redisURL)
	require.NoError(t, err)
	pool := &database.Pool{Pool: app.pool}
	srv := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency: 1,
		Queues:      map[string]int{jobs.QueueCritical: 1, jobs.QueueDefault: 1, jobs.QueueLow: 1},
		Logger:      zap.NewNop().Sugar(),
	})
	require.NoError(t, srv.Start(jobs.NewMux(&jobs.Handlers{
		Tokens: service.NewTokenCleanupService(postgres.NewTokenCleanupStore(pool), zap.NewNop()),
		Secrets: service.NewSecretExpiryService(postgres.NewSecretExpiryStore(pool), postgres.NewTransactor(pool),
			postgres.NewAuditStore(pool), zap.NewNop()),
		ShareLinks:    service.NewShareLinkPurgeService(postgres.NewShareLinkPurgeStore(pool), zap.NewNop()),
		Notifications: app.notifications,
		Email:         email,
	})))
	t.Cleanup(srv.Shutdown)

	client := asynq.NewClient(redisOpt)
	t.Cleanup(func() { _ = client.Close() })
	return client
}
