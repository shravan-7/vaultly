package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// AccessRequestService is the consumer-owned port for the access request
// handler (ADR-014). *service.AccessRequestService satisfies it.
type AccessRequestService interface {
	Create(ctx context.Context, workspaceID, vaultID uuid.UUID, message string) (service.AccessRequest, error)
	List(ctx context.Context, workspaceID uuid.UUID, f service.AccessRequestFilter, mine bool, limit, offset int) (service.AccessRequestPage, error)
	Approve(ctx context.Context, workspaceID, id uuid.UUID, expiresAt *time.Time) (service.AccessRequest, error)
	Reject(ctx context.Context, workspaceID, id uuid.UUID, reason string) (service.AccessRequest, error)
	Withdraw(ctx context.Context, workspaceID, id uuid.UUID) (service.AccessRequest, error)
}

// AccessRequestHandler serves /access-requests (Slice 3.2, ADR-045).
type AccessRequestHandler struct {
	requests AccessRequestService
}

// NewAccessRequestHandler returns an AccessRequestHandler.
func NewAccessRequestHandler(requests AccessRequestService) *AccessRequestHandler {
	return &AccessRequestHandler{requests: requests}
}

func toAccessRequestResponse(r *service.AccessRequest) dto.AccessRequestResponse {
	out := dto.AccessRequestResponse{
		ID: r.ID.String(), VaultID: r.VaultID.String(), VaultName: r.VaultName,
		RequesterID: r.RequesterID.String(), RequesterEmail: r.RequesterEmail, RequesterName: r.RequesterName,
		Message: r.Message, Status: string(r.Status), ReviewerEmail: r.ReviewerEmail,
		ReviewedAt: formatOptTime(r.ReviewedAt), GrantExpiresAt: formatOptTime(r.GrantExpiresAt),
		RejectionReason: r.RejectionReason, CreatedAt: formatTime(r.CreatedAt), UpdatedAt: formatTime(r.UpdatedAt),
	}
	if r.ReviewedBy != nil {
		by := r.ReviewedBy.String()
		out.ReviewedBy = &by
	}
	return out
}

// requestInScope reads the verified workspace and the {id} request.
func requestInScope(w http.ResponseWriter, r *http.Request) (workspaceID, id uuid.UUID, ok bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	if id, ok = pathUUID(w, r, "id", "Access request"); !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return scope.ID, id, true
}

// respondRequest writes one request, or the mapped error.
func respondRequest(w http.ResponseWriter, status int, req *service.AccessRequest, err error, failMsg string) {
	if err != nil {
		response.Error(w, httperr.FromService(err, failMsg))
		return
	}
	response.Success(w, status, toAccessRequestResponse(req))
}

// Create handles POST /access-requests.
func (h *AccessRequestHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.CreateAccessRequestRequest
	if !bindJSON(w, r, &req) {
		return
	}
	vaultID, err := uuid.Parse(req.VaultID)
	if err != nil {
		response.Error(w, apperrors.ValidationError("vaultId must be a UUID.", "vaultId"))
		return
	}
	created, err := h.requests.Create(r.Context(), scope.ID, vaultID, req.Message)
	respondRequest(w, http.StatusCreated, &created, err, "Failed to request access.")
}

// List handles GET /access-requests?status=&decided=&mine=&page=&perPage=.
func (h *AccessRequestHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := pagination.FromQuery(q)
	page, err := h.requests.List(r.Context(), scope.ID,
		service.AccessRequestFilter{Status: service.AccessRequestStatus(q.Get("status")), Decided: q.Get("decided") == queryTrue},
		q.Get("mine") == queryTrue, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list access requests."))
		return
	}
	out := make([]dto.AccessRequestResponse, len(page.Requests))
	for i := range page.Requests {
		out[i] = toAccessRequestResponse(&page.Requests[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Approve handles POST /access-requests/{id}/approve.
func (h *AccessRequestHandler) Approve(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := requestInScope(w, r)
	if !ok {
		return
	}
	var req dto.ApproveAccessRequestRequest
	if !bindJSON(w, r, &req) {
		return
	}
	approved, err := h.requests.Approve(r.Context(), workspaceID, id, req.ExpiresAt)
	respondRequest(w, http.StatusOK, &approved, err, "Failed to approve the request.")
}

// Reject handles POST /access-requests/{id}/reject.
func (h *AccessRequestHandler) Reject(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := requestInScope(w, r)
	if !ok {
		return
	}
	var req dto.RejectAccessRequestRequest
	if !bindJSON(w, r, &req) {
		return
	}
	rejected, err := h.requests.Reject(r.Context(), workspaceID, id, req.Reason)
	respondRequest(w, http.StatusOK, &rejected, err, "Failed to reject the request.")
}

// Withdraw handles POST /access-requests/{id}/withdraw.
func (h *AccessRequestHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := requestInScope(w, r)
	if !ok {
		return
	}
	withdrawn, err := h.requests.Withdraw(r.Context(), workspaceID, id)
	respondRequest(w, http.StatusOK, &withdrawn, err, "Failed to withdraw the request.")
}
