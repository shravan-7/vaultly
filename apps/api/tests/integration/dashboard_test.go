//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// The dashboard (Slice 7.5).

func (e *accessEnv) dashboard(t *testing.T, role string) dto.DashboardResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/dashboard", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.DashboardResponse
	decodeData(t, res.body, &out)
	return out
}

// pageTotal is a listing's meta.total, as the page it comes from shows it.
func (e *accessEnv) pageTotal(t *testing.T, role, path string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var meta struct {
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &meta))
	return meta.Meta.Total
}

// visibleSecrets sums the vault list's secret counts, as the vaults page
// shows them.
func (e *accessEnv) visibleSecrets(t *testing.T, role string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults?perPage=100", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var vaults []dto.VaultResponse
	decodeData(t, res.body, &vaults)
	n := 0
	for i := range vaults {
		if vaults[i].SecretCount != nil {
			n += *vaults[i].SecretCount
		}
	}
	return n
}

func (e *accessEnv) expiringListed(t *testing.T, role string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/secrets/expiring?limit=50", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out []dto.ExpiringSecretResponse
	decodeData(t, res.body, &out)
	return len(out)
}

// newDashboardEnv: the member and the viewer hold Staging, not Production.
// Both secrets expire this week; a trashed one doesn't count. The owner
// shared from Production and the member from Staging. The member and the
// viewer each asked for Production.
func newDashboardEnv(t *testing.T) accessEnv {
	t.Helper()
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, nil)
	app.grantVault(t, owner, e.ws, e.vault, e.people["viewer"].id, nil)
	inDays(t, e.secret, 3)
	inDays(t, e.lockedSecret, 2)

	trashed := e.secretFor(t)
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+trashed, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	e.shareLocked(t, "owner")
	res = e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	e.requestAccess(t, "member", "")
	e.requestAccess(t, "viewer", "")
	return e
}

// Each role's counts: what they can see, and whose requests are counted.
func TestDashboard_CountsPerRole(t *testing.T) {
	e := newDashboardEnv(t)
	two, one := 2, 1
	want := map[string]dto.DashboardResponse{
		"owner":  {Vaults: 2, Secrets: 2, ExpiringSoon: 2, PendingRequests: 2, RequestsScope: "queue", ActiveShareLinks: &two},
		"admin":  {Vaults: 2, Secrets: 2, ExpiringSoon: 2, PendingRequests: 2, RequestsScope: "queue", ActiveShareLinks: &two},
		"member": {Vaults: 2, Secrets: 1, ExpiringSoon: 1, PendingRequests: 1, RequestsScope: "mine", ActiveShareLinks: &one},
		"viewer": {Vaults: 2, Secrets: 1, ExpiringSoon: 1, PendingRequests: 1, RequestsScope: "mine", ActiveShareLinks: nil},
	}
	for role, w := range want {
		assert.Equal(t, w, e.dashboard(t, role), role)
	}
}

// Every count is the number the page it links to shows.
func TestDashboard_MatchesThePages(t *testing.T) {
	e := newDashboardEnv(t)
	for _, role := range []string{"owner", "admin", "member", "viewer"} {
		d := e.dashboard(t, role)
		assert.Equal(t, e.pageTotal(t, role, "/vaults"), d.Vaults, role+" vaults")
		assert.Equal(t, e.visibleSecrets(t, role), d.Secrets, role+" secrets")
		assert.Equal(t, e.expiringListed(t, role), d.ExpiringSoon, role+" expiring")
		assert.Equal(t, e.pageTotal(t, role, "/access-requests?status=pending"), d.PendingRequests, role+" requests")
		if d.ActiveShareLinks != nil {
			assert.Equal(t, e.pageTotal(t, role, "/share-links?status=active"), *d.ActiveShareLinks, role+" links")
		}
	}
	// The viewer has no share-links page to match.
	res := e.as(t, "viewer", http.MethodGet, "/share-links", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
}

// Losing a grant takes its vault's secrets, expiring secrets and the
// person's links into it off their dashboard; a decided request leaves the
// queue.
func TestDashboard_FollowsChanges(t *testing.T) {
	e := newDashboardEnv(t)
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	none := 0
	d := e.dashboard(t, "member")
	assert.Equal(t, 0, d.Secrets)
	assert.Equal(t, 0, d.ExpiringSoon)
	assert.Equal(t, &none, d.ActiveShareLinks, "the link into the vault they lost")
	assert.Equal(t, 2, d.Vaults, "every vault is still listed, locked")

	pending := e.listRequests(t, "admin", "?status=pending")
	require.NotEmpty(t, pending)
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+pending[0].ID+"/reject", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 1, e.dashboard(t, "admin").PendingRequests)
}

// Someone outside the workspace gets nothing.
func TestDashboard_OutsiderRefused(t *testing.T) {
	e := newAccessEnv(t)
	stranger := app.newPerson(t)
	res := app.do(t, http.MethodGet, "/api/v1/dashboard", nil, withBearer(stranger.token), withWorkspace(e.ws))
	assert.NotEqual(t, http.StatusOK, res.statusCode)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, res.statusCode)
}
