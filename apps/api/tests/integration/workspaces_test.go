//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// signedInUser registers a fresh user and returns its access token.
func (a *testApp) signedInUser(t *testing.T) string {
	t.Helper()
	return a.newPerson(t).token
}

func (a *testApp) createWorkspace(t *testing.T, token, name string) dto.WorkspaceResponse {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": name}, withBearer(token))
	require.Equalf(t, http.StatusCreated, res.statusCode, "create workspace: %s", res.body)
	var ws dto.WorkspaceResponse
	decodeData(t, res.body, &ws)
	return ws
}

func (a *testApp) listWorkspaces(t *testing.T, token string) []dto.WorkspaceResponse {
	t.Helper()
	res := a.do(t, http.MethodGet, "/api/v1/workspaces", nil, withBearer(token))
	require.Equalf(t, http.StatusOK, res.statusCode, "list workspaces: %s", res.body)
	var list []dto.WorkspaceResponse
	decodeData(t, res.body, &list)
	return list
}

// Slice 1.2 end to end: a user creates several workspaces, sees them listed
// with counts, renames one, and soft-deletes another.
func TestWorkspaces_Lifecycle(t *testing.T) {
	app.resetTables(t)
	token := app.signedInUser(t)

	require.Empty(t, app.listWorkspaces(t, token), "a new user has no workspaces")

	acme := app.createWorkspace(t, token, "Acme Corp")
	assert.Equal(t, "acme-corp", acme.Slug)
	assert.Equal(t, "org", acme.Type)
	assert.Equal(t, "owner", acme.Role)
	globex := app.createWorkspace(t, token, "Globex")

	// No plans (ADR-056): the workspace JSON has no plan field.
	res := app.do(t, http.MethodGet, "/api/v1/workspaces", nil, withBearer(token))
	require.Equal(t, http.StatusOK, res.statusCode)
	var raw []map[string]any
	decodeData(t, res.body, &raw)
	require.NotEmpty(t, raw)
	assert.NotContains(t, raw[0], "plan")

	list := app.listWorkspaces(t, token)
	require.Len(t, list, 2)
	assert.Equal(t, []string{acme.ID, globex.ID}, []string{list[0].ID, list[1].ID}, "oldest first")
	for _, ws := range list {
		assert.Zero(t, ws.VaultCount)
		assert.Zero(t, ws.SecretCount)
	}

	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+acme.ID, map[string]string{"name": "Acme Renamed"}, withBearer(token))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var renamed dto.WorkspaceResponse
	decodeData(t, res.body, &renamed)
	assert.Equal(t, "Acme Renamed", renamed.Name)
	assert.Equal(t, "acme-corp", renamed.Slug, "the address survives a rename")

	app.reverify(t, token)
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+globex.ID, nil, withBearer(token))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)

	list = app.listWorkspaces(t, token)
	require.Len(t, list, 1)
	assert.Equal(t, acme.ID, list[0].ID)

	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+globex.ID, nil, withBearer(token))
	assert.Equal(t, http.StatusNotFound, res.statusCode, "a deleted workspace is gone")
	requireErrorCode(t, res.body, "not_found")

	// Soft delete: the row is kept, marked deleted.
	var deleted bool
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT deleted_at IS NOT NULL FROM workspaces WHERE id = $1`, globex.ID).Scan(&deleted))
	assert.True(t, deleted)
}

// Only members can see a workspace, and only the owner can manage it: everyone else gets 403.
func TestWorkspaces_NonOwnerIsForbidden(t *testing.T) {
	app.resetTables(t)
	owner := app.signedInUser(t)
	stranger := app.signedInUser(t)
	app.reverify(t, stranger) // past the Slice 4.4 gate, to the membership check
	ws := app.createWorkspace(t, owner, "Private")

	for _, tc := range []struct {
		method string
		body   any
	}{
		{http.MethodGet, nil},
		{http.MethodPatch, map[string]string{"name": "Hijacked"}},
		{http.MethodDelete, nil},
	} {
		res := app.do(t, tc.method, "/api/v1/workspaces/"+ws.ID, tc.body, withBearer(stranger))
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s: %s", tc.method, res.body)
		requireErrorCode(t, res.body, "workspace_access_denied")
	}
	assert.Empty(t, app.listWorkspaces(t, stranger), "another user's workspace is not listed")

	// Still intact for the owner.
	res := app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID, nil, withBearer(owner))
	require.Equal(t, http.StatusOK, res.statusCode)
	var got dto.WorkspaceResponse
	decodeData(t, res.body, &got)
	assert.Equal(t, "Private", got.Name)
}

func TestWorkspaces_UniqueNamesAndSlugs(t *testing.T) {
	app.resetTables(t)
	alice := app.signedInUser(t)
	bob := app.signedInUser(t)

	app.createWorkspace(t, alice, "Acme")
	res := app.do(t, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "acme"}, withBearer(alice))
	assert.Equal(t, http.StatusConflict, res.statusCode, "one owner can't have two workspaces named alike: %s", res.body)
	requireErrorCode(t, res.body, "conflict")

	// A different owner may use the name; the global slug gets a suffix.
	bobs := app.createWorkspace(t, bob, "Acme")
	assert.Regexp(t, `^acme-[a-z0-9]{4}$`, bobs.Slug)

	// An explicit slug that's taken is a conflict, never silently changed.
	res = app.do(t, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "Mine", "slug": "acme"}, withBearer(bob))
	assert.Equal(t, http.StatusConflict, res.statusCode, "%s", res.body)

	// The table refuses a malformed slug even if the service let one through;
	// the service rejects it first with a validation error.
	res = app.do(t, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "Bad", "slug": "Not_A_Slug"}, withBearer(bob))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "%s", res.body)
	requireErrorCode(t, res.body, "validation_error")
}

func TestWorkspaces_ValidationAndAuth(t *testing.T) {
	app.resetTables(t)
	token := app.signedInUser(t)

	res := app.do(t, http.MethodPost, "/api/v1/workspaces", map[string]string{"name": "   "}, withBearer(token))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "%s", res.body)
	requireErrorCode(t, res.body, "validation_error")

	res = app.do(t, http.MethodGet, "/api/v1/workspaces/not-a-uuid", nil, withBearer(token))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+uuid.NewString(), nil, withBearer(token))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	res = app.do(t, http.MethodGet, "/api/v1/workspaces", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "workspaces require sign-in")
}
