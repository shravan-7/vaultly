package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hibiken/asynq"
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

type expirerStub struct {
	calls int
	err   error
}

func (e *expirerStub) ExpireDueSecrets(context.Context) error {
	e.calls++
	return e.err
}

type sharePurgerStub struct {
	calls int
	err   error
}

func (s *sharePurgerStub) PurgeEndedShareLinks(context.Context) error {
	s.calls++
	return s.err
}

type emailStub struct {
	payloads [][]byte
	err      error
}

func (e *emailStub) SendEmail(_ context.Context, payload []byte) error {
	e.payloads = append(e.payloads, payload)
	return e.err
}

type vaultAccessStub struct {
	calls int
	err   error
}

func (v *vaultAccessStub) ExpireGrants(context.Context) error {
	v.calls++
	return v.err
}

func TestPurgeTask_HasPurgeType(t *testing.T) {
	task := jobs.NewPurgeExpiredTokensTask()
	assert.Equal(t, jobs.TypePurgeExpiredTokens, task.Type())
	assert.Equal(t, jobs.TypeExpireSecrets, jobs.NewExpireSecretsTask().Type())
	assert.Equal(t, jobs.TypePurgeEndedShareLinks, jobs.NewPurgeEndedShareLinksTask().Type())
	assert.Equal(t, jobs.TypeSendEmail, jobs.NewSendEmailTask([]byte("x")).Type())
	assert.Equal(t, jobs.TypeExpireVaultAccess, jobs.NewExpireVaultAccessTask().Type())
}

func TestMux_RoutesEachTaskToItsHandler(t *testing.T) {
	purger, expirer, shares, email, access := &purgerStub{}, &expirerStub{}, &sharePurgerStub{}, &emailStub{}, &vaultAccessStub{}
	mux := jobs.NewMux(&jobs.Handlers{Tokens: purger, Secrets: expirer, ShareLinks: shares, Email: email, VaultAccess: access})

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewPurgeExpiredTokensTask()))
	assert.Equal(t, 1, purger.calls)
	assert.Equal(t, 0, expirer.calls)

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewExpireSecretsTask()))
	assert.Equal(t, 1, expirer.calls)
	assert.Equal(t, 1, purger.calls)

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewPurgeEndedShareLinksTask()))
	assert.Equal(t, 1, shares.calls)
	assert.Equal(t, 1, purger.calls)

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewSendEmailTask([]byte("sealed"))))
	assert.Equal(t, [][]byte{[]byte("sealed")}, email.payloads, "the handler gets the task's payload untouched")

	require.NoError(t, mux.ProcessTask(context.Background(), jobs.NewExpireVaultAccessTask()))
	assert.Equal(t, 1, access.calls)
	assert.Equal(t, 1, expirer.calls)
}

// A failed task returns an error so asynq retries it with backoff, and a
// SkipRetry from the handler survives the wrapping so asynq archives instead.
func TestMux_FailuresAreReturnedForRetry(t *testing.T) {
	mux := jobs.NewMux(&jobs.Handlers{
		Tokens:      &purgerStub{err: errors.New("db down")},
		Secrets:     &expirerStub{err: errors.New("db gone")},
		ShareLinks:  &sharePurgerStub{err: errors.New("db away")},
		Email:       &emailStub{err: errors.Join(errors.New("rejected"), asynq.SkipRetry)},
		VaultAccess: &vaultAccessStub{err: errors.New("db out")},
	})
	err := mux.ProcessTask(context.Background(), jobs.NewPurgeExpiredTokensTask())
	require.ErrorContains(t, err, "db down")
	err = mux.ProcessTask(context.Background(), jobs.NewExpireSecretsTask())
	require.ErrorContains(t, err, "db gone")
	err = mux.ProcessTask(context.Background(), jobs.NewPurgeEndedShareLinksTask())
	require.ErrorContains(t, err, "db away")
	err = mux.ProcessTask(context.Background(), jobs.NewSendEmailTask(nil))
	require.ErrorIs(t, err, asynq.SkipRetry)
	err = mux.ProcessTask(context.Background(), jobs.NewExpireVaultAccessTask())
	require.ErrorContains(t, err, "db out")
}
