package dto

// Device login: the CLI's browser sign-in (Slice 8.2, ADR-066).

// DeviceLoginStartResponse is what the CLI shows and polls with.
type DeviceLoginStartResponse struct {
	// DeviceCode is the CLI's secret for polling; never shown.
	DeviceCode string `json:"deviceCode"`
	// UserCode is what the person types in the browser, e.g. BCDF-GHJK.
	UserCode string `json:"userCode"`
	// VerificationURI is the page where it's typed. There's deliberately
	// no link with the code in it: the person types the code their own
	// terminal shows, so a link someone else sent can't get their
	// approval for a sign-in someone else started (RFC 8628 §5.4).
	VerificationURI string `json:"verificationUri"`
	ExpiresIn       int    `json:"expiresIn"`
	Interval        int    `json:"interval"`
}

// DeviceLoginTokenRequest is one poll.
type DeviceLoginTokenRequest struct {
	DeviceCode string `json:"deviceCode" validate:"required,max=128"`
}

// DeviceLoginRequestResponse is a pending sign-in as the approver sees it,
// to tell whether it's theirs.
type DeviceLoginRequestResponse struct {
	UserCode string `json:"userCode"`
	// Client is what the terminal says it is (its User-Agent): a hint,
	// not proof.
	Client    string `json:"client"`
	IPAddress string `json:"ipAddress"`
	// SameIP reports whether the request came from the IP address the
	// approver is using now; when it didn't, the page warns.
	SameIP    bool   `json:"sameIp"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

// CLISessionResponse is the session an approved CLI receives: both tokens
// in the body, since it has no cookies.
type CLISessionResponse struct {
	AccessToken  string       `json:"accessToken"`
	RefreshToken string       `json:"refreshToken"`
	ExpiresAt    string       `json:"expiresAt"`
	User         UserResponse `json:"user"`
}
