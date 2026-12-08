package cookie_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/cookie"
)

// The binding cookie is HttpOnly, Lax (sent on the navigation back from
// Google), scoped to the sign-in endpoints, and Secure outside development.
func TestOAuthBinding_Attributes(t *testing.T) {
	for env, secure := range map[string]bool{"development": false, "staging": true, "production": true} {
		w := httptest.NewRecorder()
		cookie.NewOAuthBinding(env).Set(w, "v", 10*time.Minute)
		cookies := w.Result().Cookies()
		require.Len(t, cookies, 1)
		c := cookies[0]
		assert.Equal(t, cookie.OAuthBindingCookieName, c.Name)
		assert.True(t, c.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, c.SameSite)
		assert.Equal(t, "/api/v1/auth/oauth", c.Path)
		assert.Equal(t, 600, c.MaxAge)
		assert.Equal(t, secure, c.Secure, env)
	}
	r := reqWithCookie(cookie.OAuthBindingCookieName + "=abc")
	assert.Equal(t, "abc", cookie.NewOAuthBinding("production").Get(r))
	assert.Empty(t, cookie.NewOAuthBinding("production").Get(reqWithCookie("")))
}
