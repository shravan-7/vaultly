package dto

// CreateShareLinkRequest is the POST /vaults/{id}/secrets/{sid}/share body.
type CreateShareLinkRequest struct {
	TTL      string `json:"ttl" validate:"required,oneof=1h 24h 7d"`
	MaxViews *int   `json:"maxViews" validate:"omitempty,min=1,max=1000"`
	// Password is optional; 8-72 bytes when set (bcrypt's limit).
	Password string `json:"password" validate:"omitempty,min=8,max=72"`
}

// ShareLinkResponse is a link as its creator's workspace sees it. The token
// (and so the URL) is never included: only its hash is stored.
type ShareLinkResponse struct {
	ID                string  `json:"id"`
	SecretID          string  `json:"secretId"`
	VaultID           string  `json:"vaultId"`
	SecretLabel       string  `json:"secretLabel"`
	VersionNumber     int     `json:"versionNumber"`
	PasswordProtected bool    `json:"passwordProtected"`
	MaxViews          *int    `json:"maxViews"`
	ViewCount         int     `json:"viewCount"`
	State             string  `json:"state"`
	ExpiresAt         string  `json:"expiresAt"`
	RevokedAt         *string `json:"revokedAt"`
	CreatedBy         string  `json:"createdBy"`
	CreatedAt         string  `json:"createdAt"`
}

// CreatedShareLinkResponse adds the token, returned this once. Path is the
// web route ("/share/<token>"); the web app prefixes its own origin.
type CreatedShareLinkResponse struct {
	ShareLinkResponse
	Token string `json:"token"`
	Path  string `json:"path"`
}

// PublicShareResponse is what a recipient sees. Fields is null until a
// reveal; SecretType and SecretLabel are null for a password-protected link
// until it is unlocked and revealed.
type PublicShareResponse struct {
	SecretType        *string           `json:"secretType"`
	SecretLabel       *string           `json:"secretLabel"`
	PasswordProtected bool              `json:"passwordProtected"`
	ExpiresAt         string            `json:"expiresAt"`
	ViewsRemaining    *int              `json:"viewsRemaining"`
	Fields            map[string]string `json:"fields"`
}

// UnlockShareRequest is the POST /share/{token}/unlock body.
type UnlockShareRequest struct {
	Password string `json:"password" validate:"required,max=72"`
}

// UnlockShareResponse carries the unlock token to send as X-Share-Unlock.
type UnlockShareResponse struct {
	UnlockToken      string `json:"unlockToken"`
	ExpiresInSeconds int    `json:"expiresInSeconds"`
}
