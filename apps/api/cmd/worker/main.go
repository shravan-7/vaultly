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
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/auditstream"
	"github.com/shravan-7/vaultly/internal/background"
	"github.com/shravan-7/vaultly/internal/buildinfo"
	"github.com/shravan-7/vaultly/internal/config"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/export"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/live"
	"github.com/shravan-7/vaultly/internal/mail"
	"github.com/shravan-7/vaultly/internal/metrics"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/internal/tracing"
	"github.com/shravan-7/vaultly/internal/webhook"
	"github.com/shravan-7/vaultly/pkg/logger"
)

func main() {
	// The Compose health check (Slice 6.3): the image has no shell or curl.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(probeHealth())
	}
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
	zapLog, atom, err := logger.Initialize(&logger.Config{
		Environment: cfg.AppEnv,
		Level:       cfg.LogLevel,
		Color:       logger.ShouldColor(cfg.IsProduction()),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		return 1
	}
	defer logger.Sync(zapLog)
	logger.ToggleDebugOnHUP(atom, zapLog)

	zapLog.Info("starting vaultly worker", zap.String("env", cfg.AppEnv))

	if err = work(cfg, zapLog); err != nil {
		zapLog.Error("worker failed to start", zap.Error(err))
		return 1
	}
	return 0
}

// work starts everything the worker does and waits to be told to stop.
func work(cfg *config.Config, log *zap.Logger) error {
	stopTracing, err := tracing.Start(context.Background(), "vaultly-worker", buildinfo.Version, log)
	if err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	defer stopTracing()

	db, err := database.NewPool(context.Background(), cfg.DatabaseURL, cfg.DatabaseMaxOpenConns,
		time.Duration(cfg.DatabaseConnMaxLifetime)*time.Minute)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer db.Close()

	redisOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("invalid REDIS_URL: %w", err)
	}

	// The grant expiry job queues its emails through the same sealed outbox
	// as the API (ADR-040).
	queue := asynq.NewClient(redisOpt)
	defer func() {
		if closeErr := queue.Close(); closeErr != nil {
			log.Warn("close task queue", zap.Error(closeErr))
		}
	}()
	handlers, loops, err := newHandlers(db, queue, cfg, log)
	if err != nil {
		return fmt.Errorf("task handlers: %w", err)
	}
	defer background.Start(loops...)()

	counts, stopMetrics, err := serveMetrics(db, cfg, log)
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	defer stopMetrics()
	handlers.Metrics = counts

	srv := asynq.NewServer(redisOpt, serverConfig(cfg, log))
	if err = srv.Start(jobs.NewMux(&handlers)); err != nil {
		return fmt.Errorf("task server: %w", err)
	}
	defer srv.Shutdown()

	health, err := startHealthServer(cfg.WorkerHealthAddr, db, cfg.RedisURL, log)
	if err != nil {
		return fmt.Errorf("health server: %w", err)
	}
	defer health.close()

	scheduler, err := startScheduler(redisOpt, cfg, log)
	if err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	defer scheduler.Shutdown()

	waitForSignal(cfg, log)
	return nil
}

// serveMetrics builds the worker's metrics and answers for them on
// WORKER_METRICS_ADDR (Slice 11.1).
func serveMetrics(db *database.Pool, cfg *config.Config, log *zap.Logger) (*metrics.Worker, func(), error) {
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	// Reading the queues gives up quickly, so without Redis a scrape still
	// answers in time with everything else.
	opts.DialTimeout, opts.ReadTimeout, opts.MaxRetries = 2*time.Second, 2*time.Second, -1
	opts.DialerRetries = 1
	rdb := redis.NewClient(opts)
	counts := metrics.NewWorker(buildinfo.Version, db, asynq.NewInspectorFromRedisClient(rdb), jobs.QueueNames(), jobs.TaskTypes())
	stop, err := metrics.Serve(cfg.WorkerMetricsAddr, counts.Handler(), log)
	if err != nil {
		_ = rdb.Close() //nolint:errcheck // failing anyway
		return nil, nil, err
	}
	return counts, func() {
		stop()
		if closeErr := rdb.Close(); closeErr != nil {
			log.Warn("close metrics redis client", zap.Error(closeErr))
		}
	}, nil
}

