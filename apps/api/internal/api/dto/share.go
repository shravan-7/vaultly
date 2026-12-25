package dto

import "time"

// CreateShareLinkRequest is the POST /vaults/{id}/secrets/{sid}/share body.
type CreateShareLinkRequest struct {
	// TTL is a preset; ExpiresAt a custom expiry 5 minutes to 30 days ahead.
	// Give one of them.
	TTL       string     `json:"ttl" validate:"omitempty,oneof=1h 24h 7d"`
	ExpiresAt *time.Time `json:"expiresAt"`
	// VersionID shares an older version of the secret (default: current).
	VersionID *string `json:"versionId" validate:"omitempty,uuid"`
	MaxViews  *int    `json:"maxViews" validate:"omitempty,min=1,max=1000"`
	// Password is optional; 8-72 bytes when set (bcrypt's limit).
	Password string `json:"password" validate:"omitempty,min=8,max=72"`
	// NotifyOnView emails the creator when the link is opened.
	NotifyOnView bool `json:"notifyOnView"`
	// Recipient says who the link is for. Never shown to them.
	Recipient string `json:"recipient" validate:"max=100"`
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
	CreatorName       string  `json:"creatorName,omitempty"`
	CreatorEmail      string  `json:"creatorEmail,omitempty"`
	CreatedAt         string  `json:"createdAt"`
	LastViewedAt      *string `json:"lastViewedAt"`
	NotifyOnView      bool    `json:"notifyOnView"`
	Recipient         string  `json:"recipient"`
}

// ShareViewResponse is one opening of a link, for its creator: when, from
// which address, and in which browser.
type ShareViewResponse struct {
	ID        string `json:"id"`
	ViewedAt  string `json:"viewedAt"`
	IP        string `json:"ip"`
	Browser   string `json:"browser"`
	UserAgent string `json:"userAgent"`
}

// ShareLinkDetailResponse is a link with its newest views; older ones come
// from GET /share-links/{id}/views?cursor=.
type ShareLinkDetailResponse struct {
	ShareLinkResponse
	Views      []ShareViewResponse `json:"views"`
	NextCursor string              `json:"nextCursor"`
}

// CreatedShareLinkResponse adds the token, returned this once. Path is the
// web route ("/share#<token>"); the web app prefixes its own origin.
type CreatedShareLinkResponse struct {
	ShareLinkResponse
	Token string `json:"token"`
	Path  string `json:"path"`
}

// PublicShareResponse is what a recipient sees. Fields is null until a
// reveal; SecretType and SecretLabel are null for a password-protected link
// until it is unlocked and revealed.
type PublicShareResponse struct {
	SecretType  *string `json:"secretType"`
	SecretLabel *string `json:"secretLabel"`
	// SharedBy is the sharer's display name and WorkspaceName the workspace's
	// name: nothing else about either. Null on a password-protected link
	// until it is unlocked.
	SharedBy          *string           `json:"sharedBy"`
	WorkspaceName     *string           `json:"workspaceName"`
	PasswordProtected bool              `json:"passwordProtected"`
	ExpiresAt         string            `json:"expiresAt"`
	ViewsRemaining    *int              `json:"viewsRemaining"`
	Fields            map[string]string `json:"fields"`
	CustomFields      []CustomField     `json:"customFields"`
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
