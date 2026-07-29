package swagger_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/shravan-7/vaultly/internal/api/swagger"
)

// The spec handler serves the embedded OpenAPI YAML as application/yaml. The
// marker assertions prove the real spec is served (not an empty/stub file) and
// that the embed resolved at build time.
func TestHandler_Spec(t *testing.T) {
	h := swagger.NewHandler()
	w := httptest.NewRecorder()

	h.Spec(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/docs/openapi.yaml", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "application/yaml")
	assert.NotEmpty(t, w.Body.String())
	assert.Contains(t, w.Body.String(), "openapi: 3.1")
	assert.Contains(t, w.Body.String(), "/api/v1/auth/login")
}

// The UI handler serves the embedded HTML shell as text/html, with the absolute
// spec URL the shell points Swagger UI at.
func TestHandler_UI(t *testing.T) {
	h := swagger.NewHandler()
	w := httptest.NewRecorder()

	h.UI(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/docs", nil))

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, w.Body.String(), "swagger-ui")
	assert.Contains(t, w.Body.String(), "/docs/openapi.yaml")
}