// waitForSignal logs that the worker is running and blocks until SIGINT or
// SIGTERM.
func waitForSignal(cfg *config.Config, log *zap.Logger) {
	log.Info("worker running",
		zap.Int("concurrency", cfg.WorkerConcurrency),
		zap.String("purge_schedule", cfg.CronPurgeSchedule),
		zap.String("expiry_schedule", cfg.CronExpiryCheckSchedule),
		zap.String("vault_access_schedule", cfg.CronVaultAccessSchedule),
		zap.Int("trash_retention_days", cfg.TrashRetentionDays),
		zap.Int("audit_retention_days", cfg.AuditRetentionDays),
		zap.Bool("audit_stream", cfg.AuditStreamURL != ""),
		zap.String("mail_driver", cfg.MailDriver),
	)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info("worker shutting down...")
}

// newHandlers builds the services behind every task type, and the loops that
// run beside them: sending webhooks and streaming the audit log.
func newHandlers(db *database.Pool, queue mail.Enqueuer, cfg *config.Config, log *zap.Logger) (jobs.Handlers, []func(context.Context), error) {
	email, err := newEmailDispatcher(cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("email delivery: %w", err)
	}
	// What the jobs change shows in open pages at once (Slice 10.5).
	rdb, err := database.NewRedis(context.Background(), cfg.RedisURL, cfg.RedisMaxRetries, cfg.RedisPoolSize)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("live updates: %w", err)
	}
	updates := live.NewPublisher(rdb.Client, log)
	vaultAccess, err := newVaultAccessExpiry(db, queue, updates, cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("vault access expiry: %w", err)
	}
	cipher, err := cfg.MasterKeyRing()
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("master key: %w", err)
	}
	expiryStore := postgres.NewSecretExpiryStore(db)
	trash, err := service.NewTrashPurgeService(postgres.NewTrashPurgeStore(db),
		time.Duration(cfg.TrashRetentionDays)*24*time.Hour, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("trash purge: %w", err)
	}
	exports, err := newVaultExports(db, queue, updates, cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("vault exports: %w", err)
	}
	webhooks, err := newWebhookDispatcher(db, queue, updates, cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("webhooks: %w", err)
	}
	notifications := service.NewNotificationService(postgres.NewNotificationStore(db), log).WithLive(updates)
	audit, err := newAuditPurge(db, cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("audit retention: %w", err)
	}
	stream, err := newAuditStreamer(db, cfg, log)
	if err != nil {
		return jobs.Handlers{}, nil, fmt.Errorf("audit streaming: %w", err)
	}
	return jobs.Handlers{
		Tokens: service.NewTokenCleanupService(postgres.NewTokenCleanupStore(db), log),
		Secrets: service.NewSecretExpiryService(expiryStore, postgres.NewTransactor(db), service.NewLiveAudit(postgres.NewAuditStore(db), updates), log).
			WithWarnings(expiryStore, mail.NewOutbox(queue, cipher, cfg.AppWebURL)).
			WithNotifications(notifications),
		ShareLinks:    service.NewShareLinkPurgeService(postgres.NewShareLinkPurgeStore(db), log),
		Email:         email,
		VaultAccess:   vaultAccess,
		Trash:         trash,
		Exports:       exports,
		Notifications: notifications,
		Webhooks:      webhooks,
		Audit:         audit,
		Log:           log,
	}, []func(context.Context){webhooks.Run, stream.Run, updates.Run}, nil
}

