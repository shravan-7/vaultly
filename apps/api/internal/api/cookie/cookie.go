// Package cookie owns the refresh-token cookie policy (SECURITY.md §3.2): the
// cookie name, and the HttpOnly, Secure (environment-derived), SameSite=Strict,
// and Path="/" attributes. The auth handler reads, sets, and clears the refresh
// cookie only through RefreshCookie, so the policy lives in one place and
// cannot drift across call sites.
package cookie

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// refreshCookieName is the wire-level name of the HttpOnly refresh-token
	// cookie. It is shared by contract with the Next.js web app, which knows it
	// as REFRESH_COOKIE (apps/web/lib/auth/constants.ts).
	refreshCookieName = "vaultly_refresh"

	// envDevelopment is the APP_ENV value for which the Secure flag is relaxed
	// to permit local HTTP. Every other environment sets Secure=true.
	envDevelopment = "development"
)

// RefreshCookie is the refresh-token cookie policy. Construct it once with the
// application environment; Secure is derived as env != "development" (the only
// flag that varies). HttpOnly, SameSite=Strict, and Path="/" are fixed
// constants, so the §3.2 policy cannot be weakened at a call site.
type RefreshCookie struct {
	secure bool
}

// NewRefreshCookie builds the cookie policy for the given environment.
func NewRefreshCookie(appEnv string) *RefreshCookie {
	return &RefreshCookie{secure: appEnv != envDevelopment}
}

// Set writes the refresh-token cookie with the given token and TTL. MaxAge is
// derived from ttl, since gin's SetCookie expects seconds.
func (r *RefreshCookie) Set(c *gin.Context, token string, ttl time.Duration) {
	r.writeCookie(c, token, int(ttl.Seconds()))
}

// Clear deletes the refresh-token cookie by writing an empty value with
// MaxAge -1, which instructs the browser to remove it immediately. The
// remaining attributes are preserved so the deletion matches the original cookie.
func (r *RefreshCookie) Clear(c *gin.Context) {
	r.writeCookie(c, "", -1)
}

// writeCookie emits the Set-Cookie with the full §3.2 policy — name, HttpOnly,
// Secure, SameSite=Strict, Path — applied. Set and Clear differ only in value
// and MaxAge, so the flag set is stated once here and cannot drift between them.
func (r *RefreshCookie) writeCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(refreshCookieName, value, maxAge, "/", "", r.secure, true)
}

// Get reads the refresh-token cookie. It returns "" when the cookie is absent,
// so callers need not distinguish a missing cookie from an empty one.
func (r *RefreshCookie) Get(c *gin.Context) string {
	v, err := c.Cookie(refreshCookieName)
	if err != nil {
		// Absent cookie (http.ErrNoCookie) reads as empty, so callers need
		// not distinguish "missing" from "empty".
		return ""
	}
	return v
}
