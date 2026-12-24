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
	"github.com/shravan-7/vaultly/pkg/response"
)

// VaultAccessService is the consumer-owned port for the vault access handler
// (ADR-014). *service.VaultAccessService satisfies it.
type VaultAccessService interface {
	List(ctx context.Context, workspaceID, vaultID uuid.UUID) (service.VaultAccessList, error)
	Grant(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, expiresAt *time.Time) (service.VaultGrantView, error)
	GrantMany(ctx context.Context, workspaceID uuid.UUID, userIDs, vaultIDs []uuid.UUID, expiresAt *time.Time) (service.GrantManyResult, error)
	Revoke(ctx context.Context, workspaceID, vaultID, userID uuid.UUID) error
	Change(ctx context.Context, workspaceID, vaultID, userID uuid.UUID, expiresAt *time.Time) (service.VaultGrantView, error)
	Overview(ctx context.Context, workspaceID uuid.UUID, f *service.GrantFilter, limit, offset int) (service.GrantPage, error)
	Mine(ctx context.Context, workspaceID uuid.UUID) (service.MyAccess, error)
	ExportGrants(ctx context.Context, workspaceID uuid.UUID, f *service.GrantFilter, write func([]service.GrantOverview) error) error
}

// VaultAccessHandler serves /vaults/{id}/access (Slice 3.1, ADR-044): who
// can open a vault, and granting and revoking access. Owners and admins only.
type VaultAccessHandler struct {
	access VaultAccessService
}

// NewVaultAccessHandler returns a VaultAccessHandler.
func NewVaultAccessHandler(access VaultAccessService) *VaultAccessHandler {
	return &VaultAccessHandler{access: access}
}

func toVaultGrantResponse(g *service.VaultGrantView) dto.VaultGrantResponse {
	out := dto.VaultGrantResponse{
		UserID: g.UserID.String(), Email: g.Email, FullName: g.FullName, AvatarURL: g.AvatarURL,
		Role: string(g.Role), ExpiresAt: formatOptTime(g.ExpiresAt),
		GrantedBy: g.GrantedBy.String(), GrantedByEmail: g.GrantedByEmail, GrantedAt: formatTime(g.CreatedAt),
	}
	if g.GroupID != nil {
		out.Group = &dto.GrantGroupResponse{ID: g.GroupID.String(), Name: g.GroupName}
	}
	return out
}

// vaultInScope reads the verified workspace and the {id} vault.
func vaultInScope(w http.ResponseWriter, r *http.Request) (workspaceID, vaultID uuid.UUID, ok bool) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	vaultID, ok = pathUUID(w, r, "id", "Vault")
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return scope.ID, vaultID, true
}

// List handles GET /vaults/{id}/access.
func (h *VaultAccessHandler) List(w http.ResponseWriter, r *http.Request) {
	workspaceID, vaultID, ok := vaultInScope(w, r)
	if !ok {
		return
	}
	list, err := h.access.List(r.Context(), workspaceID, vaultID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list vault access."))
		return
	}
	out := dto.VaultAccessResponse{
		FullAccess: make([]dto.MemberResponse, len(list.FullAccess)),
		Grants:     make([]dto.VaultGrantResponse, len(list.Grants)),
	}
	for i := range list.FullAccess {
		out.FullAccess[i] = toMemberResponse(&list.FullAccess[i])
	}
	for i := range list.Grants {
		out.Grants[i] = toVaultGrantResponse(&list.Grants[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Grant handles POST /vaults/{id}/access.
func (h *VaultAccessHandler) Grant(w http.ResponseWriter, r *http.Request) {
	workspaceID, vaultID, ok := vaultInScope(w, r)
	if !ok {
		return
	}
	var req dto.GrantVaultAccessRequest
	if !bindJSON(w, r, &req) {
		return
	}
	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		response.Error(w, apperrors.ValidationError("userId must be a UUID.", "userId"))
		return
	}
	g, err := h.access.Grant(r.Context(), workspaceID, vaultID, userID, req.ExpiresAt)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to grant vault access."))
		return
	}
	response.Success(w, http.StatusCreated, toVaultGrantResponse(&g))
}

// GrantMany handles POST /vault-access: several people, several vaults.
func (h *VaultAccessHandler) GrantMany(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	var req dto.GrantManyRequest
	if !bindJSON(w, r, &req) {
		return
	}
	done, err := h.access.GrantMany(r.Context(), scope.ID, mustUUIDs(req.UserIDs), mustUUIDs(req.VaultIDs), req.ExpiresAt)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to grant vault access."))
		return
	}
	response.Success(w, http.StatusCreated, dto.GrantManyResponse{Granted: done.Granted, Already: done.Already})
}

// mustUUIDs parses ids the request's validation already checked.
func mustUUIDs(raw []string) []uuid.UUID {
	ids := make([]uuid.UUID, len(raw))
	for i, id := range raw {
		ids[i] = uuid.MustParse(id)
	}
	return ids
}

// Change handles PATCH /vaults/{id}/access/{userId} (Slice 3.3): extend or
// shorten a live grant. expiresAt is required; null makes it permanent.
func (h *VaultAccessHandler) Change(w http.ResponseWriter, r *http.Request) {
	workspaceID, vaultID, ok := vaultInScope(w, r)
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId", "Grant")
	if !ok {
		return
	}
	var req dto.ChangeVaultAccessRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if !req.ExpiresAt.Set {
		response.Error(w, apperrors.ValidationError("expiresAt is required (null for permanent access).", "expiresAt"))
		return
	}
	g, err := h.access.Change(r.Context(), workspaceID, vaultID, userID, req.ExpiresAt.Value)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change vault access."))
		return
	}
	response.Success(w, http.StatusOK, toVaultGrantResponse(&g))
}

// Revoke handles DELETE /vaults/{id}/access/{userId}.
func (h *VaultAccessHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	workspaceID, vaultID, ok := vaultInScope(w, r)
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId", "Grant")
	if !ok {
		return
	}
	if err := h.access.Revoke(r.Context(), workspaceID, vaultID, userID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to revoke vault access."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Access revoked."})
}
