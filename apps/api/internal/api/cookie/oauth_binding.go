package cookie

import (
	"net/http"
	"time"
)

// OAuthBindingCookieName binds a sign-in through a provider (Google,
// GitHub or single sign-on) to the browser that started it (ADR-053).
const OAuthBindingCookieName = "vaultly_oauth"

// oauthBindingPath scopes the cookie to the provider sign-in endpoints.
const oauthBindingPath = "/api/v1/auth/oauth"

// OAuthBinding owns the binding cookie: a random value set when a flow
// starts, whose hash the flow keeps. The callback and the hand-off only
// work with it, so a callback link from someone else's flow does nothing
// in this browser.
//
// SameSite=Lax, not Strict: the callback is a top-level navigation coming
// from the provider, and a Strict cookie isn't sent on it.
type OAuthBinding struct {
	secure bool
}

// NewOAuthBinding returns the binding cookie for appEnv: Secure outside
// development, like the refresh cookie.
func NewOAuthBinding(appEnv string) *OAuthBinding {
	return &OAuthBinding{secure: appEnv != envDevelopment}
}

// Set sets the binding for ttl.
func (b *OAuthBinding) Set(w http.ResponseWriter, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is derived from appEnv (false only in development), as for the refresh cookie
		Name:     OAuthBindingCookieName,
		Value:    value,
		MaxAge:   int(ttl.Seconds()),
		Path:     oauthBindingPath,
		Secure:   b.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// Get returns the binding, or "".
func (b *OAuthBinding) Get(r *http.Request) string {
	c, err := r.Cookie(OAuthBindingCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
