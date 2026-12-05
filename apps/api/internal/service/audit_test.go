package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// Every secret operation leaves its event, in order, and no event carries a
// secret value.
func TestAudit_SecretLifecycleIsRecorded(t *testing.T) {
	ctx := service.WithRequestInfo(context.Background(), service.RequestInfo{IP: "203.0.113.9", UserAgent: "test-agent"})
	f := newSecretFixture(t)
	sec, err := f.svc.Create(ctx, f.ws, f.vault, f.user, &service.SecretInput{
		Type: "password", Label: "Admin", Fields: service.SecretFields{"password": "pw-one-secret"},
	})
	require.NoError(t, err)
	_, err = f.svc.Update(ctx, f.ws, f.vault, sec.ID, f.user, &service.SecretUpdate{Fields: service.SecretFields{"password": "pw-two-secret"}})
	require.NoError(t, err)
	_, _, err = f.svc.Reveal(ctx, f.ws, f.vault, sec.ID, f.user)
	require.NoError(t, err)
	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)
	_, _, err = f.svc.GetVersion(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, true)
	require.NoError(t, err)
	_, _, err = f.svc.GetVersion(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, false)
	require.NoError(t, err, "metadata-only reads aren't openings and aren't recorded")
	_, err = f.svc.RestoreVersion(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user)
	require.NoError(t, err)
	_, err = f.svc.SetVersionLabel(ctx, f.ws, f.vault, sec.ID, versions[1].ID, f.user, "original")
	require.NoError(t, err)
	require.NoError(t, f.svc.Trash(ctx, f.ws, f.vault, sec.ID, f.user))
	_, err = f.svc.Restore(ctx, f.ws, f.vault, sec.ID, f.user)
	require.NoError(t, err)

	assert.Equal(t, []string{
		service.AuditVaultCreated,
		service.AuditSecretCreated,
		service.AuditSecretUpdated,
		service.AuditSecretViewed,
		service.AuditSecretVersionViewed,
		service.AuditSecretVersionRestored,
		service.AuditSecretVersionLabeled,
		service.AuditSecretDeleted,
		service.AuditSecretRestored,
	}, f.audit.Actions())

	for _, e := range f.audit.Entries()[1:] {
		assert.Equal(t, f.ws, e.WorkspaceID)
		require.NotNil(t, e.ActorID)
		assert.Equal(t, f.user, *e.ActorID)
		assert.Equal(t, service.ResourceSecret, e.ResourceType)
		require.NotNil(t, e.ResourceID)
		assert.Equal(t, sec.ID, *e.ResourceID)
		assert.Equal(t, "Admin", e.ResourceLabel)
		assert.Equal(t, "203.0.113.9", e.IPAddress)
		assert.Equal(t, "test-agent", e.UserAgent)
		assert.NotContains(t, string(e.Metadata), "pw-", "values never reach the log")
	}
	updated := f.audit.Entries()[2]
	assert.JSONEq(t, `{"changed":[],"version":2,"valuesChanged":true,"previousVersion":1,"vaultId":"`+f.vault.String()+`"}`, string(updated.Metadata))
}

// A secret is never opened without its record: if the audit write fails, the
// reveal fails and returns no values.
func TestAudit_RevealFailsWhenRecordingFails(t *testing.T) {
	ctx := context.Background()
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("Guarded"))

	f.audit.Fail = errors.New("audit store down")
	_, fields, err := f.svc.Reveal(ctx, f.ws, f.vault, sec.ID, f.user)
	require.Error(t, err)
	assert.Nil(t, fields)

	versions, err := f.svc.ListVersions(ctx, f.ws, f.vault, sec.ID)
	require.NoError(t, err)
	_, fields, err = f.svc.GetVersion(ctx, f.ws, f.vault, sec.ID, versions[0].ID, f.user, true)
	require.Error(t, err)
	assert.Nil(t, fields)

	_, err = f.svc.Create(ctx, f.ws, f.vault, f.user, passwordSecret("Not recorded"))
	require.Error(t, err, "a change whose record fails fails too")
}

