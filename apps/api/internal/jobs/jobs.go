// Package jobs defines the background tasks the worker runs (ADR-003,
// ADR-029): task types, their queues, constructors, and the handler mux.
// Producers (the API, the worker's scheduler) build tasks here; the worker
// routes them to handlers here. Both sides share the type names, so they
// can't drift.
package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/tracing"
)

// Queue names. All three must be configured on the asynq server or their
// tasks are never processed (ENV_VARS.md §3.10).
const (
	QueueCritical = "critical"
	QueueDefault  = "default"
	QueueLow      = "low"
)

// TaskTypes are all the tasks the worker runs.
func TaskTypes() []string {
	types := make([]string, 0, len(scheduled)+2)
	types = append(types, TypeBuildVaultExport, TypeSendEmail)
	for t := range scheduled {
		types = append(types, t)
	}
	return types
}

// QueueNames are all the queues.
func QueueNames() []string { return []string{QueueCritical, QueueDefault, QueueLow} }

// TypePurgeExpiredTokens deletes expired auth-token rows (refresh tokens, the
// access-token denylist, password-reset and email-verification tokens).
// Scheduled by CRON_PURGE_SCHEDULE.
const TypePurgeExpiredTokens = "maintenance:purge_expired_tokens"

// NewPurgeExpiredTokensTask builds the token-purge task. It carries no
// payload and runs on the low-priority queue.
func NewPurgeExpiredTokensTask() *asynq.Task {
	return asynq.NewTask(TypePurgeExpiredTokens, nil, asynq.Queue(QueueLow))
}

// TokenPurger is what the purge handler needs:
// *service.TokenCleanupService satisfies it.
type TokenPurger interface {
	PurgeExpiredTokens(ctx context.Context) error
}

// TypeExpireSecrets is the daily secret expiry check (Slice 1.6, ADR-034):
// active secrets past their expiry become 'expired'.
const TypeExpireSecrets = "maintenance:expire_secrets"

// NewExpireSecretsTask builds the expiry check task.
func NewExpireSecretsTask() *asynq.Task {
	return asynq.NewTask(TypeExpireSecrets, nil, asynq.Queue(QueueDefault))
}

// SecretExpirer runs the expiry check. *service.SecretExpiryService
// satisfies it.
type SecretExpirer interface {
	ExpireDueSecrets(ctx context.Context) error
}

// TypePurgeEndedShareLinks deletes share links that ended (expired or
// revoked) more than 30 days ago (ADR-036). Scheduled by CRON_PURGE_SCHEDULE,
// with the token purge.
const TypePurgeEndedShareLinks = "maintenance:purge_ended_share_links"

// NewPurgeEndedShareLinksTask builds the share-link purge task.
func NewPurgeEndedShareLinksTask() *asynq.Task {
	return asynq.NewTask(TypePurgeEndedShareLinks, nil, asynq.Queue(QueueLow))
}

// ShareLinkPurger runs the share-link purge. *service.ShareLinkPurgeService
// satisfies it.
type ShareLinkPurger interface {
	PurgeEndedShareLinks(ctx context.Context) error
}

// TypeExpireVaultAccess is the grant expiry job (Slice 3.3, ADR-046): it
// warns of grants ending within the hour and expires the ones that ran
// out. Scheduled by CRON_VAULT_ACCESS_SCHEDULE (every minute).
const TypeExpireVaultAccess = "vault_access:expire"

// expireVaultAccessTimeout keeps a slow run from overlapping many others.
const expireVaultAccessTimeout = 2 * time.Minute

// NewExpireVaultAccessTask builds the grant expiry task. Runs that overlap
// are safe: each grant is handled once (ADR-046).
func NewExpireVaultAccessTask() *asynq.Task {
	return asynq.NewTask(TypeExpireVaultAccess, nil, asynq.Queue(QueueDefault), asynq.Timeout(expireVaultAccessTimeout))
}

// VaultAccessExpirer runs the grant expiry job. *service.VaultAccessService
// satisfies it.
type VaultAccessExpirer interface {
	ExpireGrants(ctx context.Context) error
}

