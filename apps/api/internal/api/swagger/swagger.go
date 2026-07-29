// Package swagger serves the hand-written OpenAPI spec and the Swagger UI.
//
// Two static assets are compiled in via //go:embed: openapi.yaml (the API
// contract) and index.html (a Swagger UI shell that loads swagger-ui-bundle
// from a CDN and points it at the spec). No swagger/OpenAPI Go library is used
// — the spec is authored by hand and served verbatim, mirroring the
// migrations/embed.go asset pattern.
//
// The router mounts these handlers at GET /docs (the UI) and
// GET /docs/openapi.yaml (the spec) only when documentation is enabled, i.e.
// outside production (see router.Setup's enableDocs flag).
package swagger

import (
	_ "embed"
	"net/http"
)

// specYAML is the hand-written OpenAPI 3.1 document. Embedding it into a
// []byte (rather than embed.FS.ReadFile at runtime) removes the error path
// entirely: //go:embed of a named file into a byte slice is a compile-time
// check, so a missing file fails the build, not a request.
//
//go:embed openapi.yaml
var specYAML []byte

// indexHTML is the Swagger UI shell. It pins a specific swagger-ui-dist
// version and carries Subresource Integrity hashes on its <script>/<link>
// tags; the only runtime bytes served are this static HTML.
//
//go:embed index.html
var indexHTML []byte

// Handler serves the OpenAPI spec and the Swagger UI shell. It holds no state
// — both assets are fixed at build time — so it mirrors the field-less shape
// of handler.HealthHandler.
type Handler struct{}

// NewHandler returns a Handler. There are no dependencies to inject: the spec
// and HTML are compile-time assets (contrast with handler.NewHealthHandler,
// which takes a Pinger).
func NewHandler() *Handler { return &Handler{} }

// Spec serves GET /docs/openapi.yaml as application/yaml. Swagger UI fetches
// this URL to render the interactive docs.
func (h *Handler) Spec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(specYAML) //nolint:errcheck // response-body write failure is not actionable
}

// UI serves GET /docs — the Swagger UI HTML shell that loads swagger-ui-bundle
// from the CDN and points it at /docs/openapi.yaml.
func (h *Handler) UI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML) //nolint:errcheck // response-body write failure is not actionable
}
