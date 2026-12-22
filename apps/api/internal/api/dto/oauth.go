package dto

// Sign in with Google (Slice 4.6, ADR-053).

// OAuthProvidersResponse lists the sign-in providers that are on; the web
// app shows a button for each.
type OAuthProvidersResponse struct {
	Providers []string `json:"providers"`
	// OIDCName names the OpenID Connect provider ("oidc") on its button,
	// when it's on (Slice 9.4).
	OIDCName string `json:"oidcName,omitempty"`
	// SSORequired: new accounts come through the OpenID Connect provider,
	// and an account linked to it signs in only through it (ADR-072).
	SSORequired bool `json:"ssoRequired"`
	// Passkeys: this instance's address can use them (Slice 12.2).
	Passkeys bool `json:"passkeys"`
}

// OAuthCompleteRequest collects a Google sign-in the callback checked: the
// hand-off code it passed to the web app.
type OAuthCompleteRequest struct {
	Code string `json:"code" validate:"required,max=128"`
}

// OAuthLinkResponse is where to send the browser to link a provider.
type OAuthLinkResponse struct {
	URL string `json:"url"`
}

// LinkedAccountResponse is a linked identity.
type LinkedAccountResponse struct {
	Provider string `json:"provider"`
	Email    string `json:"email"`
	LinkedAt string `json:"linkedAt"`
}

// SignInMethodsResponse is how the account can sign in.
type SignInMethodsResponse struct {
	HasPassword bool                    `json:"hasPassword"`
	Accounts    []LinkedAccountResponse `json:"accounts"`
	// SSOLinkRequired: single sign-on is required and this account must
	// link it before anything else (ADR-072). Never for instance admins.
	SSOLinkRequired bool `json:"ssoLinkRequired"`
}
