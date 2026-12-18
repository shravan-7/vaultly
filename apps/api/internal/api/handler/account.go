package handler

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
)

// emailKey names the new address in the confirmation's response.
const emailKey = "email"

// AccountService is the account handler's port; *service.AccountService
// satisfies it.
type AccountService interface {
	ChangePassword(ctx context.Context, userID uuid.UUID, newPassword string) error
	ChangeName(ctx context.Context, userID uuid.UUID, name string) (service.User, error)
	RequestEmailChange(ctx context.Context, userID uuid.UUID, newEmail string) error
	ConfirmEmailChange(ctx context.Context, plainToken string) (service.User, error)
	DeleteAccount(ctx context.Context, userID uuid.UUID) error
}

// AccountHandler serves account self-service (Slice 7.2, ADR-062): the
// signed-in person's name, password and email, and deleting the account.
// It uses the UserHandler to start the session a password change ends and
// to clear the cookie of a deleted account.
type AccountHandler struct {
	accounts AccountService
	users    *UserHandler
}

// NewAccountHandler returns an AccountHandler.
func NewAccountHandler(accounts AccountService, users *UserHandler) *AccountHandler {
	return &AccountHandler{accounts: accounts, users: users}
}

// UpdateProfile handles PATCH /api/v1/users/me: the display name.
func (h *AccountHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.caller(w, r)
	if !ok {
		return
	}
	var req dto.UpdateProfileRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.accounts.ChangeName(r.Context(), userID, req.FullName)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to update your name."))
		return
	}
	response.Success(w, http.StatusOK, userResponse(&user))
}

// ChangePassword handles POST /api/v1/users/me/password, behind
// re-verification. Every session ends, so this one is replaced: the
// response is a fresh sign-in (a new refresh cookie and access token).
func (h *AccountHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.caller(w, r)
	if !ok {
		return
	}
	var req dto.ChangePasswordRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.accounts.ChangePassword(r.Context(), userID, req.NewPassword); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change your password."))
		return
	}
	user, err := h.users.userService.GetUserByID(r.Context(), userID)
	if err != nil {
		// The password changed and every session ended; this browser signs
		// in again with the new one.
		h.users.refreshCookie.Clear(w)
		response.Error(w, apperrors.Internal(err, "Your password was changed. Sign in again."))
		return
	}
	// The cutoff that ended every session is at this second; a token
	// minted in it would read as revoked (see respondWithSession).
	if sleepErr := sleepToNextSecond(r.Context()); sleepErr != nil {
		return // the client went away
	}
	h.users.issueSession(w, r, &user)
}

// RequestEmailChange handles POST /api/v1/users/me/email, behind
// re-verification: a link goes to the new address, and nothing changes
// until it's followed.
func (h *AccountHandler) RequestEmailChange(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.caller(w, r)
	if !ok {
		return
	}
	var req dto.ChangeEmailRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.accounts.RequestEmailChange(r.Context(), userID, req.Email); err != nil {
		setRetryAfter(w, err)
		response.Error(w, httperr.FromService(err, "Failed to send the confirmation email."))
		return
	}
	response.Success(w, http.StatusAccepted, map[string]any{
		messageKey: "Check the new address for a link to confirm it.",
	})
}

// ConfirmEmailChange handles POST /api/v1/auth/email-change/confirm. It
// needs no session: the link may be opened on another device. The token is
// the proof.
func (h *AccountHandler) ConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
	var req dto.ConfirmEmailChangeRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.accounts.ConfirmEmailChange(r.Context(), req.Token)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to change your email."))
		return
	}
	response.Success(w, http.StatusOK, map[string]any{
		messageKey: "Your email was changed.",
		emailKey:   user.Email,
	})
}

// Delete handles DELETE /api/v1/users/me, behind re-verification. The
// account is tombstoned (ADR-062) and this browser's cookie cleared.
func (h *AccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.caller(w, r)
	if !ok {
		return
	}
	if err := h.accounts.DeleteAccount(r.Context(), userID); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to delete your account."))
		return
	}
	h.users.refreshCookie.Clear(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AccountHandler) caller(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Could not get user from context"))
		return uuid.UUID{}, false
	}
	return userID, true
}
