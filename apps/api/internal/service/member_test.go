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

// fakeRevoker hands back one link per call and records who it was for and
// with which filter.
type fakeRevoker struct {
	calls   []uuid.UUID
	filters []service.ShareRevokeFilter
}

func (f *fakeRevoker) RevokeAllBy(_ context.Context, workspaceID, createdBy uuid.UUID, filter service.ShareRevokeFilter) ([]service.ShareLink, error) {
	f.calls = append(f.calls, createdBy)
	f.filters = append(f.filters, filter)
	return []service.ShareLink{{ID: uuid.New(), WorkspaceID: workspaceID, CreatedBy: createdBy, SecretLabel: "DB"}}, nil
}

// fakeGrantRevoker records whose vault grants were revoked.
type fakeGrantRevoker struct{ calls []uuid.UUID }

func (f *fakeGrantRevoker) LockAllFor(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (f *fakeGrantRevoker) RevokeAllFor(_ context.Context, _, userID uuid.UUID) (int, error) {
	f.calls = append(f.calls, userID)
	return 2, nil
}

// fakeInviteRevoker records each RevokeOpenBy call.
type fakeInviteRevoker struct {
	calls []struct {
		by   uuid.UUID
		keep []service.WorkspaceRole
	}
}

func (f *fakeInviteRevoker) RevokeOpenBy(_ context.Context, _, invitedBy uuid.UUID, keep []service.WorkspaceRole) (int, error) {
	f.calls = append(f.calls, struct {
		by   uuid.UUID
		keep []service.WorkspaceRole
	}{invitedBy, keep})
	return 0, nil
}

// fakePasswords accepts only "right".
type fakePasswords struct{}

func (fakePasswords) VerifyPassword(_ context.Context, _ uuid.UUID, pw string) error {
	if pw != "right" {
		return service.ErrPasswordIncorrect
	}
	return nil
}

type memberFixture struct {
	invites *fakeInviteRevoker
	svc     *service.MemberService
	store   *mock.WorkspaceStore
	audit   *mock.AuditStore
	links   *fakeRevoker
	grants  *fakeGrantRevoker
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
		store: store, audit: audit, links: &fakeRevoker{}, grants: &fakeGrantRevoker{}, invites: &fakeInviteRevoker{}, owner: uuid.New(),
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
		Workspaces: workspaces, Members: store, Links: f.links, Invites: f.invites, Grants: f.grants, Passwords: fakePasswords{}, Audit: audit, Tx: tx,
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
	assert.Equal(t, []service.ShareRevokeFilter{{}}, f.links.filters, "every link they made, in any vault")
	assert.Equal(t, []uuid.UUID{member}, f.grants.calls, "their vault grants end with them")
	actions := f.audit.Actions()
	assert.Contains(t, actions, service.AuditShareLinkRevoked)
	assert.Contains(t, actions, service.AuditMemberRemoved)
}

// Leaving admin closes the vaults the person has no grant for, and their
// links into those; moving between member and viewer changes no access.
func TestMemberChangeRole_DemotedAdminLosesLinksIntoClosedVaults(t *testing.T) {
	f := newMemberFixture(t)
	admin, member := f.byRole[service.RoleAdmin], f.byRole[service.RoleMember]
	_, err := f.svc.ChangeRole(f.context, f.owner, f.ws, member, service.RoleViewer)
	require.NoError(t, err)
	assert.Empty(t, f.links.calls)

	_, err = f.svc.ChangeRole(f.context, f.owner, f.ws, admin, service.RoleMember)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{admin}, f.links.calls)
	assert.Equal(t, []service.ShareRevokeFilter{{LostAccessOnly: true}}, f.links.filters)
	assert.Empty(t, f.grants.calls, "a role change keeps grants")
}

func TestMemberLeave(t *testing.T) {
	f := newMemberFixture(t)
	require.ErrorIs(t, f.svc.Leave(f.context, f.owner, f.ws), service.ErrOwnerCannotLeave)
	viewer := f.byRole[service.RoleViewer]
	require.NoError(t, f.svc.Leave(f.context, viewer, f.ws))
	require.ErrorIs(t, f.svc.Leave(f.context, viewer, f.ws), service.ErrWorkspaceForbidden)
	assert.Contains(t, f.audit.Actions(), service.AuditMemberLeft)
}

// A demoted admin keeps no invites they can no longer grant; someone who
// goes keeps none.
func TestMember_InvitesFollowTheSendersRights(t *testing.T) {
	f := newMemberFixture(t)
	admin, member := f.byRole[service.RoleAdmin], f.byRole[service.RoleMember]
	_, err := f.svc.ChangeRole(f.context, f.owner, f.ws, admin, service.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.svc.Remove(f.context, f.owner, f.ws, member))
	require.Len(t, f.invites.calls, 2)
	assert.Equal(t, admin, f.invites.calls[0].by)
	assert.Empty(t, f.invites.calls[0].keep, "a member grants nothing")
	assert.Equal(t, member, f.invites.calls[1].by)
	assert.Empty(t, f.invites.calls[1].keep)
}

func TestMemberTransferOwnership(t *testing.T) {
	f := newMemberFixture(t)
	admin, member := f.byRole[service.RoleAdmin], f.byRole[service.RoleMember]

	_, err := f.svc.TransferOwnership(f.context, admin, f.ws, f.owner, "right")
	require.ErrorIs(t, err, service.ErrForbidden, "only the owner transfers")
	_, err = f.svc.TransferOwnership(f.context, f.owner, f.ws, member, "right")
	require.ErrorIs(t, err, service.ErrTransferTarget, "only to an admin")
	_, err = f.svc.TransferOwnership(f.context, f.owner, f.ws, f.owner, "right")
	require.ErrorIs(t, err, service.ErrTransferTarget)
	_, err = f.svc.TransferOwnership(f.context, f.owner, f.ws, admin, "wrong")
	require.ErrorIs(t, err, service.ErrPasswordIncorrect)

	ws, err := f.svc.TransferOwnership(f.context, f.owner, f.ws, admin, "right")
	require.NoError(t, err)
	assert.Equal(t, admin, ws.OwnerID)
	assert.Equal(t, service.RoleAdmin, ws.Role, "the caller is now an admin")
	newOwner, err := f.store.GetLive(f.context, f.ws, admin)
	require.NoError(t, err)
	assert.Equal(t, service.RoleOwner, newOwner.Role)
	oldOwner, err := f.store.GetLive(f.context, f.ws, f.owner)
	require.NoError(t, err)
	assert.Equal(t, service.RoleAdmin, oldOwner.Role)
	assert.Contains(t, f.audit.Actions(), service.AuditOwnershipTransferred)

	// The former owner can leave now.
	require.NoError(t, f.svc.Leave(f.context, f.owner, f.ws))
}
