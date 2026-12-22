package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/hibiken/asynq"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/dbsetup"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/keyprovider"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// rotateKeys runs `migrate rotate-keys`: as the database owner, re-encrypt
// every value sealed with another master key than VAULT_MASTER_KEY_ID's.
// Batches commit one by one, so Ctrl-C (or a crash) loses nothing; run it
// again to carry on. -check only reports what's left.
//
// Environment: DATABASE_URL (the owner's), the master key settings
// (VAULT_MASTER_KEY, VAULT_MASTER_KEYS, VAULT_MASTER_KEY_ID), and optionally
// REDIS_URL, to report queued emails sealed with an old key.
func rotateKeys(args []string) error {
	fs := flag.NewFlagSet("rotate-keys", flag.ContinueOnError)
	batch := fs.Int("batch", 500, "values re-encrypted per transaction")
	check := fs.Bool("check", false, "only report how many values are sealed with an old key")
	if err := fs.Parse(args); err != nil {
		return err
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errNoDatabaseURL
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ring, err := ringFromEnv(ctx)
	if err != nil {
		return err
	}

	pool, err := database.NewPool(ctx, databaseURL, 4, 1, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()
	if ownerErr := checkOwnerPool(ctx, pool); ownerErr != nil {
		return ownerErr
	}

	rotation := service.NewKeyRotation(postgres.NewKeyRotationStore(pool), postgres.NewTransactor(pool), ring, *batch)
	fmt.Printf("rotate-keys: sealing with key %d; keys configured: %v\n", ring.Active(), ring.IDs())
	if !*check {
		if runErr := rotation.Run(ctx, printProgress); runErr != nil {
			return fmt.Errorf("%w (what finished is kept; fix the cause and run again)", runErr)
		}
	}
	stale, err := rotation.Stale(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("rotate-keys: left on old keys: %d secret versions, %d TOTP secrets, %d webhooks\n", stale.Versions, stale.TOTP, stale.Webhooks)
	reportQueuedEmails(ctx, ring)
	// Non-zero while anything is left, with -check too, so a script can
	// wait on it before retiring an old key.
	if stale.Total() > 0 {
		return fmt.Errorf("%w: %d values", errStillStale, stale.Total())
	}
	return nil
}

// errStillStale means values were left on old keys: changed during the run.
var errStillStale = errors.New("values are still sealed with old keys: run again")

// ringFromEnv reads the master key settings the way the API does.
func ringFromEnv(ctx context.Context) (*crypto.KeyRing, error) {
	cfg := config.Config{
		VaultMasterKey: os.Getenv("VAULT_MASTER_KEY"), VaultMasterKeys: os.Getenv("VAULT_MASTER_KEYS"),
	}
	if id := os.Getenv("VAULT_MASTER_KEY_ID"); id != "" {
		n, err := strconv.Atoi(id)
		if err != nil {
			return nil, fmt.Errorf("VAULT_MASTER_KEY_ID: %w", err)
		}
		cfg.VaultMasterKeyID = n
	}
	if err := cfg.OpenMasterKeys(ctx, keyprovider.FromEnv()); err != nil {
		return nil, err
	}
	return cfg.MasterKeyRing()
}

func printProgress(p service.RotationProgress) {
	fmt.Printf("rotate-keys: %s: %d of %d re-encrypted", p.Kind, p.Done, p.Total)
	if p.Skipped > 0 {
		fmt.Printf(", %d changed during the run (run again)", p.Skipped)
	}
	fmt.Println()
}

// checkOwnerPool refuses the app role: it can't open the version trigger's
// door, and rotation is the owner's job (ADR-058).
func checkOwnerPool(ctx context.Context, pool *database.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer conn.Release()
	return dbsetup.CheckOwner(ctx, conn.Conn())
}

// reportQueuedEmails counts emails waiting in Redis by the key that sealed
// them. They aren't re-encrypted: they're sent within minutes (or hours, for
// retries), and the worker opens them as long as their key stays in
// VAULT_MASTER_KEYS. The count says when an old key can go.
func reportQueuedEmails(ctx context.Context, ring *crypto.KeyRing) {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		fmt.Println("rotate-keys: REDIS_URL not set: queued emails not checked. Keep the old key until the queue is empty.")
		return
	}
	counts, err := queuedEmailKeys(ctx, redisURL)
	if err != nil {
		fmt.Printf("rotate-keys: couldn't check queued emails: %v\n", err)
		return
	}
	old := 0
	for id, n := range counts {
		if id != ring.Active() {
			old += n
			fmt.Printf("rotate-keys: %d queued emails are sealed with key %d: keep it until they're sent\n", n, id)
		}
	}
	if old == 0 {
		fmt.Println("rotate-keys: no queued emails need an old key")
	}
}

// queuedEmailKeys counts the email tasks waiting to run (pending, scheduled
// or retrying), by the key that sealed their envelope.
func queuedEmailKeys(ctx context.Context, redisURL string) (map[crypto.KeyID]int, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	insp := asynq.NewInspector(opt)
	defer insp.Close() //nolint:errcheck // reporting only
	queues, err := insp.Queues()
	if err != nil {
		return nil, fmt.Errorf("list queues: %w", err)
	}
	counts := map[crypto.KeyID]int{}
	for _, q := range queues {
		for _, list := range []func(string, ...asynq.ListOption) ([]*asynq.TaskInfo, error){
			insp.ListPendingTasks, insp.ListScheduledTasks, insp.ListRetryTasks,
		} {
			for page := 1; ; page++ {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				tasks, err := list(q, asynq.PageSize(500), asynq.Page(page))
				if err != nil {
					return nil, fmt.Errorf("list tasks in %s: %w", q, err)
				}
				for _, t := range tasks {
					if t.Type == jobs.TypeSendEmail {
						id, _ := crypto.SplitKeyID(string(t.Payload))
						counts[id]++
					}
				}
				if len(tasks) < 500 {
					break
				}
			}
		}
	}
	return counts, nil
}
