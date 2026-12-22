package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// WebhookManager is the webhook handler's port; *service.WebhookService
// satisfies it.
type WebhookManager interface {
	List(ctx context.Context, workspaceID uuid.UUID) ([]service.Webhook, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (service.WebhookDetail, error)
	Create(ctx context.Context, workspaceID uuid.UUID, in *service.NewWebhook) (service.CreatedWebhook, error)
	Update(ctx context.Context, workspaceID, id uuid.UUID, in *service.WebhookUpdate) (service.Webhook, error)
	Delete(ctx context.Context, workspaceID, id uuid.UUID) error
	RotateSecret(ctx context.Context, workspaceID, id uuid.UUID) (string, error)
	Test(ctx context.Context, workspaceID, id uuid.UUID) (service.WebhookDelivery, error)
	Redeliver(ctx context.Context, workspaceID, id, deliveryID uuid.UUID) (service.WebhookDelivery, error)
}

// WebhookHandler serves /webhooks (Slice 10.2, ADR-074).
type WebhookHandler struct {
	webhooks WebhookManager
}

// NewWebhookHandler returns a WebhookHandler.
func NewWebhookHandler(webhooks WebhookManager) *WebhookHandler {
	return &WebhookHandler{webhooks: webhooks}
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toWebhookResponse(w *service.Webhook) dto.WebhookResponse {
	return dto.WebhookResponse{
		ID: w.ID.String(), Name: w.Name, Format: string(w.Format), Host: w.Host, Events: w.Events, Enabled: w.Enabled,
		DisabledReason: optString(w.DisabledReason), FailingSince: formatOptTime(w.FailingSince),
		LastStatus: optString(w.LastStatus), LastDeliveryAt: formatOptTime(w.LastAt),
		CreatedByName: w.CreatedByName, CreatedAt: formatTime(w.CreatedAt),
	}
}

func toWebhookDeliveryResponse(d *service.WebhookDelivery) dto.WebhookDeliveryResponse {
	out := dto.WebhookDeliveryResponse{
		ID: d.ID.String(), Event: d.Event, Status: d.Status, Attempts: d.Attempts,
		LastAttemptAt: formatOptTime(d.LastAttemptAt), ResponseStatus: d.ResponseStatus, ResponseBody: d.ResponseBody,
		Error: d.Error, DurationMS: d.DurationMS, CreatedAt: formatTime(d.CreatedAt),
	}
	if d.Status == service.WebhookPending {
		out.NextAttemptAt = formatOptTime(&d.NextAttemptAt)
	}
	return out
}

func (h *WebhookHandler) fail(w http.ResponseWriter, err error, msg string) {
	response.Error(w, httperr.FromService(err, msg))
}

// webhookInScope reads the workspace and the {id} path parameter.
func webhookInScope(w http.ResponseWriter, r *http.Request) (workspaceID, id uuid.UUID, ok bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok = pathUUID(w, r, "id", "Webhook")
	return scope.ID, id, ok
}

// List handles GET /webhooks: the webhooks, and the events there are to
// choose from.
func (h *WebhookHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	webhooks, err := h.webhooks.List(r.Context(), scope.ID)
	if err != nil {
		h.fail(w, err, "Failed to list webhooks.")
		return
	}
	out := make([]dto.WebhookResponse, len(webhooks))
	for i := range webhooks {
		out[i] = toWebhookResponse(&webhooks[i])
	}
	response.Success(w, http.StatusOK, map[string]any{"webhooks": out, "events": service.AuditActions})
}

// Get handles GET /webhooks/{id}: the webhook and its latest deliveries.
func (h *WebhookHandler) Get(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	d, err := h.webhooks.Get(r.Context(), workspaceID, id)
	if err != nil {
		h.fail(w, err, "Failed to load the webhook.")
		return
	}
	deliveries := make([]dto.WebhookDeliveryResponse, len(d.Deliveries))
	for i := range d.Deliveries {
		deliveries[i] = toWebhookDeliveryResponse(&d.Deliveries[i])
	}
	response.Success(w, http.StatusOK, dto.WebhookDetailResponse{WebhookResponse: toWebhookResponse(&d.Webhook), Deliveries: deliveries})
}

// Create handles POST /webhooks.
func (h *WebhookHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.CreateWebhookRequest
	if !bindJSON(w, r, &req) {
		return
	}
	created, err := h.webhooks.Create(r.Context(), scope.ID, &service.NewWebhook{
		Name: req.Name, URL: req.URL, Format: service.WebhookFormat(req.Format), Events: req.Events,
	})
	if err != nil {
		h.fail(w, err, "Failed to create the webhook.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusCreated, dto.CreatedWebhookResponse{
		WebhookResponse: toWebhookResponse(&created.Webhook), Secret: optString(created.Secret),
	})
}

// Update handles PATCH /webhooks/{id}.
func (h *WebhookHandler) Update(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	var req dto.UpdateWebhookRequest
	if !bindJSON(w, r, &req) {
		return
	}
	updated, err := h.webhooks.Update(r.Context(), workspaceID, id, &service.WebhookUpdate{
		Name: req.Name, URL: req.URL, Events: req.Events, Enabled: req.Enabled,
	})
	if err != nil {
		h.fail(w, err, "Failed to update the webhook.")
		return
	}
	response.Success(w, http.StatusOK, toWebhookResponse(&updated))
}

// Delete handles DELETE /webhooks/{id}.
func (h *WebhookHandler) Delete(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	if err := h.webhooks.Delete(r.Context(), workspaceID, id); err != nil {
		h.fail(w, err, "Failed to delete the webhook.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RotateSecret handles POST /webhooks/{id}/rotate-secret.
func (h *WebhookHandler) RotateSecret(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	secret, err := h.webhooks.RotateSecret(r.Context(), workspaceID, id)
	if err != nil {
		h.fail(w, err, "Failed to replace the signing secret.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, dto.WebhookSecretResponse{Secret: secret})
}

// Test handles POST /webhooks/{id}/test: queue a test delivery.
func (h *WebhookHandler) Test(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	d, err := h.webhooks.Test(r.Context(), workspaceID, id)
	if err != nil {
		h.fail(w, err, "Failed to queue the test.")
		return
	}
	response.Success(w, http.StatusAccepted, toWebhookDeliveryResponse(&d))
}

// Redeliver handles POST /webhooks/{id}/deliveries/{deliveryId}/redeliver.
func (h *WebhookHandler) Redeliver(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := webhookInScope(w, r)
	if !ok {
		return
	}
	deliveryID, ok := pathUUID(w, r, "deliveryId", "Delivery")
	if !ok {
		return
	}
	d, err := h.webhooks.Redeliver(r.Context(), workspaceID, id, deliveryID)
	if err != nil {
		h.fail(w, err, "Failed to queue the delivery.")
		return
	}
	response.Success(w, http.StatusAccepted, toWebhookDeliveryResponse(&d))
}
