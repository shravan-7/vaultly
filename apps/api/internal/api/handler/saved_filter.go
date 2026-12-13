package handler

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SavedFilterService is the consumer-owned port for saved filters (Slice 5.5).
type SavedFilterService interface {
	List(ctx context.Context, workspaceID uuid.UUID, vaultID *uuid.UUID) ([]service.SavedFilter, error)
	Create(ctx context.Context, workspaceID uuid.UUID, vaultID *uuid.UUID, name string, filters json.RawMessage) (service.SavedFilter, error)
	Update(ctx context.Context, workspaceID, id uuid.UUID, name *string, filters json.RawMessage) (service.SavedFilter, error)
	Delete(ctx context.Context, workspaceID, id uuid.UUID) error
}

// SavedFilterHandler serves /saved-filters, behind RequireWorkspace. Every
// call is for the caller's own filters.
type SavedFilterHandler struct {
	filters SavedFilterService
}

// NewSavedFilterHandler returns a SavedFilterHandler.
func NewSavedFilterHandler(filters SavedFilterService) *SavedFilterHandler {
	return &SavedFilterHandler{filters: filters}
}

func toSavedFilterResponse(f *service.SavedFilter) dto.SavedFilterResponse {
	out := dto.SavedFilterResponse{
		ID: f.ID.String(), Name: f.Name, Filters: f.Filters,
		CreatedAt: formatTime(f.CreatedAt), UpdatedAt: formatTime(f.UpdatedAt),
	}
	if f.VaultID != nil {
		id := f.VaultID.String()
		out.VaultID = &id
	}
	return out
}

func (h *SavedFilterHandler) fail(w http.ResponseWriter, err error) {
	response.Error(w, httperr.FromService(err, "Failed to handle saved filter."))
}

// vaultParam reads an optional vault id; ok is false after answering 400.
func vaultParam(w http.ResponseWriter, raw *string) (*uuid.UUID, bool) {
	if raw == nil || *raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(*raw)
	if err != nil {
		response.Error(w, apperrors.ValidationError("vaultId must be a vault id.", "vaultId"))
		return nil, false
	}
	return &id, true
}

// List handles GET /saved-filters?vaultId=: a vault's filters, or without
// vaultId those of workspace search.
func (h *SavedFilterHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	raw := r.URL.Query().Get("vaultId")
	vaultID, ok := vaultParam(w, &raw)
	if !ok {
		return
	}
	rows, err := h.filters.List(r.Context(), scope.ID, vaultID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]dto.SavedFilterResponse, len(rows))
	for i := range rows {
		out[i] = toSavedFilterResponse(&rows[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Create handles POST /saved-filters.
func (h *SavedFilterHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.CreateSavedFilterRequest
	if !bindJSON(w, r, &req) {
		return
	}
	vaultID, ok := vaultParam(w, req.VaultID)
	if !ok {
		return
	}
	f, err := h.filters.Create(r.Context(), scope.ID, vaultID, req.Name, req.Filters)
	if err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusCreated, toSavedFilterResponse(&f))
}

// Update handles PATCH /saved-filters/{id}: rename and/or replace the filters.
func (h *SavedFilterHandler) Update(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Saved filter")
	if !ok {
		return
	}
	var req dto.UpdateSavedFilterRequest
	if !bindJSON(w, r, &req) {
		return
	}
	f, err := h.filters.Update(r.Context(), scope.ID, id, req.Name, req.Filters)
	if err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusOK, toSavedFilterResponse(&f))
}

// Delete handles DELETE /saved-filters/{id}.
func (h *SavedFilterHandler) Delete(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Saved filter")
	if !ok {
		return
	}
	if err := h.filters.Delete(r.Context(), scope.ID, id); err != nil {
		h.fail(w, err)
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Saved filter deleted."})
}
