package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// A vault the caller can't open answers vault_access_denied on every secret
// route; one outside the workspace stays not found.
func TestSecret_LockedVault(t *testing.T) {
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("DB"))
	member := uuid.New()
	ctx := asRole(t.Context(), service.RoleMember, member)
	_, err := f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{}, 10, 0)
	require.NoError(t, err, "the mock opens every vault until denied")

	f.vaults.Deny(f.vault, member)
	_, err = f.svc.List(ctx, f.ws, f.vault, &service.SecretFilter{}, 10, 0)
	require.ErrorIs(t, err, service.ErrVaultAccessDenied)
	_, err = f.svc.Get(ctx, f.ref(sec.ID))
	require.ErrorIs(t, err, service.ErrVaultAccessDenied)
	_, _, err = f.svc.Reveal(ctx, f.ref(sec.ID), member)
	require.ErrorIs(t, err, service.ErrVaultAccessDenied)
	_, err = f.svc.ListVersions(ctx, f.ref(sec.ID), &service.SecretVersionFilter{})
	require.ErrorIs(t, err, service.ErrVaultAccessDenied)
	_, err = f.svc.Create(ctx, f.ws, f.vault, member, passwordSecret("New"))
	require.ErrorIs(t, err, service.ErrVaultAccessDenied)

	_, err = f.svc.List(ctx, f.ws, uuid.New(), &service.SecretFilter{}, 10, 0)
	require.ErrorIs(t, err, service.ErrVaultNotFound)
	_, err = f.svc.List(ctx, uuid.New(), f.vault, &service.SecretFilter{}, 10, 0)
	require.ErrorIs(t, err, service.ErrVaultNotFound, "a vault id from another workspace")

	// The role check still comes first: a viewer can't reveal even with access.
	_, _, err = f.svc.Reveal(asRole(t.Context(), service.RoleViewer, uuid.New()), f.ref(sec.ID), uuid.New())
	require.ErrorIs(t, err, service.ErrForbidden)
}

// Every vault is listed; a locked one carries no contents.
func TestVault_ListShowsAccess(t *testing.T) {
	f := newSecretFixture(t)
	f.create(t, passwordSecret("DB"))
	member := uuid.New()
	f.vaults.Deny(f.vault, member)

	page, err := f.vaultSv.List(asRole(t.Context(), service.RoleMember, member), f.ws, "", "", 10, 0)
	require.NoError(t, err)
	require.Len(t, page.Vaults, 1)
	assert.Equal(t, service.VaultAccessNone, page.Vaults[0].Access)
	assert.Zero(t, page.Vaults[0].SecretCount)

	v, err := f.vaultSv.Get(asRole(t.Context(), service.RoleAdmin, member), f.ws, f.vault)
	require.NoError(t, err)
	assert.Equal(t, service.VaultAccessFull, v.Access, "an admin opens every vault")

	v, err = f.vaultSv.Get(asRole(t.Context(), service.RoleViewer, uuid.New()), f.ws, f.vault)
	require.NoError(t, err)
	assert.Equal(t, service.VaultAccessGranted, v.Access)
}

type accessFixture struct {
	svc    *service.VaultAccessService
	grants *mock.VaultGrantStore
	links  *fakeRevoker
	audit  *mock.AuditStore
	ws     uuid.UUID
	vault  uuid.UUID
	byRole map[service.WorkspaceRole]uuid.UUID
	now    time.Time
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	audit, tx := mock.NewAuditStore(), mock.NewTransactor()
	workspaces, members := newWorkspaceServiceWith(audit, tx)
	owner := uuid.New()
	ws, err := workspaces.Create(t.Context(), owner, "Acme", "")
	require.NoError(t, err)
	f := &accessFixture{
		grants: mock.NewVaultGrantStore(), links: &fakeRevoker{}, audit: audit, ws: ws.ID,
		byRole: map[service.WorkspaceRole]uuid.UUID{service.RoleOwner: owner}, now: time.Now(),
	}
	for _, role := range []service.WorkspaceRole{service.RoleAdmin, service.RoleMember, service.RoleViewer} {
		id := uuid.New()
		_, addErr := members.Add(t.Context(), ws.ID, id, role, &owner)
		require.NoError(t, addErr)
		f.byRole[role] = id
	}
	vaults := mock.NewVaultStore()
	v, err := vaults.Create(t.Context(), ws.ID, owner, "Production", "", service.DefaultVaultColor)
	require.NoError(t, err)
	f.vault = v.ID
	f.svc = service.NewVaultAccessService(&service.VaultAccessDeps{
		Vaults: vaults, Members: members, Grants: f.grants, Links: f.links, Audit: audit, Tx: tx,
		Now: func() time.Time { return f.now },
	})
	return f
}

