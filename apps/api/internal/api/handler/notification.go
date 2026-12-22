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

// NotificationCenter is the notification handler's port;
// *service.NotificationService satisfies it.
type NotificationCenter interface {
	List(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit, offset int) (service.NotificationPage, error)
	MarkRead(ctx context.Context, userID, id uuid.UUID) error
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int, error)
	Preferences(ctx context.Context, userID uuid.UUID) ([]service.NotificationPreference, error)
	SetPreference(ctx context.Context, userID uuid.UUID, kind service.NotificationKind, email bool) error
}

// NotificationHandler serves the caller's notifications and their email
// preferences (Slice 10.1, ADR-073). They span every workspace the caller
// is in, so no X-Workspace-ID is involved.
type NotificationHandler struct {
	center NotificationCenter
}

// NewNotificationHandler returns a NotificationHandler.
func NewNotificationHandler(center NotificationCenter) *NotificationHandler {
	return &NotificationHandler{center: center}
}

func toNotificationResponse(n *service.Notification) dto.NotificationResponse {
	out := dto.NotificationResponse{
		ID: n.ID.String(), Kind: string(n.Kind), Data: &n.Data, CreatedAt: formatTime(n.CreatedAt),
	}
	if n.WorkspaceID != nil {
		out.Workspace = &dto.NotificationWorkspace{ID: n.WorkspaceID.String(), Name: n.WorkspaceName}
	}
	if n.ReadAt != nil {
		at := formatTime(*n.ReadAt)
		out.ReadAt = &at
	}
	return out
}

// List handles GET /api/v1/users/me/notifications?unread=true.
func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := pagination.FromQuery(q)
	page, err := h.center.List(r.Context(), userID, q.Get("unread") == queryTrue, p.PerPage, p.Offset())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list your notifications."))
		return
	}
	out := make([]dto.NotificationResponse, len(page.Notifications))
	for i := range page.Notifications {
		out[i] = toNotificationResponse(&page.Notifications[i])
	}
	response.SuccessWithMeta(w, http.StatusOK, out,
		dto.NotificationMeta{Meta: pagination.NewMeta(p, page.Total), Unread: page.Unread})
}

// MarkRead handles POST /api/v1/users/me/notifications/{id}/read.
func (h *NotificationHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "Notification")
	if !ok {
		return
	}
	if err := h.center.MarkRead(r.Context(), userID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to mark the notification read."))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// MarkAllRead handles POST /api/v1/users/me/notifications/read-all.
func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	n, err := h.center.MarkAllRead(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to mark your notifications read."))
		return
	}
	response.Success(w, http.StatusOK, map[string]int{"read": n})
}

// Preferences handles GET /api/v1/users/me/notification-preferences.
func (h *NotificationHandler) Preferences(w http.ResponseWriter, r *http.Request) {
	if userID, ok := callerID(w, r); ok {
		h.writePreferences(w, r, userID)
	}
}

// SetPreference handles PUT /api/v1/users/me/notification-preferences: one
// kind's email on or off. It answers with every preference.
func (h *NotificationHandler) SetPreference(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var req dto.NotificationPreferenceRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.center.SetPreference(r.Context(), userID, service.NotificationKind(req.Kind), *req.Email); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to save your preferences."))
		return
	}
	h.writePreferences(w, r, userID)
}

func (h *NotificationHandler) writePreferences(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	prefs, err := h.center.Preferences(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read your preferences."))
		return
	}
	out := make([]dto.NotificationPreferenceResponse, len(prefs))
	for i, p := range prefs {
		out[i] = dto.NotificationPreferenceResponse{Kind: string(p.Kind), Email: p.Email, Required: p.Required}
	}
	response.Success(w, http.StatusOK, out)
}
