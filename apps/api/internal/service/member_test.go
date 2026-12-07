package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// fakeRevoker hands back one link per call and records who it was for.
type fakeRevoker struct{ calls []uuid.UUID }

func (f *fakeRevoker) RevokeAllBy(_ context.Context, workspaceID, createdBy uuid.UUID) ([]service.ShareLink, error) {
	f.calls = append(f.calls, createdBy)
	return []service.ShareLink{{ID: uuid.New(), WorkspaceID: workspaceID, CreatedBy: createdBy, SecretLabel: "DB"}}, nil
}

type memberFixture struct {
	svc     *service.MemberService
	store   *mock.WorkspaceStore
	audit   *mock.AuditStore
	links   *fakeRevoker
	ws      uuid.UUID
	owner   uuid.UUID
	byRole  map[service.WorkspaceRole]uuid.UUID
	context context.Context
}

func newMemberFixture(t *testing.T) *memberFixture {
	t.Helper()
	audit, tx := mock.NewAuditStore(), mock.NewTransactor()
	workspaces, store := newWorkspaceServiceWith(audit, tx)
	f := &memberFixture{
		store: store, audit: audit, links: &fakeRevoker{}, owner: uuid.New(),
		byRole: map[service.WorkspaceRole]uuid.UUID{}, context: context.Background(),
	}
	ws, err := workspaces.Create(f.context, f.owner, "Acme", "")
	require.NoError(t, err)
	f.ws = ws.ID
	f.byRole[service.RoleOwner] = f.owner
	for _, role := range []service.WorkspaceRole{service.RoleAdmin, service.RoleMember, service.RoleViewer} {
		id := uuid.New()
		_, err := store.Add(f.context, ws.ID, id, role, &f.owner)
		require.NoError(t, err)
		f.byRole[role] = id
	}
	f.svc = service.NewMemberService(&service.MemberDeps{
		Workspaces: workspaces, Members: store, Links: f.links, Audit: audit, Tx: tx,
	})
	return f
}

func TestMemberChangeRole_Refusals(t *testing.T) {
	f := newMemberFixture(t)
	admin, member := f.byRole[service.RoleAdmin], f.byRole[service.RoleMember]

	_, err := f.svc.ChangeRole(f.context, f.owner, f.ws, admin, service.RoleOwner)
	require.ErrorIs(t, err, service.ErrOwnerRoleNotAssignable)
	_, err = f.svc.ChangeRole(f.context, f.owner, f.ws, admin, "root")
	require.ErrorIs(t, err, service.ErrInvalidMemberRole)
	_, err = f.svc.ChangeRole(f.context, admin, f.ws, admin, service.RoleViewer)
	require.ErrorIs(t, err, service.ErrCannotManageSelf)
	_, err = f.svc.ChangeRole(f.context, admin, f.ws, member, service.RoleAdmin)
	require.ErrorIs(t, err, service.ErrForbidden, "an admin can't make admins")
	_, err = f.svc.ChangeRole(f.context, admin, f.ws, f.owner, service.RoleViewer)
	require.ErrorIs(t, err, service.ErrForbidden, "nobody manages the owner")
	_, err = f.svc.ChangeRole(f.context, member, f.ws, f.byRole[service.RoleViewer], service.RoleMember)
	require.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.ChangeRole(f.context, f.owner, f.ws, uuid.New(), service.RoleViewer)
	require.ErrorIs(t, err, service.ErrMemberNotFound)
	assert.NotContains(t, f.audit.Actions(), service.AuditMemberRoleChanged)
}

func TestMemberChangeRole_AdminDemotesMember(t *testing.T) {
	f := newMemberFixture(t)
	member := f.byRole[service.RoleMember]
	m, err := f.svc.ChangeRole(f.context, f.byRole[service.RoleAdmin], f.ws, member, service.RoleViewer)
	require.NoError(t, err)
	assert.Equal(t, service.RoleViewer, m.Role)
	live, err := f.store.GetLive(f.context, f.ws, member)
	require.NoError(t, err)
	assert.Equal(t, service.RoleViewer, live.Role)
	assert.Contains(t, f.audit.Actions(), service.AuditMemberRoleChanged)
}

func TestMemberRemove_RevokesTheirLinks(t *testing.T) {
	f := newMemberFixture(t)
	member := f.byRole[service.RoleMember]
	require.ErrorIs(t, f.svc.Remove(f.context, f.byRole[service.RoleAdmin], f.ws, f.owner), service.ErrForbidden)
	require.NoError(t, f.svc.Remove(f.context, f.byRole[service.RoleAdmin], f.ws, member))

	_, err := f.store.GetLive(f.context, f.ws, member)
	require.ErrorIs(t, err, service.ErrMembershipNotFound)
	assert.Equal(t, []uuid.UUID{member}, f.links.calls)
	actions := f.audit.Actions()
	assert.Contains(t, actions, service.AuditShareLinkRevoked)
	assert.Contains(t, actions, service.AuditMemberRemoved)
}

func TestMemberLeave(t *testing.T) {
	f := newMemberFixture(t)
	require.ErrorIs(t, f.svc.Leave(f.context, f.owner, f.ws), service.ErrOwnerCannotLeave)
	viewer := f.byRole[service.RoleViewer]
	require.NoError(t, f.svc.Leave(f.context, viewer, f.ws))
	require.ErrorIs(t, f.svc.Leave(f.context, viewer, f.ws), service.ErrWorkspaceForbidden)
	assert.Contains(t, f.audit.Actions(), service.AuditMemberLeft)
}
