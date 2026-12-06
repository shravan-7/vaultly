package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/repository/mock"
	"github.com/shravan-7/vaultly/internal/service"
)

// newWorkspaceServiceWith wires a WorkspaceService over an in-memory store
// that is both the workspace and the membership store, returned so tests can
// seed memberships.
func newWorkspaceServiceWith(audit *mock.AuditStore, tx service.Transactor) (*service.WorkspaceService, *mock.WorkspaceStore) {
	store := mock.NewWorkspaceStore()
	return service.NewWorkspaceService(store, store, audit, tx), store
}

func newWorkspaceService(suffixes ...string) *service.WorkspaceService {
	svc, _ := newWorkspaceServiceWith(mock.NewAuditStore(), mock.NewTransactor())
	if len(suffixes) > 0 {
		i := 0
		service.SetSlugSuffixForTest(svc, func() string {
			s := suffixes[i%len(suffixes)]
			i++
			return s
		})
	}
	return svc
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Acme Corp":        "acme-corp",
		"  Acme   Corp  ":  "acme-corp",
		"Acme_Corp!! (EU)": "acme-corp-eu",
		"Ünïcode Café":     "n-code-caf",
		"日本":               "workspace",
		"!!":               "workspace",
		"a":                "workspace",
		"Team 42":          "team-42",
		// Truncated to 43, leaving room for a "-xxxx" suffix within 48.
		strings.Repeat("ab ", 40): "ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-ab-a",
	}
	for in, want := range cases {
		assert.Equalf(t, want, service.Slugify(in), "Slugify(%q)", in)
	}
}

// The slug is derived from the name, and a taken slug is suffixed instead of
// failing: the user chose a name, not an address.
func TestWorkspaceCreate_DerivesSlugAndSuffixesCollisions(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService("x7k2")
	alice, bob := uuid.New(), uuid.New()

	first, err := svc.Create(ctx, alice, "  Acme Corp ", "")
	require.NoError(t, err)
	assert.Equal(t, "Acme Corp", first.Name, "surrounding whitespace is trimmed")
	assert.Equal(t, "acme-corp", first.Slug)
	assert.Equal(t, "org", first.Type)
	assert.Equal(t, "free", first.Plan)

	// Another user may reuse the name; the slug is global, so it's suffixed.
	second, err := svc.Create(ctx, bob, "Acme Corp", "")
	require.NoError(t, err)
	assert.Equal(t, "acme-corp-x7k2", second.Slug)
}

func TestWorkspaceCreate_ExplicitSlug(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService()
	alice, bob := uuid.New(), uuid.New()

	ws, err := svc.Create(ctx, alice, "Acme", "acme-hq")
	require.NoError(t, err)
	assert.Equal(t, "acme-hq", ws.Slug)

	_, err = svc.Create(ctx, bob, "Other", "acme-hq")
	require.ErrorIs(t, err, service.ErrWorkspaceSlugTaken, "an explicit slug is never silently changed")

	for _, bad := range []string{"Acme", "acme_hq", "-acme", "acme-", "a--b", "a", strings.Repeat("a", 49)} {
		_, err = svc.Create(ctx, alice, "Name "+bad, bad)
		require.ErrorIsf(t, err, service.ErrInvalidWorkspaceSlug, "slug %q", bad)
	}
}

func TestWorkspaceCreate_NameRules(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService()
	alice := uuid.New()

	for _, bad := range []string{"", "   ", strings.Repeat("n", 65), "tab\tname"} {
		_, err := svc.Create(ctx, alice, bad, "")
		require.ErrorIsf(t, err, service.ErrInvalidWorkspaceName, "name %q", bad)
	}
	_, err := svc.Create(ctx, alice, strings.Repeat("n", 64), "")
	require.NoError(t, err, "64 characters is allowed")

	_, err = svc.Create(ctx, alice, "Acme", "")
	require.NoError(t, err)
	_, err = svc.Create(ctx, alice, "ACME", "")
	require.ErrorIs(t, err, service.ErrWorkspaceNameTaken, "names are unique per owner, case-insensitively")
}

// Every suffix colliding is a bug, not bad luck: Create gives up with the
// conflict rather than looping.
func TestWorkspaceCreate_GivesUpAfterRepeatedCollisions(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService("same")
	_, err := svc.Create(ctx, uuid.New(), "Acme", "")
	require.NoError(t, err)
	_, err = svc.Create(ctx, uuid.New(), "Acme", "")
	require.NoError(t, err) // takes acme-same

	_, err = svc.Create(ctx, uuid.New(), "Acme", "")
	require.ErrorIs(t, err, service.ErrWorkspaceSlugTaken)
}

func TestWorkspaceAuthorize(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService()
	owner, stranger := uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)

	got, err := svc.Authorize(ctx, owner, ws.ID)
	require.NoError(t, err)
	assert.Equal(t, ws.ID, got.ID)

	_, err = svc.Authorize(ctx, stranger, ws.ID)
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)

	_, err = svc.Authorize(ctx, owner, uuid.New())
	require.ErrorIs(t, err, service.ErrWorkspaceNotFound)
}

