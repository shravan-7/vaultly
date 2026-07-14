package cookie_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
)

// These tests pin the full §3.2 refresh-cookie policy (Secure/SameSite/HttpOnly/
// Path/MaxAge) at the module's interface. The handler tests (#4) only assert the
// cookie's name and MaxAge; the security flags themselves were previously
// untested. With the policy centralized here, the seam is where it is locked.

// newContext returns a gin.Context backed by an httptest recorder, ready for a
// Set/Clear/Get call. Get callers must attach c.Request themselves.
func newContext() (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	return c, w
}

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

func TestRefreshCookie_Set_DevelopmentRelaxesSecure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rc := cookie.NewRefreshCookie("development")
	ttl := 7 * 24 * time.Hour
	c, w := newContext()

	rc.Set(c, "dev-refresh-token", ttl)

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
	gin.SetMode(gin.TestMode)
	ttl := time.Hour

	for _, env := range []string{"staging", "production"} {
		t.Run(env, func(t *testing.T) {
			rc := cookie.NewRefreshCookie(env)
			c, w := newContext()

			rc.Set(c, env+"-token", ttl)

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
	gin.SetMode(gin.TestMode)
	rc := cookie.NewRefreshCookie("production")
	c, w := newContext()

	rc.Clear(c)

	ck := findRefresh(w)
	require.NotNil(t, ck, "Clear must still emit a cookie to overwrite the old one")
	assert.Equal(t, "", ck.Value, "Clear writes an empty value")
	assert.Equal(t, -1, ck.MaxAge, "MaxAge -1 tells the browser to delete the cookie now")
	// The policy flags are intact on clear, so the deletion targets the same cookie.
	assert.True(t, ck.Secure)
	assert.True(t, ck.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, ck.SameSite)
	assert.Equal(t, "/", ck.Path)
}

func TestRefreshCookie_Get_PresentAndAbsent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rc := cookie.NewRefreshCookie("development")

	t.Run("present", func(t *testing.T) {
		c, _ := newContext()
		c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		// Set the inbound Cookie header directly: Secure/HttpOnly/SameSite are
		// Set-Cookie concerns, not request-cookie ones, so no http.Cookie struct.
		c.Request.Header.Set("Cookie", "vaultly_refresh=stored-token")

		assert.Equal(t, "stored-token", rc.Get(c))
	})

	t.Run("absent collapses to empty", func(t *testing.T) {
		c, _ := newContext()
		c.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)

		assert.Equal(t, "", rc.Get(c), "a missing cookie must read as empty, not error")
	})
}
