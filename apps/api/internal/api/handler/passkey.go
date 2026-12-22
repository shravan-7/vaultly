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

// PasskeyService is the consumer-owned port for the passkey handler.
// *service.PasskeyService satisfies it.
type PasskeyService interface {
	Available() bool
	List(ctx context.Context, userID uuid.UUID) ([]service.Passkey, error)
	BeginRegistration(ctx context.Context, userID uuid.UUID) (service.PasskeyPrompt, error)
	FinishRegistration(ctx context.Context, userID uuid.UUID, token, name string, credential []byte) ([]string, error)
	Rename(ctx context.Context, userID, id uuid.UUID, name string) error
	Remove(ctx context.Context, userID, id uuid.UUID) error
	BeginSignIn(ctx context.Context) (service.PasskeyPrompt, error)
	FinishSignIn(ctx context.Context, token string, credential []byte) (service.User, error)
	BeginSecondStep(ctx context.Context, mfaToken string) (service.PasskeyPrompt, error)
	FinishSecondStep(ctx context.Context, mfaToken, token string, credential []byte) (service.User, error)
	BeginConfirm(ctx context.Context, userID uuid.UUID) (service.PasskeyPrompt, error)
	FinishConfirm(ctx context.Context, userID uuid.UUID, token string, credential []byte) (string, error)
}

// PasskeyHandler serves /auth/passkeys and /auth/2fa/passkey (Slice 12.2,
// ADR-082). Sessions come from the two-factor and user handlers.
type PasskeyHandler struct {
	svc PasskeyService
	tf  *TwoFactorHandler
}

// NewPasskeyHandler returns a PasskeyHandler.
func NewPasskeyHandler(svc PasskeyService, tf *TwoFactorHandler) *PasskeyHandler {
	return &PasskeyHandler{svc: svc, tf: tf}
}

const passkeyFailed = "Failed to check the passkey."

func respondPrompt(w http.ResponseWriter, p service.PasskeyPrompt, err error) {
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to ask for a passkey."))
		return
	}
	response.Success(w, http.StatusOK, dto.PasskeyPromptResponse{Token: p.Token, Options: p.Options})
}

// List handles GET /auth/passkeys.
func (h *PasskeyHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	keys, err := h.svc.List(r.Context(), userID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to list the passkeys."))
		return
	}
	out := dto.PasskeyListResponse{Available: h.svc.Available(), Passkeys: make([]dto.PasskeyResponse, len(keys))}
	for i := range keys {
		k := &keys[i]
		out.Passkeys[i] = dto.PasskeyResponse{
			ID: k.ID.String(), Name: k.Name, Synced: k.BackedUp, NeedsPassword: k.NeedsPassword, CreatedAt: formatTime(k.CreatedAt), LastUsedAt: optFormat(k.LastUsedAt),
		}
	}
	response.Success(w, http.StatusOK, out)
}

// BeginRegistration handles POST /auth/passkeys/register/begin.
func (h *PasskeyHandler) BeginRegistration(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	p, err := h.svc.BeginRegistration(r.Context(), userID)
	respondPrompt(w, p, err)
}

// FinishRegistration handles POST /auth/passkeys/register/finish: the first
// second factor brings backup codes, and this client gets a fresh session.
func (h *PasskeyHandler) FinishRegistration(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.PasskeyRegisterRequest
	if !bindJSON(w, r, &req) {
		return
	}
	codes, err := h.svc.FinishRegistration(r.Context(), userID, req.Token, req.Name, req.Credential)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to add the passkey."))
		return
	}
	h.tf.respondWithSession(w, r, userID, codes)
}

// Rename handles PATCH /auth/passkeys/{id}.
func (h *PasskeyHandler) Rename(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "passkey")
	if !ok {
		return
	}
	var req dto.PasskeyRenameRequest
	if !bindJSON(w, r, &req) {
		return
	}
	if err := h.svc.Rename(r.Context(), userID, id, req.Name); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to rename the passkey."))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Remove handles DELETE /auth/passkeys/{id}.
func (h *PasskeyHandler) Remove(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id", "passkey")
	if !ok {
		return
	}
	if err := h.svc.Remove(r.Context(), userID, id); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to remove the passkey."))
		return
	}
	h.tf.respondWithSession(w, r, userID, nil)
}

// BeginSignIn handles POST /auth/passkeys/signin/begin.
func (h *PasskeyHandler) BeginSignIn(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.BeginSignIn(r.Context())
	respondPrompt(w, p, err)
}

// FinishSignIn handles POST /auth/passkeys/signin/finish: a whole sign-in.
func (h *PasskeyHandler) FinishSignIn(w http.ResponseWriter, r *http.Request) {
	var req dto.PasskeyAnswerRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.svc.FinishSignIn(r.Context(), req.Token, req.Credential)
	if err != nil {
		response.Error(w, httperr.FromService(err, passkeyFailed))
		return
	}
	h.tf.users.issueSession(w, r, &user)
}

// BeginSecondStep handles POST /auth/2fa/passkey/begin.
func (h *PasskeyHandler) BeginSecondStep(w http.ResponseWriter, r *http.Request) {
	var req dto.MFASendCodeRequest
	if !bindJSON(w, r, &req) {
		return
	}
	p, err := h.svc.BeginSecondStep(r.Context(), req.MFAToken)
	respondPrompt(w, p, err)
}

// FinishSecondStep handles POST /auth/2fa/passkey/verify.
func (h *PasskeyHandler) FinishSecondStep(w http.ResponseWriter, r *http.Request) {
	var req dto.MFAPasskeyRequest
	if !bindJSON(w, r, &req) {
		return
	}
	user, err := h.svc.FinishSecondStep(r.Context(), req.MFAToken, req.Token, req.Credential)
	if err != nil {
		response.Error(w, httperr.FromService(err, passkeyFailed))
		return
	}
	h.tf.users.issueSession(w, r, &user)
}

// BeginConfirm handles POST /auth/passkeys/confirm/begin.
func (h *PasskeyHandler) BeginConfirm(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	p, err := h.svc.BeginConfirm(r.Context(), userID)
	respondPrompt(w, p, err)
}

// FinishConfirm handles POST /auth/passkeys/confirm/finish.
func (h *PasskeyHandler) FinishConfirm(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.PasskeyAnswerRequest
	if !bindJSON(w, r, &req) {
		return
	}
	code, err := h.svc.FinishConfirm(r.Context(), userID, req.Token, req.Credential)
	if err != nil {
		response.Error(w, httperr.FromService(err, passkeyFailed))
		return
	}
	response.Success(w, http.StatusOK, dto.PasskeyConfirmedResponse{Code: code})
}
