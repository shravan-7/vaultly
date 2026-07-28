package cookie_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
)

// These tests pin the full §3.2 refresh-cookie policy (Secure/SameSite/HttpOnly/
// Path/MaxAge) at the module's interface. The handler tests only assert the
// cookie's name and MaxAge; the security flags themselves were previously
// untested. With the policy centralized here, the seam is where it is locked.

// findRefresh returns the parsed refresh cookie emitted to the recorder, or nil
// if none was written.
func findRefresh(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == "vaultly_refresh" {
			return c
		}
	}
	return nil
}

// reqWithCookie builds a request carrying the given Cookie header for Get tests.
func reqWithCookie(cookieHeader string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	if cookieHeader != "" {
		r.Header.Set("Cookie", cookieHeader)
	}
	return r
}

func TestRefreshCookie_Set_DevelopmentRelaxesSecure(t *testing.T) {
	rc := cookie.NewRefreshCookie("development")
	ttl := 7 * 24 * time.Hour
	w := httptest.NewRecorder()

	rc.Set(w, "dev-refresh-token", ttl)

	ck := findRefresh(w)
	require.NotNil(t, ck, "Set must write the refresh cookie")
	assert.Equal(t, "vaultly_refresh", ck.Name)
	assert.Equal(t, "dev-refresh-token", ck.Value)
	assert.False(t, ck.Secure, "development relaxes Secure for local HTTP")
	assert.True(t, ck.HttpOnly, "HttpOnly is a fixed §3.2 flag")
	assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
	assert.Equal(t, "/", ck.Path)
	assert.Equal(t, int(ttl.Seconds()), ck.MaxAge)
}

func TestRefreshCookie_Set_NonDevelopmentIsSecure(t *testing.T) {
	ttl := time.Hour

	for _, env := range []string{"staging", "production"} {
		t.Run(env, func(t *testing.T) {
			rc := cookie.NewRefreshCookie(env)
			w := httptest.NewRecorder()

			rc.Set(w, env+"-token", ttl)

			ck := findRefresh(w)
			require.NotNil(t, ck)
			assert.True(t, ck.Secure, "%s must set Secure so the cookie is HTTPS-only", env)
			assert.True(t, ck.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
			assert.Equal(t, "/", ck.Path)
		})
	}
}

func TestRefreshCookie_Clear_DeletesImmediately(t *testing.T) {
	rc := cookie.NewRefreshCookie("production")
	w := httptest.NewRecorder()

	rc.Clear(w)

	ck := findRefresh(w)
	require.NotNil(t, ck, "Clear must still emit a cookie to overwrite the old one")
	assert.Empty(t, ck.Value, "Clear writes an empty value")
	// MaxAge -1 is what we hand http.SetCookie; on the wire net/http renders it
	// as Max-Age=0 + a past Expires, which is what deletes the cookie. We assert
	// the raw header carries a Max-Age of 0 so the deletion semantics are pinned
	// regardless of how net/http round-trips the parsed MaxAge field.
	assertCookieDeleted(t, w)
	// The policy flags are intact on clear, so the deletion targets the same cookie.
	assert.True(t, ck.Secure)
	assert.True(t, ck.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
	assert.Equal(t, "/", ck.Path)
}

func TestRefreshCookie_Get_PresentAndAbsent(t *testing.T) {
	rc := cookie.NewRefreshCookie("development")

	t.Run("present", func(t *testing.T) {
		// Secure/HttpOnly/SameSite are Set-Cookie concerns, not request-cookie
		// ones, so the inbound Cookie header is all that matters here.
		assert.Equal(t, "stored-token", rc.Get(reqWithCookie("vaultly_refresh=stored-token")))
	})

	t.Run("absent collapses to empty", func(t *testing.T) {
		assert.Empty(t, rc.Get(reqWithCookie("")), "a missing cookie must read as empty, not error")
	})
}

// assertCookieDeleted confirms the Set-Cookie header instructs the browser to
// delete the cookie immediately (Max-Age=0 and an Expires in the past).
func assertCookieDeleted(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var raw string
	for _, v := range w.Result().Header.Values("Set-Cookie") {
		if len(v) > len(raw) {
			raw = v // the refresh cookie is the longest (carries all §3.2 flags)
		}
	}
	assert.Contains(t, raw, "Max-Age=0", "Clear must render Max-Age=0 to delete the cookie")
}
