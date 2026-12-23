package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/shravan-7/vaultly/internal/api/handler"
)

// The re-verification gate fails closed (Slice 4.4): without it, Setup
// refuses to build a router that would let sensitive actions through.
func TestSetup_RequiresTheReverifyGate(t *testing.T) {
	_, err := Setup(&Handlers{}, Middleware{}, RateLimits{}, zap.NewNop(), zap.NewNop(), nil, nil, false)
	require.ErrorIs(t, err, errReverifyUnwired)
}

// So does the two-factor gate for owners and admins (Slice 4.5).
func TestSetup_RequiresTheManagerTwoFactorGates(t *testing.T) {
	pass := func(next http.Handler) http.Handler { return next }
	_, err := Setup(&Handlers{Reverify: &handler.ReverifyHandler{}}, Middleware{Reverified: pass}, RateLimits{}, zap.NewNop(), zap.NewNop(), nil, nil, false)
	require.ErrorIs(t, err, errManagerTwoFactorUnwired)
}

// What no route answers is in the API's own error format.
func TestUnroutedAnswers(t *testing.T) {
	r := chi.NewRouter()
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed(r))
	ok := func(http.ResponseWriter, *http.Request) {}
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/vaults/{id}", ok)
		r.Delete("/vaults/{id}", ok)
	})
	serve := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody))
		return rec
	}

	for _, path := range []string{"/nope", "/api/v1/nope"} {
		rec := serve(http.MethodGet, path)
		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Contains(t, rec.Body.String(), `"code":"not_found"`)
	}
	rec := serve(http.MethodPost, "/api/v1/vaults/1")
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"method_not_allowed"`)
	assert.Equal(t, []string{"GET", "DELETE"}, rec.Header().Values("Allow"))
}

func TestAccessLevel(t *testing.T) {
	assert.Equal(t, zapcore.DebugLevel, accessLevel("/readyz", http.StatusOK))
	assert.Equal(t, zapcore.ErrorLevel, accessLevel("/readyz", http.StatusServiceUnavailable))
	assert.Equal(t, zapcore.InfoLevel, accessLevel("/api/v1/vaults", http.StatusNotFound))
	assert.Equal(t, zapcore.ErrorLevel, accessLevel("/api/v1/vaults", http.StatusInternalServerError))
}
