package dto

// Sign in with Google (Slice 4.6, ADR-053).

// OAuthProvidersResponse lists the sign-in providers that are on; the web
// app shows a button for each.
type OAuthProvidersResponse struct {
	Providers []string `json:"providers"`
}

// OAuthCompleteRequest collects a Google sign-in the callback checked: the
// hand-off code it passed to the web app.
type OAuthCompleteRequest struct {
	Code string `json:"code" validate:"required,max=128"`
}

// OAuthLinkResponse is where to send the browser to link a provider (or
// re-verify with one).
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
}

// OAuthReverifyRequest starts re-verifying with a linked provider (Slice
// 4.7): next is the same-site page to come back to.
type OAuthReverifyRequest struct {
	Next string `json:"next,omitempty" validate:"max=512"`
}
