package jobs_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/jobs"
)

type fakeInspector struct {
	down bool
}

var errRedisDown = errors.New("redis down")

func (f fakeInspector) Queues() ([]string, error) { return []string{"low", "critical"}, nil }

func (f fakeInspector) GetQueueInfo(q string) (*asynq.QueueInfo, error) {
	return &asynq.QueueInfo{Queue: q, Pending: 2, Archived: 1, Failed: 3, Latency: time.Second}, nil
}

func (f fakeInspector) Servers() ([]*asynq.ServerInfo, error) {
	if f.down {
		return nil, errRedisDown
	}
	return []*asynq.ServerInfo{{Status: "active", Concurrency: 10}}, nil
}

func (f fakeInspector) SchedulerEntries() ([]*asynq.SchedulerEntry, error) {
	return []*asynq.SchedulerEntry{
		{Spec: "@daily", Task: jobs.NewPurgeExpiredTokensTask()},
		{Spec: "@daily", Task: jobs.NewExpireSecretsTask()},
	}, nil
}

func TestReadHealth(t *testing.T) {
	h := jobs.ReadHealth(fakeInspector{})
	assert.Empty(t, h.Error)
	require.Len(t, h.Workers, 1)
	assert.Equal(t, 10, h.Workers[0].Concurrency)
	require.Len(t, h.Queues, 2)
	assert.Equal(t, "critical", h.Queues[0].Name, "sorted")
	assert.Equal(t, 1, h.Queues[0].Archived)
	assert.Equal(t, 3, h.Queues[0].FailedToday)
	require.Len(t, h.Schedules, 2)
	assert.Equal(t, jobs.TypeExpireSecrets, h.Schedules[0].Task, "sorted by task")

	down := jobs.ReadHealth(fakeInspector{down: true})
	assert.NotEmpty(t, down.Error)
	assert.NotContains(t, down.Error, "redis down", "a fixed message, not the driver's")
}
