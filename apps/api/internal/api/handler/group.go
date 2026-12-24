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

// GroupService is the consumer-owned port for the group handler (ADR-014).
// *service.GroupService satisfies it.
type GroupService interface {
	List(ctx context.Context, workspaceID uuid.UUID) ([]service.Group, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (service.GroupDetail, error)
	Create(ctx context.Context, workspaceID uuid.UUID, name string) (service.Group, error)
	Rename(ctx context.Context, workspaceID, id uuid.UUID, name string) error
	Delete(ctx context.Context, workspaceID, id uuid.UUID) error
	AddMember(ctx context.Context, workspaceID, id, userID uuid.UUID) error
	RemoveMember(ctx context.Context, workspaceID, id, userID uuid.UUID) error
	AddVault(ctx context.Context, workspaceID, id, vaultID uuid.UUID) error
	RemoveVault(ctx context.Context, workspaceID, id, vaultID uuid.UUID) error
}

// GroupHandler serves /groups (ADR-090). Owners and admins only.
type GroupHandler struct {
	groups GroupService
}

// NewGroupHandler returns a GroupHandler.
func NewGroupHandler(groups GroupService) *GroupHandler {
	return &GroupHandler{groups: groups}
}

func toGroupResponse(g *service.Group) dto.GroupResponse {
	return dto.GroupResponse{
		ID: g.ID.String(), Name: g.Name, MemberCount: g.Members, VaultCount: g.Vaults, CreatedAt: formatTime(g.CreatedAt),
	}
}

func failGroup(w http.ResponseWriter, err error) {
	response.Error(w, httperr.FromService(err, "Failed to handle the group."))
}

// groupInScope reads the verified workspace and the {id} group.
func groupInScope(w http.ResponseWriter, r *http.Request) (workspaceID, id uuid.UUID, ok bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok = pathUUID(w, r, "id", "Group")
	return scope.ID, id, ok
}

// List handles GET /groups.
func (h *GroupHandler) List(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	groups, err := h.groups.List(r.Context(), scope.ID)
	if err != nil {
		failGroup(w, err)
		return
	}
	out := make([]dto.GroupResponse, len(groups))
	for i := range groups {
		out[i] = toGroupResponse(&groups[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Create handles POST /groups.
func (h *GroupHandler) Create(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.GroupNameRequest
	if !bindJSON(w, r, &req) {
		return
	}
	g, err := h.groups.Create(r.Context(), scope.ID, req.Name)
	if err != nil {
		failGroup(w, err)
		return
	}
	response.Success(w, http.StatusCreated, toGroupResponse(&g))
}

// Get handles GET /groups/{id}: the group, everyone in it and what it opens.
func (h *GroupHandler) Get(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := groupInScope(w, r)
	if !ok {
		return
	}
	g, err := h.groups.Get(r.Context(), workspaceID, id)
	if err != nil {
		failGroup(w, err)
		return
	}
	out := dto.GroupDetailResponse{
		GroupResponse: toGroupResponse(&g.Group),
		Members:       make([]dto.GroupMemberResponse, len(g.People)),
		Vaults:        make([]dto.GroupVaultResponse, len(g.Opens)),
	}
	for i := range g.People {
		m := &g.People[i]
		out.Members[i] = dto.GroupMemberResponse{
			UserID: m.UserID.String(), Email: m.Email, FullName: m.FullName, AvatarURL: m.AvatarURL,
			Role: string(m.Role), AddedAt: formatTime(m.AddedAt),
		}
	}
	for i := range g.Opens {
		v := &g.Opens[i]
		out.Vaults[i] = dto.GroupVaultResponse{ID: v.ID.String(), Name: v.Name, Color: v.Color, AddedAt: formatTime(v.AddedAt)}
	}
	response.Success(w, http.StatusOK, out)
}

// Rename handles PATCH /groups/{id}.
func (h *GroupHandler) Rename(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := groupInScope(w, r)
	if !ok {
		return
	}
	var req dto.GroupNameRequest
	if !bindJSON(w, r, &req) {
		return
	}
	h.done(w, h.groups.Rename(r.Context(), workspaceID, id, req.Name), "Group renamed.")
}

// Delete handles DELETE /groups/{id}: the group and the access it gave.
func (h *GroupHandler) Delete(w http.ResponseWriter, r *http.Request) {
	workspaceID, id, ok := groupInScope(w, r)
	if !ok {
		return
	}
	h.done(w, h.groups.Delete(r.Context(), workspaceID, id), "Group deleted.")
}

// AddMember handles PUT /groups/{id}/members/{userId}.
func (h *GroupHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, "userId", "Member", h.groups.AddMember, "Added to the group.")
}

// RemoveMember handles DELETE /groups/{id}/members/{userId}.
func (h *GroupHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, "userId", "Member", h.groups.RemoveMember, "Removed from the group.")
}

// AddVault handles PUT /groups/{id}/vaults/{vaultId}.
func (h *GroupHandler) AddVault(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, "vaultId", "Vault", h.groups.AddVault, "Vault added to the group.")
}

// RemoveVault handles DELETE /groups/{id}/vaults/{vaultId}.
func (h *GroupHandler) RemoveVault(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, "vaultId", "Vault", h.groups.RemoveVault, "Vault removed from the group.")
}

// change runs one of the four on the group and the thing param names.
func (h *GroupHandler) change(w http.ResponseWriter, r *http.Request, param, what string, fn func(ctx context.Context, workspaceID, id, thing uuid.UUID) error, message string) {
	workspaceID, id, ok := groupInScope(w, r)
	if !ok {
		return
	}
	thing, ok := pathUUID(w, r, param, what)
	if !ok {
		return
	}
	h.done(w, fn(r.Context(), workspaceID, id, thing), message)
}

func (h *GroupHandler) done(w http.ResponseWriter, err error, message string) {
	if err != nil {
		failGroup(w, err)
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: message})
}
