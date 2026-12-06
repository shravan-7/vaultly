// Command worker runs Vaultly's background jobs (ADR-003, ADR-029): an asynq
// server that processes tasks from Redis queues, and a scheduler that enqueues
// the periodic maintenance tasks. It shares internal/ with the API.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	os.Exit(run())
}

// run holds the program so deferred cleanup happens before main exits.
func run() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		return 1
	}

	// Named zapLog to mirror cmd/api (gocritic reads a `log` var's Fatal as
	// stdlib log.Fatal).
	zapLog, _, err := logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       "info",
		Color:       logger.ShouldColor(cfg.IsProduction()),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		return 1
	}
	defer logger.Sync(zapLog)

	zapLog.Info("starting vaultly worker", zap.String("env", cfg.AppEnv))

	db, err := database.NewPool(context.Background(), cfg.DatabaseURL, cfg.DatabaseMaxOpenConns,
		cfg.DatabaseMaxIdleConns, time.Duration(cfg.DatabaseConnMaxLifetime)*time.Minute)
	if err != nil {
		zapLog.Error("failed to connect to database", zap.Error(err))
		return 1
	}
	defer db.Close()

	redisOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		zapLog.Error("invalid REDIS_URL", zap.Error(err))
		return 1
	}

	cleanup := service.NewTokenCleanupService(postgres.NewTokenCleanupStore(db), zapLog)

	srv := asynq.NewServer(redisOpt, serverConfig(cfg, zapLog))
	expiry := service.NewSecretExpiryService(postgres.NewSecretExpiryStore(db), postgres.NewTransactor(db),
		postgres.NewAuditStore(db), zapLog)
	sharePurge := service.NewShareLinkPurgeService(postgres.NewShareLinkPurgeStore(db), zapLog)
	email, err := newEmailDispatcher(cfg, zapLog)
	if err != nil {
		zapLog.Error("failed to set up email delivery", zap.Error(err))
		return 1
	}
	handlers := jobs.Handlers{Tokens: cleanup, Secrets: expiry, ShareLinks: sharePurge, Email: email}
	if err = srv.Start(jobs.NewMux(handlers)); err != nil {
		zapLog.Error("failed to start task server", zap.Error(err))
		return 1
	}
	defer srv.Shutdown()

	scheduler, err := newScheduler(redisOpt, cfg, zapLog)
	if err != nil {
		zapLog.Error("failed to set up scheduler", zap.Error(err))
		return 1
	}
	if err = scheduler.Start(); err != nil {
		zapLog.Error("failed to start scheduler", zap.Error(err))
		return 1
	}
	defer scheduler.Shutdown()

	zapLog.Info("worker running",
		zap.Int("concurrency", cfg.WorkerConcurrency),
		zap.String("purge_schedule", cfg.CronPurgeSchedule),
		zap.String("expiry_schedule", cfg.CronExpiryCheckSchedule),
		zap.String("mail_driver", cfg.MailDriver),
	)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	zapLog.Info("worker shutting down...")
	return 0
}

// newEmailDispatcher builds the email:send handler: Resend in deployed
// environments, SMTP to Mailpit in development (config forbids SMTP in
// production). It opens envelopes with the master key the API sealed them
// with (ADR-040).
func newEmailDispatcher(cfg *config.Config, log *zap.Logger) (*mail.Dispatcher, error) {
	cipher, err := crypto.NewCipherFromHex(cfg.VaultMasterKey)
	if err != nil {
		return nil, fmt.Errorf("master key: %w", err)
	}
	from := mail.FormatFrom(cfg.EmailFromName, cfg.EmailFromAddress)
	var sender mail.Sender
	switch cfg.MailDriver {
	case config.MailDriverResend:
		resend, err := mail.NewResendSender(cfg.ResendAPIKey, from.String(), mail.ResendBaseURL)
		if err != nil {
			return nil, err
		}
		sender = resend
	default:
		sender = mail.NewSMTPSender(cfg.SMTPAddr, from)
	}
	return mail.NewDispatcher(sender, cipher, log), nil
}

// serverConfig builds the asynq server config: concurrency and the weighted
// queues (ENV_VARS.md §3.10). All three queues must be listed or their tasks
// are never processed.
func serverConfig(cfg *config.Config, log *zap.Logger) asynq.Config {
	return asynq.Config{
		Concurrency: cfg.WorkerConcurrency,
		Queues: map[string]int{
			jobs.QueueCritical: cfg.WorkerQueueCriticalPriority,
			jobs.QueueDefault:  cfg.WorkerQueueDefaultPriority,
			jobs.QueueLow:      cfg.WorkerQueueLowPriority,
		},
		Logger: log.Sugar(),
	}
}

// newScheduler registers the periodic tasks. Schedules are cron expressions
// in UTC. Completed tasks are kept for WORKER_TASK_RETENTION_HOURS so they
// can be inspected.
func newScheduler(redisOpt asynq.RedisConnOpt, cfg *config.Config, log *zap.Logger) (*asynq.Scheduler, error) {
	scheduler := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{
		Location: time.UTC,
		Logger:   log.Sugar(),
	})
	retention := asynq.Retention(time.Duration(cfg.WorkerTaskRetentionHours) * time.Hour)
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeExpiredTokensTask(), retention); err != nil {
		return nil, fmt.Errorf("register token purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeEndedShareLinksTask(), retention); err != nil {
		return nil, fmt.Errorf("register share link purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronExpiryCheckSchedule, jobs.NewExpireSecretsTask(), retention); err != nil {
		return nil, fmt.Errorf("register secret expiry (%q): %w", cfg.CronExpiryCheckSchedule, err)
	}
	return scheduler, nil
}
