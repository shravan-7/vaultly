//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/metrics"
)

func scrapeMetrics(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

// Slice 11.1: the real router's requests are counted by route, a share
// link's token stays out of it, and a refusal names its limit.
func TestMetrics_API(t *testing.T) {
	srv := httptest.NewServer(app.buildRouter("metrics-auth", 1, 100))
	defer srv.Close()
	for _, want := range []int{http.StatusNotFound, http.StatusTooManyRequests} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/v1/share", http.NoBody)
		require.NoError(t, err)
		withShareToken("not-a-real-token")(req)
		resp, err := app.client.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, want, resp.StatusCode)
	}

	out := scrapeMetrics(t, app.metrics.Handler())
	assert.Contains(t, out, `vaultly_http_requests_total{method="GET",route="/api/v1/share",status="429"}`)
	assert.Contains(t, out, `vaultly_rate_limit_refusals_total{scope="metrics-auth"} 1`)
	assert.Contains(t, out, `vaultly_db_pool_connections{state="idle"}`)
	assert.NotContains(t, out, "not-a-real-token")
}

// The queues are read from the Redis the worker uses, one nothing was ever
// put on included.
func TestMetrics_WorkerQueues(t *testing.T) {
	redisOpt, err := asynq.ParseRedisURI(app.redisURL)
	require.NoError(t, err)
	client := asynq.NewClient(redisOpt)
	t.Cleanup(func() { _ = client.Close() })
	inspector := asynq.NewInspectorFromRedisClient(app.redis)
	const queue = "metrics-test"
	_, err = client.Enqueue(jobs.NewPurgeExpiredTokensTask(), asynq.Queue(queue), asynq.ProcessIn(time.Hour))
	require.NoError(t, err)
	t.Cleanup(func() { _ = inspector.DeleteQueue(queue, true) })

	out := scrapeMetrics(t, metrics.NewWorker("test", app.pool, inspector, []string{queue, "never-used"}, jobs.TaskTypes()).Handler())
	assert.Contains(t, out, `vaultly_queue_up 1`)
	assert.Contains(t, out, `vaultly_queue_tasks{queue="metrics-test",state="scheduled"} 1`)
	assert.Contains(t, out, `vaultly_queue_tasks{queue="never-used",state="pending"} 0`)
}