func (f *accessFixture) as(role service.WorkspaceRole) context.Context {
	return service.WithActor(context.Background(), service.Actor{UserID: f.byRole[role], WorkspaceID: f.ws, Role: role})
}

func TestVaultAccess_GrantAndRevoke(t *testing.T) {
	f := newAccessFixture(t)
	member := f.byRole[service.RoleMember]
	until := f.now.Add(24 * time.Hour)

	g, err := f.svc.Grant(f.as(service.RoleAdmin), f.ws, f.vault, member, &until)
	require.NoError(t, err)
	assert.Equal(t, member, g.UserID)
	assert.Equal(t, f.byRole[service.RoleAdmin], g.GrantedBy)
	assert.Equal(t, service.RoleMember, g.Role)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, member, nil)
	require.ErrorIs(t, err, service.ErrVaultGrantExists)

	list, err := f.svc.List(f.as(service.RoleOwner), f.ws, f.vault)
	require.NoError(t, err)
	require.Len(t, list.Grants, 1)

	require.NoError(t, f.svc.Revoke(f.as(service.RoleOwner), f.ws, f.vault, member))
	vault := f.vault
	// Granting ends any dormant links first; revoking ends the live ones.
	assert.Equal(t, []service.ShareRevokeFilter{
		{VaultID: &vault, LostAccessOnly: true}, {VaultID: &vault, LostAccessOnly: true},
	}, f.links.filters,
		"their links into the vault go too")
	require.ErrorIs(t, f.svc.Revoke(f.as(service.RoleOwner), f.ws, f.vault, member), service.ErrVaultGrantNotFound)

	actions := f.audit.Actions()
	assert.Contains(t, actions, service.AuditVaultAccessGranted)
	assert.Contains(t, actions, service.AuditVaultAccessRevoked)
	assert.Contains(t, actions, service.AuditShareLinkRevoked)
}

func TestVaultAccess_Refusals(t *testing.T) {
	f := newAccessFixture(t)
	member, viewer := f.byRole[service.RoleMember], f.byRole[service.RoleViewer]

	_, err := f.svc.Grant(f.as(service.RoleMember), f.ws, f.vault, viewer, nil)
	require.ErrorIs(t, err, service.ErrForbidden, "members don't manage access")
	_, err = f.svc.List(f.as(service.RoleViewer), f.ws, f.vault)
	require.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, f.byRole[service.RoleAdmin], nil)
	require.ErrorIs(t, err, service.ErrVaultGrantFullAccess)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, uuid.New(), nil)
	require.ErrorIs(t, err, service.ErrMemberNotFound)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, uuid.New(), member, nil)
	require.ErrorIs(t, err, service.ErrVaultNotFound)

	past, far := f.now.Add(-time.Minute), f.now.Add(400*24*time.Hour)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, member, &past)
	require.ErrorIs(t, err, service.ErrInvalidGrantExpiry)
	_, err = f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, member, &far)
	require.ErrorIs(t, err, service.ErrInvalidGrantExpiry)
	require.ErrorIs(t, f.svc.Revoke(f.as(service.RoleOwner), f.ws, f.vault, member), service.ErrVaultGrantNotFound)
	assert.NotContains(t, f.audit.Actions(), service.AuditVaultAccessGranted)
}

// A grant past its expiry that the cleanup job hasn't revoked yet still
// holds the one-grant slot; granting again replaces it.
func TestVaultAccess_GrantReplacesAnExpiredOne(t *testing.T) {
	f := newAccessFixture(t)
	member := f.byRole[service.RoleMember]
	ended := f.now.Add(-time.Hour)
	f.grants.Put(&service.VaultGrant{WorkspaceID: f.ws, VaultID: f.vault, UserID: member, ExpiresAt: &ended})

	g, err := f.svc.Grant(f.as(service.RoleOwner), f.ws, f.vault, member, nil)
	require.NoError(t, err)
	assert.Nil(t, g.ExpiresAt)
	list, err := f.svc.List(f.as(service.RoleOwner), f.ws, f.vault)
	require.NoError(t, err)
	require.Len(t, list.Grants, 1)
	assert.Nil(t, list.Grants[0].ExpiresAt)
}
