package handler

import (
	"net/http"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/httperr"
	"github.com/shravan-7/vaultly/internal/service"
	"github.com/shravan-7/vaultly/pkg/response"
)

// InstanceHandler serves what the web app must know about this instance
// before anyone signs in (ADR-056).
type InstanceHandler struct {
	signup     *service.SignupPolicy
	shareLinks bool
	trashDays  int
}

// NewInstanceHandler returns an InstanceHandler. shareLinks is whether share
// links are on (SHARE_LINKS_ENABLED), trashDays how long the trash is kept
// (TRASH_RETENTION_DAYS).
func NewInstanceHandler(signup *service.SignupPolicy, shareLinks bool, trashDays int) *InstanceHandler {
	return &InstanceHandler{signup: signup, shareLinks: shareLinks, trashDays: trashDays}
}

// Get handles GET /api/v1/instance: the signup mode, whether the instance
// still needs its first account, whether signup is limited to some email
// domains (the list itself isn't disclosed), whether share links are on, and
// how long the trash is kept. Public, never cached.
func (h *InstanceHandler) Get(w http.ResponseWriter, r *http.Request) {
	status, err := h.signup.Status(r.Context())
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to read the instance settings."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, http.StatusOK, dto.InstanceResponse{
		SignupMode:              status.Mode,
		SetupRequired:           status.SetupRequired,
		SignupDomainsRestricted: status.DomainsRestricted,
		ShareLinksEnabled:       h.shareLinks,
		TrashRetentionDays:      h.trashDays,
	})
}
