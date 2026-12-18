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

// DashboardSummarizer is the dashboard handler's port;
// *service.DashboardService satisfies it.
type DashboardSummarizer interface {
	Summary(ctx context.Context, workspaceID uuid.UUID) (service.DashboardSummary, error)
}

// DashboardHandler serves the dashboard's counts (Slice 7.5).
type DashboardHandler struct {
	dashboard DashboardSummarizer
}

// NewDashboardHandler returns a DashboardHandler.
func NewDashboardHandler(dashboard DashboardSummarizer) *DashboardHandler {
	return &DashboardHandler{dashboard: dashboard}
}

// Get handles GET /dashboard: the caller's counts in the workspace, each
// under the rule of the page it links to.
func (h *DashboardHandler) Get(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	s, err := h.dashboard.Summary(r.Context(), scope.ID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load the dashboard."))
		return
	}
	response.Success(w, http.StatusOK, dto.DashboardResponse{
		Vaults: s.Vaults, Secrets: s.Secrets, ExpiringSoon: s.ExpiringSoon,
		PendingRequests: s.PendingRequests, RequestsScope: s.RequestsScope,
		ActiveShareLinks: s.ActiveShareLinks,
	})
}
