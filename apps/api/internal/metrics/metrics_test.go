package metrics_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/metrics"
)

// idlePool is a pool that never connects.
func idlePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none?pool_max_conns=7")
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func scrape(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

type queues struct {
	known []string
	info  map[string]*asynq.QueueInfo
	err   error
}

func (q queues) Queues() ([]string, error) { return q.known, q.err }

func (q queues) GetQueueInfo(name string) (*asynq.QueueInfo, error) { return q.info[name], nil }

func TestAPI_CountsRequests(t *testing.T) {
	m := metrics.NewAPI("1.2.3", idlePool(t), []string{"auth", "user"})
	ended := m.RequestStarted()
	m.RequestDone(http.MethodGet, "/api/v1/vaults/{id}", 200, 30*time.Millisecond, false)
	m.RequestDone(http.MethodGet, "/api/v1/events", 200, time.Minute, true)
	m.RateLimited("auth")

	out := scrape(t, m.Handler())
	assert.Contains(t, out, `vaultly_build_info{version="1.2.3"} 1`)
	assert.Contains(t, out, `vaultly_http_requests_total{method="GET",route="/api/v1/vaults/{id}",status="200"} 1`)
	assert.Contains(t, out, `vaultly_http_request_duration_seconds_count{method="GET",route="/api/v1/vaults/{id}"} 1`)
	assert.Contains(t, out, `vaultly_http_requests_in_flight 1`)
	assert.Contains(t, out, `vaultly_rate_limit_refusals_total{scope="auth"} 1`)
	assert.Contains(t, out, `vaultly_db_pool_max_connections 7`)
	assert.Contains(t, out, `vaultly_db_pool_connections{state="in_use"} 0`)
	// There before it first happens, or its first time wouldn't be seen.
	assert.Contains(t, out, `vaultly_rate_limit_refusals_total{scope="user"} 0`)
	// A stream is a request, but its length isn't latency.
	assert.Contains(t, out, `vaultly_http_requests_total{method="GET",route="/api/v1/events",status="200"} 1`)
	assert.NotContains(t, out, `vaultly_http_request_duration_seconds_count{method="GET",route="/api/v1/events"}`)

	ended()
	assert.Contains(t, scrape(t, m.Handler()), `vaultly_http_requests_in_flight 0`)
}

func TestWorker_CountsJobsAndReadsQueues(t *testing.T) {
	m := metrics.NewWorker("dev", idlePool(t), queues{
		known: []string{"critical"},
		info:  map[string]*asynq.QueueInfo{"critical": {Pending: 3, Archived: 1, Latency: 2 * time.Second}},
	}, []string{"critical", "low"}, []string{"email:send", "export:build"})
	m.JobDone("email:send", true, time.Second)
	m.JobDone("email:send", false, time.Second)

	out := scrape(t, m.Handler())
	assert.Contains(t, out, `vaultly_job_runs_total{result="ok",task="email:send"} 1`)
	assert.Contains(t, out, `vaultly_job_runs_total{result="error",task="email:send"} 1`)
	assert.Contains(t, out, `vaultly_job_duration_seconds_count{task="email:send"} 2`)
	assert.Contains(t, out, `vaultly_queue_up 1`)
	assert.Contains(t, out, `vaultly_queue_tasks{queue="critical",state="pending"} 3`)
	assert.Contains(t, out, `vaultly_queue_tasks{queue="critical",state="archived"} 1`)
	assert.Contains(t, out, `vaultly_queue_latency_seconds{queue="critical"} 2`)
	assert.Contains(t, out, `vaultly_job_runs_total{result="error",task="export:build"} 0`)
	// A queue nothing was ever put on is empty, not missing.
	assert.Contains(t, out, `vaultly_queue_tasks{queue="low",state="pending"} 0`)
}

// Without Redis the scrape still answers, and says so.
func TestWorker_QueuesUnreadable(t *testing.T) {
	m := metrics.NewWorker("dev", idlePool(t), queues{err: errors.New("no redis")}, []string{"critical"}, nil)
	out := scrape(t, m.Handler())
	assert.Contains(t, out, `vaultly_queue_up 0`)
	assert.NotContains(t, out, `vaultly_queue_tasks{`)
	assert.Contains(t, out, `vaultly_db_pool_max_connections`)
}

func TestServe(t *testing.T) {
	stop, err := metrics.Serve("", http.NotFoundHandler(), zap.NewNop())
	require.NoError(t, err)
	stop()

	_, err = metrics.Serve("256.0.0.1:1", http.NotFoundHandler(), zap.NewNop())
	require.ErrorContains(t, err, "listen for metrics")
}

// The address answers GET /metrics and nothing else.
func TestServe_OnlyMetrics(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	stop, err := metrics.Serve("127.0.0.1:0", metrics.NewAPI("dev", idlePool(t), nil).Handler(), zap.New(core))
	require.NoError(t, err)
	defer stop()
	base := "http://" + logs.FilterMessage("metrics listening").All()[0].ContextMap()["addr"].(string)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/metrics", http.StatusOK},
		{http.MethodPost, "/metrics", http.StatusMethodNotAllowed},
		{http.MethodGet, "/", http.StatusNotFound},
		{http.MethodGet, "/debug/pprof/", http.StatusNotFound},
	} {
		req, err := http.NewRequestWithContext(context.Background(), tc.method, base+tc.path, http.NoBody)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, tc.want, resp.StatusCode, tc.path)
	}
}

// Every metric the sample dashboard draws is one Vaultly has.
func TestDashboard_UsesMetricsThatExist(t *testing.T) {
	dashboard, err := os.ReadFile("../../../../deploy/grafana/vaultly-dashboard.json")
	require.NoError(t, err)
	api := metrics.NewAPI("dev", idlePool(t), nil)
	api.RequestDone(http.MethodGet, "/", 200, 0, false)
	api.RateLimited("auth")
	worker := metrics.NewWorker("dev", idlePool(t), queues{}, []string{"low"}, nil)
	worker.JobDone("x", true, 0)
	have := scrape(t, api.Handler()) + scrape(t, worker.Handler())

	used := regexp.MustCompile(`\b(vaultly|go|process)_[a-z_]+`).FindAllString(string(dashboard), -1)
	require.NotEmpty(t, used)
	for _, name := range used {
		assert.True(t, strings.Contains(have, "\n"+name+"{") || strings.Contains(have, "\n"+name+" "), "the dashboard uses %s", name)
	}
}
