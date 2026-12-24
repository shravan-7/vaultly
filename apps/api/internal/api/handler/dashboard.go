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
	Attention(ctx context.Context, workspaceID uuid.UUID) (service.DashboardAttention, error)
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

// Attention handles GET /dashboard/attention: what needs doing in the vaults
// the caller can open, and how their secrets are kept.
func (h *DashboardHandler) Attention(w http.ResponseWriter, r *http.Request) {
	scope, ok := workspaceScope(w, r)
	if !ok {
		return
	}
	a, err := h.dashboard.Attention(r.Context(), scope.ID)
	if err != nil {
		response.Error(w, httperr.FromService(err, "Failed to load what needs attention."))
		return
	}
	out := dto.DashboardAttentionResponse{
		Due: make([]dto.DueSecretResponse, len(a.Due)), DueTotal: a.DueTotal,
		Upkeep: dto.SecretUpkeep{
			Reminded: a.Upkeep.Reminded, Overdue: a.Upkeep.Overdue,
			Credentials: a.Upkeep.Credentials, Planned: a.Upkeep.Planned,
		},
		HealthCheckedAt: formatOptTime(a.HealthCheckedAt),
	}
	for i := range a.Due {
		d := &a.Due[i]
		out.Due[i] = dto.DueSecretResponse{
			ID: d.ID.String(), VaultID: d.VaultID.String(), VaultName: d.VaultName, Type: string(d.Type), Label: d.Label,
			ExpiresAt: formatOptTime(d.ExpiresAt), RotationDueAt: formatOptTime(d.RotationDueAt), Mine: d.Mine,
		}
	}
	if a.Departures != nil {
		out.Departures = make([]dto.DepartureResponse, len(a.Departures))
		for i := range a.Departures {
			d := &a.Departures[i]
			out.Departures[i] = dto.DepartureResponse{
				UserID: d.UserID.String(), Email: d.Email, FullName: d.FullName, LeftAt: formatTime(d.LeftAt), ToChange: d.ToChange,
			}
		}
	}
	response.Success(w, http.StatusOK, out)
}
