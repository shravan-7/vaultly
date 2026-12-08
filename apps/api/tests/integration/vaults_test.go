//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// withWorkspace sets X-Workspace-ID.
func withWorkspace(id string) requestOpt {
	return func(r *http.Request) { r.Header.Set(middleware.HeaderWorkspaceID, id) }
}

func (a *testApp) createVault(t *testing.T, token, workspaceID string, body map[string]string) dto.VaultResponse {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/vaults", body, withBearer(token), withWorkspace(workspaceID))
	require.Equalf(t, http.StatusCreated, res.statusCode, "create vault: %s", res.body)
	var v dto.VaultResponse
	decodeData(t, res.body, &v)
	return v
}

type vaultList struct {
	Data []dto.VaultResponse `json:"data"`
	Meta struct {
		Page    int `json:"page"`
		PerPage int `json:"perPage"`
		Total   int `json:"total"`
	} `json:"meta"`
}

func (a *testApp) listVaults(t *testing.T, token, workspaceID, query string) vaultList {
	t.Helper()
	res := a.do(t, http.MethodGet, "/api/v1/vaults"+query, nil, withBearer(token), withWorkspace(workspaceID))
	require.Equalf(t, http.StatusOK, res.statusCode, "list vaults: %s", res.body)
	var out vaultList
	require.NoError(t, json.Unmarshal(res.body, &out))
	return out
}

// Slice 1.3 end to end: create, list with search and paging, update, delete,
// and the workspace's vault count follows along.
func TestVaults_Lifecycle(t *testing.T) {
	app.resetTables(t)
	token := app.signedInUser(t)
	ws := app.createWorkspace(t, token, "Acme")

	empty := app.listVaults(t, token, ws.ID, "")
	assert.Empty(t, empty.Data)
	assert.Equal(t, 0, empty.Meta.Total, "an empty page still reports total 0")

	prod := app.createVault(t, token, ws.ID, map[string]string{"name": "Production", "description": "prod creds", "color": "#EF4444"})
	assert.Equal(t, "#ef4444", prod.Color)
	assert.Equal(t, ws.ID, prod.WorkspaceID)
	require.NotNil(t, prod.SecretCount)
	assert.Zero(t, *prod.SecretCount)
	assert.Equal(t, "full", prod.Access)
	app.createVault(t, token, ws.ID, map[string]string{"name": "Staging"})
	app.createVault(t, token, ws.ID, map[string]string{"name": "Dev"})

	all := app.listVaults(t, token, ws.ID, "?perPage=2")
	assert.Equal(t, 3, all.Meta.Total)
	require.Len(t, all.Data, 2)
	assert.Equal(t, "Dev", all.Data[0].Name, "alphabetical")
	page2 := app.listVaults(t, token, ws.ID, "?perPage=2&page=2")
	require.Len(t, page2.Data, 1)
	assert.Equal(t, "Staging", page2.Data[0].Name)
	beyond := app.listVaults(t, token, ws.ID, "?perPage=2&page=9")
	assert.Empty(t, beyond.Data)
	assert.Equal(t, 3, beyond.Meta.Total, "a page past the end still reports the total")

	found := app.listVaults(t, token, ws.ID, "?search=PROD")
	require.Len(t, found.Data, 1)
	assert.Equal(t, prod.ID, found.Data[0].ID)
	assert.Empty(t, app.listVaults(t, token, ws.ID, "?search=%25").Data, "LIKE wildcards in a search match literally")

	res := app.do(t, http.MethodPatch, "/api/v1/vaults/"+prod.ID,
		map[string]string{"name": "Prod", "color": "#22c55e"}, withBearer(token), withWorkspace(ws.ID))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var updated dto.VaultResponse
	decodeData(t, res.body, &updated)
	assert.Equal(t, "Prod", updated.Name)
	assert.Equal(t, "prod creds", updated.Description, "an omitted field is unchanged")
	assert.Equal(t, "#22c55e", updated.Color)

	list := app.listWorkspaces(t, token)
	require.Len(t, list, 1)
	assert.Equal(t, 3, list[0].VaultCount)

	res = app.do(t, http.MethodDelete, "/api/v1/vaults/"+prod.ID, nil, withBearer(token), withWorkspace(ws.ID))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	res = app.do(t, http.MethodGet, "/api/v1/vaults/"+prod.ID, nil, withBearer(token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	assert.Equal(t, 2, app.listWorkspaces(t, token)[0].VaultCount, "deleted vaults don't count")
}

// Vaults never leak across workspaces: another user's workspace is 403, and
// a vault id from another workspace is 404 even for its own owner.
func TestVaults_Isolation(t *testing.T) {
	app.resetTables(t)
	alice := app.signedInUser(t)
	bob := app.signedInUser(t)
	aliceWS := app.createWorkspace(t, alice, "Alice Co")
	aliceOther := app.createWorkspace(t, alice, "Alice Side")
	bobWS := app.createWorkspace(t, bob, "Bob Co")
	vault := app.createVault(t, alice, aliceWS.ID, map[string]string{"name": "Production"})

	// Bob naming Alice's workspace: forbidden on every route.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/vaults"},
		{http.MethodPost, "/api/v1/vaults"},
		{http.MethodGet, "/api/v1/vaults/" + vault.ID},
		{http.MethodPatch, "/api/v1/vaults/" + vault.ID},
		{http.MethodDelete, "/api/v1/vaults/" + vault.ID},
	} {
		res := app.do(t, tc.method, tc.path, map[string]string{"name": "x"}, withBearer(bob), withWorkspace(aliceWS.ID))
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s %s: %s", tc.method, tc.path, res.body)
	}

	// Bob naming his own workspace but Alice's vault id: not found.
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		res := app.do(t, method, "/api/v1/vaults/"+vault.ID, map[string]string{"name": "x"}, withBearer(bob), withWorkspace(bobWS.ID))
		assert.Equalf(t, http.StatusNotFound, res.statusCode, "%s: %s", method, res.body)
	}
	assert.Empty(t, app.listVaults(t, bob, bobWS.ID, "").Data)

	// Alice's own other workspace can't see it either.
	res := app.do(t, http.MethodGet, "/api/v1/vaults/"+vault.ID, nil, withBearer(alice), withWorkspace(aliceOther.ID))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	assert.Empty(t, app.listVaults(t, alice, aliceOther.ID, "").Data)

	// Still intact where it lives.
	res = app.do(t, http.MethodGet, "/api/v1/vaults/"+vault.ID, nil, withBearer(alice), withWorkspace(aliceWS.ID))
	require.Equal(t, http.StatusOK, res.statusCode)
}