func TestWorkspaceRename(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService()
	owner, stranger := uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)
	_, err = svc.Create(ctx, owner, "Globex", "")
	require.NoError(t, err)

	renamed, err := svc.Rename(ctx, owner, ws.ID, " Acme Renamed ")
	require.NoError(t, err)
	assert.Equal(t, "Acme Renamed", renamed.Name)
	assert.Equal(t, "acme", renamed.Slug, "renaming never moves the address")

	_, err = svc.Rename(ctx, owner, ws.ID, "globex")
	require.ErrorIs(t, err, service.ErrWorkspaceNameTaken)

	_, err = svc.Rename(ctx, owner, ws.ID, "Acme renamed")
	require.NoError(t, err, "re-casing its own name is not a conflict")

	_, err = svc.Rename(ctx, stranger, ws.ID, "Mine now")
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)

	_, err = svc.Rename(ctx, owner, ws.ID, "")
	require.ErrorIs(t, err, service.ErrInvalidWorkspaceName)
}

func TestWorkspaceDelete(t *testing.T) {
	ctx := context.Background()
	svc := newWorkspaceService()
	owner, stranger := uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)

	require.ErrorIs(t, svc.Delete(ctx, stranger, ws.ID), service.ErrWorkspaceForbidden)

	require.NoError(t, svc.Delete(ctx, owner, ws.ID))
	_, err = svc.Authorize(ctx, owner, ws.ID)
	require.ErrorIs(t, err, service.ErrWorkspaceNotFound, "a deleted workspace is gone")
	list, err := svc.List(ctx, owner)
	require.NoError(t, err)
	assert.Empty(t, list)

	again, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err, "deleting frees the name and slug")
	assert.Equal(t, "acme", again.Slug)
}

// Access is membership (ADR-041): the creator is the owner member, another
// member is authorized with their own role, and a non-member is forbidden.
func TestWorkspaceAuthorize_ByMembership(t *testing.T) {
	ctx := context.Background()
	svc, store := newWorkspaceServiceWith(mock.NewAuditStore(), mock.NewTransactor())
	owner, viewer, stranger := uuid.New(), uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)
	assert.Equal(t, service.RoleOwner, ws.Role)

	m, err := store.GetLive(ctx, ws.ID, owner)
	require.NoError(t, err)
	assert.Equal(t, service.RoleOwner, m.Role)
	assert.Nil(t, m.InvitedBy)

	_, err = store.Add(ctx, ws.ID, viewer, service.RoleViewer, &owner)
	require.NoError(t, err)
	got, err := svc.Authorize(ctx, viewer, ws.ID)
	require.NoError(t, err)
	assert.Equal(t, service.RoleViewer, got.Role)

	list, err := svc.List(ctx, viewer)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, service.RoleViewer, list[0].Role)

	_, err = svc.Authorize(ctx, stranger, ws.ID)
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)
	_, err = svc.Authorize(ctx, owner, uuid.New())
	require.ErrorIs(t, err, service.ErrWorkspaceNotFound)
}

// Renaming and deleting stay with the owner; an admin is forbidden.
func TestWorkspaceRenameDelete_OwnerOnly(t *testing.T) {
	ctx := context.Background()
	svc, store := newWorkspaceServiceWith(mock.NewAuditStore(), mock.NewTransactor())
	owner, admin := uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)
	_, err = store.Add(ctx, ws.ID, admin, service.RoleAdmin, &owner)
	require.NoError(t, err)

	_, err = svc.Rename(ctx, admin, ws.ID, "Taken over")
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)
	require.ErrorIs(t, svc.Delete(ctx, admin, ws.ID), service.ErrWorkspaceForbidden)

	renamed, err := svc.Rename(ctx, owner, ws.ID, "Acme Corp")
	require.NoError(t, err)
	assert.Equal(t, service.RoleOwner, renamed.Role)
}

// Any member lists the members; the role filter is validated first.
func TestWorkspaceListMembers(t *testing.T) {
	ctx := context.Background()
	svc, store := newWorkspaceServiceWith(mock.NewAuditStore(), mock.NewTransactor())
	owner, member, stranger := uuid.New(), uuid.New(), uuid.New()
	ws, err := svc.Create(ctx, owner, "Acme", "")
	require.NoError(t, err)
	_, err = store.Add(ctx, ws.ID, member, service.RoleMember, &owner)
	require.NoError(t, err)

	page, err := svc.ListMembers(ctx, member, ws.ID, "", 20, 0)
	require.NoError(t, err)
	require.Equal(t, 2, page.Total)
	assert.Equal(t, owner, page.Members[0].UserID, "the owner comes first")

	page, err = svc.ListMembers(ctx, owner, ws.ID, service.RoleMember, 20, 0)
	require.NoError(t, err)
	require.Len(t, page.Members, 1)
	assert.Equal(t, member, page.Members[0].UserID)

	_, err = svc.ListMembers(ctx, owner, ws.ID, "superuser", 20, 0)
	require.ErrorIs(t, err, service.ErrInvalidWorkspaceRole)
	_, err = svc.ListMembers(ctx, stranger, ws.ID, "", 20, 0)
	require.ErrorIs(t, err, service.ErrWorkspaceForbidden)
}
