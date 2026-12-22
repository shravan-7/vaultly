package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// WebhookStore is the postgres adapter for service.WebhookStore and
// service.WebhookDeliveryStore (Slice 10.2, ADR-074).
type WebhookStore struct {
	pool *database.Pool
}

var (
	_ service.WebhookStore         = (*WebhookStore)(nil)
	_ service.WebhookDeliveryStore = (*WebhookStore)(nil)
)

// NewWebhookStore creates a WebhookStore.
func NewWebhookStore(pool *database.Pool) *WebhookStore { return &WebhookStore{pool: pool} }

func (s *WebhookStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// List returns the workspace's webhooks by name.
func (s *WebhookStore) List(ctx context.Context, workspaceID uuid.UUID) ([]service.Webhook, error) {
	return s.list(ctx, workspaceID, nil)
}

// Get returns one webhook, or service.ErrWebhookNotFound.
func (s *WebhookStore) Get(ctx context.Context, workspaceID, id uuid.UUID) (service.Webhook, error) {
	found, err := s.list(ctx, workspaceID, &id)
	if err != nil {
		return service.Webhook{}, err
	}
	if len(found) == 0 {
		return service.Webhook{}, service.ErrWebhookNotFound
	}
	return found[0], nil
}

func (s *WebhookStore) list(ctx context.Context, workspaceID uuid.UUID, id *uuid.UUID) ([]service.Webhook, error) {
	rows, err := s.queries(ctx).ListWebhooks(ctx, sqlc.ListWebhooksParams{WorkspaceID: toPgUUID(workspaceID), ID: optUUID(id)})
	if err != nil {
		return nil, err
	}
	out := make([]service.Webhook, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.Webhook{
			ID: uuid.UUID(r.ID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), Name: r.Name, Format: service.WebhookFormat(r.Format), Host: r.Host,
			Events: r.Events, Enabled: r.Enabled, DisabledReason: r.DisabledReason.String,
			FailingSince: optTime(r.FailingSince), CreatedAt: r.CreatedAt.Time, CreatedByName: r.CreatedByName,
			LastStatus: r.LastStatus, LastAt: optTime(r.LastCreatedAt),
		}.WithConfig(r.ConfigEnc)
	}
	return out, nil
}

// CountForCreate counts the workspace's webhooks, holding others off adding
// one until the transaction ends.
func (s *WebhookStore) CountForCreate(ctx context.Context, workspaceID uuid.UUID) (int, error) {
	q := s.queries(ctx)
	if err := q.LockWebhookCount(ctx, toPgUUID(workspaceID)); err != nil {
		return 0, err
	}
	n, err := q.CountWebhooks(ctx, toPgUUID(workspaceID))
	return int(n), err
}

// Create inserts a webhook.
func (s *WebhookStore) Create(ctx context.Context, w *service.WebhookRow) error {
	return s.queries(ctx).CreateWebhook(ctx, sqlc.CreateWebhookParams{
		ID: toPgUUID(w.ID), WorkspaceID: toPgUUID(w.WorkspaceID), Name: w.Name, Format: string(w.Format), Host: w.Host,
		ConfigEnc: w.ConfigEnc, Events: w.Events, CreatedBy: toPgUUID(w.CreatedBy),
	})
}

// Lock holds a webhook until the transaction ends.
func (s *WebhookStore) Lock(ctx context.Context, workspaceID, id uuid.UUID) error {
	_, err := s.queries(ctx).LockWebhook(ctx, sqlc.LockWebhookParams{WorkspaceID: toPgUUID(workspaceID), ID: toPgUUID(id)})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.ErrWebhookNotFound
	}
	return err
}

// Update writes a webhook's name, URL, secret and events.
func (s *WebhookStore) Update(ctx context.Context, w *service.WebhookRow) error {
	return s.queries(ctx).UpdateWebhook(ctx, sqlc.UpdateWebhookParams{
		ID: toPgUUID(w.ID), Name: w.Name, Host: w.Host, ConfigEnc: w.ConfigEnc, Events: w.Events, UrlChanged: w.URLChanged,
	})
}

