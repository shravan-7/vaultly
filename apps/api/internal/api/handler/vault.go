package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// VaultService is the consumer-owned port for the vault handler (ADR-014).
type VaultService interface {
	Create(ctx context.Context, workspaceID, userID uuid.UUID, in service.VaultInput) (service.Vault, error)
	List(ctx context.Context, workspaceID uuid.UUID, search string, sort service.VaultSort, limit, offset int) (service.VaultPage, error)
	Pin(ctx context.Context, workspaceID, id uuid.UUID) error
	Unpin(ctx context.Context, workspaceID, id uuid.UUID) error
	Get(ctx context.Context, workspaceID, id uuid.UUID) (service.Vault, error)
	Update(ctx context.Context, workspaceID, id, userID uuid.UUID, patch service.VaultPatch) (service.Vault, error)
	Delete(ctx context.Context, workspaceID, id, userID uuid.UUID) error
	ListDeleted(ctx context.Context, workspaceID uuid.UUID, limit, offset int) (service.VaultPage, error)
	Restore(ctx context.Context, workspaceID, id, userID uuid.UUID) (service.Vault, error)
}

// VaultHandler serves /vaults (Slice 1.3). Every route sits behind
// RequireWorkspace; the workspace comes only from the verified scope.
type VaultHandler struct {
	vaults VaultService
}

// NewVaultHandler returns a VaultHandler.
func NewVaultHandler(vaults VaultService) *VaultHandler {
	return &VaultHandler{vaults: vaults}
}

func toVaultResponse(v *service.Vault) dto.VaultResponse {
	out := dto.VaultResponse{
		ID:              v.ID.String(),
		WorkspaceID:     v.WorkspaceID.String(),
		Name:            v.Name,
		Description:     v.Description,
		Color:           v.Color,
		Access:          string(v.Access),
		AccessExpiresAt: formatOptTime(v.AccessExpiresAt),
		CreatedBy:       v.CreatedBy.String(),
		CreatedAt:       formatTime(v.CreatedAt),
		UpdatedAt:       formatTime(v.UpdatedAt),
	}
	if v.Access != service.VaultAccessNone {
		count := v.SecretCount
		out.SecretCount = &count
	}
	if v.Use != nil {
		out.Pinned, out.PeopleCount, out.ExpiringCount = &v.Pinned, v.Use.People, &v.Use.Expiring
		out.ChangedAt = formatOptTime(v.Use.ChangedAt)
	}
	return out
}

// formatOptTime formats t, or nil.
func formatOptTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

// workspaceScope reads the verified workspace, writing a 500 when the route
// is missing RequireWorkspace (a wiring bug, never a client error).
func workspaceScope(w http.ResponseWriter, r *http.Request) (middleware.WorkspaceScope, bool) {
	scope, err := middleware.WorkspaceScopeFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Workspace scope missing."))
		return middleware.WorkspaceScope{}, false
	}
	return scope, true
}

// List handles GET /vaults?search=&page=&perPage=.
func (h *VaultHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	sort, err := service.ParseVaultSort(r.URL.Query().Get("sort"))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list vaults."))
		return
	}
	page, err := h.vaults.List(r.Context(), scope.ID, r.URL.Query().Get("search"), sort, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list vaults."))
		return
	}
	out := make([]dto.VaultResponse, len(page.Vaults))
	for i := range page.Vaults {
		out[i] = toVaultResponse(&page.Vaults[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Create handles POST /vaults.
func (h *VaultHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateVaultRequest
	if !bindJSON(w, r, &req) {
		return
	}
	v, err := h.vaults.Create(r.Context(), scope.ID, userID, service.VaultInput{
		Name: req.Name, Description: req.Description, Color: req.Color,
	})
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to create vault."))
		return
	}
	response.Success(w, http.StatusCreated, toVaultResponse(&v))
}

// Pin handles PUT /vaults/{id}/pin.
func (h *VaultHandler) Pin(w http.ResponseWriter, r *http.Request) {
	h.changePin(w, r, h.vaults.Pin, "Vault pinned.")
}

// Unpin handles DELETE /vaults/{id}/pin.
func (h *VaultHandler) Unpin(w http.ResponseWriter, r *http.Request) {
	h.changePin(w, r, h.vaults.Unpin, "Vault unpinned.")
}

func (h *VaultHandler) changePin(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, workspaceID, id uuid.UUID) error, message string) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	if err := fn(r.Context(), scope.ID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change your pinned vaults."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: message})
}

// Get handles GET /vaults/{id}.
func (h *VaultHandler) Get(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	v, err := h.vaults.Get(r.Context(), scope.ID, id)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load vault."))
		return
	}
	response.Success(w, http.StatusOK, toVaultResponse(&v))
}

// Update handles PATCH /vaults/{id}.
func (h *VaultHandler) Update(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.UpdateVaultRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if req.Name == nil && req.Description == nil && req.Color == nil {
		response.Error(w, apperrors.ValidationError("Provide at least one of name, description, color.", ""))
		return
	}
	v, err := h.vaults.Update(r.Context(), scope.ID, id, userID, service.VaultPatch{
		Name: req.Name, Description: req.Description, Color: req.Color,
	})
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to update vault."))
		return
	}
	response.Success(w, http.StatusOK, toVaultResponse(&v))
}

// Delete handles DELETE /vaults/{id}: soft delete.
func (h *VaultHandler) Delete(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	if err := h.vaults.Delete(r.Context(), scope.ID, id, userID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to delete vault."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Vault deleted."})
}

// Deleted handles GET /vaults/deleted?page=&perPage=: the vaults in the trash.
func (h *VaultHandler) Deleted(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	page, err := h.vaults.ListDeleted(r.Context(), scope.ID, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list deleted vaults."))
		return
	}
	out := make([]dto.VaultResponse, len(page.Vaults))
	for i := range page.Vaults {
		v := &page.Vaults[i]
		v.Access = service.VaultAccessFull // only those who open every vault see this
		out[i] = toVaultResponse(v)
		out[i].DeletedAt = formatOptTime(v.DeletedAt)
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

// Restore handles POST /vaults/{id}/restore.
func (h *VaultHandler) Restore(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Vault")
	if !ok {
		return
	}
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	v, err := h.vaults.Restore(r.Context(), scope.ID, id, userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to restore vault."))
		return
	}
	response.Success(w, http.StatusOK, toVaultResponse(&v))
}