// TypePurgeTrashedSecrets deletes secrets that have been in the trash longer
// than TRASH_RETENTION_DAYS (Slice 6.5, ADR-059). Scheduled by
// CRON_PURGE_SCHEDULE, with the other purges.
const TypePurgeTrashedSecrets = "maintenance:purge_trashed_secrets"

// trashPurgeTimeout bounds one night's purge; what it didn't reach waits
// for the next run.
const trashPurgeTimeout = 30 * time.Minute

// NewPurgeTrashedSecretsTask builds the trash purge task.
func NewPurgeTrashedSecretsTask() *asynq.Task {
	return asynq.NewTask(TypePurgeTrashedSecrets, nil, asynq.Queue(QueueLow), asynq.Timeout(trashPurgeTimeout))
}

// TrashPurger runs the trash purge. *service.TrashPurgeService satisfies it.
type TrashPurger interface {
	PurgeTrashedSecrets(ctx context.Context) error
}

// TypeBuildVaultExport builds one vault export (Slice 6.6, ADR-060). The
// payload is the export's id, nothing secret.
const TypeBuildVaultExport = "export:build"

// TypePurgeVaultExports deletes exports, and their files, 7 days after they
// were asked for. Scheduled by CRON_PURGE_SCHEDULE.
const TypePurgeVaultExports = "maintenance:purge_vault_exports"

const (
	buildExportMaxRetry = 3
	buildExportTimeout  = 10 * time.Minute
)

// NewBuildVaultExportTask builds the export task for exportID.
func NewBuildVaultExportTask(exportID uuid.UUID) *asynq.Task {
	return asynq.NewTask(TypeBuildVaultExport, []byte(exportID.String()),
		asynq.Queue(QueueDefault), asynq.MaxRetry(buildExportMaxRetry), asynq.Timeout(buildExportTimeout))
}

// NewPurgeVaultExportsTask builds the export purge task.
func NewPurgeVaultExportsTask() *asynq.Task {
	return asynq.NewTask(TypePurgeVaultExports, nil, asynq.Queue(QueueLow))
}

// VaultExporter builds and purges exports. *service.VaultExportService
// satisfies it.
type VaultExporter interface {
	Build(ctx context.Context, exportID uuid.UUID) error
	Fail(ctx context.Context, exportID uuid.UUID) error
	PurgeExpired(ctx context.Context) error
}

// TypePurgeNotifications deletes notifications older than 90 days (Slice
// 10.1, ADR-073). Scheduled by CRON_PURGE_SCHEDULE, with the other purges.
const TypePurgeNotifications = "maintenance:purge_notifications"

// NewPurgeNotificationsTask builds the notification purge task.
func NewPurgeNotificationsTask() *asynq.Task {
	return asynq.NewTask(TypePurgeNotifications, nil, asynq.Queue(QueueLow))
}

// NotificationPurger runs the notification purge.
// *service.NotificationService satisfies it.
type NotificationPurger interface {
	PurgeNotifications(ctx context.Context) error
}

// TypePurgeWebhookDeliveries deletes webhook deliveries older than 30 days
// (Slice 10.2, ADR-074). Scheduled by CRON_PURGE_SCHEDULE.
const TypePurgeWebhookDeliveries = "maintenance:purge_webhook_deliveries"

// NewPurgeWebhookDeliveriesTask builds the webhook delivery purge task.
func NewPurgeWebhookDeliveriesTask() *asynq.Task {
	return asynq.NewTask(TypePurgeWebhookDeliveries, nil, asynq.Queue(QueueLow))
}

// WebhookPurger runs the webhook delivery purge.
// *service.WebhookDispatcher satisfies it.
type WebhookPurger interface {
	PurgeWebhookDeliveries(ctx context.Context) error
}

// TypePurgeAuditLogs deletes audit entries older than AUDIT_RETENTION_DAYS
// (Slice 10.4, ADR-076). Scheduled by CRON_PURGE_SCHEDULE, and only when a
// retention is set.
const TypePurgeAuditLogs = "maintenance:purge_audit_logs"

