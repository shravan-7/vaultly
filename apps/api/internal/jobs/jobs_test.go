package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/jobs"
)

type purgerStub struct {
	calls int
	err   error
}

func (p *purgerStub) PurgeExpiredTokens(context.Context) error {
	p.calls++
	return p.err
}

func TestPurgeTask_HasPurgeType(t *testing.T) {
	task := jobs.NewPurgeExpiredTokensTask()
	assert.Equal(t, jobs.TypePurgeExpiredTokens, task.Type())
}

func TestMux_RoutesPurgeTaskToPurger(t *testing.T) {
	purger := &purgerStub{}
	mux := jobs.NewMux(purger)

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewPurgeExpiredTokensTask()))
	assert.Equal(t, 1, purger.calls)
}

// A failed purge returns an error so asynq retries it with backoff.
func TestMux_PurgeFailureIsReturnedForRetry(t *testing.T) {
	purger := &purgerStub{err: errors.New("db down")}
	err := jobs.NewMux(purger).ProcessTask(context.Background(), jobs.NewPurgeExpiredTokensTask())
	require.Error(t, err)
	assert.ErrorContains(t, err, "db down")
}
