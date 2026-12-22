package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type published struct{ events []LiveEvent }

func (p *published) Publish(e *LiveEvent) { p.events = append(p.events, *e) }

type recorderFunc func() error

func (f recorderFunc) Record(context.Context, *AuditEvent) error { return f() }

// Every action either changes what some page shows, or is known to change
// nothing: a new one has to be put in one or the other.
func TestLiveTopics_EveryAction(t *testing.T) {
	for _, action := range AuditActions {
		topics, managers := liveTopics(action)
		assert.Contains(t, managers, LiveAudit, action)
		if liveReads[action] {
			assert.Empty(t, topics, action)
			assert.Len(t, managers, 1, action)
			continue
		}
		assert.Greater(t, len(topics)+len(managers), 1, "%s has no topic", action)
	}
	topics, _ := liveTopics(AuditVaultAccessGranted)
	assert.Equal(t, []string{LiveAccess}, topics)
	topics, managers := liveTopics(AuditWebhookCreated)
	assert.Empty(t, topics, "members don't hear about webhooks")
	assert.Contains(t, managers, LiveWebhooks)
}

func TestLiveAudit(t *testing.T) {
	ws, member := uuid.New(), uuid.New()
	p := &published{}
	rec := NewLiveAudit(recorderFunc(func() error { return nil }), p)
	require.NoError(t, rec.Record(t.Context(), &AuditEvent{WorkspaceID: ws, Action: AuditMemberRemoved, ResourceID: &member}))
	require.Len(t, p.events, 2)
	assert.False(t, p.events[0].Close)
	assert.Equal(t, LiveEvent{Workspace: &ws, Users: []uuid.UUID{member}, Close: true}, p.events[1], "only the one removed")

	p.events = nil
	require.NoError(t, rec.Record(t.Context(), &AuditEvent{WorkspaceID: ws, Action: AuditWorkspaceDeleted, ResourceID: &ws}))
	assert.Equal(t, LiveEvent{Workspace: &ws, Close: true}, p.events[1], "everyone in it")

	p.events = nil
	failed := errors.New("no")
	rec = NewLiveAudit(recorderFunc(func() error { return failed }), p)
	require.ErrorIs(t, rec.Record(t.Context(), &AuditEvent{WorkspaceID: ws, Action: AuditVaultCreated}), failed)
	assert.Empty(t, p.events)
}

// Nothing is published before the commit, nor at all without one.
func TestAfterCommit(t *testing.T) {
	p := &published{}
	ctx, run := WithAfterCommit(t.Context())
	publishAfterCommit(ctx, p, &LiveEvent{Topics: []string{"a"}})
	assert.Empty(t, p.events)
	run()
	assert.Len(t, p.events, 1)

	publishAfterCommit(t.Context(), p, &LiveEvent{Topics: []string{"b"}})
	assert.Len(t, p.events, 2, "outside a transaction: at once")
	publishAfterCommit(t.Context(), nil, &LiveEvent{})
}

// A thousand revoked links in one transaction are one event, and what comes
// after them still leaves.
func TestAfterCommit_SaysEachThingOnce(t *testing.T) {
	p, ws, user := &published{}, uuid.New(), uuid.New()
	ctx, run := WithAfterCommit(t.Context())
	rec := NewLiveAudit(recorderFunc(func() error { return nil }), p)
	for range 1000 {
		require.NoError(t, rec.Record(ctx, &AuditEvent{WorkspaceID: ws, Action: AuditShareLinkRevoked}))
	}
	require.NoError(t, rec.Record(ctx, &AuditEvent{WorkspaceID: ws, Action: AuditMemberRemoved, ResourceID: &user}))
	run()
	require.Len(t, p.events, 3)
	assert.Equal(t, LiveEvent{Workspace: &ws, Users: []uuid.UUID{user}, Close: true}, p.events[2])
}
