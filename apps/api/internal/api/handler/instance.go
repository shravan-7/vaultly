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
	signup   *service.SignupPolicy
	settings PublicSettings
}

// PublicSettings are the operator's settings the web app follows.
type PublicSettings struct {
	// ShareLinks is whether share links are on (SHARE_LINKS_ENABLED).
	ShareLinks bool
	// TrashDays is how long the trash is kept (TRASH_RETENTION_DAYS).
	TrashDays int
	// IdleMinutes is how long without activity ends a session in the web
	// app (IDLE_SIGN_OUT_MINUTES); 0 is never.
	IdleMinutes int
}

// NewInstanceHandler returns an InstanceHandler.
func NewInstanceHandler(signup *service.SignupPolicy, settings PublicSettings) *InstanceHandler {
	return &InstanceHandler{signup: signup, settings: settings}
}

// Get handles GET /api/v1/instance: the signup mode, whether the instance
// still needs its first account, whether signup is limited to some email
// domains (the list itself isn't disclosed), whether share links are on,
// how long the trash is kept, and when an idle session ends. Public, never cached.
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
		ShareLinksEnabled:       h.settings.ShareLinks,
		TrashRetentionDays:      h.settings.TrashDays,
		IdleSignOutMinutes:      h.settings.IdleMinutes,
	})
}
