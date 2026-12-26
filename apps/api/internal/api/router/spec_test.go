package router

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/api/swagger"
	"github.com/shravan-7/vaultly/internal/pkg/jwt"
)

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// The API's stability promise is about what openapi.yaml describes, so every
// route is in it, and nothing else is. Parameters may have other names there.
func TestEveryRouteIsInTheSpec(t *testing.T) {
	var routed []string
	require.NoError(t, chi.Walk(everything(t), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/docs") {
			route = strings.TrimSuffix(route, "/")
			routed = append(routed, method+" "+pathParam.ReplaceAllString(route, "{}"))
		}
		return nil
	}))

	rec := httptest.NewRecorder()
	swagger.NewHandler().Spec(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	var described []string
	path := ""
	paths := false
	for line := range strings.Lines(rec.Body.String()) {
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "paths:":
			paths = true
		case line != "" && line[0] != ' ' && line[0] != '#':
			paths = false
		case paths && strings.HasPrefix(line, "  /"):
			path = pathParam.ReplaceAllString(strings.TrimSuffix(strings.TrimSpace(line), ":"), "{}")
		case paths && regexp.MustCompile(`^ {4}(get|post|put|patch|delete):`).MatchString(line):
			described = append(described, strings.ToUpper(strings.Split(strings.TrimSpace(line), ":")[0])+" "+path)
		}
	}
	sort.Strings(routed)
	sort.Strings(described)
	require.Greater(t, len(routed), 100)
	missing, extra := difference(routed, described), difference(described, routed)
	assert.Empty(t, missing, "routes that openapi.yaml doesn't describe")
	assert.Empty(t, extra, "in openapi.yaml, but there's no such route")
}

// everything is the router with every optional part. Its handlers can't
// answer, only be found.
func everything(t *testing.T) chi.Router {
	t.Helper()
	h := allHandlers()
	pass := func(next http.Handler) http.Handler { return next }
	mw := Middleware{
		Auth: middleware.NewAuthMiddleware(&jwt.Manager{}, nil), Workspace: pass, Verified: pass,
		Reverified: pass, ManagerTwoFactor: pass, ManagerTwoFactorPath: pass, OwnerTwoFactor: pass,
	}
	limits := RateLimits{Auth: pass, User: pass}
	r, err := Setup(h, mw, limits, zap.NewNop(), zap.NewNop(), nil, nil, false)
	require.NoError(t, err)
	routes, ok := r.(chi.Router)
	require.True(t, ok)
	return routes
}

func allHandlers() *Handlers {
	h := &Handlers{}
	v := reflect.ValueOf(h).Elem()
	for i := range v.NumField() {
		if f := v.Field(i); f.Kind() == reflect.Pointer {
			f.Set(reflect.New(f.Type().Elem()))
		}
	}
	return h
}

func difference(a, b []string) []string {
	in := map[string]bool{}
	for _, s := range b {
		in[s] = true
	}
	var out []string
	for _, s := range a {
		if !in[s] {
			out = append(out, s)
		}
	}
	return out
}
