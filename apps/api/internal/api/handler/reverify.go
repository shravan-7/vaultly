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
	"github.com/shravan-7/vaultly/pkg/response"
)

// Reverifier is the consumer-owned port for the re-verify handler.
// *service.ReverifyService satisfies it.
type Reverifier interface {
	Reverify(ctx context.Context, userID uuid.UUID, refreshTokenID *uuid.UUID, password, code string) error
}

// ReverifyHandler serves POST /auth/reverify (Slice 4.4, ADR-051).
type ReverifyHandler struct {
	svc Reverifier
	now func() time.Time
}

// NewReverifyHandler returns a ReverifyHandler.
func NewReverifyHandler(svc Reverifier) *ReverifyHandler {
	return &ReverifyHandler{svc: svc, now: time.Now}
}

// Reverify handles POST /auth/reverify: the password, or a code when
// two-factor is on, marks this session re-verified for ten minutes.
func (h *ReverifyHandler) Reverify(w http.ResponseWriter, r *http.Request) {
	userID, ok := signedInUser(w, r)
	if !ok {
		return
	}
	var req dto.ReverifyRequest
	if !bindJSON(w, r, &req) {
		return
	}
	rti := middleware.RefreshTokenIDFromContext(r.Context())
	if err := h.svc.Reverify(r.Context(), userID, rti, req.Password, req.Code); err != nil {
		response.Error(w, httperr.FromService(err, "Failed to confirm it's you."))
		return
	}
	response.Success(w, http.StatusOK, dto.ReverifyResponse{VerifiedUntil: h.now().Add(service.ReverifyWindow).UTC()})
}
