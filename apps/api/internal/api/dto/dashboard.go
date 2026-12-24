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
