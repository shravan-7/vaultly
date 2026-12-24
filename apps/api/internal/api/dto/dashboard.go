package dto

// DashboardResponse is the dashboard's count strip (Slice 7.5).
type DashboardResponse struct {
	Vaults          int `json:"vaults"`
	Secrets         int `json:"secrets"`
	ExpiringSoon    int `json:"expiringSoon"`
	PendingRequests int `json:"pendingRequests"`
	// RequestsScope is "queue" (everyone's, waiting on the caller) or
	// "mine" (the caller's own, waiting on someone else).
	RequestsScope string `json:"requestsScope"`
	// ActiveShareLinks is null for a role that can't share.
	ActiveShareLinks *int `json:"activeShareLinks"`
}

// DashboardAttentionResponse is what needs doing, and how the secrets are kept
// (ADR-093).
type DashboardAttentionResponse struct {
	Due []DueSecretResponse `json:"due"`
	// DueTotal is how many there are; Due lists the first few.
	DueTotal int `json:"dueTotal"`
	// Departures is null for a role that can't read the audit log.
	Departures []DepartureResponse `json:"departures"`
	Upkeep     SecretUpkeep        `json:"upkeep"`
	// HealthCheckedAt is when the caller last had values checked.
	HealthCheckedAt *string `json:"healthCheckedAt"`
}

// DueSecretResponse is a secret that expires soon, has, or is overdue to change.
type DueSecretResponse struct {
	ID            string  `json:"id"`
	VaultID       string  `json:"vaultId"`
	VaultName     string  `json:"vaultName"`
	Type          string  `json:"type"`
	Label         string  `json:"label"`
	ExpiresAt     *string `json:"expiresAt"`
	RotationDueAt *string `json:"rotationDueAt"`
	// Mine: the caller made it.
	Mine bool `json:"mine"`
}

// DepartureResponse is someone who left while values they had are still in use.
type DepartureResponse struct {
	UserID   string `json:"userId"`
	Email    string `json:"email"`
	FullName string `json:"fullName"`
	LeftAt   string `json:"leftAt"`
	ToChange int    `json:"toChange"`
}

// SecretUpkeep counts how secrets are looked after.
type SecretUpkeep struct {
	Reminded    int `json:"reminded"`
	Overdue     int `json:"overdue"`
	Credentials int `json:"credentials"`
	Planned     int `json:"planned"`
}

// ActivityCount is how often secrets were opened, changed and shared.
type ActivityCount struct {
	Opened  int `json:"opened"`
	Changed int `json:"changed"`
	Shared  int `json:"shared"`
}

// ActivityDay is one day's counts.
type ActivityDay struct {
	Date string `json:"date"`
	ActivityCount
}

// DashboardActivityResponse is what was done lately, by day (ADR-094).
type DashboardActivityResponse struct {
	Days []ActivityDay `json:"days"`
	// Previous is the total for as many days before them.
	Previous ActivityCount `json:"previous"`
}

// UpcomingEvent is a secret that expires or should change, or someone's
// access ending.
type UpcomingEvent struct {
	Kind      string `json:"kind"`
	At        string `json:"at"`
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	// SubjectID and Label are the secret, or whose access ends.
	SubjectID string `json:"subjectId"`
	Label     string `json:"label"`
}

// UpcomingTotals count what there is of each kind, listed or not.
type UpcomingTotals struct {
	Expires    int `json:"expires"`
	Change     int `json:"change"`
	AccessEnds int `json:"accessEnds"`
}

// DashboardUpcomingResponse is what the next 30 days bring (ADR-094).
type DashboardUpcomingResponse struct {
	Events []UpcomingEvent `json:"events"`
	Totals UpcomingTotals  `json:"totals"`
}
