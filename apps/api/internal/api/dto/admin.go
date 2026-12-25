package dto

// Instance administration (Slice 9.3, ADR-071).

// AdminUserResponse is an account in the admin area's list. Never a
// secret: how it signs in, its state, and its workspaces' names.
type AdminUserResponse struct {
	ID              string   `json:"id"`
	Email           string   `json:"email"`
	FullName        string   `json:"fullName"`
	CreatedAt       string   `json:"createdAt"`
	EmailVerified   bool     `json:"emailVerified"`
	SignInMethods   []string `json:"signInMethods"` // "password", "google", "github", "oidc"
	TOTPEnabled     bool     `json:"totpEnabled"`
	EmailOTPEnabled bool     `json:"emailOtpEnabled"`
	PasskeysEnabled bool     `json:"passkeysEnabled"`
	IsInstanceAdmin bool     `json:"isInstanceAdmin"`
	DisabledAt      *string  `json:"disabledAt"`
	LastSeenAt      *string  `json:"lastSeenAt"`
	Workspaces      []string `json:"workspaces"`
	OwnedWorkspaces []string `json:"ownedWorkspaces"` // addresses
}

// AdminUserListResponse is a page of accounts.
type AdminUserListResponse struct {
	Users    []AdminUserResponse `json:"users"`
	Total    int                 `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"pageSize"`
}

// AdminTwoFactorResetResponse says what a reset turned off.
type AdminTwoFactorResetResponse struct {
	Authenticator bool `json:"authenticator"`
	EmailCodes    bool `json:"emailCodes"`
	Passkeys      bool `json:"passkeys"`
	BackupCodes   int  `json:"backupCodes"`
	Emailed       bool `json:"emailed"`
}

// InstanceAuditEntryResponse is one entry of the instance audit log.
type InstanceAuditEntryResponse struct {
	ID           string         `json:"id"`
	Actor        string         `json:"actor"`
	ActorID      *string        `json:"actorId"`
	Action       string         `json:"action"`
	TargetUserID *string        `json:"targetUserId"`
	TargetEmail  string         `json:"targetEmail"`
	Metadata     map[string]any `json:"metadata"`
	CreatedAt    string         `json:"createdAt"`
}

// InstanceAuditListResponse is a page of the log; NextCursor is null at
// the end.
type InstanceAuditListResponse struct {
	Entries    []InstanceAuditEntryResponse `json:"entries"`
	NextCursor *string                      `json:"nextCursor"`
}

// InstanceSettingsResponse is the configuration in effect, as far as it
// says nothing secret: no key, password, token or connection string.
type InstanceSettingsResponse struct {
	Version            string               `json:"version"`
	WebURL             string               `json:"webUrl"`
	SignupMode         string               `json:"signupMode"`
	SignupDomains      []string             `json:"signupDomains"`
	SignInProviders    []string             `json:"signInProviders"`
	ShareLinksEnabled  bool                 `json:"shareLinksEnabled"`
	Mail               InstanceMailSettings `json:"mail"`
	ExportStorage      string               `json:"exportStorage"`
	ExportBucket       string               `json:"exportBucket,omitempty"`
	TrashRetentionDays int                  `json:"trashRetentionDays"`
	// AuditRetentionDays is 0 when audit entries are kept forever.
	AuditRetentionDays int `json:"auditRetentionDays"`
	// AuditStream is how the audit log is streamed: off, http or syslog.
	AuditStream string `json:"auditStream"`
	MasterKeyID int    `json:"masterKeyId"`
	// OIDC is the OpenID Connect provider, when there is one (Slice 9.4).
	OIDC *InstanceOIDCSettings `json:"oidc,omitempty"`
	Jobs JobHealthResponse     `json:"jobs"`
}

// InstanceOIDCSettings is the OpenID Connect provider: never its secret.
type InstanceOIDCSettings struct {
	Issuer      string `json:"issuer"`
	ClientID    string `json:"clientId"`
	DisplayName string `json:"displayName"`
	TrustEmail  bool   `json:"trustEmail"`
	SSORequired bool   `json:"ssoRequired"`
}

// InstanceMailSettings is how email is sent.
type InstanceMailSettings struct {
	Driver      string `json:"driver"`
	FromAddress string `json:"fromAddress"`
	FromName    string `json:"fromName"`
	// SMTPServer is host:port, never the username or password.
	SMTPServer string `json:"smtpServer,omitempty"`
}

// JobHealthResponse is the worker's state.
type JobHealthResponse struct {
	Workers   []JobWorkerResponse   `json:"workers"`
	Queues    []JobQueueResponse    `json:"queues"`
	Schedules []JobScheduleResponse `json:"schedules"`
	Error     string                `json:"error,omitempty"`
}

// JobWorkerResponse is one running worker.
type JobWorkerResponse struct {
	StartedAt   string `json:"startedAt"`
	Status      string `json:"status"`
	Concurrency int    `json:"concurrency"`
	Busy        int    `json:"busy"`
}

// JobQueueResponse is one queue.
type JobQueueResponse struct {
	Name           string  `json:"name"`
	Pending        int     `json:"pending"`
	Active         int     `json:"active"`
	Scheduled      int     `json:"scheduled"`
	Retry          int     `json:"retry"`
	Archived       int     `json:"archived"`
	ProcessedToday int     `json:"processedToday"`
	FailedToday    int     `json:"failedToday"`
	LatencySeconds float64 `json:"latencySeconds"`
	Paused         bool    `json:"paused"`
}

// JobScheduleResponse is one periodic job.
type JobScheduleResponse struct {
	Task   string  `json:"task"`
	Spec   string  `json:"spec"`
	NextAt string  `json:"nextAt"`
	PrevAt *string `json:"prevAt"`
}
