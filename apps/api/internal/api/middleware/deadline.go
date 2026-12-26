package middleware

import (
	"context"
	"net/http"
	"time"
)

// RequestDeadline is how long the API works on one request. It's under the
// server's write timeout (30 seconds), after which nobody would get the answer.
const RequestDeadline = 25 * time.Second

// Deadline ends a request's work when its time is up: a query that is still
// running is canceled, and gives its connection back. The limit is on the
// request, not in Postgres, where the worker's jobs may rightly take longer.
func Deadline(limit time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
