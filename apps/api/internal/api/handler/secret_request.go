package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SecretRequestService is the consumer-owned port for the secret request
// handler (ADR-014). *service.SecretRequestService satisfies it.
type SecretRequestService interface {
	Create(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, in service.SecretRequestInput) (service.CreatedSecretRequest, error)
	List(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (service.SecretRequestPage, error)
	Withdraw(ctx context.Context, workspaceID, id uuid.UUID) error
	Inspect(ctx context.Context, token string) (service.SecretRequest, error)
	Answer(ctx context.Context, token string, fields service.SecretFields) error
}

// SecretRequestHandler serves secret requests (ADR-092): asking, and the public
// page that answers.
type SecretRequestHandler struct {
	requests SecretRequestService
}

// NewSecretRequestHandler returns a SecretRequestHandler.
func NewSecretRequestHandler(requests SecretRequestService) *SecretRequestHandler {
	return &SecretRequestHandler{requests: requests}
}

// Create handles POST /vaults/{id}/secret-requests.
func (h *SecretRequestHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	vaultID, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateSecretRequestRequest
	if !bindJSON(w, r, &req) {
		return
	}
	made, err := h.requests.Create(r.Context(), scope.ID, vaultID, userID, service.SecretRequestInput{
		Type: service.SecretType(req.Type), Label: req.Label, Message: req.Message, TTL: req.TTL,
	})
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to ask for the secret."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusCreated, dto.CreatedSecretRequestResponse{
		ID: made.Request.ID.String(), Token: made.Token, Path: "/send#" + made.Token,
		ExpiresAt: formatTime(made.Request.ExpiresAt),
	})
}

// List handles GET /secret-requests.
func (h *SecretRequestHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	page, err := h.requests.List(r.Context(), scope.ID, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list what was asked for."))
		return
	}
	out := make([]dto.SecretRequestResponse, len(page.Requests))
	for i := range page.Requests {
		q := &page.Requests[i]
		out[i] = dto.SecretRequestResponse{
			ID: q.ID.String(), VaultID: q.VaultID.String(), VaultName: q.VaultName, Type: string(q.Type),
			Label: q.Label, Message: q.Message, AskedBy: q.AskerName,
			CreatedAt: formatTime(q.CreatedAt), ExpiresAt: formatTime(q.ExpiresAt),
		}
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Withdraw handles DELETE /secret-requests/{id}.
func (h *SecretRequestHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Secret request")
	if !ok {
		return
	}
	if err := h.requests.Withdraw(r.Context(), scope.ID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to withdraw the request."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Request withdrawn."})
}

// Inspect handles the public GET /secret-request.
func (h *SecretRequestHandler) Inspect(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w)
	q, err := h.requests.Inspect(r.Context(), r.Header.Get(HeaderShareToken))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to open the link."))
		return
	}
	response.Success(w, http.StatusOK, dto.PublicSecretRequestResponse{
		Type: string(q.Type), Label: q.Label, Message: q.Message, AskedBy: q.AskerName,
		WorkspaceName: q.WorkspaceName, ExpiresAt: formatTime(q.ExpiresAt),
	})
}

// Answer handles the public POST /secret-request.
func (h *SecretRequestHandler) Answer(w http.ResponseWriter, r *http.Request) {
	publicHeaders(w)
	var req dto.AnswerSecretRequestRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.requests.Answer(r.Context(), r.Header.Get(HeaderShareToken), req.Fields); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to send the secret."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Sent."})
}
