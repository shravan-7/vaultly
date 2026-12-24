package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/service"
)

type trashStoreStub struct {
	left      int
	calls     int
	olderThan time.Duration
	err       error
	vaults    int
}

func (s *trashStoreStub) PurgeTrashedSecrets(_ context.Context, olderThan time.Duration, batch int) (int, error) {
	s.calls++
	s.olderThan = olderThan
	if s.err != nil {
		return 0, s.err
	}
	n := min(batch, s.left)
	s.left -= n
	return n, nil
}

func (s *trashStoreStub) PurgeDeletedVaults(_ context.Context, _ time.Duration, batch int) (int, error) {
	n := min(batch, s.vaults)
	s.vaults -= n
	return n, nil
}

func TestTrashPurge_RunsBatchesUntilDone(t *testing.T) {
	store := &trashStoreStub{left: 450, vaults: 25}
	svc, err := service.NewTrashPurgeService(store, 30*24*time.Hour, zap.NewNop())
	require.NoError(t, err)
	require.NoError(t, svc.PurgeTrashedSecrets(context.Background()))
	assert.Zero(t, store.left)
	assert.Zero(t, store.vaults)
	assert.Equal(t, 3, store.calls, "200, 200, then 50 ends it")
	assert.Equal(t, 30*24*time.Hour, store.olderThan)
}

func TestTrashPurge_RefusesUnderADay(t *testing.T) {
	_, err := service.NewTrashPurgeService(&trashStoreStub{}, 23*time.Hour, zap.NewNop())
	require.ErrorIs(t, err, service.ErrTrashRetentionTooShort)
}

func TestTrashPurge_StopsOnError(t *testing.T) {
	boom := errors.New("db down")
	store := &trashStoreStub{err: boom, vaults: 1}
	svc, err := service.NewTrashPurgeService(store, 48*time.Hour, zap.NewNop())
	require.NoError(t, err)
	require.ErrorIs(t, svc.PurgeTrashedSecrets(context.Background()), boom)
	assert.Zero(t, store.vaults, "the vaults are purged all the same")
}