func TestVaults_WorkspaceHeaderAndValidation(t *testing.T) {
	app.resetTables(t)
	token := app.signedInUser(t)
	ws := app.createWorkspace(t, token, "Acme")

	res := app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(token))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the header is required")
	res = app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(token), withWorkspace("nope"))
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	res = app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(token), withWorkspace(uuid.NewString()))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	// A deleted workspace takes its vaults with it.
	app.createVault(t, token, ws.ID, map[string]string{"name": "Production"})
	app.reverify(t, token)
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws.ID, nil, withBearer(token))
	require.Equal(t, http.StatusOK, res.statusCode)
	res = app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	ws = app.createWorkspace(t, token, "Acme 2")
	app.createVault(t, token, ws.ID, map[string]string{"name": "Production"})
	for _, body := range []map[string]string{
		{"name": ""},
		{"name": "ok", "color": "red"},
	} {
		res = app.do(t, http.MethodPost, "/api/v1/vaults", body, withBearer(token), withWorkspace(ws.ID))
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%v: %s", body, res.body)
		requireErrorCode(t, res.body, "validation_error")
	}
	res = app.do(t, http.MethodPost, "/api/v1/vaults", map[string]string{"name": "PRODUCTION"}, withBearer(token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusConflict, res.statusCode)
	res = app.do(t, http.MethodPatch, "/api/v1/vaults/"+uuid.NewString(), map[string]string{}, withBearer(token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "an empty patch is rejected")
}