// newWebhookDispatcher builds what sends webhooks (Slice 10.2, ADR-074):
// only to the public internet and the networks the operator allows.
func newWebhookDispatcher(db *database.Pool, queue mail.Enqueuer, updates service.LivePublisher, cfg *config.Config, log *zap.Logger) (*service.WebhookDispatcher, error) {
	ring, err := cfg.MasterKeyRing()
	if err != nil {
		return nil, fmt.Errorf("master key: %w", err)
	}
	return service.NewWebhookDispatcher(&service.WebhookDispatcherDeps{
		Store: postgres.NewWebhookStore(db), Sealer: ring,
		Sender:   webhook.NewSender(webhook.Policy{Allowed: cfg.WebhookAllowedNetworks}),
		Managers: postgres.NewVaultGrantStore(db), Tx: postgres.NewTransactor(db), Audit: service.NewLiveAudit(postgres.NewAuditStore(db), updates),
		Notifications: service.NewNotificationService(postgres.NewNotificationStore(db), log).WithLive(updates),
		Mailer:        mail.NewOutbox(queue, ring, cfg.AppWebURL), WebURL: cfg.AppWebURL, Log: log,
	}), nil
}

// newAuditPurge builds the audit retention, or nothing when entries are kept
// forever.
func newAuditPurge(db *database.Pool, cfg *config.Config, log *zap.Logger) (jobs.AuditPurger, error) {
	if cfg.AuditRetentionDays == 0 {
		return nil, nil //nolint:nilnil // no retention is a setting, not a failure
	}
	return service.NewAuditPurgeService(postgres.NewAuditStreamStore(db), time.Duration(cfg.AuditRetentionDays)*24*time.Hour, log)
}

// newAuditStreamer builds what sends the audit log to the operator's
// collector (Slice 10.4, ADR-076); without one it only turns the queue off.
func newAuditStreamer(db *database.Pool, cfg *config.Config, log *zap.Logger) (*service.AuditStreamer, error) {
	var sink service.AuditSink
	if cfg.AuditStreamURL != "" {
		name, value, _ := cfg.AuditStreamHeaderPair()
		var err error
		sink, err = auditstream.New(&auditstream.Config{
			URL: cfg.AuditStreamURL, HeaderName: name, HeaderValue: value, CAFile: cfg.AuditStreamCAFile, WebURL: cfg.AppWebURL,
		})
		if err != nil {
			return nil, err
		}
	}
	return service.NewAuditStreamer(postgres.NewAuditStreamStore(db), postgres.NewTransactor(db), sink, log), nil
}

// newVaultExports builds the export handlers (Slice 6.6): decrypting with
// the master key ring, storing with EXPORT_STORAGE, mailing through the
// sealing outbox.
func newVaultExports(db *database.Pool, queue mail.Enqueuer, updates service.LivePublisher, cfg *config.Config, log *zap.Logger) (*service.VaultExportService, error) {
	ring, err := cfg.MasterKeyRing()
	if err != nil {
		return nil, err
	}
	storage, _, err := export.NewStorage(cfg.ExportStorage, cfg.ExportDir, &export.S3Config{
		Bucket: cfg.S3Bucket, Region: cfg.S3Region, Endpoint: cfg.S3Endpoint,
		AccessKeyID: cfg.S3AccessKeyID, SecretKey: cfg.S3SecretKey, UsePathStyle: cfg.S3UsePathStyle,
	})
	if err != nil {
		return nil, fmt.Errorf("export storage: %w", err)
	}
	return service.NewVaultExportService(&service.VaultExportDeps{
		Store: postgres.NewVaultExportStore(db), Storage: storage, Cipher: ring, Keys: ring,
		Audit: service.NewLiveAudit(postgres.NewAuditStore(db), updates), Tx: postgres.NewTransactor(db),
		Mailer: mail.NewOutbox(queue, ring, cfg.AppWebURL), WebURL: cfg.AppWebURL, Log: log,
	}), nil
}

