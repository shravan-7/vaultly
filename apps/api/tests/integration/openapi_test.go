//go:build integration

package integration

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// Slice 8.4: the OpenAPI document covers every route the CLI uses, and so
// every route the GitHub Action uses (it runs the CLI). The suite's server
// records the route each request from the CLI it built matched, by its
// User-Agent; every test that runs the CLI checks, as it ends, that all of
// them are in openapi.yaml. A new call in the CLI that a test runs is
// caught without a list to keep.

// builtCLI is how the CLI cliBinary builds (version 0.0.0-it) introduces
// itself; requests a test makes in the CLI's name aren't the CLI's.
const builtCLI = "vaultly-cli/0.0.0-it "

// routeRecorder keeps the routes the CLI has called: all of them, and,
// for a test that asks (tap), those called while it runs.
type routeRecorder struct {
	mu      sync.Mutex
	seen    map[string]bool
	taps    map[int]map[string]bool
	nextTap int
}

func newRouteRecorder() *routeRecorder {
	return &routeRecorder{seen: map[string]bool{}, taps: map[int]map[string]bool{}}
}

// cliRoutes records for the suite's server (main_test.go).
var cliRoutes = newRouteRecorder()

// wrap records around the router. chi fills a route context it finds
// already in the request rather than making its own, so the pattern it
// matched ("/api/v1/vaults/{id}/secrets/{sid}") is readable after.
func (rr *routeRecorder) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.UserAgent(), builtCLI) {
			next.ServeHTTP(w, r)
			return
		}
		rctx := chi.NewRouteContext()
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx)))
		if pattern := rctx.RoutePattern(); pattern != "" {
			route := r.Method + " " + pattern
			rr.mu.Lock()
			rr.seen[route] = true
			for _, tap := range rr.taps {
				tap[route] = true
			}
			rr.mu.Unlock()
		}
	})
}

// routes is every "METHOD /path" the CLI has called so far.
func (rr *routeRecorder) routes() []string {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	return sortedKeys(rr.seen)
}

// tap starts collecting the routes called from now on; the function it
// returns stops and gives them.
func (rr *routeRecorder) tap() func() []string {
	tap := map[string]bool{}
	rr.mu.Lock()
	id := rr.nextTap
	rr.nextTap++
	rr.taps[id] = tap
	rr.mu.Unlock()
	return func() []string {
		rr.mu.Lock()
		defer rr.mu.Unlock()
		delete(rr.taps, id)
		return sortedKeys(tap)
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// documentedRoutes is every "METHOD /path" in openapi.yaml, with path
// parameters as {} (the spec and the router may name them differently).
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "api", "swagger", "openapi.yaml"))
	require.NoError(t, err)
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &spec))
	out := map[string]bool{}
	for path, ops := range spec.Paths {
		for method := range ops {
			out[strings.ToUpper(method)+" "+pathParam.ReplaceAllString(path, "{}")] = true
		}
	}
	return out
}

// assertCLIRoutesDocumented fails t if the CLI has called a route that
// openapi.yaml doesn't describe.
func assertCLIRoutesDocumented(t *testing.T) {
	t.Helper()
	documented := documentedRoutes(t)
	for _, route := range cliRoutes.routes() {
		method, path, _ := strings.Cut(route, " ")
		assert.True(t, documented[method+" "+pathParam.ReplaceAllString(path, "{}")],
			"the CLI calls %s, which openapi.yaml doesn't describe (docs/API_STABILITY.md)", route)
	}
}

// The recorder sees routes, and the check fails on one the spec lacks.
// It records into its own recorder, never the suite's.
func TestOpenAPI_CLIRouteRecorder(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/vaults/{vaultID}/secrets/{secretID}", func(http.ResponseWriter, *http.Request) {})
		r.Get("/not-in-the-spec", func(http.ResponseWriter, *http.Request) {})
	})
	rec := newRouteRecorder()
	h := rec.wrap(r)
	call := func(path, userAgent string) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
		require.NoError(t, err)
		req.Header.Set("User-Agent", userAgent)
		h.ServeHTTP(discard{}, req)
	}
	call("/api/v1/not-in-the-spec", builtCLI+"(Linux; amd64)")
	called := rec.tap()
	call("/api/v1/vaults/a/secrets/b", builtCLI+"(Linux; amd64)")
	call("/api/v1/vaults/a/secrets/c", "vaultly-cli/0.0.0-test (Linux; amd64)") // not the built CLI

	assert.Equal(t, []string{"GET /api/v1/not-in-the-spec", "GET /api/v1/vaults/{vaultID}/secrets/{secretID}"}, rec.routes())
	assert.Equal(t, []string{"GET /api/v1/vaults/{vaultID}/secrets/{secretID}"}, called(), "only what came after the tap")

	documented := documentedRoutes(t)
	assert.True(t, documented["GET /api/v1/vaults/{}/secrets/{}"], "named differently, the same route")
	assert.False(t, documented["GET /api/v1/not-in-the-spec"])
}

type discard struct{}

func (discard) Header() http.Header         { return http.Header{} }
func (discard) Write(b []byte) (int, error) { return len(b), nil }
func (discard) WriteHeader(int)             {}
