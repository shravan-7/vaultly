package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/service"
)

type familiesStub struct {
	family uuid.UUID
	err    error
}

func (f *familiesStub) SessionFamily(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return f.family, f.err
}

type marksStub struct {
	marked map[uuid.UUID]time.Duration
}

func (m *marksStub) Mark(_ context.Context, id uuid.UUID, ttl time.Duration) error {
	m.marked[id] = ttl
	return nil
}

func (m *marksStub) IsMarked(_ context.Context, id uuid.UUID) (bool, error) {
	_, ok := m.marked[id]
	return ok, nil
}

type proofStub struct{ err error }

func (p proofStub) CheckReverify(context.Context, uuid.UUID, string, string) error { return p.err }

var errWrongProof = errors.New("wrong")

func TestReverifyService(t *testing.T) {
	family := uuid.New()
	rti := uuid.New()
	user := uuid.New()
	ctx := context.Background()

	t.Run("a good proof marks the session for the window", func(t *testing.T) {
		marks := &marksStub{marked: map[uuid.UUID]time.Duration{}}
		svc := service.NewReverifyService(&familiesStub{family: family}, marks, proofStub{})
		recent, err := svc.Recent(ctx, user, &rti)
		require.NoError(t, err)
		assert.False(t, recent)
		require.NoError(t, svc.Reverify(ctx, user, &rti, "pw", ""))
		assert.Equal(t, service.ReverifyWindow, marks.marked[family])
		recent, err = svc.Recent(ctx, user, &rti)
		require.NoError(t, err)
		assert.True(t, recent)
	})
	t.Run("a wrong proof marks nothing", func(t *testing.T) {
		marks := &marksStub{marked: map[uuid.UUID]time.Duration{}}
		svc := service.NewReverifyService(&familiesStub{family: family}, marks, proofStub{err: errWrongProof})
		require.ErrorIs(t, svc.Reverify(ctx, user, &rti, "pw", ""), errWrongProof)
		assert.Empty(t, marks.marked)
	})
	t.Run("no session, nothing to mark", func(t *testing.T) {
		marks := &marksStub{marked: map[uuid.UUID]time.Duration{}}
		svc := service.NewReverifyService(&familiesStub{err: service.ErrSessionUnknown}, marks, proofStub{})
		require.ErrorIs(t, svc.Reverify(ctx, user, nil, "pw", ""), service.ErrSessionUnknown)
		require.ErrorIs(t, svc.Reverify(ctx, user, &rti, "pw", ""), service.ErrSessionUnknown)
		recent, err := svc.Recent(ctx, user, &rti)
		require.NoError(t, err)
		assert.False(t, recent, "an unknown session isn't verified")
	})
}
