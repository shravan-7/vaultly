package handler

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// SessionLister is the sessions handler's port; *service.SessionListService
// satisfies it.
type SessionLister interface {
	List(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) ([]service.ActiveSession, error)
	SignOut(ctx context.Context, userID, sessionID uuid.UUID) error
	SignOutOthers(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID) (int, error)
	SetNotifyNewSignIn(ctx context.Context, userID uuid.UUID, on bool) (service.User, error)
}

// SessionListHandler serves the caller's active sessions and the
// new-browser email preference (Slice 7.3, ADR-063).
type SessionListHandler struct {
	sessions SessionLister
}

// NewSessionListHandler returns a SessionListHandler.
func NewSessionListHandler(sessions SessionLister) *SessionListHandler {
	return &SessionListHandler{sessions: sessions}
}

// List handles GET /api/v1/users/me/sessions.
func (h *SessionListHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	sessions, err := h.sessions.List(r.Context(), userID, middleware.RefreshTokenIDFromContext(r.Context()))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list your sessions."))
		return
	}
	out := make([]dto.SessionResponse, 0, len(sessions))
	for i := range sessions {
		s := &sessions[i]
		out = append(out, dto.SessionResponse{
			ID: s.ID.String(), Browser: service.BrowserSummary(s.UserAgent), UserAgent: s.UserAgent,
			IPAddress: s.IPAddress, StartedAt: formatTime(s.StartedAt), LastUsedAt: formatTime(s.LastUsedAt),
			Current: s.Current,
		})
	}
	response.Success(w, http.StatusOK, out)
}

// SignOut handles DELETE /api/v1/users/me/sessions/{id}: that session's
// refresh token and access tokens stop working at once.
func (h *SessionListHandler) SignOut(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperrors.NotFound("Session not found."))
		return
	}
	if err := h.sessions.SignOut(r.Context(), userID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to sign that session out."))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SignOutOthers handles POST /api/v1/users/me/sessions/sign-out-others:
// every session but this one ends.
func (h *SessionListHandler) SignOutOthers(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	n, err := h.sessions.SignOutOthers(r.Context(), userID, middleware.RefreshTokenIDFromContext(r.Context()))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to sign the other sessions out."))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{"signedOut": n})
}

// SetPreferences handles PUT /api/v1/users/me/preferences.
func (h *SessionListHandler) SetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var req dto.PreferencesRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.sessions.SetNotifyNewSignIn(r.Context(), userID, *req.NotifyNewSignIn)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to save your preferences."))
		return
	}
	response.Success(w, http.StatusOK, userResponse(&user))
}

// callerID is the signed-in user, or a 401 written.
func callerID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Could not get user from context"))
		return uuid.UUID{}, false
	}
	return userID, true
}
