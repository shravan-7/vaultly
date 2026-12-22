package handler

import (
	"context"
	"errors"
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

// DeviceLoginService runs the CLI's browser sign-in.
// *service.DeviceLoginService satisfies it.
type DeviceLoginService interface {
	Start(ctx context.Context, ip, userAgent string) (service.DeviceLoginStart, error)
	Lookup(ctx context.Context, userCode string) (service.DeviceLoginRequest, error)
	Approve(ctx context.Context, userCode string, user *service.User) error
	Deny(ctx context.Context, userCode string) error
	Poll(ctx context.Context, deviceCode string) (service.DeviceLoginApproval, error)
	Issued(ctx context.Context, deviceCode string) error
	IssueFailed(ctx context.Context, deviceCode string) error
}

// CLISessionIssuer issues the session an approved CLI receives.
// *UserHandler satisfies it.
type CLISessionIssuer interface {
	IssueCLISession(r *http.Request, user *service.User) (dto.CLISessionResponse, error)
}

// UserLookup finds the approver when the CLI collects its session.
type UserLookup interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (service.User, error)
}

// DeviceLoginHandler serves /auth/device (Slice 8.2, ADR-066).
type DeviceLoginHandler struct {
	logins   DeviceLoginService
	sessions CLISessionIssuer
	users    UserLookup
	// verifyURL is the web page where the code is typed.
	verifyURL string
}

// NewDeviceLoginHandler wires the handler; webURL is APP_WEB_URL.
func NewDeviceLoginHandler(logins DeviceLoginService, sessions CLISessionIssuer, users UserLookup, webURL string) *DeviceLoginHandler {
	return &DeviceLoginHandler{logins: logins, sessions: sessions, users: users, verifyURL: webURL + "/device"}
}

// Start handles POST /auth/device: a pair of codes for the CLI.
func (h *DeviceLoginHandler) Start(w http.ResponseWriter, r *http.Request) {
	start, err := h.logins.Start(r.Context(), middleware.ClientIPFromContext(r.Context()), r.Header.Get("User-Agent"))
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to start the sign-in."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, dto.DeviceLoginStartResponse{
		DeviceCode:      start.DeviceCode,
		UserCode:        start.UserCode,
		VerificationURI: h.verifyURL,
		ExpiresIn:       int(service.DeviceLoginTTL.Seconds()),
		Interval:        int(start.Interval.Seconds()),
	})
}

// Token handles POST /auth/device/token: the CLI's poll. Once approved,
// it answers with the session, once.
func (h *DeviceLoginHandler) Token(w http.ResponseWriter, r *http.Request) {
	var req dto.DeviceLoginTokenRequest
	if !bindJSON(w, r, &req) {
		return
	}
	approval, err := h.logins.Poll(r.Context(), req.DeviceCode)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to check the sign-in."))
		return
	}
	// The approval is leased to this poll: handed back if issuing fails
	// (the next poll retries), ended once the session exists.
	ctx := context.WithoutCancel(r.Context())
	user, err := h.users.GetUserByID(r.Context(), approval.UserID)
	if errors.Is(err, service.ErrUserNotFound) || (err == nil && !approval.Still(&user)) {
		// Approved, then the account went away or its password changed: start
		// again.
		_ = h.logins.Issued(ctx, req.DeviceCode) //nolint:errcheck // it expires anyway
		response.Error(w, httperr.FromService(service.ErrDeviceLoginExpired, ""))
		return
	}
	if err != nil {
		_ = h.logins.IssueFailed(ctx, req.DeviceCode) //nolint:errcheck // it expires anyway
		response.Error(w, apperrors.Internal(err, "Failed to sign in."))
		return
	}
	session, err := h.sessions.IssueCLISession(r, &user)
	if err != nil {
		_ = h.logins.IssueFailed(ctx, req.DeviceCode) //nolint:errcheck // it expires anyway
		response.Error(w, httperr.FromService(err, "Failed to sign in."))
		return
	}
	// Ended, so no later poll collects a second session. Should this fail,
	// the lease keeps answering "pending" until the request expires.
	_ = h.logins.Issued(ctx, req.DeviceCode) //nolint:errcheck // see above
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, session)
}

// Show handles GET /auth/device/{code}: the pending sign-in, for the
// signed-in person to recognize before approving.
func (h *DeviceLoginHandler) Show(w http.ResponseWriter, r *http.Request) {
	req, err := h.logins.Lookup(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to find the sign-in."))
		return
	}
	response.Success(w, http.StatusOK, dto.DeviceLoginRequestResponse{
		UserCode:  req.UserCode,
		Client:    service.BrowserSummary(req.UserAgent),
		IPAddress: req.IPAddress,
		SameIP:    req.IPAddress != "" && req.IPAddress == middleware.ClientIPFromContext(r.Context()),
		CreatedAt: formatTime(req.CreatedAt),
		ExpiresAt: formatTime(req.ExpiresAt),
	})
}

// Approve handles POST /auth/device/{code}/approve: the CLI signs in as
// the caller. Mounted behind a recent re-verification.
func (h *DeviceLoginHandler) Approve(w http.ResponseWriter, r *http.Request) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.InvalidAuth("Could not get user from context"))
		return
	}
	user, err := h.users.GetUserByID(r.Context(), userID)
	if err == nil {
		err = h.logins.Approve(r.Context(), chi.URLParam(r, "code"), &user)
	}
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to approve the sign-in."))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{messageKey: "Approved. Return to your terminal."})
}

// Deny handles POST /auth/device/{code}/deny.
func (h *DeviceLoginHandler) Deny(w http.ResponseWriter, r *http.Request) {
	if err := h.logins.Deny(r.Context(), chi.URLParam(r, "code")); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to deny the sign-in."))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{messageKey: "Denied."})
}