// NewPurgeAuditLogsTask builds the audit retention task.
func NewPurgeAuditLogsTask() *asynq.Task {
	return asynq.NewTask(TypePurgeAuditLogs, nil, asynq.Queue(QueueLow), asynq.Timeout(trashPurgeTimeout))
}

// AuditPurger runs the audit retention. *service.AuditPurgeService
// satisfies it.
type AuditPurger interface {
	PurgeAuditLogs(ctx context.Context) error
}

// Enqueuer is the asynq client's enqueue method.
type Enqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

// ExportQueue enqueues export builds for the API (service.ExportEnqueuer).
type ExportQueue struct{ Client Enqueuer }

// EnqueueVaultExport queues the build of exportID.
func (q ExportQueue) EnqueueVaultExport(ctx context.Context, exportID uuid.UUID) error {
	_, err := q.Client.EnqueueContext(ctx, NewBuildVaultExportTask(exportID))
	return err
}

// TypeSendEmail delivers one email (Slice 2.1, ADR-040). The payload is the
// mail package's sealed envelope: the worker opens, renders and sends it.
const TypeSendEmail = "email:send"

// Email delivery retries: a provider outage of up to roughly a day is ridden
// out (asynq's backoff grows with each retry), then the task is archived.
const (
	sendEmailMaxRetry = 15
	sendEmailTimeout  = 30 * time.Second
)

// NewSendEmailTask builds an email task around a sealed payload. People are
// waiting on these emails, so they go on the critical queue. Completed tasks
// are deleted at once (no Retention).
func NewSendEmailTask(sealedPayload []byte) *asynq.Task {
	return asynq.NewTask(TypeSendEmail, sealedPayload,
		asynq.Queue(QueueCritical), asynq.MaxRetry(sendEmailMaxRetry), asynq.Timeout(sendEmailTimeout))
}

// EmailSender delivers a sealed email payload. *mail.Dispatcher satisfies it.
// An error wrapping asynq.SkipRetry means retrying can't help.
type EmailSender interface {
	SendEmail(ctx context.Context, sealedPayload []byte) error
}

// Handlers are the services the worker's tasks call.
type Handlers struct {
	Tokens      TokenPurger
	Secrets     SecretExpirer
	ShareLinks  ShareLinkPurger
	Email       EmailSender
	VaultAccess VaultAccessExpirer
	Trash       TrashPurger
	Exports     VaultExporter
	// Notifications purges old notifications (Slice 10.1).
	Notifications NotificationPurger
	// Webhooks purges old webhook deliveries (Slice 10.2).
	Webhooks WebhookPurger
	// Audit deletes entries past the retention (Slice 10.4). Nil when
	// they're kept forever.
	Audit AuditPurger
	// Log records each scheduled job's start, result and duration. Nil
	// logs nothing.
	Log *zap.Logger
	// Metrics counts every run (Slice 11.1). Nil counts nothing.
	Metrics Recorder
}

// Recorder counts job runs; *metrics.Worker satisfies it.
type Recorder interface {
	JobDone(job string, ok bool, took time.Duration)
}

// observe counts and traces every task's run (Slice 11.1). One that panics
// failed: asynq recovers it above and retries.
func observe(m Recorder) asynq.MiddlewareFunc {
	return func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, t *asynq.Task) (err error) {
			start := time.Now()
			ctx, end := tracing.StartJob(ctx, t.Type())
			ok := false
			defer func() {
				end(ok)
				if m != nil {
					m.JobDone(t.Type(), ok, time.Since(start))
				}
			}()
			err = next.ProcessTask(ctx, t)
			ok = err == nil
			return err
		})
	}
}

// scheduled are the task types the scheduler enqueues: each run is logged.
var scheduled = map[string]bool{
	TypePurgeExpiredTokens: true, TypeExpireSecrets: true, TypePurgeEndedShareLinks: true,
	TypeExpireVaultAccess: true, TypePurgeTrashedSecrets: true, TypePurgeVaultExports: true,
	TypePurgeNotifications: true, TypePurgeWebhookDeliveries: true, TypePurgeAuditLogs: true,
}

