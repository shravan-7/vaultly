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
