//go:build integration

package integration

import (
	"context"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/pkg/password"
	"github.com/shravan-7/vaultly/internal/ratelimit"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// inbox is a mail.Sender that keeps what the worker sends.
type inbox struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (b *inbox) Send(_ context.Context, msg *mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.msgs = append(b.msgs, *msg)
	return nil
}

func (b *inbox) to(addr string) []mail.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []mail.Message
	for i := range b.msgs {
		if b.msgs[i].To == addr {
			out = append(out, b.msgs[i])
		}
	}
	return out
}

var linkToken = regexp.MustCompile(`/verify-email#token=([0-9a-f]{64})`)

// emailPipeline is a UserService wired to the real delivery path: the
// sealing Outbox on real Redis, the Redis cooldown, and a real asynq worker
// whose Dispatcher sends into an inbox.
func emailPipeline(t *testing.T) (*service.UserService, *inbox) {
	t.Helper()
	box := &inbox{}
	startWorkerWith(t, mail.NewDispatcher(box, app.cipher, zap.NewNop()))

	redisOpt, err := asynq.ParseRedisURI(app.redisURL)
	require.NoError(t, err)
	queue := asynq.NewClient(redisOpt)
	t.Cleanup(func() { _ = queue.Close() })

	pool := &database.Pool{Pool: app.pool}
	tokens := postgres.NewSingleUseTokenStore(pool)
	tx := postgres.NewTransactor(pool)
	access := service.NewAccessTokenService(postgres.NewAccessTokenStore(pool), zap.NewNop())
	sessions := service.NewSessionRevoker(postgres.NewRefreshTokenStore(pool), access, tx)
	emails := service.NewAccountEmails(tokens, mail.NewOutbox(queue, app.cipher, "http://localhost:3000"),
		ratelimit.NewRedisCooldown(app.redis), zap.NewNop())
	svc := service.NewUserService(postgres.NewUserStore(pool), tokens, sessions,
		service.NewLoginGuard(ratelimit.NewRedisLoginThrottle(app.redis), 5, 15*time.Minute, zap.NewNop()),
		password.NewHasher(password.Params{Memory: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}),
		tx, emails, zap.NewNop())
	return svc, box
}

// Registering queues a sealed verification email; the worker sends it; the
// token in its link verifies the account over the real API (Slice 2.1).
func TestAccountEmailPipeline_RegisterToVerify(t *testing.T) {
	app.resetTables(t)
	svc, box := emailPipeline(t)
	email := uniqueEmail()

	user, err := svc.RegisterUser(t.Context(), email, testPassword, testFullName)
	require.NoError(t, err)

	require.Eventually(t, func() bool { return len(box.to(email)) == 1 }, 10*time.Second, 50*time.Millisecond,
		"the worker must deliver the verification email")
	msg := box.to(email)[0]
	assert.Equal(t, "Verify your email for Vaultly", msg.Subject)
	assert.NotEmpty(t, msg.IdempotencyKey, "retries of one task must send one email")
	match := linkToken.FindStringSubmatch(msg.Text)
	require.Len(t, match, 2, "the email links to the web app's verify page: %s", msg.Text)
	assert.Contains(t, msg.HTML, match[0])

	res := app.do(t, http.MethodPost, "/api/v1/auth/verify-email", map[string]string{"token": match[1]})
	require.Equalf(t, http.StatusOK, res.statusCode, "verify: %s", res.body)
	verified, err := svc.GetUserByID(t.Context(), user.ID)
	require.NoError(t, err)
	assert.True(t, verified.EmailVerified)
}

// The Redis cooldown paces resends to one a minute per account, reports the
// wait, and is per account.
func TestAccountEmailPipeline_ResendIsPaced(t *testing.T) {
	app.resetTables(t)
	svc, box := emailPipeline(t)
	email := uniqueEmail()
	user, err := svc.RegisterUser(t.Context(), email, testPassword, testFullName)
	require.NoError(t, err)

	var cooldown *service.EmailCooldownError
	require.ErrorAs(t, svc.ResendEmailVerification(t.Context(), user.ID), &cooldown,
		"registration's email started the cooldown")
	assert.InDelta(t, service.AccountEmailCooldown.Seconds(), cooldown.RetryAfter.Seconds(), 5)

	// The public request is paced by the same cooldown, silently.
	require.NoError(t, svc.RequestEmailVerification(t.Context(), email))

	other, err := svc.RegisterUser(t.Context(), uniqueEmail(), testPassword, testFullName)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, other.ID)

	// The other account's email proves the worker drained the queue; by then
	// any extra email to the first account would have arrived too.
	require.Eventually(t, func() bool { return len(box.to(other.Email)) == 1 }, 10*time.Second, 50*time.Millisecond)
	assert.Len(t, box.to(email), 1, "only registration's email went out")
}

// The cooldown key is the account, not the address: the store holds no email.
func TestRedisCooldown_StartsOnceThenReportsTheWait(t *testing.T) {
	c := ratelimit.NewRedisCooldown(app.redis)
	key := "test:" + uuid.NewString()

	started, _, err := c.Start(t.Context(), key, 2*time.Second)
	require.NoError(t, err)
	require.True(t, started)

	started, wait, err := c.Start(t.Context(), key, 2*time.Second)
	require.NoError(t, err)
	assert.False(t, started)
	assert.Greater(t, wait, time.Second)
	assert.LessOrEqual(t, wait, 2*time.Second)

	require.Eventually(t, func() bool {
		started, _, err := c.Start(t.Context(), key, 2*time.Second)
		return err == nil && started
	}, 5*time.Second, 100*time.Millisecond, "the cooldown ends")
}
