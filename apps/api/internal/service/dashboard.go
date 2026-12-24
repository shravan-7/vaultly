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
	// Activity counts what was done between each bound and the next: one
	// count fewer than there are bounds.
	Activity(ctx context.Context, workspaceID uuid.UUID, bounds []time.Time) ([]ActivityCount, error)
	// Upcoming returns what the next 30 days bring in the vaults the user can
	// open, up to perKind of each, soonest first; with everyone, whose access
	// ends and not only the user's.
	Upcoming(ctx context.Context, workspaceID, userID uuid.UUID, everyone bool, perKind int) (Upcoming, error)
	// Insights returns what stands out in the workspace's audit log, and who
	// can open what. The bounds are the midnights busy days are told by.
	Insights(ctx context.Context, workspaceID uuid.UUID, bounds []time.Time) (Insights, error)
}

// BusyDay is a day on which someone opened far more secrets than they do.
type BusyDay struct {
	ActorID uuid.UUID
	Name    string
	// Date is the day where it was asked for: 2026-12-24.
	Date   string
	Opened int
	// Usual is their average on other days, 0 if they rarely open any.
	Usual int
}

// VaultExported is a vault's latest export.
type VaultExported struct {
	VaultID   uuid.UUID
	VaultName string
	// ActorID is nil once whoever did it is gone.
	ActorID *uuid.UUID
	Name    string
	At      time.Time
	// First: there was no other in the 90 days before.
	First bool
}

// FirstOpen is a service account that opened secrets it never had before.
type FirstOpen struct {
	ActorID uuid.UUID
	Name    string
	Opened  int
	// Label is the latest one's.
	Label string
	At    time.Time
}

// SecretNote is a secret, where it is, and a number or a day about it.
type SecretNote struct {
	ID        uuid.UUID
	VaultID   uuid.UUID
	VaultName string
	Label     string
	CreatedAt time.Time
	Opened    int
}

// VaultReach is how many can open a vault.
type VaultReach struct {
	ID       uuid.UUID
	Name     string
	People   int
	Services int
	Secrets  int
}

// Insights are what stands out, by rules that say why (ADR-095).
type Insights struct {
	BusyDays   []BusyDay
	Exports    []VaultExported
	FirstOpens []FirstOpen
	// Unused are the oldest secrets nobody opened or changed in 90 days, and
	// UnusedTotal is how many there are.
	Unused      []SecretNote
	UnusedTotal int
	// MostOpened covers 30 days.
	MostOpened []SecretNote
	// Vaults are those the most can open, of VaultsTotal.
	Vaults      []VaultReach
	VaultsTotal int
}

// ActivityCount is how often secrets were opened, changed and shared.
type ActivityCount struct {
	Opened  int
	Changed int
	Shared  int
}

// ActivityDay is one day's counts.
type ActivityDay struct {
	// Date is the day where it was asked for: 2026-12-24.
	Date string
	ActivityCount
}

// Activity is what was done lately, by day (ADR-094).
type Activity struct {
	// Days end with today.
	Days []ActivityDay
	// Previous is the total for as many days before them.
	Previous ActivityCount
}

// UpcomingKind is why a day is on the timeline.
type UpcomingKind string

// What the timeline shows.
const (
	UpcomingExpires    UpcomingKind = "expires"
	UpcomingChange     UpcomingKind = "change"
	UpcomingAccessEnds UpcomingKind = "access_ends"
)

// UpcomingEvent is one thing that's about to happen.
type UpcomingEvent struct {
	Kind      UpcomingKind
	At        time.Time
	VaultID   uuid.UUID
	VaultName string
	// SubjectID and Label are the secret, or whose access ends.
	SubjectID uuid.UUID
	Label     string
}

// Upcoming is what the next 30 days bring (ADR-094).
type Upcoming struct {
	Events []UpcomingEvent
	// Totals count what there is of each kind, listed or not.
	Totals map[UpcomingKind]int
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
	// dashboardUpcomingMax is how much of each kind the timeline has room for.
	dashboardUpcomingMax = 12
	// dashboardUsualDays is how far back someone's usual day is looked for.
	dashboardUsualDays = 90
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
	List(ctx context.Context, workspaceID uuid.UUID, secretID *uuid.UUID, status ShareStatusFilter, search string, limit, offset int) (ShareLinkPage, error)
}

// DashboardRequests lists access requests under the requests page's rule;
// *AccessRequestService satisfies it.
type DashboardRequests interface {
	List(ctx context.Context, workspaceID uuid.UUID, f AccessRequestFilter, mine bool, limit, offset int) (AccessRequestPage, error)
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
	requests, err := s.requests.List(ctx, workspaceID, AccessRequestFilter{Status: AccessRequestPending}, false, 1, 0)
	if err != nil {
		return DashboardSummary{}, err
	}
	out.PendingRequests = requests.Total
	if a.Role.Can(PermShareSecrets) {
		links, err := s.links.List(ctx, workspaceID, nil, ShareStatusActive, "", 1, 0)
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

// Activity returns how much secrets were opened, changed and shared on each of
// the last days, today included, where loc is. It counts what the audit log
// has, so it needs the same permission.
func (s *DashboardService) Activity(ctx context.Context, workspaceID uuid.UUID, days int, loc *time.Location) (Activity, error) {
	if _, err := requirePermission(ctx, workspaceID, PermViewAudit); err != nil {
		return Activity{}, err
	}
	bounds := midnights(2*days, loc)
	counts, err := s.store.Activity(ctx, workspaceID, bounds)
	if err != nil {
		return Activity{}, err
	}
	out := Activity{Days: make([]ActivityDay, days)}
	for i := range days {
		out.Previous.Opened += counts[i].Opened
		out.Previous.Changed += counts[i].Changed
		out.Previous.Shared += counts[i].Shared
		out.Days[i] = ActivityDay{Date: bounds[days+i].Format(time.DateOnly), ActivityCount: counts[days+i]}
	}
	return out, nil
}

// Upcoming returns what the next 30 days bring in the vaults the caller can
// open: secrets that expire or should change, and access that ends. Whoever
// decides about access sees everyone's; others see their own.
func (s *DashboardService) Upcoming(ctx context.Context, workspaceID uuid.UUID) (Upcoming, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return Upcoming{}, err
	}
	return s.store.Upcoming(ctx, workspaceID, a.UserID, a.Role.Can(PermManageVaultAccess), dashboardUpcomingMax)
}

// Insights returns what stands out in the audit log and who can open what, for
// whoever may read the log.
func (s *DashboardService) Insights(ctx context.Context, workspaceID uuid.UUID, loc *time.Location) (Insights, error) {
	if _, err := requirePermission(ctx, workspaceID, PermViewAudit); err != nil {
		return Insights{}, err
	}
	return s.store.Insights(ctx, workspaceID, midnights(dashboardUsualDays, loc))
}

// midnights returns where each of the last days starts where loc is, today
// included, and where today ends. They aren't steps of 24 hours: a day can
// have 23 or 25.
func midnights(days int, loc *time.Location) []time.Time {
	y, m, d := time.Now().In(loc).Date()
	bounds := make([]time.Time, days+1)
	for i := range bounds {
		bounds[i] = time.Date(y, m, d+1-days+i, 0, 0, 0, 0, loc)
	}
	return bounds
}
