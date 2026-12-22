package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/ratelimit"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// reset2FA runs `migrate reset-2fa --email ...` (Slice 7.4, ADR-064): as
// the database owner, turn off the account's two-factor, sign it out
// everywhere, record it in the instance audit log and the person's
// workspaces, and email them. It asks the operator to type the address
// back unless -yes.
//
// Environment: DATABASE_URL (the owner's); for the email, REDIS_URL,
// APP_WEB_URL and the master key settings (VAULT_MASTER_KEY...), which
// seal queued emails. Without them it resets, and says to tell the person.
func reset2FA(args []string) error {
	fs := flag.NewFlagSet("reset-2fa", flag.ContinueOnError)
	email := fs.String("email", "", "the account's email address")
	yes := fs.Bool("yes", false, "don't ask for confirmation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" {
		return errNoEmailFlag
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errNoDatabaseURL
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := database.NewPool(ctx, databaseURL, 4, 1, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()
	// The instance audit log is the owner's to write (ADR-064).
	if ownerErr := checkOwnerPool(ctx, pool); ownerErr != nil {
		return ownerErr
	}

	emails, closeEmails := operatorEmails(ctx, pool)
	defer closeEmails()
	svc := newTwoFactorReset(pool, emails)
	return operator.ResetTwoFactor(ctx, svc, *email, *yes, os.Stdin, os.Stdout)
}

// errNoEmailFlag: reset-2fa needs the account.
var errNoEmailFlag = errors.New("give the account with -email")

// newTwoFactorReset wires the reset over the owner's pool. emails may be
// nil.
func newTwoFactorReset(pool *database.Pool, emails *service.AccountEmails) *service.TwoFactorResetService {
	tx := postgres.NewTransactor(pool)
	access := service.NewAccessTokenService(postgres.NewAccessTokenStore(pool), zap.NewNop())
	sessions := service.NewSessionRevoker(postgres.NewRefreshTokenStore(pool), access, tx).
		WithEmailChanges(postgres.NewAccountStore(pool))
	return service.NewTwoFactorResetService(&service.TwoFactorResetDeps{
		Users: postgres.NewUserStore(pool), Store: postgres.NewTwoFactorResetStore(pool),
		Workspaces: postgres.NewWorkspaceStore(pool), Sessions: sessions, Audit: postgres.NewAuditStore(pool),
		Tx: tx, Emails: emails, Log: zap.NewNop(),
		Notifications: service.NewNotificationService(postgres.NewNotificationStore(pool), zap.NewNop()),
	})
}

// operatorEmails builds the account email sender from the environment, or
// nil (with a note) when it can't: the reset doesn't depend on it.
func operatorEmails(ctx context.Context, pool *database.Pool) (emails *service.AccountEmails, closeFn func()) {
	redisURL, webURL := os.Getenv("REDIS_URL"), os.Getenv("APP_WEB_URL")
	if redisURL == "" || webURL == "" {
		return nil, func() {}
	}
	ring, err := ringFromEnv(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reset-2fa: no email: master key: %v\n", err)
		return nil, func() {}
	}
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "reset-2fa: no email: REDIS_URL: %v\n", err)
		return nil, func() {}
	}
	queue := asynq.NewClient(opt)
	rdb, err := database.NewRedis(ctx, redisURL, 1, 2)
	if err != nil {
		closeQuietly(queue)
		fmt.Fprintf(os.Stderr, "reset-2fa: no email: redis: %v\n", err)
		return nil, func() {}
	}
	outbox := mail.NewOutbox(queue, ring, webURL)
	emails = service.NewAccountEmails(postgres.NewSingleUseTokenStore(pool), outbox, ratelimit.NewRedisCooldown(rdb.Client), zap.NewNop())
	return emails, func() { closeQuietly(queue); closeQuietly(rdb.Client) }
}

// closeQuietly closes c on the way out, noting a failure.
func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "reset-2fa: close: %v\n", err)
	}
}
