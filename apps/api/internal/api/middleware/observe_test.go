package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/api/middleware"
	"github.com/shravan-7/vaultly/internal/service"
)

type requestLog struct {
	method, route string
	status        int
	streamed      bool
}

type recorder struct {
	inFlight int
	done     []requestLog
	limited  []string
}

func (r *recorder) RequestStarted() func() {
	r.inFlight++
	return func() { r.inFlight-- }
}

func (r *recorder) RequestDone(method, route string, status int, _ time.Duration, streamed bool) {
	r.done = append(r.done, requestLog{method, route, status, streamed})
}

func (r *recorder) RateLimited(scope string) { r.limited = append(r.limited, scope) }

// counter is a rate-limit store that counts in process.
type counter map[string]int64

func (c counter) Hit(_ context.Context, key string, window time.Duration) (int64, time.Time, error) {
	c[key]++
	return c[key], time.Now().Add(window), nil
}

func observed(rec *recorder) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Observe(rec))
	r.Use(chimw.Recoverer)
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/share/{token}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
		r.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
		r.Get("/code", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
		r.With(middleware.RateLimit(counter{}, "auth", 1, time.Minute, zap.NewNop())).
			Get("/limited", func(http.ResponseWriter, *http.Request) {})
		r.Get("/events", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_ = http.NewResponseController(w).Flush()
		})
	})
	return r
}

func TestObserve(t *testing.T) {
	cases := []struct {
		name, method, path string
		want               requestLog
	}{
		{"by its pattern, not its path", http.MethodGet, "/api/v1/share/s3cret-token", requestLog{http.MethodGet, "/api/v1/share/{token}", 200, false}},
		{"a panic's 500", http.MethodGet, "/api/v1/panic", requestLog{http.MethodGet, "/api/v1/panic", 500, false}},
		{"no such route", http.MethodGet, "/made/up", requestLog{http.MethodGet, "unmatched", 404, false}},
		{"no such route under the API", http.MethodGet, "/api/v1/made/up", requestLog{http.MethodGet, "unmatched", 404, false}},
		{"a made-up method", "BREW", "/made/up", requestLog{"OTHER", "unmatched", 405, false}},
		{"a stream, which can still flush", http.MethodGet, "/api/v1/events", requestLog{http.MethodGet, "/api/v1/events", 200, true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{}
			w := httptest.NewRecorder()
			observed(rec).ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), tc.method, tc.path, http.NoBody))
			assert.Equal(t, []requestLog{tc.want}, rec.done)
			assert.Zero(t, rec.inFlight)
			assert.Equal(t, tc.want.streamed, w.Flushed)
		})
	}
}

func TestObserve_NamesTheLimit(t *testing.T) {
	rec := &recorder{}
	h := observed(rec)
	for _, path := range []string{"/api/v1/limited", "/api/v1/limited", "/api/v1/code"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody))
	}
	assert.Equal(t, []string{"auth", "action"}, rec.limited)
}

type refuseTokens struct{}

func (refuseTokens) Authenticate(context.Context, string) (service.ServiceTokenIdentity, error) {
	return service.ServiceTokenIdentity{}, service.ErrInvalidServiceToken
}

// Every limit with a name of its own is counted under it.
func TestObserve_TokenFailures(t *testing.T) {
	rec := &recorder{}
	budget := middleware.NewFailureBudget(counter{}, middleware.LimitTokenFailures, 1, time.Minute, zap.NewNop())
	auth := middleware.NewAuthMiddleware(nil, nil).WithServiceTokens(refuseTokens{})
	h := middleware.Observe(rec)(auth.RequireAuthOrServiceToken(budget)(http.NotFoundHandler()))
	for range 3 { // refused, over the budget, then blocked before any lookup
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
		req.Header.Set("Authorization", "Bearer "+service.ServiceTokenPrefix+"bad")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	assert.Equal(t, []string{"token-fail", "token-fail"}, rec.limited)
}

func TestObserve_AbortedIsNotOK(t *testing.T) {
	rec := &recorder{}
	h := middleware.Observe(rec)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	assert.Panics(t, func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody))
	})
	require.Len(t, rec.done, 1)
	assert.Equal(t, http.StatusInternalServerError, rec.done[0].status)
	assert.Zero(t, rec.inFlight)
}

// Traces leave the instance: no path (it may hold a share link's token), and
// a caller's traceparent doesn't decide the trace's id.
func TestObserve_Traces(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	const theirs = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/share/s3cret-token?code=hush", http.NoBody)
	req.Header.Set("Traceparent", "00-"+theirs+"-00f067aa0ba902b7-01")
	observed(&recorder{}).ServeHTTP(httptest.NewRecorder(), req)
	// A health check has no trace.
	observed(&recorder{}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", http.NoBody))

	ended := spans.Ended()
	require.Len(t, ended, 1)
	span := ended[0]
	assert.Equal(t, "GET /api/v1/share/{token}", span.Name())
	assert.NotEqual(t, theirs, span.SpanContext().TraceID().String())
	assert.False(t, span.Parent().IsValid())
	require.Len(t, span.Links(), 1)
	assert.Equal(t, theirs, span.Links()[0].SpanContext.TraceID().String())
	for _, a := range span.Attributes() {
		assert.NotContains(t, a.Value.String(), "s3cret")
		assert.NotContains(t, a.Value.String(), "hush")
	}
}