// SetEnabled turns a webhook on or off; false if it already was.
func (s *WebhookStore) SetEnabled(ctx context.Context, id uuid.UUID, enabled bool, reason string) (bool, error) {
	n, err := s.queries(ctx).SetWebhookEnabled(ctx, sqlc.SetWebhookEnabledParams{
		ID: toPgUUID(id), Enabled: enabled, DisabledReason: optNonEmpty(reason),
	})
	return n == 1, err
}

// Delete soft-deletes a webhook.
func (s *WebhookStore) Delete(ctx context.Context, id uuid.UUID) error {
	return s.queries(ctx).SoftDeleteWebhook(ctx, toPgUUID(id))
}

// FailPending ends what's still queued for a webhook.
func (s *WebhookStore) FailPending(ctx context.Context, id uuid.UUID, why string) error {
	return s.queries(ctx).FailPendingWebhookDeliveries(ctx, sqlc.FailPendingWebhookDeliveriesParams{
		WebhookID: toPgUUID(id), Error: optNonEmpty(why),
	})
}

// QueueTest queues a test delivery.
func (s *WebhookStore) QueueTest(ctx context.Context, id uuid.UUID) (service.WebhookDelivery, error) {
	d, err := s.queries(ctx).CreateTestWebhookDelivery(ctx, sqlc.CreateTestWebhookDeliveryParams{
		WebhookID: toPgUUID(id), Event: service.WebhookTestEvent,
	})
	return toWebhookDelivery(&d), err
}

