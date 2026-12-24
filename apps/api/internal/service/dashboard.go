package service

import (
	"context"
	"time"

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
	// Due returns the secrets the user can open that need doing something
	// about, the nearest to today first; with mineFirst, theirs before others'.
	Due(ctx context.Context, workspaceID, userID uuid.UUID, mineFirst bool, limit int) ([]DueSecret, int, error)
	// Upkeep counts how the secrets the user can open are looked after.
	Upkeep(ctx context.Context, workspaceID, userID uuid.UUID) (SecretUpkeep, error)
	// LastHealthCheck is when the user last had values checked, nil if never.
	LastHealthCheck(ctx context.Context, workspaceID, userID uuid.UUID) (*time.Time, error)
	// Departures returns who left lately and hasn't come back, latest first.
	Departures(ctx context.Context, workspaceID uuid.UUID, limit int) ([]Departure, error)
}

// DueSecret is a secret that expires within 7 days, has expired, or is overdue
// to change (ADR-093).
type DueSecret struct {
	ID        uuid.UUID
	VaultID   uuid.UUID
	VaultName string
	Type      SecretType
	Label     string
	ExpiresAt *time.Time
	// RotationDueAt is when its values should change, nil without an interval.
	RotationDueAt *time.Time
	// Mine: the caller made it.
	Mine bool
}

// SecretUpkeep is how well secrets are looked after, from their metadata
// alone: no value is opened for it.
type SecretUpkeep struct {
	Reminded    int // have an interval to change in
	Overdue     int // of those, past it
	Credentials int // aren't notes
	Planned     int // of those, have an interval or an expiry
}

// Departure is someone who left, and how many of the secrets they knew still
// have the value they had (ADR-087).
type Departure struct {
	UserID   uuid.UUID
	Email    string
	FullName string
	LeftAt   time.Time
	ToChange int
}

// DashboardKnown lists what someone who left knows; *AuditService satisfies it.
type DashboardKnown interface {
	KnownSecrets(ctx context.Context, workspaceID, actorID uuid.UUID, limit, offset int) (KnownSecretPage, error)
}

const (
	// dashboardDueMax and dashboardDeparturesMax are how many rows are listed.
	dashboardDueMax        = 6
	dashboardDeparturesMax = 3
	// dashboardDeparturesRead is how many who left are looked at: each reads
	// their part of the audit log.
	dashboardDeparturesRead = 10
)

// DashboardAttention is what needs doing, and how the secrets are kept.
type DashboardAttention struct {
	Due      []DueSecret
	DueTotal int
	// Departures is nil for a role that can't read the audit log.
	Departures []Departure
	Upkeep     SecretUpkeep
	// HealthCheckedAt is when the caller last had values checked.
	HealthCheckedAt *time.Time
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
	known    DashboardKnown
}

// NewDashboardService returns a DashboardService.
func NewDashboardService(store DashboardStore, links DashboardShareLinks, requests DashboardRequests, known DashboardKnown) *DashboardService {
	return &DashboardService{store: store, links: links, requests: requests, known: known}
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

// Attention returns what needs doing in the vaults the caller can open. Someone
// who doesn't run the workspace sees the secrets they made first.
func (s *DashboardService) Attention(ctx context.Context, workspaceID uuid.UUID) (DashboardAttention, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return DashboardAttention{}, err
	}
	var out DashboardAttention
	mineFirst := !a.Role.Can(PermManageVaultAccess)
	if out.Due, out.DueTotal, err = s.store.Due(ctx, workspaceID, a.UserID, mineFirst, dashboardDueMax); err != nil {
		return DashboardAttention{}, err
	}
	if out.Upkeep, err = s.store.Upkeep(ctx, workspaceID, a.UserID); err != nil {
		return DashboardAttention{}, err
	}
	if out.HealthCheckedAt, err = s.store.LastHealthCheck(ctx, workspaceID, a.UserID); err != nil {
		return DashboardAttention{}, err
	}
	if a.Role.Can(PermViewAudit) {
		if out.Departures, err = s.departures(ctx, workspaceID); err != nil {
			return DashboardAttention{}, err
		}
	}
	return out, nil
}

// departures returns the latest people who left still knowing something.
func (s *DashboardService) departures(ctx context.Context, workspaceID uuid.UUID) ([]Departure, error) {
	left, err := s.store.Departures(ctx, workspaceID, dashboardDeparturesRead)
	if err != nil {
		return nil, err
	}
	out := []Departure{}
	for i := range left {
		known, err := s.known.KnownSecrets(ctx, workspaceID, left[i].UserID, 1, 0)
		if err != nil {
			return nil, err
		}
		if known.ToChange == 0 {
			continue
		}
		left[i].ToChange = known.ToChange
		if out = append(out, left[i]); len(out) == dashboardDeparturesMax {
			break
		}
	}
	return out, nil
}
