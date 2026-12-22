package middleware

import (
	"context"
	"net/http"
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

const (
	// routeUnmatched is a request no route matched. Its path isn't used:
	// anyone could then make up as many as they like.
	routeUnmatched = "unmatched"
	// limitAction is a refusal by one action's own limit (codes and invites
	// sent, wrong passwords), which doesn't name itself.
	limitAction = "action"
)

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
			limit := limitAction
			ctx, end := tracing.StartRequest(context.WithValue(r.Context(), limitKey{}, &limit), r.Header, method)
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)

			// Deferred for http.ErrAbortHandler, which goes on through.
			defer func() {
				route, status := routePattern(ctx), ww.Status()
				if status == 0 {
					status = http.StatusOK // what net/http sends for no answer
				}
				end(method, route, status)
				streamed := ww.Header().Get("Content-Type") == "text/event-stream"
				m.RequestDone(method, route, status, time.Since(start), streamed)
				if status == http.StatusTooManyRequests {
					m.RateLimited(limit)
				}
			}()
			next.ServeHTTP(ww, r.WithContext(ctx))
		})
	}
}

// routePattern is the pattern of the route that matched, e.g.
// /api/v1/secrets/{id}. chi fills it in while it routes.
func routePattern(ctx context.Context) string {
	if rc := chi.RouteContext(ctx); rc != nil {
		if p := rc.RoutePattern(); p != "" {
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
