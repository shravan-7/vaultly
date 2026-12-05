// Package jobs defines the background tasks the worker runs (ADR-003,
// ADR-029): task types, their queues, constructors, and the handler mux.
// Producers (the API, the worker's scheduler) build tasks here; the worker
// routes them to handlers here. Both sides share the type names, so they
// can't drift.
package jobs

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
)

// Queue names. All three must be configured on the asynq server or their
// tasks are never processed (ENV_VARS.md §3.10).
const (
	QueueCritical = "critical"
	QueueDefault  = "default"
	QueueLow      = "low"
)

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

// NewMux routes every task type to its handler.
func NewMux(purger TokenPurger) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TypePurgeExpiredTokens, func(ctx context.Context, _ *asynq.Task) error {
		if err := purger.PurgeExpiredTokens(ctx); err != nil {
			// Returning the error lets asynq retry the task with backoff.
			return fmt.Errorf("%s: %w", TypePurgeExpiredTokens, err)
		}
		return nil
	})
	return mux
}
