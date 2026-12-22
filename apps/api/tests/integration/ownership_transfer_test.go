//go:build integration

package integration

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e mgmtEnv) transfer(t *testing.T, caller, target, password string) response {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/transfer",
		map[string]string{"userId": e.people[target].id, "password": password}, withBearer(e.people[caller].token))
}

// ownerOf is the workspace's owner_id, and how many live owner memberships it has.
func (e mgmtEnv) ownerOf(t *testing.T) (ownerID string, owners int) {
	t.Helper()
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT w.owner_id::text,
		        (SELECT count(*) FROM workspace_memberships m
		          WHERE m.workspace_id = w.id AND m.role = 'owner' AND m.removed_at IS NULL)::int
		   FROM workspaces w WHERE w.id = $1`, e.ws).Scan(&ownerID, &owners))
	return ownerID, owners
}

// The owner hands the workspace to an admin (#93): roles swap in the
// memberships and owner_id together, it's audited, and the former owner can
// then leave.
func TestTransfer_HandsTheWorkspaceToAnAdmin(t *testing.T) {
	e := newMgmtEnv(t)
	owned := []requestOpt{withBearer(e.people["owner"].token), withWorkspace(e.ws)}
	res := app.do(t, http.MethodPost, "/api/v1/vaults", map[string]string{"name": "Counted"}, owned...)
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var vault dto.VaultResponse
	decodeData(t, res.body, &vault)
	res = app.do(t, http.MethodPost, "/api/v1/vaults/"+vault.ID+"/secrets",
		map[string]any{"type": "api_key", "label": "Counted", "fields": map[string]string{"key": "sk"}}, owned...)
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var before, ws dto.WorkspaceResponse
	decodeData(t, app.authed(t, e.people["owner"].token, http.MethodGet, "/workspaces/"+e.ws, nil).body, &before)
	require.Positive(t, before.SecretCount)

	res = e.transfer(t, "owner", "admin", testPassword)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &ws)
	assert.Equal(t, "admin", ws.Role, "the response is from the caller's new seat")
	assert.Equal(t, before.VaultCount, ws.VaultCount)
	assert.Equal(t, before.SecretCount, ws.SecretCount)

	owner, owners := e.ownerOf(t)
	assert.Equal(t, e.people["admin"].id, owner)
	assert.Equal(t, 1, owners)
	assert.Equal(t, "owner", e.roleOf(t, "admin"))
	assert.Equal(t, "admin", e.roleOf(t, "owner"))

	events := e.auditMeta(t, "workspace.ownership_transferred")
	require.Len(t, events, 1)
	assert.Equal(t, e.people["owner"].id, events[0]["from"])
	assert.Equal(t, e.people["admin"].id, events[0]["to"])

	// The new owner runs the workspace; the old one can't rename it, and can leave.
	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws, map[string]string{"name": "Renamed"},
		withBearer(e.people["admin"].token))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws, map[string]string{"name": "Mine"},
		withBearer(e.people["owner"].token))
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	res = e.leave(t, "owner")
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// Only the owner transfers, only to a live admin, and only with the right
// password.
func TestTransfer_Refusals(t *testing.T) {
	e := newMgmtEnv(t)
	for _, caller := range []string{"admin", "member", "viewer"} {
		res := e.transfer(t, caller, "admin2", testPassword)
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s transfers: %s", caller, res.body)
	}
	for _, target := range []string{"member", "viewer", "owner"} {
		res := e.transfer(t, "owner", target, testPassword)
		assert.Equalf(t, http.StatusUnprocessableEntity, res.statusCode, "to %s: %s", target, res.body)
	}
	// A bad target is refused before the password is looked at, so it
	// spends no lockout attempt.
	res := e.transfer(t, "owner", "member", "not-my-password")
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, string(res.body))
	e.people["outsider"] = app.newPerson(t)
	app.reverify(t, e.people["outsider"].token)
	res = e.transfer(t, "owner", "outsider", testPassword)
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, string(res.body))
	res = e.transfer(t, "outsider", "admin", testPassword)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "workspace_access_denied")

	res = e.transfer(t, "owner", "admin", "not-my-password")
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "validation_error")

	owner, owners := e.ownerOf(t)
	assert.Equal(t, e.people["owner"].id, owner, "nothing moved")
	assert.Equal(t, 1, owners)
	assert.Empty(t, e.auditMeta(t, "workspace.ownership_transferred"))
}

// Wrong passwords count toward the login lockout (ADR-027): enough of them
// lock the account, for transfers and for sign-in alike.
func TestTransfer_WrongPasswordsLockTheAccount(t *testing.T) {
	e := newMgmtEnv(t)
	for i := 0; i < testLoginMaxAttempts; i++ {
		res := e.transfer(t, "owner", "admin", "not-my-password")
		require.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	}
	res := e.transfer(t, "owner", "admin", testPassword)
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode, "locked, even with the right password: %s", res.body)
	res = app.do(t, http.MethodPost, "/api/v1/auth/login",
		map[string]string{"email": e.people["owner"].email, "password": testPassword})
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	requireErrorCode(t, res.body, "account_locked")
	owner, _ := e.ownerOf(t)
	assert.Equal(t, e.people["owner"].id, owner)
}

// The new owner can't end up with two workspaces of one name: 409
// name_conflict, and nothing changes.
func TestTransfer_NameClash(t *testing.T) {
	e := newMgmtEnv(t)
	app.createWorkspace(t, e.people["admin"].token, "acme") // same name, any case
	res := e.transfer(t, "owner", "admin", testPassword)
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "name_conflict")
	owner, owners := e.ownerOf(t)
	assert.Equal(t, e.people["owner"].id, owner)
	assert.Equal(t, 1, owners)
	assert.Equal(t, "admin", e.roleOf(t, "admin"))
	assert.Equal(t, "owner", e.roleOf(t, "owner"))
}

// Two transfers at once (to two different admins): exactly one wins, and
// the workspace ends with one owner, the one owner_id names.
func TestTransfer_ConcurrentTransfers(t *testing.T) {
	e := newMgmtEnv(t)
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i, target := range []string{"admin", "admin2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := `{"userId":"` + e.people[target].id + `","password":"` + testPassword + `"}`
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
				app.server.URL+"/api/v1/workspaces/"+e.ws+"/transfer", strings.NewReader(body))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			withBearer(e.people["owner"].token)(req)
			if resp, doErr := app.client.Do(req); doErr == nil {
				statuses[i] = resp.StatusCode
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	ok := 0
	for _, s := range statuses {
		if s == http.StatusOK {
			ok++
		} else {
			assert.Equal(t, http.StatusForbidden, s, "the loser finds it no longer owns the workspace")
		}
	}
	assert.Equal(t, 1, ok, "statuses %v", statuses)

	owner, owners := e.ownerOf(t)
	assert.Equal(t, 1, owners)
	assert.Contains(t, []string{e.people["admin"].id, e.people["admin2"].id}, owner)
	assert.Equal(t, "admin", e.roleOf(t, "owner"))
	assert.Len(t, e.auditMeta(t, "workspace.ownership_transferred"), 1)
}

// The database itself refuses two owners or a mismatched owner_id, whatever
// the code above it does.
func TestTransfer_DatabaseRefusesBrokenOwnership(t *testing.T) {
	e := newMgmtEnv(t)
	_, err := app.pool.Exec(t.Context(),
		`UPDATE workspace_memberships SET role = 'owner' WHERE workspace_id = $1 AND user_id = $2`,
		e.ws, e.people["admin"].id)
	require.Error(t, err, "a second owner")
	_, err = app.pool.Exec(t.Context(), `UPDATE workspaces SET owner_id = $2 WHERE id = $1`, e.ws, e.people["admin"].id)
	require.Error(t, err, "owner_id naming someone who isn't the owner member")
}