// newVaultAccessExpiry builds the vault_access:expire handler (Slice 3.3):
// the vault access service, mailing through a sealing outbox.
func newVaultAccessExpiry(db *database.Pool, queue mail.Enqueuer, updates service.LivePublisher, cfg *config.Config, log *zap.Logger) (*service.VaultAccessService, error) {
	cipher, err := cfg.MasterKeyRing()
	if err != nil {
		return nil, fmt.Errorf("master key: %w", err)
	}
	return service.NewVaultAccessService(&service.VaultAccessDeps{
		Vaults: postgres.NewVaultStore(db), Members: postgres.NewMembershipStore(db),
		Grants: postgres.NewVaultGrantStore(db), Links: postgres.NewShareLinkStore(db),
		Audit: service.NewLiveAudit(postgres.NewAuditStore(db), updates), Tx: postgres.NewTransactor(db),
		Mailer: mail.NewOutbox(queue, cipher, cfg.AppWebURL), Log: log,
		Notifications: service.NewNotificationService(postgres.NewNotificationStore(db), log).WithLive(updates),
	}), nil
}

// newEmailDispatcher builds the email:send handler: Resend, or any SMTP
// server (Mailpit in development; ADR-056). It opens envelopes with the master key the API sealed them
// with (ADR-040).
func newEmailDispatcher(cfg *config.Config, log *zap.Logger) (*mail.Dispatcher, error) {
	cipher, err := cfg.MasterKeyRing()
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
		sender = mail.NewSMTPSender(cfg.SMTPAddr, from, mail.SMTPOptions{
			Security: cfg.SMTPTLS, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		})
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
		Logger: asynqLogger(log),
	}
}

// startScheduler starts enqueueing the periodic tasks.
func startScheduler(redisOpt asynq.RedisConnOpt, cfg *config.Config, log *zap.Logger) (*asynq.Scheduler, error) {
	scheduler, err := newScheduler(redisOpt, cfg, log)
	if err != nil {
		return nil, err
	}
	if err = scheduler.Start(); err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	return scheduler, nil
}

// newScheduler registers the periodic tasks. Schedules are cron expressions
// in UTC. Completed tasks are kept for WORKER_TASK_RETENTION_HOURS so they
// can be inspected.
func newScheduler(redisOpt asynq.RedisConnOpt, cfg *config.Config, log *zap.Logger) (*asynq.Scheduler, error) {
	scheduler := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{
		Location: time.UTC,
		Logger:   asynqLogger(log),
	})
	retention := asynq.Retention(time.Duration(cfg.WorkerTaskRetentionHours) * time.Hour)
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeExpiredTokensTask(), retention); err != nil {
		return nil, fmt.Errorf("register token purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeEndedShareLinksTask(), retention); err != nil {
		return nil, fmt.Errorf("register share link purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeTrashedSecretsTask(), retention); err != nil {
		return nil, fmt.Errorf("register trash purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeVaultExportsTask(), retention); err != nil {
		return nil, fmt.Errorf("register export purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeNotificationsTask(), retention); err != nil {
		return nil, fmt.Errorf("register notification purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeWebhookDeliveriesTask(), retention); err != nil {
		return nil, fmt.Errorf("register webhook delivery purge (%q): %w", cfg.CronPurgeSchedule, err)
	}
	if cfg.AuditRetentionDays > 0 {
		if _, err := scheduler.Register(cfg.CronPurgeSchedule, jobs.NewPurgeAuditLogsTask(), retention); err != nil {
			return nil, fmt.Errorf("register audit retention (%q): %w", cfg.CronPurgeSchedule, err)
		}
	}
	if _, err := scheduler.Register(cfg.CronExpiryCheckSchedule, jobs.NewExpireSecretsTask(), retention); err != nil {
		return nil, fmt.Errorf("register secret expiry (%q): %w", cfg.CronExpiryCheckSchedule, err)
	}
	// Every minute by default: the run is cheap when nothing is due, so it
	// keeps no retention (a day of runs would fill Redis with records).
	if _, err := scheduler.Register(cfg.CronVaultAccessSchedule, jobs.NewExpireVaultAccessTask()); err != nil {
		return nil, fmt.Errorf("register vault access expiry (%q): %w", cfg.CronVaultAccessSchedule, err)
	}
	return scheduler, nil
}

// asynqLogger gives asynq our logger. It logs through a wrapper of its own,
// which would otherwise be named as the place of every line.
func asynqLogger(log *zap.Logger) asynq.Logger {
	return log.WithOptions(zap.AddCallerSkip(1)).Sugar()
}
