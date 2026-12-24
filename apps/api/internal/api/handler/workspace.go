package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/pagination"
	"github.com/shravan-7/vaultly/pkg/response"
)

// WorkspaceService is the consumer-owned port for the workspace handler
// (ADR-014). *service.WorkspaceService satisfies it.
type WorkspaceService interface {
	Create(ctx context.Context, ownerID uuid.UUID, name, slug string) (service.Workspace, error)
	List(ctx context.Context, userID uuid.UUID) ([]service.Workspace, error)
	Get(ctx context.Context, userID, workspaceID uuid.UUID) (service.Workspace, error)
	Rename(ctx context.Context, userID, workspaceID uuid.UUID, name string) (service.Workspace, error)
	Delete(ctx context.Context, userID, workspaceID uuid.UUID) error
	ListDeleted(ctx context.Context, userID uuid.UUID, since time.Time) ([]service.Workspace, error)
	Restore(ctx context.Context, userID, workspaceID uuid.UUID, since time.Time) (service.Workspace, error)
	GetIPAllowlist(ctx context.Context, userID, workspaceID uuid.UUID) (service.IPAllowlist, error)
	SetIPAllowlist(ctx context.Context, userID, workspaceID uuid.UUID, people, serviceAccounts []string) (service.IPAllowlist, error)
	ListMembers(ctx context.Context, userID, workspaceID uuid.UUID, role service.WorkspaceRole, limit, offset int) (service.MemberPage, error)
}

// WorkspaceHandler serves /workspaces (Slice 1.2). These routes take the
// workspace from the path, not X-Workspace-ID: they manage workspaces rather
// than act inside one.
type WorkspaceHandler struct {
	workspaces WorkspaceService
	// trashRetention is how long a deleted workspace can be restored.
	trashRetention time.Duration
}

// NewWorkspaceHandler returns a WorkspaceHandler.
func NewWorkspaceHandler(workspaces WorkspaceService, trashRetention time.Duration) *WorkspaceHandler {
	return &WorkspaceHandler{workspaces: workspaces, trashRetention: trashRetention}
}

func toWorkspaceResponse(ws *service.Workspace) dto.WorkspaceResponse {
	return dto.WorkspaceResponse{
		ID:          ws.ID.String(),
		Name:        ws.Name,
		Slug:        ws.Slug,
		Type:        ws.Type,
		Role:        string(ws.Role),
		OwnerID:     ws.OwnerID.String(),
		LogoURL:     ws.LogoURL,
		VaultCount:  ws.VaultCount,
		SecretCount: ws.SecretCount,
		CreatedAt:   formatTime(ws.CreatedAt),
		UpdatedAt:   formatTime(ws.UpdatedAt),
		IPAllowed:   !ws.IPBlocked,
		DeletedAt:   formatOptTime(ws.DeletedAt),
	}
}

// currentUser reads the authenticated user, writing a 401 when absent.
func currentUser(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Authentication required"))
		return uuid.Nil, false
	}
	return userID, true
}

// pathUUID parses a UUID path parameter, writing a 404 when it isn't one: a
// malformed id names no resource.
func pathUUID(w http.ResponseWriter, r *http.Request, name, what string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		response.Error(w, apperrors.NotFound(what+" not found."))
		return uuid.Nil, false
	}
	return id, true
}

// List handles GET /workspaces: every workspace the caller is a live member
// of, with their role there (ADR-041).
func (h *WorkspaceHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	list, err := h.workspaces.List(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list workspaces."))
		return
	}
	out := make([]dto.WorkspaceResponse, len(list))
	for i := range list {
		out[i] = toWorkspaceResponse(&list[i])
		out[i].MemberCount = &list[i].MemberCount
	}
	response.Success(w, http.StatusOK, out)
}

// Create handles POST /workspaces.
func (h *WorkspaceHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateWorkspaceRequest
	if !bindJSON(w, r, &req) {
		return
	}
	ws, err := h.workspaces.Create(r.Context(), userID, req.Name, req.Slug)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to create workspace."))
		return
	}
	response.Success(w, http.StatusCreated, toWorkspaceResponse(&ws))
}

// Get handles GET /workspaces/{id}.
func (h *WorkspaceHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	ws, err := h.workspaces.Get(r.Context(), userID, id)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load workspace."))
		return
	}
	response.Success(w, http.StatusOK, toWorkspaceResponse(&ws))
}

