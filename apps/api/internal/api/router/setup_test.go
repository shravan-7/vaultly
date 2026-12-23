package router

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/api/handler"
	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/pkg/apperrors"
	"github.com/shravan-7/vaultly/pkg/response"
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

// Why a request failed is in its log line, through whatever wraps the
// response, and never in the answer.
func TestAccessLog_SaysWhyARequestFailed(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	serve := func(ctx context.Context, cause error) (*httptest.ResponseRecorder, observer.LoggedEntry) {
		h := middleware.RequestID(accessLog(zap.New(core))(middleware.Recover(zap.NewNop())(http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				response.Error(w, apperrors.Internal(cause, "Failed to list vaults."))
			}))))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/vaults", http.NoBody))
		all := logs.TakeAll()
		require.Len(t, all, 1)
		return rec, all[0]
	}

	rec, entry := serve(t.Context(), errors.New("connection refused"))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "connection refused")
	assert.Equal(t, zapcore.ErrorLevel, entry.Level)
	assert.Equal(t, "connection refused", entry.ContextMap()["error"])
	assert.Equal(t, rec.Header().Get(middleware.HeaderRequestID), entry.ContextMap()["request_id"])

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	_, entry = serve(gone, fmt.Errorf("list vaults: %w", context.Canceled))
	assert.Equal(t, zapcore.InfoLevel, entry.Level, "the client leaving isn't the server's fault")
}
