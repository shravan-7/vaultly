// Package cookie owns the refresh-token cookie policy (SECURITY.md §3.2): the
// cookie name, and the HttpOnly, Secure (environment-derived), SameSite=Strict,
// and Path="/" attributes. The auth handler reads, sets, and clears the refresh
// cookie only through RefreshCookie, so the policy lives in one place and
// cannot drift across call sites.
package cookie

import (
	"net/http"
	"time"
)

const (
	// RefreshCookieName is the wire-level name of the HttpOnly refresh-token
	// cookie. It is shared by contract with the Next.js web app, which knows it
	// as REFRESH_COOKIE (apps/web/lib/auth/constants.ts). Exported so tests
	// reference this single source of truth instead of re-inlining the literal
	// (ADR-015); the exact value is pinned in cookie_test.go.
	RefreshCookieName = "vaultly_refresh"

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
// derived from ttl.
func (rc *RefreshCookie) Set(w http.ResponseWriter, token string, ttl time.Duration) {
	rc.writeCookie(w, token, int(ttl.Seconds()))
}

// Clear deletes the refresh-token cookie by writing an empty value with MaxAge
// -1, which instructs the browser to remove it immediately. The remaining
// attributes are preserved so the deletion matches the original cookie.
func (rc *RefreshCookie) Clear(w http.ResponseWriter) {
	rc.writeCookie(w, "", -1)
}

// writeCookie emits the Set-Cookie with the full §3.2 policy — name, HttpOnly,
// Secure, SameSite=Strict, Path — applied. Set and Clear differ only in value
// and MaxAge, so the flag set is stated once here and cannot drift between them.
func (rc *RefreshCookie) writeCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is derived from appEnv (false only in development); staging/production pin Secure=true in cookie_test.go
		Name:     RefreshCookieName,
		Value:    value,
		MaxAge:   maxAge,
		Path:     "/",
		Secure:   rc.secure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// Get reads the refresh-token cookie from the request. It returns "" when the
// cookie is absent, so callers need not distinguish a missing cookie from an
// empty one.
func (rc *RefreshCookie) Get(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		// Absent cookie (http.ErrNoCookie) reads as empty, so callers need
		// not distinguish "missing" from "empty".
		return ""
	}
	return c.Value
}

// DeviceCookieName marks a browser across sign-ins (Slice 7.3): a random
// token, stored hashed, so a sign-in from a browser the account hasn't
// used before can be told apart and emailed about. It proves nothing and
// unlocks nothing.
const DeviceCookieName = "vaultly_device"

// deviceCookieTTL is the longest lifetime browsers accept (400 days).
const deviceCookieTTL = 400 * 24 * time.Hour

// DeviceCookie is the device marker's policy: HttpOnly, SameSite=Strict,
// Path "/", Secure outside development, like the refresh cookie.
type DeviceCookie struct {
	secure bool
}

// NewDeviceCookie builds the device cookie policy for the environment.
func NewDeviceCookie(appEnv string) *DeviceCookie {
	return &DeviceCookie{secure: appEnv != envDevelopment}
}

// Set writes the device marker, renewing its lifetime.
func (dc *DeviceCookie) Set(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is derived from appEnv, as for the refresh cookie
		Name:     DeviceCookieName,
		Value:    token,
		MaxAge:   int(deviceCookieTTL.Seconds()),
		Path:     "/",
		Secure:   dc.secure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// Get reads the device marker, or "".
func (dc *DeviceCookie) Get(r *http.Request) string {
	c, err := r.Cookie(DeviceCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