// Update handles PATCH /workspaces/{id}: rename.
func (h *WorkspaceHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	var req dto.UpdateWorkspaceRequest
	if !bindJSON(w, r, &req) {
		return
	}
	ws, err := h.workspaces.Rename(r.Context(), userID, id, req.Name)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to update workspace."))
		return
	}
	response.Success(w, http.StatusOK, toWorkspaceResponse(&ws))
}

// IPAllowlist handles GET /workspaces/{id}/ip-allowlist (Slice 12.3).
func (h *WorkspaceHandler) IPAllowlist(w http.ResponseWriter, r *http.Request) {
	h.ipAllowlist(w, r, func(ctx context.Context, userID, id uuid.UUID) (service.IPAllowlist, error) {
		return h.workspaces.GetIPAllowlist(ctx, userID, id)
	})
}

// SetIPAllowlist handles PUT /workspaces/{id}/ip-allowlist: replace both
// lists.
func (h *WorkspaceHandler) SetIPAllowlist(w http.ResponseWriter, r *http.Request) {
	var req dto.IPAllowlistRequest
	if !bindJSON(w, r, &req) {
		return
	}
	h.ipAllowlist(w, r, func(ctx context.Context, userID, id uuid.UUID) (service.IPAllowlist, error) {
		return h.workspaces.SetIPAllowlist(ctx, userID, id, *req.People, *req.ServiceAccounts)
	})
}

func (h *WorkspaceHandler) ipAllowlist(w http.ResponseWriter, r *http.Request, do func(ctx context.Context, userID, id uuid.UUID) (service.IPAllowlist, error)) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	l, err := do(r.Context(), userID, id)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load or change the IP allowlist."))
		return
	}
	response.Success(w, http.StatusOK, dto.IPAllowlistResponse{
		People: service.IPRangeStrings(l.People), ServiceAccounts: service.IPRangeStrings(l.ServiceAccounts),
		YourIP: middleware.ClientIPFromContext(r.Context()),
	})
}

// Delete handles DELETE /workspaces/{id}: soft delete.
func (h *WorkspaceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	if err := h.workspaces.Delete(r.Context(), userID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to delete workspace."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Workspace deleted."})
}

// Members handles GET /workspaces/{id}/members?page=&perPage=&role=: the
// workspace's live members, for any member of it (Slice 2.3).
func (h *WorkspaceHandler) Members(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	p := pagination.FromQuery(r.URL.Query())
	role := service.WorkspaceRole(r.URL.Query().Get("role"))
	page, err := h.workspaces.ListMembers(r.Context(), userID, id, role, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list members."))
		return
	}
	out := make([]dto.MemberResponse, len(page.Members))
	for i := range page.Members {
		out[i] = toMemberResponse(&page.Members[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out, pagination.NewMeta(p, page.Total))
}

func toMemberResponse(m *service.Member) dto.MemberResponse {
	out := dto.MemberResponse{
		UserID:    m.UserID.String(),
		Email:     m.Email,
		FullName:  m.FullName,
		AvatarURL: m.AvatarURL,
		Role:      string(m.Role),
		JoinedAt:  formatTime(m.JoinedAt),

		TwoFactorEnabled: m.TwoFactorEnabled,
		LastActiveAt:     formatOptTime(m.LastActiveAt),
	}
	if m.Groups != nil {
		out.Groups = &m.Groups
	}
	return out
}

// Deleted handles GET /workspaces/deleted: the caller's own deleted
// workspaces that can still be restored.
func (h *WorkspaceHandler) Deleted(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	list, err := h.workspaces.ListDeleted(r.Context(), userID, time.Now().Add(-h.trashRetention))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list deleted workspaces."))
		return
	}
	out := make([]dto.WorkspaceResponse, len(list))
	for i := range list {
		list[i].Role = service.RoleOwner
		out[i] = toWorkspaceResponse(&list[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Restore handles POST /workspaces/{id}/restore.
func (h *WorkspaceHandler) Restore(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Workspace")
	if !ok {
		return
	}
	ws, err := h.workspaces.Restore(r.Context(), userID, id, time.Now().Add(-h.trashRetention))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to restore workspace."))
		return
	}
	response.Success(w, http.StatusOK, toWorkspaceResponse(&ws))
}
