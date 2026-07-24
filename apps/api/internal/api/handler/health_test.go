package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/shravan-7/vaultly/internal/api/handler"
)

// pingerStub satisfies handler.Pinger with a canned outcome.
type pingerStub struct {
	err error
}

func (p *pingerStub) Ping(context.Context) error { return p.err }

func init() { gin.SetMode(gin.TestMode) }

// Liveness is dependency-free: always 200, routed through the envelope.
func TestHealthHandler_GetHealth_OK(t *testing.T) {
	h := handler.NewHealthHandler(&pingerStub{})
	r := gin.New()
	r.GET("/healthz", h.GetHealth)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"ok"`)
	assert.Contains(t, w.Body.String(), `"data"`)
}

// Readiness is 200 when the datastore is reachable.
func TestHealthHandler_GetReady_ReadyWhenPingOK(t *testing.T) {
	h := handler.NewHealthHandler(&pingerStub{})
	r := gin.New()
	r.GET("/readyz", h.GetReady)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"status":"ready"`)
}

// Readiness is 503 when the datastore is unreachable, so traffic is withheld.
func TestHealthHandler_GetReady_UnavailableWhenPingFails(t *testing.T) {
	h := handler.NewHealthHandler(&pingerStub{err: errors.New("down")})
	r := gin.New()
	r.GET("/readyz", h.GetReady)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil))

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), `"error"`)
}
