package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/shravan-7/vaultly/internal/tracing"
)

// RequestRecorder counts requests; *metrics.API satisfies it.
type RequestRecorder interface {
	RequestStarted() (ended func())
	RequestDone(method, route string, status int, took time.Duration, streamed bool)
	RateLimited(scope string)
}

// routeUnmatched is a request no route matched. Its path isn't used: anyone
// could then make up as many as they like.
const routeUnmatched = "unmatched"

// The limits a request can be refused by, as the metrics name them.
const (
	LimitAuth          = "auth"
	LimitUser          = "user"
	LimitToken         = "token"
	LimitTokenFailures = "token-fail"
	LimitHealth        = "health"
	LimitStreams       = "streams"
	// LimitAction is one action's own limit (codes and invites sent, wrong
	// passwords), which doesn't name itself.
	LimitAction = "action"
)

// LimitScopes are all of them.
func LimitScopes() []string {
	return []string{LimitAuth, LimitUser, LimitToken, LimitTokenFailures, LimitHealth, LimitStreams, LimitAction}
}

type limitKey struct{}

// NoteLimit says which limit a request is about to be refused by, for the
// metrics. Without Observe it does nothing.
func NoteLimit(ctx context.Context, scope string) {
	if noted, ok := ctx.Value(limitKey{}).(*string); ok {
		*noted = scope
	}
}

// Observe counts every request in m and traces it (Slice 11.1, ADR-078),
// named by its route's pattern, never its path: paths hold ids and share
// links' tokens. Mount it outside everything that may answer.
func Observe(m RequestRecorder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer m.RequestStarted()()
			start := time.Now()
			method := knownMethod(r.Method)
			limit := LimitAction
			ctx := context.WithValue(r.Context(), limitKey{}, &limit)
			end := func(_, _ string, _ int) {}
			if !isProbe(r) {
				ctx, end = tracing.StartRequest(ctx, r.Header, method)
			}
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)

			// Deferred for http.ErrAbortHandler, which goes on through.
			finished := false
			defer func() {
				status := ww.Status()
				switch {
				case !finished:
					status = http.StatusInternalServerError // aborted: no whole answer
				case status == 0:
					status = http.StatusOK // what net/http sends for no answer
				}
				route := routePattern(ctx, status)
				end(method, route, status)
				streamed := ww.Header().Get("Content-Type") == "text/event-stream"
				m.RequestDone(method, route, status, time.Since(start), streamed)
				if status == http.StatusTooManyRequests {
					m.RateLimited(limit)
				}
			}()
			next.ServeHTTP(ww, r.WithContext(ctx))
			finished = true
		})
	}
}

// isProbe reports a health check. They come every few seconds, and their
// traces would bury the rest.
func isProbe(r *http.Request) bool {
	return r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
}

// routePattern is the pattern of the route that matched, e.g.
// /api/v1/secrets/{id}. chi fills it in while it routes, so a request
// refused on the way has the group it got to: /api/v1/workspaces/*.
func routePattern(ctx context.Context, status int) string {
	if rc := chi.RouteContext(ctx); rc != nil {
		p := rc.RoutePattern()
		if p != "" && (status != http.StatusNotFound || !strings.HasSuffix(p, "/*")) {
			return p
		}
	}
	return routeUnmatched
}

// knownMethod keeps made-up methods from becoming labels.
func knownMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	default:
		return "OTHER"
	}
}