// ListDeliveries returns a webhook's deliveries, newest first.
func (s *WebhookStore) ListDeliveries(ctx context.Context, id uuid.UUID, limit int) ([]service.WebhookDelivery, error) {
	rows, err := s.queries(ctx).ListWebhookDeliveries(ctx, sqlc.ListWebhookDeliveriesParams{
		WebhookID: toPgUUID(id), PageSize: clampInt32(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.WebhookDelivery, len(rows))
	for i := range rows {
		out[i] = toWebhookDelivery(&rows[i])
	}
	return out, nil
}

// GetDelivery returns one delivery, or service.ErrWebhookDeliveryNotFound.
func (s *WebhookStore) GetDelivery(ctx context.Context, webhookID, id uuid.UUID) (service.WebhookDelivery, error) {
	d, err := s.queries(ctx).GetWebhookDelivery(ctx, sqlc.GetWebhookDeliveryParams{WebhookID: toPgUUID(webhookID), ID: toPgUUID(id)})
	if errors.Is(err, pgx.ErrNoRows) {
		return service.WebhookDelivery{}, service.ErrWebhookDeliveryNotFound
	}
	return toWebhookDelivery(&d), err
}

// Retry queues a finished delivery again; false if it's still pending.
func (s *WebhookStore) Retry(ctx context.Context, webhookID, id uuid.UUID) (bool, error) {
	n, err := s.queries(ctx).RetryWebhookDelivery(ctx, sqlc.RetryWebhookDeliveryParams{WebhookID: toPgUUID(webhookID), ID: toPgUUID(id)})
	return n == 1, err
}

func toWebhookDelivery(d *sqlc.WebhookDelivery) service.WebhookDelivery {
	return service.WebhookDelivery{
		ID: uuid.UUID(d.ID.Bytes), Event: d.Event, Test: !d.AuditLogID.Valid, Status: d.Status, Attempts: int(d.Attempts),
		NextAttemptAt: d.NextAttemptAt.Time, LastAttemptAt: optTime(d.LastAttemptAt),
		ResponseStatus: fromOptInt(d.ResponseStatus), ResponseBody: d.ResponseBody.String, Error: d.Error.String,
		DurationMS: fromOptInt(d.DurationMs), CreatedAt: d.CreatedAt.Time,
	}
}

// Claim takes due deliveries for this worker, for as long as the lease.
func (s *WebhookStore) Claim(ctx context.Context, l *service.WebhookClaim) ([]service.ClaimedDelivery, error) {
	var rows []sqlc.ClaimWebhookDeliveriesRow
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockWebhookClaims(ctx); err != nil {
			return err
		}
		var err error
		rows, err = q.ClaimWebhookDeliveries(ctx, sqlc.ClaimWebhookDeliveriesParams{
			BatchSize: clampInt32(l.Batch), PerWebhook: clampInt32(l.PerWebhook), PerWorkspace: clampInt32(l.PerWorkspace),
			LeaseSeconds: l.Lease.Seconds(),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]service.ClaimedDelivery, len(rows))
	for i := range rows {
		r := &rows[i]
		out[i] = service.ClaimedDelivery{
			ID: uuid.UUID(r.ID.Bytes), WebhookID: uuid.UUID(r.WebhookID.Bytes), Test: !r.AuditLogID.Valid,
			Event: r.Event, Attempts: int(r.Attempts), CreatedAt: r.CreatedAt.Time, Live: r.Live,
			WebhookName: r.WebhookName, Format: service.WebhookFormat(r.Format), ConfigEnc: r.ConfigEnc, URLVersion: int(r.UrlVersion),
			WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes), WorkspaceName: r.WorkspaceName,
		}
		if !r.AuditLogID.Valid {
			continue
		}
		e := service.AuditEntry{
			ID: uuid.UUID(r.AuditLogID.Bytes), WorkspaceID: uuid.UUID(r.WorkspaceID.Bytes),
			ActorID: fromOptUUID(r.ActorID), ActorEmail: r.ActorEmail.String, Action: r.Event,
			ResourceType: r.ResourceType.String, ResourceID: fromOptUUID(r.ResourceID), ResourceLabel: r.ResourceLabel.String,
			Metadata: r.Metadata, CreatedAt: r.OccurredAt.Time,
		}
		if r.IpAddress != nil {
			e.IPAddress = r.IpAddress.String()
		}
		out[i].Entry = e
	}
	return out, nil
}

// LockForSettling holds a webhook until the transaction ends, and returns
// whether it's on and its URL's version.
func (s *WebhookStore) LockForSettling(ctx context.Context, webhookID uuid.UUID) (live bool, urlVersion int, err error) {
	r, err := s.queries(ctx).LockWebhookForSettling(ctx, toPgUUID(webhookID))
	return r.Live, int(r.UrlVersion), err
}

// Finish records an attempt; false if another worker has the delivery now.
func (s *WebhookStore) Finish(ctx context.Context, a *service.WebhookAttempt) (bool, error) {
	p := sqlc.FinishWebhookAttemptParams{
		ID: toPgUUID(a.ID), Attempts: clampInt32(a.Attempts), Status: a.Status,
		NextAttemptAt: pgtype.Timestamptz{Time: a.NextAt, Valid: true}, Error: optNonEmpty(a.Result.Error),
		DurationMs: pgtype.Int4{Int32: clampInt32(int(a.Result.Duration.Milliseconds())), Valid: true},
	}
	if a.Result.Status != 0 {
		p.ResponseStatus = pgtype.Int4{Int32: clampInt32(a.Result.Status), Valid: true}
		p.ResponseBody = pgtype.Text{String: a.Result.Body, Valid: true}
	}
	n, err := s.queries(ctx).FinishWebhookAttempt(ctx, p)
	return n == 1, err
}

// ClearFailing records a success.
func (s *WebhookStore) ClearFailing(ctx context.Context, webhookID uuid.UUID) error {
	return s.queries(ctx).ClearWebhookFailing(ctx, toPgUUID(webhookID))
}

// MarkFailing records a failure and returns when they began.
func (s *WebhookStore) MarkFailing(ctx context.Context, webhookID uuid.UUID) (time.Time, error) {
	since, err := s.queries(ctx).MarkWebhookFailing(ctx, toPgUUID(webhookID))
	return since.Time, err
}

// Purge deletes finished deliveries and deleted webhooks from before.
func (s *WebhookStore) Purge(ctx context.Context, before time.Time) (deliveries, webhooks int64, err error) {
	q := s.queries(ctx)
	cutoff := pgtype.Timestamptz{Time: before, Valid: true}
	if deliveries, err = q.PurgeWebhookDeliveries(ctx, cutoff); err != nil {
		return 0, 0, err
	}
	webhooks, err = q.PurgeDeletedWebhooks(ctx, cutoff)
	return deliveries, webhooks, err
}