func TestAudit_VaultAndWorkspaceEvents(t *testing.T) {
	ctx := context.Background()
	audit := mock.NewAuditStore()
	tx := mock.NewTransactor()
	owner := uuid.New()

	workspaces := service.NewWorkspaceService(mock.NewWorkspaceStore(), audit, tx)
	ws, err := workspaces.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)
	_, err = workspaces.Rename(ctx, owner, ws.ID, "Acme 2")
	require.NoError(t, err)

	vaults := service.NewVaultService(mock.NewVaultStore(), audit, tx)
	v, err := vaults.Create(ctx, ws.ID, owner, service.VaultInput{Name: "Prod"})
	require.NoError(t, err)
	name := "Production"
	_, err = vaults.Update(ctx, ws.ID, v.ID, owner, service.VaultPatch{Name: &name})
	require.NoError(t, err)
	require.NoError(t, vaults.Delete(ctx, ws.ID, v.ID, owner))
	require.NoError(t, workspaces.Delete(ctx, owner, ws.ID))

	assert.Equal(t, []string{
		service.AuditWorkspaceCreated, service.AuditWorkspaceRenamed,
		service.AuditVaultCreated, service.AuditVaultUpdated, service.AuditVaultDeleted,
		service.AuditWorkspaceDeleted,
	}, audit.Actions())
	renamed := audit.Entries()[1]
	assert.JSONEq(t, `{"from":"Acme","to":"Acme 2"}`, string(renamed.Metadata))
	vaultUpdated := audit.Entries()[3]
	assert.JSONEq(t, `{"changed":["name"],"from":"Prod"}`, string(vaultUpdated.Metadata))
}

func TestAuditCursor_RoundTripAndRejectsGarbage(t *testing.T) {
	c := service.AuditCursor{CreatedAt: time.Date(2026, 12, 5, 10, 0, 0, 123456000, time.UTC), ID: uuid.New()}
	got, err := service.DecodeAuditCursor(service.EncodeAuditCursor(c))
	require.NoError(t, err)
	assert.True(t, c.CreatedAt.Equal(got.CreatedAt))
	assert.Equal(t, c.ID, got.ID)

	for _, bad := range []string{"!!", "bm90LWEtY3Vyc29y", "MjAyNi0xMi0wNXxub3QtYS11dWlk"} {
		_, err := service.DecodeAuditCursor(bad)
		require.ErrorIsf(t, err, service.ErrInvalidAuditCursor, "cursor %q", bad)
	}
}

func TestAuditList_Pages(t *testing.T) {
	ctx := context.Background()
	store := mock.NewAuditStore()
	ws, user := uuid.New(), uuid.New()
	for range 5 {
		require.NoError(t, store.Record(ctx, &service.AuditEvent{
			WorkspaceID: ws, ActorID: &user, Action: service.AuditSecretViewed, ResourceType: service.ResourceSecret,
		}))
	}
	svc := service.NewAuditService(store)

	seen := map[uuid.UUID]bool{}
	cursor := ""
	pages := 0
	for {
		page, err := svc.List(ctx, ws, &service.AuditFilter{}, cursor, 2)
		require.NoError(t, err)
		pages++
		for _, e := range page.Entries {
			assert.False(t, seen[e.ID], "no entry appears twice")
			seen[e.ID] = true
		}
		if !page.HasMore {
			assert.Empty(t, page.NextCursor)
			break
		}
		cursor = page.NextCursor
	}
	assert.Len(t, seen, 5)
	assert.Equal(t, 3, pages)

	_, err := svc.List(ctx, ws, &service.AuditFilter{}, "garbage", 2)
	require.ErrorIs(t, err, service.ErrInvalidAuditCursor)
}
