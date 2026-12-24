package dto

// InstanceResponse is GET /api/v1/instance (ADR-056).
type InstanceResponse struct {
	// SignupMode is open, invite or closed.
	SignupMode string `json:"signupMode"`
	// SetupRequired: the instance has no account yet, so the next
	// registration is admitted whatever the mode.
	SetupRequired bool `json:"setupRequired"`
	// SignupDomainsRestricted: only some email domains may sign up.
	SignupDomainsRestricted bool `json:"signupDomainsRestricted"`
	// ShareLinksEnabled: secrets can be shared by link.
	ShareLinksEnabled bool `json:"shareLinksEnabled"`
	// TrashRetentionDays is how long deleted things can be restored.
	TrashRetentionDays int `json:"trashRetentionDays"`
	// IdleSignOutMinutes: the web app signs out after this long without
	// activity; 0 is never.
	IdleSignOutMinutes int `json:"idleSignOutMinutes"`
}
