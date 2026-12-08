package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// MemberService is the consumer-owned port for the member handler (ADR-014).
// *service.MemberService satisfies it.
type MemberService interface {
	ChangeRole(ctx context.Context, callerID, workspaceID, targetID uuid.UUID, role service.WorkspaceRole) (service.Member, error)
	Remove(ctx context.Context, callerID, workspaceID, targetID uuid.UUID) error
	Leave(ctx context.Context, userID, workspaceID uuid.UUID) error
	TransferOwnership(ctx context.Context, callerID, workspaceID, targetID uuid.UUID, password string) (service.Workspace, error)
}

// MemberHandler manages the people in a workspace (Slice 2.6): changing a
// role, removing someone, and leaving.
type MemberHandler struct {
	members MemberService
}

// NewMemberHandler returns a MemberHandler.
func NewMemberHandler(members MemberService) *MemberHandler {
	return &MemberHandler{members: members}
}

// memberTarget reads the caller, the {id} workspace and the {uid} member,
// writing the error response when any is missing.
func memberTarget(w http.ResponseWriter, r *http.Request) (userID, workspaceID, targetID uuid.UUID, ok bool) {
	if userID, workspaceID, ok = workspaceAndUser(w, r); !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	if targetID, ok = pathUUID(w, r, "uid", "Member"); !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return userID, workspaceID, targetID, true
}

// ChangeRole handles PATCH /workspaces/{id}/members/{uid}/role.
func (h *MemberHandler) ChangeRole(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, targetID, ok := memberTarget(w, r)
	if !ok {
		return
	}
	var req dto.UpdateMemberRoleRequest
	if !bindJSON(w, r, &req) {
		return
	}
	m, err := h.members.ChangeRole(r.Context(), userID, workspaceID, targetID, service.WorkspaceRole(req.Role))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change the role."))
		return
	}
	response.Success(w, http.StatusOK, dto.MemberRoleChangedResponse{
		MemberResponse:    toMemberResponse(&m),
		TwoFactorRequired: m.Role.ManagesWorkspace() && !m.TwoFactorEnabled,
	})
}

// Remove handles DELETE /workspaces/{id}/members/{uid}.
func (h *MemberHandler) Remove(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, targetID, ok := memberTarget(w, r)
	if !ok {
		return
	}
	if err := h.members.Remove(r.Context(), userID, workspaceID, targetID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to remove the member."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Member removed."})
}

// Leave handles POST /workspaces/{id}/leave.
func (h *MemberHandler) Leave(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	if err := h.members.Leave(r.Context(), userID, workspaceID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to leave the workspace."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "You left the workspace."})
}

// Transfer handles POST /workspaces/{id}/transfer (Slice 2.7).
func (h *MemberHandler) Transfer(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	var req dto.TransferOwnershipRequest
	if !bindJSON(w, r, &req) {
		return
	}
	targetID, err := uuid.Parse(req.UserID)
	if err != nil {
		response.Error(w, apperrors.ValidationError("Choose an admin to transfer the workspace to.", "userId"))
		return
	}
	if req.Password == "" {
		response.Error(w, apperrors.ValidationError("Enter your password.", "password"))
		return
	}
	ws, err := h.members.TransferOwnership(r.Context(), userID, workspaceID, targetID, req.Password)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to transfer ownership."))
		return
	}
	response.Success(w, http.StatusOK, toWorkspaceResponse(&ws))
}