// logScheduled logs a scheduled job's start, its result and its duration
// (Slice 6.5). Email tasks log through the dispatcher instead.
func logScheduled(log *zap.Logger) asynq.MiddlewareFunc {
	return func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, t *asynq.Task) error {
			if !scheduled[t.Type()] {
				return next.ProcessTask(ctx, t)
			}
			start := time.Now()
			log.Info("job started", zap.String("job", t.Type()))
			err := next.ProcessTask(ctx, t)
			fields := []zap.Field{zap.String("job", t.Type()), zap.Duration("duration", time.Since(start))}
			if err != nil {
				log.Error("job failed", append(fields, zap.Error(err))...)
				return err
			}
			log.Info("job finished", fields...)
			return nil
		})
	}
}

// NewMux routes every task type to its handler.
func NewMux(h *Handlers) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.Use(observe(h.Metrics))
	if h.Log != nil {
		mux.Use(logScheduled(h.Log))
	}
	mux.HandleFunc(TypePurgeExpiredTokens, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Tokens.PurgeExpiredTokens(ctx); err != nil {
			// Returning the error lets asynq retry the task with backoff.
			return fmt.Errorf("%s: %w", TypePurgeExpiredTokens, err)
		}
		return nil
	})
	mux.HandleFunc(TypeExpireSecrets, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Secrets.ExpireDueSecrets(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypeExpireSecrets, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeEndedShareLinks, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.ShareLinks.PurgeEndedShareLinks(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypePurgeEndedShareLinks, err)
		}
		return nil
	})
	mux.HandleFunc(TypeExpireVaultAccess, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.VaultAccess.ExpireGrants(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypeExpireVaultAccess, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeTrashedSecrets, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Trash.PurgeTrashedSecrets(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypePurgeTrashedSecrets, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeVaultExports, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Exports.PurgeExpired(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypePurgeVaultExports, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeNotifications, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Notifications.PurgeNotifications(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypePurgeNotifications, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeWebhookDeliveries, func(ctx context.Context, _ *asynq.Task) error {
		if err := h.Webhooks.PurgeWebhookDeliveries(ctx); err != nil {
			return fmt.Errorf("%s: %w", TypePurgeWebhookDeliveries, err)
		}
		return nil
	})
	mux.HandleFunc(TypePurgeAuditLogs, func(ctx context.Context, _ *asynq.Task) error {
		return purgeAudit(ctx, h.Audit)
	})
	mux.HandleFunc(TypeBuildVaultExport, func(ctx context.Context, t *asynq.Task) error {
		return buildExport(ctx, h.Exports, t)
	})
	mux.HandleFunc(TypeSendEmail, func(ctx context.Context, t *asynq.Task) error {
		if err := h.Email.SendEmail(ctx, t.Payload()); err != nil {
			return fmt.Errorf("%s: %w", TypeSendEmail, err)
		}
		return nil
	})
	return mux
}

// purgeAudit runs the audit retention. No purger: the task was queued before
// the retention was turned off.
func purgeAudit(ctx context.Context, p AuditPurger) error {
	if p == nil {
		return nil
	}
	if err := p.PurgeAuditLogs(ctx); err != nil {
		return fmt.Errorf("%s: %w", TypePurgeAuditLogs, err)
	}
	return nil
}

// buildExport runs an export build. On the last attempt's failure the
// export is marked failed and the requester told, so it never stays
// "pending" forever.
func buildExport(ctx context.Context, exporter VaultExporter, t *asynq.Task) error {
	id, err := uuid.Parse(string(t.Payload()))
	if err != nil {
		return fmt.Errorf("%s: bad payload: %w", TypeBuildVaultExport, asynq.SkipRetry)
	}
	buildErr := exporter.Build(ctx, id)
	if buildErr == nil {
		return nil
	}
	retried, _ := asynq.GetRetryCount(ctx)
	maxRetry, ok := asynq.GetMaxRetry(ctx)
	if !ok || retried >= maxRetry {
		if failErr := exporter.Fail(context.WithoutCancel(ctx), id); failErr != nil {
			return fmt.Errorf("%s: %w (and marking it failed: %w)", TypeBuildVaultExport, buildErr, failErr)
		}
	}
	return fmt.Errorf("%s: %w", TypeBuildVaultExport, buildErr)
}
