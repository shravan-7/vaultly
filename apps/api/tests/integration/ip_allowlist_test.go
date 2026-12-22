//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// Slice 12.3 (ADR-083): a workspace limited to IP ranges.

const (
	officeIP    = "203.0.113.7"
	elsewhereIP = "192.0.2.50"
)

// fromIP makes the request come from ip, as a trusted proxy (the harness's
// client is on loopback) reports it.
func fromIP(ip string) requestOpt {
	return func(r *http.Request) { r.Header.Set("X-Forwarded-For", ip) }
}

func (e permEnv) setIPAllowlist(t *testing.T, role, ip string, people, accounts []string) response {
	t.Helper()
	return app.do(t, http.MethodPut, "/api/v1/workspaces/"+e.ws+"/ip-allowlist",
		map[string]any{"people": people, "serviceAccounts": accounts}, withBearer(e.people[role].token), fromIP(ip))
}

func TestIPAllowlist_PeopleAndServiceAccounts(t *testing.T) {
	e := newSAEnv(t, "reader")
	res := e.setIPAllowlist(t, "owner", officeIP, []string{"203.0.113.0/24"}, []string{"198.51.100.4"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var l dto.IPAllowlistResponse
	decodeData(t, res.body, &l)
	assert.Equal(t, dto.IPAllowlistResponse{People: []string{"203.0.113.0/24"}, ServiceAccounts: []string{"198.51.100.4/32"}, YourIP: officeIP}, l)

	get := func(token, path, ip string) response {
		return app.do(t, http.MethodGet, "/api/v1"+path, nil, withBearer(token), withWorkspace(e.ws), fromIP(ip))
	}
	refused := func(res response, why string) {
		t.Helper()
		assert.Equal(t, http.StatusForbidden, res.statusCode, why)
		requireErrorCode(t, res.body, "ip_not_allowed")
	}
	for role := range e.people {
		token := e.people[role].token
		assert.Equal(t, http.StatusOK, get(token, "/vaults", officeIP).statusCode, role)
		refused(get(token, "/vaults", elsewhereIP), role)
		refused(get(token, "/vaults", "198.51.100.4"), role+" from the service accounts' address")
		// The routes that name the workspace in their path.
		refused(get(token, "/workspaces/"+e.ws, elsewhereIP), role)
		refused(get(token, "/workspaces/"+e.ws+"/members", elsewhereIP), role)
		refused(get(token, "/events", elsewhereIP), role)
	}
	refused(e.setIPAllowlist(t, "owner", elsewhereIP, []string{}, []string{}), "it can't be lifted from outside")
	assert.Equal(t, http.StatusOK, get(e.token, "/vaults", "198.51.100.4").statusCode)
	refused(get(e.token, "/vaults", officeIP), "a service account from people's range")

	// A client's own X-Forwarded-For line doesn't help.
	res = app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(e.people["owner"].token), withWorkspace(e.ws), func(r *http.Request) {
		r.Header.Add("X-Forwarded-For", officeIP)
		r.Header.Add("X-Forwarded-For", elsewhereIP)
	})
	refused(res, "spoofed")

	// The list of workspaces still names it, and says why it's closed.
	var list []dto.WorkspaceResponse
	decodeData(t, get(e.people["owner"].token, "/workspaces", elsewhereIP).body, &list)
	require.Len(t, list, 1)
	assert.False(t, list[0].IPAllowed)
	assert.Zero(t, list[0].VaultCount, "nothing of what's in it")
	decodeData(t, get(e.people["owner"].token, "/workspaces", officeIP).body, &list)
	assert.True(t, list[0].IPAllowed)
	assert.NotZero(t, list[0].VaultCount)

	// The operator's way back.
	db := &database.Pool{Pool: app.pool}
	svc := service.NewWorkspaceService(postgres.NewWorkspaceStore(db), postgres.NewMembershipStore(db), postgres.NewAuditStore(db), postgres.NewTransactor(db))
	_, err := svc.ClearIPAllowlist(t.Context(), list[0].Slug, operator.ClearIPAllowlistActor)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, get(e.people["owner"].token, "/vaults", elsewhereIP).statusCode)

	rows, err := app.pool.Query(t.Context(), `SELECT actor_email || ' ' || (metadata->'to'->>'people') FROM audit_logs
		WHERE workspace_id = $1 AND action = 'workspace.ip_allowlist_changed' ORDER BY created_at`, e.ws)
	require.NoError(t, err)
	defer rows.Close()
	var recorded []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		recorded = append(recorded, s)
	}
	assert.Equal(t, []string{e.people["owner"].email + ` ["203.0.113.0/24"]`, operator.ClearIPAllowlistActor + " []"}, recorded)
}

func TestIPAllowlist_WhoMayChangeIt(t *testing.T) {
	e := newPermEnv(t)
	for _, role := range []string{"admin", "member", "viewer"} {
		res := e.setIPAllowlist(t, role, officeIP, []string{}, []string{})
		assert.Equal(t, http.StatusForbidden, res.statusCode, role)
		requireErrorCode(t, res.body, "forbidden")
	}
	path := "/workspaces/" + e.ws + "/ip-allowlist"
	assert.Equal(t, http.StatusOK, e.as(t, "admin", http.MethodGet, path, nil).statusCode)
	assert.Equal(t, http.StatusForbidden, e.as(t, "member", http.MethodGet, path, nil).statusCode)

	res := e.setIPAllowlist(t, "owner", elsewhereIP, []string{officeIP}, nil)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "accounts missing: %s", res.body)
	res = e.setIPAllowlist(t, "owner", elsewhereIP, []string{officeIP}, []string{})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "lock you out")
	res = e.setIPAllowlist(t, "owner", elsewhereIP, []string{}, []string{"office"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "serviceAccounts")

	// A session alone can't: it takes a recent re-verification.
	p := app.newPerson(t)
	ws := app.createWorkspace(t, p.token, "Fresh").ID
	res = app.authed(t, p.token, http.MethodPut, "/workspaces/"+ws+"/ip-allowlist", map[string]any{"people": []string{}, "serviceAccounts": []string{}})
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "reverification_required")
}

// A change ends open live streams: they were let in under the old list.
func TestIPAllowlist_ChangeEndsStreams(t *testing.T) {
	e := newPermEnv(t)
	s := e.stream(t, "member")
	res := e.setIPAllowlist(t, "owner", officeIP, []string{officeIP}, []string{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	s.ends(t)
}

// A signed export link needs no sign-in, but does need the right address.
func TestIPAllowlist_ExportLink(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.fillVault(t)
	app.reverify(t, e.token)
	created := e.requestExport(t, "zip")
	queued, ok := app.exportQueue.last()
	require.True(t, ok)
	require.NoError(t, exportWorker(&exportMail{}).Build(t.Context(), queued))
	link, res := e.exportLink(t, created.ID)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodPut, "/api/v1/workspaces/"+e.ws+"/ip-allowlist",
		map[string]any{"people": []string{officeIP}, "serviceAccounts": []string{}}, withBearer(e.token), fromIP(officeIP))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	res = app.do(t, http.MethodGet, "/api/v1"+*link.Path, nil, fromIP(elsewhereIP))
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "ip_not_allowed")
	assert.Equal(t, http.StatusOK, app.do(t, http.MethodGet, "/api/v1"+*link.Path, nil, fromIP(officeIP)).statusCode)
}
