package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
)

func TestRequestID(t *testing.T) {
	serve := func(sent string) (seen, returned string) {
		h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			seen = chimw.GetReqID(r.Context())
		}))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		if sent != "" {
			req.Header.Set(HeaderRequestID, sent)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return seen, rec.Header().Get(HeaderRequestID)
	}

	seen, returned := serve("")
	assert.Len(t, seen, 24)
	assert.Equal(t, seen, returned)
	again, _ := serve("")
	assert.NotEqual(t, seen, again)

	seen, returned = serve("proxy/7f3a-01")
	assert.Equal(t, "proxy/7f3a-01", seen, "a proxy's id is kept")
	assert.Equal(t, seen, returned)

	for _, bad := range []string{"a b", "a\x1b[2J", `"`, strings.Repeat("a", 129)} {
		seen, returned = serve(bad)
		assert.Len(t, seen, 24, "%q is replaced", bad)
		assert.Equal(t, seen, returned)
	}
}
