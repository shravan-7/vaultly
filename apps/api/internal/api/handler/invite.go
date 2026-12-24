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

// InviteService is the consumer-owned port for the invite handler (ADR-014).
// *service.InviteService satisfies it.
type InviteService interface {
	Create(ctx context.Context, inviterID, workspaceID uuid.UUID, email string, role service.WorkspaceRole, access *service.InviteAccess) (service.Invite, error)
	List(ctx context.Context, userID, workspaceID uuid.UUID) ([]service.Invite, error)
	Resend(ctx context.Context, userID, workspaceID, inviteID uuid.UUID) (service.Invite, error)
	Cancel(ctx context.Context, userID, workspaceID, inviteID uuid.UUID) error
	Inspect(ctx context.Context, userID uuid.UUID, token string) (service.InviteView, error)
	Accept(ctx context.Context, userID uuid.UUID, token string) (service.Membership, error)
	InspectByID(ctx context.Context, userID, inviteID uuid.UUID) (service.InviteView, error)
	AcceptByID(ctx context.Context, userID, inviteID uuid.UUID) (service.Membership, error)
}

// InviteHandler serves workspace invitations (Slice 2.5, ADR-043): the
// /workspaces/{id}/invites routes for those who manage members, and
// /invites/inspect and /invites/accept for the invitee. Tokens travel only
// in request bodies.
type InviteHandler struct {
	invites InviteService
	now     func() time.Time
}

// NewInviteHandler returns an InviteHandler.
func NewInviteHandler(invites InviteService) *InviteHandler {
	return &InviteHandler{invites: invites, now: time.Now}
}

func (h *InviteHandler) toResponse(inv *service.Invite) dto.InviteResponse {
	name := inv.InviterName
	if name == "" {
		name = inv.InviterEmail
	}
	vaults := make([]dto.InviteVaultResponse, len(inv.Vaults))
	for i := range inv.Vaults {
		v := &inv.Vaults[i]
		vaults[i] = dto.InviteVaultResponse{ID: v.ID.String(), Name: v.Name}
	}
	return dto.InviteResponse{
		ID: inv.ID.String(), Email: inv.Email, Role: string(inv.Role), InvitedBy: inv.InvitedBy.String(),
		InviterName: name, ExpiresAt: formatTime(inv.ExpiresAt), Expired: !h.now().Before(inv.ExpiresAt),
		CreatedAt: formatTime(inv.CreatedAt), Vaults: vaults, AccessDays: inv.AccessDays,
	}
}

// workspaceAndUser reads the caller and the {id} workspace, writing the
// error response when either is missing.
func workspaceAndUser(w http.ResponseWriter, r *http.Request) (userID, workspaceID uuid.UUID, ok bool) {
	if userID, ok = currentUser(w, r); !ok {
		return uuid.Nil, uuid.Nil, false
	}
	if workspaceID, ok = pathUUID(w, r, "id", "Workspace"); !ok {
		return uuid.Nil, uuid.Nil, false
	}
	return userID, workspaceID, true
}

// Create handles POST /workspaces/{id}/invites.
func (h *InviteHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	var req dto.CreateInviteRequest
	if !bindJSON(w, r, &req) {
		return
	}
	access := service.InviteAccess{Days: req.AccessDays}
	for _, raw := range req.VaultIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(w, apperrors.ValidationError("vaultIds must be vault ids.", "vaultIds"))
			return
		}
		access.VaultIDs = append(access.VaultIDs, id)
	}
	inv, err := h.invites.Create(r.Context(), userID, workspaceID, req.Email, service.WorkspaceRole(req.Role), &access)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to send the invite."))
		return
	}
	response.Success(w, http.StatusCreated, h.toResponse(&inv))
}

// List handles GET /workspaces/{id}/invites: the open invites.
func (h *InviteHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	invites, err := h.invites.List(r.Context(), userID, workspaceID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list invites."))
		return
	}
	out := make([]dto.InviteResponse, len(invites))
	for i := range invites {
		out[i] = h.toResponse(&invites[i])
	}
	response.Success(w, http.StatusOK, out)
}

// Resend handles POST /workspaces/{id}/invites/{inviteId}/resend.
func (h *InviteHandler) Resend(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	inviteID, ok := pathUUID(w, r, "inviteId", "Invite")
	if !ok {
		return
	}
	inv, err := h.invites.Resend(r.Context(), userID, workspaceID, inviteID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to resend the invite."))
		return
	}
	response.Success(w, http.StatusOK, h.toResponse(&inv))
}

// Cancel handles DELETE /workspaces/{id}/invites/{inviteId}.
func (h *InviteHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	userID, workspaceID, ok := workspaceAndUser(w, r)
	if !ok {
		return
	}
	inviteID, ok := pathUUID(w, r, "inviteId", "Invite")
	if !ok {
		return
	}
	if err := h.invites.Cancel(r.Context(), userID, workspaceID, inviteID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to cancel the invite."))
		return
	}
	response.Success(w, http.StatusOK, map[string]string{messageKey: "Invite canceled."})
}

// byTokenOrID runs byToken with the request's token, or byID with its invite
// id when there's no token.
func byTokenOrID[T any](ctx context.Context, userID uuid.UUID, req *dto.InviteTokenRequest,
	byToken func(context.Context, uuid.UUID, string) (T, error), byID func(ctx context.Context, userID, inviteID uuid.UUID) (T, error),
) (T, error) {
	if req.Token != "" {
		return byToken(ctx, userID, req.Token)
	}
	id, err := uuid.Parse(req.InviteID)
	if err != nil {
		var none T
		return none, service.ErrInviteNotFound
	}
	return byID(ctx, userID, id)
}

// Inspect handles POST /invites/inspect: what the invite offers the
// signed-in user.
func (h *InviteHandler) Inspect(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.InviteTokenRequest
	if !bindJSON(w, r, &req) {
		return
	}
	v, err := byTokenOrID(r.Context(), userID, &req, h.invites.Inspect, h.invites.InspectByID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to open the invite."))
		return
	}
	response.Success(w, http.StatusOK, dto.InviteViewResponse{
		WorkspaceID: v.WorkspaceID.String(), WorkspaceName: v.WorkspaceName, InviterName: v.InviterName,
		Role: string(v.Role), ExpiresAt: formatTime(v.ExpiresAt), MaskedEmail: v.MaskedEmail, ForYou: v.ForYou,
	})
}

// Accept handles POST /invites/accept.
func (h *InviteHandler) Accept(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	var req dto.InviteTokenRequest
	if !bindJSON(w, r, &req) {
		return
	}
	m, err := byTokenOrID(r.Context(), userID, &req, h.invites.Accept, h.invites.AcceptByID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to accept the invite."))
		return
	}
	response.Success(w, http.StatusOK, dto.AcceptInviteResponse{WorkspaceID: m.WorkspaceID.String(), Role: string(m.Role)})
}
