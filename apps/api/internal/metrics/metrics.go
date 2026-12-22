// Package metrics is what the API and the worker count about themselves, in
// Prometheus's format (Slice 11.1, ADR-078). Labels name kinds of things (a
// route's pattern, a job's type), never a person, a workspace or a path.
package metrics

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
)

// Metric names. Dashboards and alerts are built on them: changing one is a
// breaking change for operators.
const (
	nameBuildInfo       = "vaultly_build_info"
	nameHTTPRequests    = "vaultly_http_requests_total"
	nameHTTPDuration    = "vaultly_http_request_duration_seconds"
	nameHTTPInFlight    = "vaultly_http_requests_in_flight"
	nameRateLimited     = "vaultly_rate_limit_refusals_total"
	nameJobRuns         = "vaultly_job_runs_total"
	nameJobDuration     = "vaultly_job_duration_seconds"
	nameQueueUp         = "vaultly_queue_up"
	nameQueueTasks      = "vaultly_queue_tasks"
	nameQueueLatency    = "vaultly_queue_latency_seconds"
	nameDBConns         = "vaultly_db_pool_connections"
	nameDBMaxConns      = "vaultly_db_pool_max_connections"
	nameDBAcquires      = "vaultly_db_pool_acquires_total"
	nameDBAcquireWaits  = "vaultly_db_pool_acquire_waits_total"
	nameDBAcquireWaited = "vaultly_db_pool_acquire_seconds_total"
)

// Label names.
const (
	labelMethod = "method"
	labelRoute  = "route"
	labelStatus = "status"
	labelScope  = "scope"
	// Not "job": Prometheus gives every scraped series that label itself.
	labelTask   = "task"
	labelResult = "result"
	labelQueue  = "queue"
	labelState  = "state"
)

// Results of a job's run.
const (
	resultOK    = "ok"
	resultError = "error"
)

// newRegistry holds what every Vaultly process reports: its version, the Go
// runtime and the process itself.
func newRegistry(version string) *prometheus.Registry {
	reg := prometheus.NewRegistry()
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: nameBuildInfo, Help: "Always 1; the label is the running version.",
	}, []string{"version"})
	build.WithLabelValues(version).Set(1)
	reg.MustRegister(build, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return reg
}

// API is what the API counts.
type API struct {
	reg      *prometheus.Registry
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
	limited  *prometheus.CounterVec
}

// NewAPI returns the API's metrics, reading the database pool's from db.
// scopes are the limits a request can be refused by. They're reported from
// the start, at 0: Prometheus can't see an increase in a series whose first
// value is already 1.
func NewAPI(version string, db PoolStatter, scopes []string) *API {
	m := &API{
		reg: newRegistry(version),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: nameHTTPRequests, Help: "Requests answered, by method, route pattern and status.",
		}, []string{labelMethod, labelRoute, labelStatus}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: nameHTTPDuration, Help: "How long requests took, by method and route pattern. Leaves out live-update streams.",
			Buckets: prometheus.DefBuckets,
		}, []string{labelMethod, labelRoute}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: nameHTTPInFlight, Help: "Requests being answered, open live-update streams included.",
		}),
		limited: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: nameRateLimited, Help: "Requests refused with 429, by the limit they were over.",
		}, []string{labelScope}),
	}
	m.reg.MustRegister(m.requests, m.duration, m.inFlight, m.limited, newPoolCollector(db))
	for _, scope := range scopes {
		m.limited.WithLabelValues(scope)
	}
	return m
}

// RequestStarted counts a request under way; call the result when it ends.
func (m *API) RequestStarted() (ended func()) {
	m.inFlight.Inc()
	return m.inFlight.Dec
}

// RequestDone counts an answered request. A streamed one is counted, but its
// length says nothing about latency.
func (m *API) RequestDone(method, route string, status int, took time.Duration, streamed bool) {
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	if !streamed {
		m.duration.WithLabelValues(method, route).Observe(took.Seconds())
	}
}

// RateLimited counts a request refused by the limit named scope.
func (m *API) RateLimited(scope string) { m.limited.WithLabelValues(scope).Inc() }

// Handler serves the metrics.
func (m *API) Handler() http.Handler { return handler(m.reg) }

// Worker is what the worker counts.
type Worker struct {
	reg      *prometheus.Registry
	runs     *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// NewWorker returns the worker's metrics, reading the database pool's from
// db and the job queues' from queues. tasks are the task types it runs,
// reported from the start as NewAPI's scopes are.
func NewWorker(version string, db PoolStatter, queues QueueInspector, queueNames, tasks []string) *Worker {
	m := &Worker{
		reg: newRegistry(version),
		runs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: nameJobRuns, Help: "Job runs, retries included, by task type and result (ok or error).",
		}, []string{labelTask, labelResult}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: nameJobDuration, Help: "How long job runs took, by task type.",
			Buckets: []float64{.01, .05, .1, .5, 1, 5, 15, 60, 300, 900, 1800},
		}, []string{labelTask}),
	}
	m.reg.MustRegister(m.runs, m.duration, newPoolCollector(db), &queueCollector{in: queues, names: queueNames})
	for _, task := range tasks {
		m.runs.WithLabelValues(task, resultOK)
		m.runs.WithLabelValues(task, resultError)
	}
	return m
}

// JobDone counts a job's run.
func (m *Worker) JobDone(job string, ok bool, took time.Duration) {
	result := resultOK
	if !ok {
		result = resultError
	}
	m.runs.WithLabelValues(job, result).Inc()
	m.duration.WithLabelValues(job).Observe(took.Seconds())
}

// Handler serves the metrics.
func (m *Worker) Handler() http.Handler { return handler(m.reg) }

func handler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}

// Serve answers GET /metrics on addr in the background until stop is called.
// An empty addr serves nothing. There is no sign-in: addr must be one only
// the operator's network reaches.
func Serve(addr string, h http.Handler, log *zap.Logger) (stop func(), err error) {
	if addr == "" {
		return func() {}, nil
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen for metrics on %q: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", h)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second}
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Error("metrics server stopped", zap.Error(serveErr))
		}
	}()
	log.Info("metrics listening", zap.String("addr", ln.Addr().String()))
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := srv.Shutdown(ctx); stopErr != nil {
			log.Warn("stop metrics server", zap.Error(stopErr))
		}
	}, nil
}
