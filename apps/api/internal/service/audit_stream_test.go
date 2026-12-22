package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeAuditPurge struct {
	left  int
	calls int
	fail  bool
}

var errPurge = errors.New("down")

func (f *fakeAuditPurge) PurgeAuditLogs(_ context.Context, _ time.Duration, batch int) (int, error) {
	f.calls++
	if f.fail {
		return 0, errPurge
	}
	n := min(f.left, batch)
	f.left -= n
	return n, nil
}

func TestAuditPurge(t *testing.T) {
	_, err := NewAuditPurgeService(&fakeAuditPurge{}, MinAuditRetention-time.Second, zap.NewNop())
	require.ErrorIs(t, err, ErrAuditRetentionTooShort)

	store := &fakeAuditPurge{left: 2*auditPurgeBatch + 1}
	svc, err := NewAuditPurgeService(store, MinAuditRetention, zap.NewNop())
	require.NoError(t, err)
	require.NoError(t, svc.PurgeAuditLogs(t.Context()))
	assert.Zero(t, store.left)
	assert.Equal(t, 3, store.calls)

	store.fail = true
	require.ErrorIs(t, svc.PurgeAuditLogs(t.Context()), errPurge)
}

func TestQueuedAuditEntry_Streamed(t *testing.T) {
	id, ws := uuid.New(), uuid.New()
	system := QueuedAuditEntry{Workspace: "Acme", WorkspaceID: &ws, Entry: AuditEntry{ID: id, ActorEmail: systemActor, Action: "secret.expired", ResourceType: "secret", ResourceLabel: "Key"}}
	got := system.streamed()
	assert.Nil(t, got.Actor)
	assert.Equal(t, &AuditNamed{ID: ws.String(), Name: "Acme"}, got.Workspace)
	assert.Equal(t, AuditSourceWorkspace, got.Source)
	assert.Equal(t, &AuditResource{Type: "secret", Label: "Key"}, got.Resource)

	operator := QueuedAuditEntry{Instance: true, Entry: AuditEntry{ID: id, ActorEmail: "operator (migrate reset-2fa)", Action: "audit_log.purged", ResourceType: "user"}}
	got = operator.streamed()
	assert.Equal(t, &AuditNamed{Name: "operator (migrate reset-2fa)"}, got.Actor)
	assert.Nil(t, got.Workspace)
	assert.Nil(t, got.Resource)
	assert.Equal(t, AuditSourceInstance, got.Source)
}
