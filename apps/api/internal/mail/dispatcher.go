package mail

import (
	"context"
	"errors"
	"fmt"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// Dispatcher is the worker side of email: it satisfies jobs.EmailSender by
// opening a sealed envelope, rendering it and sending it.
//
// Its logs carry the template, task ID, attempt and a masked recipient. They
// never carry the link or the message, which hold single-use tokens.
type Dispatcher struct {
	sender Sender
	cipher *crypto.KeyRing
	log    *zap.Logger
}

// NewDispatcher returns a Dispatcher sending through sender.
func NewDispatcher(sender Sender, cipher *crypto.KeyRing, log *zap.Logger) *Dispatcher {
	return &Dispatcher{sender: sender, cipher: cipher, log: log}
}

// SendEmail delivers one sealed envelope. Failures that retrying can't fix
// (an envelope that doesn't authenticate, an unknown template, a rejected
// message) wrap asynq.SkipRetry so the task is archived at once; anything
// else, including an envelope sealed with a key this worker doesn't hold
// yet, is returned for asynq to retry with backoff.
func (d *Dispatcher) SendEmail(ctx context.Context, sealed []byte) error {
	taskID, _ := asynq.GetTaskID(ctx)
	retried, _ := asynq.GetRetryCount(ctx)
	fields := []zap.Field{zap.String("task_id", taskID), zap.Int("attempt", retried+1)}

	env, err := openEnvelope(d.cipher, sealed)
	if errors.Is(err, crypto.ErrUnknownKey) {
		// Sealed with a key this worker doesn't hold (yet): during a key
		// rotation the API may restart with a new key before the worker
		// does (ADR-058). Retried, so fixing the config delivers it; it
		// still never opens with another key.
		d.log.Error("email envelope sealed with an unconfigured master key; will retry", append(fields, zap.Error(err))...)
		return err
	}
	if err != nil {
		d.log.Error("email envelope rejected", append(fields, zap.Error(err))...)
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	fields = append(fields, zap.String("template", string(env.Template)), zap.String("to", MaskAddress(env.To)))

	msg, err := Render(env.Template, env.To, &env.Data)
	if err != nil {
		d.log.Error("email render failed", append(fields, zap.Error(err))...)
		return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
	}
	if taskID != "" {
		msg.IdempotencyKey = "vaultly-email-" + taskID
	}

	if err := d.sender.Send(ctx, &msg); err != nil {
		if errors.Is(err, ErrPermanent) {
			d.log.Error("email rejected", append(fields, zap.Error(err))...)
			return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
		}
		d.log.Warn("email send failed; will retry", append(fields, zap.Error(err))...)
		return err
	}
	d.log.Info("email sent", fields...)
	return nil
}
