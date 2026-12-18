package service

import (
	"context"

	"github.com/google/uuid"
)

// The dashboard (Slice 7.5): the workspace at a glance, in one call. Every
// count follows the rule of the page it links to, so a number never
// promises what the page won't show.

// DashboardCounts are the counts the store computes directly.
type DashboardCounts struct {
	Vaults       int // live vaults: every one is listed (ADR-044)
	Secrets      int // in the vaults the user can open
	ExpiringSoon int // active, expiring within 7 days, in vaults they can open
}

// DashboardStore computes DashboardCounts for one user in one workspace.
type DashboardStore interface {
	Counts(ctx context.Context, workspaceID, userID uuid.UUID) (DashboardCounts, error)
}

// DashboardShareLinks lists share links under the share-links page's rule;
// *ShareService satisfies it.
type DashboardShareLinks interface {
	List(ctx context.Context, workspaceID uuid.UUID, secretID *uuid.UUID, status ShareStatusFilter, limit, offset int) (ShareLinkPage, error)
}

// DashboardRequests lists access requests under the requests page's rule;
// *AccessRequestService satisfies it.
type DashboardRequests interface {
	List(ctx context.Context, workspaceID uuid.UUID, status AccessRequestStatus, mine bool, limit, offset int) (AccessRequestPage, error)
}

// Whose pending access requests the dashboard counts.
const (
	// DashboardRequestsQueue: everyone's, waiting on the caller to decide.
	DashboardRequestsQueue = "queue"
	// DashboardRequestsMine: the caller's own, waiting on someone else.
	DashboardRequestsMine = "mine"
)

// DashboardSummary is the dashboard's count strip.
type DashboardSummary struct {
	DashboardCounts
	PendingRequests int
	// RequestsScope is DashboardRequestsQueue for those who decide requests
	// and DashboardRequestsMine for everyone else.
	RequestsScope string
	// ActiveShareLinks is nil for a role that can't share: there is no page
	// for it to link to.
	ActiveShareLinks *int
}

// DashboardService fills the dashboard.
type DashboardService struct {
	store    DashboardStore
	links    DashboardShareLinks
	requests DashboardRequests
}

// NewDashboardService returns a DashboardService.
func NewDashboardService(store DashboardStore, links DashboardShareLinks, requests DashboardRequests) *DashboardService {
	return &DashboardService{store: store, links: links, requests: requests}
}

// Summary returns the caller's counts in the workspace.
func (s *DashboardService) Summary(ctx context.Context, workspaceID uuid.UUID) (DashboardSummary, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return DashboardSummary{}, err
	}
	counts, err := s.store.Counts(ctx, workspaceID, a.UserID)
	if err != nil {
		return DashboardSummary{}, err
	}
	out := DashboardSummary{DashboardCounts: counts, RequestsScope: DashboardRequestsMine}
	if a.Role.Can(PermManageVaultAccess) {
		out.RequestsScope = DashboardRequestsQueue
	}
	requests, err := s.requests.List(ctx, workspaceID, AccessRequestPending, false, 1, 0)
	if err != nil {
		return DashboardSummary{}, err
	}
	out.PendingRequests = requests.Total
	if a.Role.Can(PermShareSecrets) {
		links, err := s.links.List(ctx, workspaceID, nil, ShareStatusActive, 1, 0)
		if err != nil {
			return DashboardSummary{}, err
		}
		out.ActiveShareLinks = &links.Total
	}
	return out, nil
}
