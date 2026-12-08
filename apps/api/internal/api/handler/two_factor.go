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
	"github.com/shravan-7/vaultly/pkg/response"
)

// TwoFactorService is the consumer-owned port for the two-factor handler
// (ADR-014). *service.TwoFactorService satisfies it.
type TwoFactorService interface {
	TwoFactorChallenger
	Status(ctx context.Context, userID uuid.UUID) (service.TwoFactorStatus, error)
	SetupTOTP(ctx context.Context, userID uuid.UUID, password string) (service.TOTPSetup, error)
	EnableTOTP(ctx context.Context, userID uuid.UUID, code string) ([]string, error)
	DisableTOTP(ctx context.Context, userID uuid.UUID, password, code string) error
	RegenerateBackupCodes(ctx context.Context, userID uuid.UUID, password, code string) ([]string, error)
	Verify(ctx context.Context, token, code string) (service.User, error)
}

// TwoFactorHandler serves /auth/2fa (Slice 4.2, ADR-049). Sessions it
// issues (after the second step, and after turning two-factor on or off,
// which ends every other session) go through the user handler.
type TwoFactorHandler struct {
	tf    TwoFactorService
	users *UserHandler
}

// NewTwoFactorHandler returns a TwoFactorHandler.
func NewTwoFactorHandler(tf TwoFactorService, users *UserHandler) *TwoFactorHandler {
	return &TwoFactorHandler{tf: tf, users: users}
}

func signedInUser(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := middleware.UserIDFromContext(r.Context())
	if err != nil {
		response.Error(w, apperrors.Unauthorized("Authentication required."))
		return uuid.Nil, false
	}
	return id, true
}

// Verify handles POST /auth/2fa/verify: the second sign-in step.
func (h *TwoFactorHandler) Verify(w http.ResponseWriter, r *http.Request) {
	var req dto.MFAVerifyRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.tf.Verify(r.Context(), req.MFAToken, req.Code)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to verify the code."))
		return
	}
	h.users.issueSession(w, r, &user)
}

// Status handles GET /auth/2fa.
func (h *TwoFactorHandler) Status(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	st, err := h.tf.Status(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read two-factor settings."))
		return
	}
	response.Success(w, http.StatusOK, dto.TwoFactorStatusResponse{TOTPEnabled: st.TOTPEnabled, BackupCodesLeft: st.BackupCodesLeft})
}

// SetupTOTP handles POST /auth/2fa/totp/setup.
func (h *TwoFactorHandler) SetupTOTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.PasswordConfirmRequest
	if !bindJSON(w, r, &req) {
		return
	}
	setup, err := h.tf.SetupTOTP(r.Context(), userID, req.Password)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to start two-factor setup."))
		return
	}
	response.Success(w, http.StatusOK, dto.TOTPSetupResponse{Secret: setup.Secret, URI: setup.URI})
}

// EnableTOTP handles POST /auth/2fa/totp/enable: confirms the setup,
// returns the backup codes (once) and a fresh session for this client.
func (h *TwoFactorHandler) EnableTOTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.TwoFactorCodeRequest
	if !bindJSON(w, r, &req) {
		return
	}
	codes, err := h.tf.EnableTOTP(r.Context(), userID, req.Code)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to turn on two-factor authentication."))
		return
	}
	h.respondWithSession(w, r, userID, codes)
}

// DisableTOTP handles POST /auth/2fa/totp/disable.
func (h *TwoFactorHandler) DisableTOTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.TwoFactorConfirmRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.tf.DisableTOTP(r.Context(), userID, req.Password, req.Code); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to turn off two-factor authentication."))
		return
	}
	h.respondWithSession(w, r, userID, nil)
}

// RegenerateBackupCodes handles POST /auth/2fa/backup-codes.
func (h *TwoFactorHandler) RegenerateBackupCodes(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.TwoFactorConfirmRequest
	if !bindJSON(w, r, &req) {
		return
	}
	codes, err := h.tf.RegenerateBackupCodes(r.Context(), userID, req.Password, req.Code)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to make new backup codes."))
		return
	}
	response.Success(w, http.StatusOK, dto.TwoFactorChangedResponse{BackupCodes: codes})
}

// sleepToNextSecond waits until the next whole second, or ctx ends.
func sleepToNextSecond(ctx context.Context) error {
	t := time.NewTimer(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// respondWithSession answers a change that ended every session: this
// client gets a fresh one, alongside any backup codes.
func (h *TwoFactorHandler) respondWithSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID, codes []string) {
	user, err := h.users.userService.GetUserByID(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to sign you back in."))
		return
	}
	// Ending every session set a cutoff at this second, and access tokens
	// carry second-precision iat: one minted in the same second reads as
	// revoked (fail closed, see AccessTokenService.IsRevoked). Mint in the
	// next second instead, a sub-second wait on a rare action.
	if sleepErr := sleepToNextSecond(r.Context()); sleepErr != nil {
		return // the client went away
	}
	session, err := h.users.newSession(w, r, &user)
	if err != nil {
		response.Error(w, apperrors.Internal(err, "Failed to sign you back in."))
		return
	}
	response.Success(w, http.StatusOK, dto.TwoFactorChangedResponse{BackupCodes: codes, Session: &session})
}
