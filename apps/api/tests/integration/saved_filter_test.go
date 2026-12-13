//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e permEnv) saveFilter(t *testing.T, role string, body map[string]any) (dto.SavedFilterResponse, response) {
	t.Helper()
	res := e.as(t, role, http.MethodPost, "/saved-filters", body)
	var f dto.SavedFilterResponse
	if res.statusCode == http.StatusCreated {
		decodeData(t, res.body, &f)
	}
	return f, res
}

func (e permEnv) savedFilters(t *testing.T, role, query string) ([]dto.SavedFilterResponse, response) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/saved-filters"+query, nil)
	var out []dto.SavedFilterResponse
	if res.statusCode == http.StatusOK {
		decodeData(t, res.body, &out)
	}
	return out, res
}

var prodBilling = map[string]any{"q": "stripe", "environments": []string{"production"}, "tags": []string{"billing"}, "tagMatch": "all"}

// A person saves, lists, renames, re-filters and deletes their filters, for
// a vault or for workspace search.
func TestSavedFilters_CRUD(t *testing.T) {
	e := newPermEnv(t)
	f, res := e.saveFilter(t, "member", map[string]any{"vaultId": e.vault, "name": "Prod billing", "filters": prodBilling})
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	require.NotNil(t, f.VaultID)
	assert.Equal(t, e.vault, *f.VaultID)
	var stored map[string]any
	require.NoError(t, json.Unmarshal(f.Filters, &stored))
	assert.Equal(t, "stripe", stored["q"])
	assert.Equal(t, []any{}, stored["types"], "every key is stored, arrays never null")

	// Empty lists, as the web app sends them, stay lists (never null).
	empty, res := e.saveFilter(t, "member", map[string]any{
		"name": "Empty lists", "vaultId": e.vault,
		"filters": map[string]any{"q": "", "types": []string{}, "environments": []string{}, "statuses": []string{}, "tags": []string{}, "tagMatch": "all"},
	})
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	assert.NotContains(t, string(empty.Filters), "null")
	require.Equal(t, http.StatusOK, e.as(t, "member", http.MethodDelete, "/saved-filters/"+empty.ID, nil).statusCode)

	ws, res := e.saveFilter(t, "member", map[string]any{"name": "Everything prod", "filters": map[string]any{"environments": []string{"production"}}})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	assert.Nil(t, ws.VaultID, "no vault: workspace search")

	vaultList, res := e.savedFilters(t, "member", "?vaultId="+e.vault)
	require.Equal(t, http.StatusOK, res.statusCode)
	require.Len(t, vaultList, 1)
	assert.Equal(t, "Prod billing", vaultList[0].Name)
	wsList, _ := e.savedFilters(t, "member", "")
	require.Len(t, wsList, 1)
	assert.Equal(t, "Everything prod", wsList[0].Name)

	// Rename, re-filter, both.
	res = e.as(t, "member", http.MethodPatch, "/saved-filters/"+f.ID, map[string]any{"name": "  Prod billing v2 "})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var renamed dto.SavedFilterResponse
	decodeData(t, res.body, &renamed)
	assert.Equal(t, "Prod billing v2", renamed.Name)
	assert.JSONEq(t, string(f.Filters), string(renamed.Filters), "the filters are kept")
	res = e.as(t, "member", http.MethodPatch, "/saved-filters/"+f.ID, map[string]any{"filters": map[string]any{"types": []string{"api_key"}}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	decodeData(t, res.body, &renamed)
	assert.Equal(t, "Prod billing v2", renamed.Name, "the name is kept")
	assert.Contains(t, string(renamed.Filters), `"api_key"`)

	// Names are unique per place, but the same name can live elsewhere.
	_, res = e.saveFilter(t, "member", map[string]any{"vaultId": e.vault, "name": "Prod billing v2", "filters": map[string]any{}})
	assert.Equal(t, http.StatusConflict, res.statusCode, "same vault, same name")
	_, res = e.saveFilter(t, "member", map[string]any{"name": "Everything prod", "filters": map[string]any{}})
	assert.Equal(t, http.StatusConflict, res.statusCode, "workspace search counts as one place (NULL vault)")
	_, res = e.saveFilter(t, "member", map[string]any{"name": "Prod billing v2", "filters": map[string]any{}})
	assert.Equal(t, http.StatusCreated, res.statusCode, "the same name in another place")
	res = e.as(t, "member", http.MethodPatch, "/saved-filters/"+ws.ID, map[string]any{"name": "Prod billing v2"})
	assert.Equal(t, http.StatusConflict, res.statusCode, "renaming onto a taken name")

	res = e.as(t, "member", http.MethodDelete, "/saved-filters/"+f.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	vaultList, _ = e.savedFilters(t, "member", "?vaultId="+e.vault)
	assert.Empty(t, vaultList)
	res = e.as(t, "member", http.MethodDelete, "/saved-filters/"+f.ID, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// Saved filters are private to their owner, and kept per workspace.
func TestSavedFilters_Privacy(t *testing.T) {
	e := newPermEnv(t)
	mine, res := e.saveFilter(t, "member", map[string]any{"vaultId": e.vault, "name": "Mine", "filters": map[string]any{}})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))

	for _, role := range []string{"owner", "admin", "viewer"} {
		list, r := e.savedFilters(t, role, "?vaultId="+e.vault)
		require.Equalf(t, http.StatusOK, r.statusCode, "%s: %s", role, r.body)
		assert.Emptyf(t, list, "%s doesn't see the member's filters", role)
		r = e.as(t, role, http.MethodPatch, "/saved-filters/"+mine.ID, map[string]any{"name": "Taken"})
		assert.Equalf(t, http.StatusNotFound, r.statusCode, "%s can't rename it", role)
		r = e.as(t, role, http.MethodDelete, "/saved-filters/"+mine.ID, nil)
		assert.Equalf(t, http.StatusNotFound, r.statusCode, "%s can't delete it", role)
	}

	// Another workspace: nothing, and no way to reach it.
	other := newSecretEnv(t)
	res = app.do(t, http.MethodGet, "/api/v1/saved-filters", nil, withBearer(other.token), withWorkspace(other.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.NotContains(t, string(res.body), mine.ID)
	res = app.do(t, http.MethodDelete, "/api/v1/saved-filters/"+mine.ID, nil, withBearer(other.token), withWorkspace(other.ws))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// The filters JSON is checked against the filter schema, and a person keeps
// 25 per workspace, even when saving at once.
func TestSavedFilters_ValidationAndLimit(t *testing.T) {
	e := newPermEnv(t)
	bad := map[string]map[string]any{
		"unknown key":          {"name": "a", "filters": map[string]any{"q": "x", "sneaky": true}},
		"unknown type":         {"name": "a", "filters": map[string]any{"types": []string{"nope"}}},
		"unknown environment":  {"name": "a", "filters": map[string]any{"environments": []string{"nope"}}},
		"unknown status":       {"name": "a", "filters": map[string]any{"statuses": []string{"nope"}}},
		"bad tag match":        {"name": "a", "filters": map[string]any{"tagMatch": "some"}},
		"bad tag":              {"name": "a", "filters": map[string]any{"tags": []string{"Not A Tag!"}}},
		"wrong shape":          {"name": "a", "filters": []string{"production"}},
		"q too long":           {"name": "a", "filters": map[string]any{"q": strings.Repeat("q", 101)}},
		"missing filters":      {"name": "a"},
		"null filters":         {"name": "a", "filters": nil},
		"empty name":           {"name": "  ", "filters": map[string]any{}},
		"name too long":        {"name": strings.Repeat("n", 65), "filters": map[string]any{}},
		"vault is not an id":   {"name": "a", "vaultId": "nope", "filters": map[string]any{}},
		"unknown field inside": {"name": "a", "filters": map[string]any{"types": "password"}},
	}
	for name, body := range bad {
		_, res := e.saveFilter(t, "member", body)
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%s: %s", name, res.body)
	}
	for _, status := range []string{"expiring", "active", "trashed", "expired"} {
		_, res := e.saveFilter(t, "member", map[string]any{"name": "ok " + status, "filters": map[string]any{"statuses": []string{status}}})
		require.Equalf(t, http.StatusCreated, res.statusCode, "%s: %s", status, res.body)
	}
	res := e.as(t, "member", http.MethodPatch, "/saved-filters/"+mustFirst(t, e).ID, map[string]any{"filters": map[string]any{"nope": 1}})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "an update is checked too")

	// 4 so far; fill to 25, in parallel.
	var wg sync.WaitGroup
	codes := make(chan int, 40)
	for i := range 30 {
		wg.Go(func() {
			r := e.as(t, "owner", http.MethodPost, "/saved-filters", map[string]any{"name": fmt.Sprintf("f%02d", i), "filters": map[string]any{}})
			codes <- r.statusCode
		})
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for c := range codes {
		counts[c]++
	}
	assert.Equal(t, map[int]int{http.StatusCreated: 25, http.StatusUnprocessableEntity: 5}, counts, "exactly 25 are kept")
	_, res = e.saveFilter(t, "owner", map[string]any{"name": "one more", "filters": map[string]any{}})
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode)

	// The limit is per person: the member still has room.
	_, res = e.saveFilter(t, "member", map[string]any{"name": "mine too", "filters": map[string]any{}})
	assert.Equal(t, http.StatusCreated, res.statusCode)
}

func mustFirst(t *testing.T, e permEnv) dto.SavedFilterResponse {
	t.Helper()
	list, _ := e.savedFilters(t, "member", "")
	require.NotEmpty(t, list)
	return list[0]
}

// A vault's filters go through the vault's access check: someone who can no
// longer open it gets the usual 403 on listing and saving.
func TestSavedFilters_VaultAccess(t *testing.T) {
	e := newPermEnv(t)
	_, res := e.saveFilter(t, "member", map[string]any{"vaultId": e.vault, "name": "Mine", "filters": map[string]any{}})
	require.Equal(t, http.StatusCreated, res.statusCode)

	res = e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)

	_, res = e.savedFilters(t, "member", "?vaultId="+e.vault)
	assert.Equal(t, http.StatusForbidden, res.statusCode, "lost access: the usual 403")
	_, res = e.saveFilter(t, "member", map[string]any{"vaultId": e.vault, "name": "Again", "filters": map[string]any{}})
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	// Workspace-search filters don't depend on one vault.
	_, res = e.savedFilters(t, "member", "")
	assert.Equal(t, http.StatusOK, res.statusCode)
	// A vault that isn't in this workspace.
	other := newSecretEnv(t)
	_, res = e.saveFilter(t, "owner", map[string]any{"vaultId": other.vault, "name": "x", "filters": map[string]any{}})
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// Leaving or being removed takes a person's saved filters with them; the
// others' stay.
func TestSavedFilters_RemovedWithTheMember(t *testing.T) {
	e := newMgmtEnv(t)
	save := func(role string) {
		res := e.as(t, role, http.MethodPost, "/saved-filters", map[string]any{"name": "Mine", "filters": map[string]any{}})
		require.Equalf(t, http.StatusCreated, res.statusCode, "%s: %s", role, res.body)
	}
	count := func(who string) int {
		var n int
		require.NoError(t, app.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM saved_filters WHERE workspace_id = $1 AND user_id = $2`, e.ws, e.people[who].id).Scan(&n))
		return n
	}
	for _, who := range []string{"member", "member2", "viewer", "admin"} {
		save(who)
	}
	require.Equal(t, http.StatusOK, e.remove(t, "owner", "member").statusCode)
	assert.Zero(t, count("member"), "removed: gone")
	require.Equal(t, http.StatusOK, e.leave(t, "member2").statusCode)
	assert.Zero(t, count("member2"), "left: gone")
	assert.Equal(t, 1, count("viewer"), "the others keep theirs")
	assert.Equal(t, 1, count("admin"))
}
