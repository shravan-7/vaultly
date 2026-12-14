package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// allowedHandler short-circuits the chain so the test only inspects what the
// CORS middleware writes to the response headers.
var allowedHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

func TestCORS_VaryOrigin(t *testing.T) {
	mw := CORS([]string{"https://app.example.com"})

	t.Run("allowed origin echoes and varies by Origin", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
		req.Header.Set("Origin", "https://app.example.com")
		mw(allowedHandler).ServeHTTP(rec, req)

		h := rec.Header()
		assert.Equal(t, "https://app.example.com", h.Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", h.Get("Access-Control-Allow-Credentials"))
		assert.Contains(t, h.Values("Vary"), "Origin")
	})

	t.Run("disallowed origin still varies by Origin", func(t *testing.T) {
		// A credentialed cross-origin request always carries an Origin header;
		// the response must vary by Origin even when this origin is rejected,
		// or a shared cache could serve an earlier allowed-origin response.
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
		req.Header.Set("Origin", "https://evil.example.com")
		mw(allowedHandler).ServeHTTP(rec, req)

		h := rec.Header()
		assert.Empty(t, h.Get("Access-Control-Allow-Origin"))
		assert.Contains(t, h.Values("Vary"), "Origin")
	})

	t.Run("no Origin header gets no CORS or Vary", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
		mw(allowedHandler).ServeHTTP(rec, req)

		h := rec.Header()
		assert.Empty(t, h.Get("Access-Control-Allow-Origin"))
		assert.Empty(t, h.Values("Vary"))
	})
}

// The browser can read Retry-After and the rate limit headers only if they
// are exposed: the web app uses them to say how long to wait after a 429.
func TestCORS_ExposesRateLimitHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.Header.Set("Origin", "https://app.example.com")
	CORS([]string{"https://app.example.com"})(allowedHandler).ServeHTTP(rec, req)

	exposed := rec.Header().Get("Access-Control-Expose-Headers")
	for _, h := range []string{"Retry-After", HeaderRateLimitLimit, HeaderRateLimitRemaining, HeaderRateLimitReset} {
		assert.Contains(t, exposed, h)
	}
}
