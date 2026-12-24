package service_test

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// Regenerate the matrix file with:
// go test ./internal/service -run PermissionMatrix -update-permissions
var updatePermissions = flag.Bool("update-permissions", false, "rewrite testdata/permissions.json")

// asOwner returns ctx carrying an owner actor, as the workspace middleware
// would put there for a workspace's owner.
func asOwner(ctx context.Context) context.Context {
	return asRole(ctx, service.RoleOwner, uuid.New())
}

func asRole(ctx context.Context, role service.WorkspaceRole, userID uuid.UUID) context.Context {
	return service.WithActor(ctx, service.Actor{UserID: userID, Role: role})
}

// The matrix as the issue (#90) and ADR-042 state it. A change to
// rolePermissions must change this table, the JSON the web app checks
// against, and the docs together.
func TestPermissionMatrix(t *testing.T) {
	want := map[service.WorkspaceRole][]service.Permission{
		service.RoleOwner: service.Permissions,
		service.RoleAdmin: {
			service.PermView, service.PermRevealSecrets, service.PermEditSecrets, service.PermTrashSecrets,
			service.PermManageVaults, service.PermManageVaultAccess, service.PermShareSecrets, service.PermManageShareLinks,
			service.PermViewAudit, service.PermManageMembers,
		},
		service.RoleMember: {service.PermView, service.PermRevealSecrets, service.PermEditSecrets, service.PermShareSecrets},
		service.RoleViewer: {service.PermView},
		// Only service accounts hold it (Slice 8.1, ADR-065).
		service.RoleReader: {service.PermView, service.PermRevealSecrets},
	}
	for _, role := range service.WorkspaceRoles {
		assert.ElementsMatchf(t, want[role], service.RolePermissions(role), "role %s", role)
		for _, p := range service.Permissions {
			assert.Equalf(t, contains(want[role], p), role.Can(p), "%s can %s", role, p)
		}
	}
	assert.False(t, service.WorkspaceRole("superuser").Can(service.PermView), "an unknown role may do nothing")

	// The web app's table (lib/workspace/permissions.ts) is tested against
	// this file, so the two can't drift.
	matrix := map[string][]string{}
	for _, role := range service.WorkspaceRoles {
		for _, p := range service.RolePermissions(role) {
			matrix[string(role)] = append(matrix[string(role)], string(p))
		}
	}
	got, err := json.MarshalIndent(matrix, "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')
	path := filepath.Join("testdata", "permissions.json")
	if *updatePermissions {
		require.NoError(t, os.WriteFile(path, got, 0o600))
	}
	file, err := os.ReadFile(path) //nolint:gosec // a fixed name under testdata/
	require.NoError(t, err, "missing testdata/permissions.json; run with -update-permissions")
	assert.JSONEq(t, string(file), string(got), "testdata/permissions.json is stale; run with -update-permissions")
}

// A service account acting with a token may view, reveal and (as a member)
// edit, whatever else its role allows: sharing, trash, exports, access and
// member management are for people (ADR-065).
func TestActor_TokenPermissions(t *testing.T) {
	tokenID := uuid.New()
	for _, role := range []service.WorkspaceRole{service.RoleMember, service.RoleReader, service.RoleAdmin} {
		withToken := service.Actor{UserID: uuid.New(), Role: role, TokenID: &tokenID}
		person := service.Actor{UserID: uuid.New(), Role: role}
		for _, p := range service.Permissions {
			allowed := role.Can(p) && (p == service.PermView || p == service.PermRevealSecrets || p == service.PermEditSecrets)
			assert.Equalf(t, allowed, withToken.Can(p), "%s with a token can %s", role, p)
			assert.Equalf(t, role.Can(p), person.Can(p), "%s as a person can %s", role, p)
		}
	}
}

func contains(ps []service.Permission, p service.Permission) bool {
	for _, x := range ps {
		if x == p {
			return true
		}
	}
	return false
}

// Without an actor on the context (a route missing the workspace middleware,
// a background job) every guarded method is refused: fail closed.
func TestPermissions_FailClosedWithoutActor(t *testing.T) {
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	_, err := svc.List(context.Background(), uuid.New(), "", "", 20, 0)
	require.ErrorIs(t, err, service.ErrForbidden)
}

// An actor verified for one workspace authorizes nothing in another, even
// with the right role.
func TestPermissions_ActorIsBoundToItsWorkspace(t *testing.T) {
	svc := service.NewVaultService(mock.NewVaultStore(), mock.NewAuditStore(), mock.NewTransactor(), nil)
	home, elsewhere := uuid.New(), uuid.New()
	ctx := service.WithActor(context.Background(), service.Actor{UserID: uuid.New(), WorkspaceID: home, Role: service.RoleOwner})

	_, err := svc.List(ctx, home, "", "", 20, 0)
	require.NoError(t, err)
	_, err = svc.List(ctx, elsewhere, "", "", 20, 0)
	require.ErrorIs(t, err, service.ErrForbidden)
}

// Each role against the secret and vault actions, through the real
// services: allowed calls work, refused ones are ErrForbidden and leave no
// audit record (ADR-042).
func TestPermissions_EnforcedByServices(t *testing.T) {
	f := newSecretFixture(t)
	sec := f.create(t, passwordSecret("Prod DB"))

	type check struct {
		name string
		call func(ctx context.Context) error
	}
	checks := map[service.Permission]check{
		service.PermView: {"list vaults", func(ctx context.Context) error {
			_, err := f.vaultSv.List(ctx, f.ws, "", "", 20, 0)
			return err
		}},
		service.PermRevealSecrets: {"reveal", func(ctx context.Context) error {
			_, _, err := f.svc.Reveal(ctx, f.ref(sec.ID), f.user)
			return err
		}},
		service.PermEditSecrets: {"edit", func(ctx context.Context) error {
			label := "Prod DB"
			_, err := f.svc.Update(ctx, f.ref(sec.ID), f.user, &service.SecretUpdate{Label: &label})
			return err
		}},
		service.PermManageVaults: {"create vault", func(ctx context.Context) error {
			_, err := f.vaultSv.Create(ctx, f.ws, f.user, service.VaultInput{Name: "V " + uuid.NewString()[:8]})
			return err
		}},
	}
	for _, role := range service.WorkspaceRoles {
		for perm, c := range checks {
			ctx := asRole(context.Background(), role, f.user)
			before := len(f.audit.Actions())
			err := c.call(ctx)
			if role.Can(perm) {
				require.NoErrorf(t, err, "%s may %s", role, c.name)
				continue
			}
			require.ErrorIsf(t, err, service.ErrForbidden, "%s may not %s", role, c.name)
			assert.Lenf(t, f.audit.Actions(), before, "a refused %s by %s leaves no audit record", c.name, role)
		}
	}
}

// Who may grant which role (Slice 2.5): the owner grants anything but owner,
// an admin grants member and viewer, nobody else grants anything.
func TestCanAssign(t *testing.T) {
	want := map[service.WorkspaceRole][]service.WorkspaceRole{
		service.RoleOwner: {service.RoleAdmin, service.RoleMember, service.RoleViewer},
		service.RoleAdmin: {service.RoleMember, service.RoleViewer},
	}
	for _, by := range service.WorkspaceRoles {
		assert.ElementsMatchf(t, want[by], service.AssignableRoles(by), "%s grants", by)
		for _, target := range service.WorkspaceRoles {
			assert.Equalf(t, slices.Contains(want[by], target), by.CanAssign(target), "%s grants %s", by, target)
		}
	}
}
