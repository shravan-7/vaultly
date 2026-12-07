//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// requestAccess asks for e.locked as role and returns the request.
func (e *accessEnv) requestAccess(t *testing.T, role, message string) dto.AccessRequestResponse {
	t.Helper()
	res := e.as(t, role, http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked, "message": message})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var r dto.AccessRequestResponse
	decodeData(t, res.body, &r)
	return r
}

func (e *accessEnv) listRequests(t *testing.T, role, query string) []dto.AccessRequestResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/access-requests"+query, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out []dto.AccessRequestResponse
	decodeData(t, res.body, &out)
	return out
}

func (e *accessEnv) canOpen(t *testing.T, role string) bool {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults/"+e.locked+"/secrets", nil)
	return res.statusCode == http.StatusOK
}

// A member asks, an admin approves for a day: the grant exists, linked to
// the request, and the member opens the vault. Admins were emailed about
// the request, and the member about the decision.
func TestAccessRequests_RequestAndApprove(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "Need it for the migration")
	assert.Equal(t, "pending", r.Status)
	assert.Equal(t, "Production", r.VaultName)
	assert.Equal(t, e.people["member"].email, r.RequesterEmail)

	for _, role := range []string{"owner", "admin"} {
		mails := app.accessMail.To(e.people[role].email)
		require.Len(t, mails, 1, role)
		assert.Equal(t, service.AccessRequestEmailNew, mails[0].Kind)
		assert.Equal(t, "Production", mails[0].VaultName)
		assert.Equal(t, "Acme", mails[0].WorkspaceName)
	}

	until := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": until.Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var approved dto.AccessRequestResponse
	decodeData(t, res.body, &approved)
	assert.Equal(t, "approved", approved.Status)
	assert.Equal(t, e.people["admin"].email, approved.ReviewerEmail)
	require.NotNil(t, approved.GrantExpiresAt)
	assert.True(t, e.canOpen(t, "member"))

	var linked string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT access_request_id::text FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`,
		e.people["member"].id).Scan(&linked))
	assert.Equal(t, r.ID, linked)

	mails := app.accessMail.To(e.people["member"].email)
	require.Len(t, mails, 1)
	assert.Equal(t, service.AccessRequestEmailApproved, mails[0].Kind)
	require.NotNil(t, mails[0].ExpiresAt)

	var meta json.RawMessage
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata FROM audit_logs WHERE action = 'access.approved' AND resource_id = $1`, r.ID).Scan(&meta))
	assert.Contains(t, string(meta), `"grantCreated": true`)
}

// The refusals: duplicates, someone who already has access, owners and
// admins, someone else's request, long text, and the hourly budget.
func TestAccessRequests_Refusals(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "")

	res := e.as(t, "member", http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked})
	assert.Equal(t, http.StatusConflict, res.statusCode, "one pending request per vault")
	for _, role := range []string{"owner", "admin"} {
		res = e.as(t, role, http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked})
		assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, "%s already opens every vault", role)
	}
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, e.people["viewer"].id, nil)
	res = e.as(t, "viewer", http.MethodPost, "/access-requests", map[string]any{"vaultId": e.vault})
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, "already granted")
	res = e.as(t, "viewer", http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked, "message": string(make([]byte, 501))})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)

	for _, role := range []string{"member", "viewer"} {
		res = e.as(t, role, http.MethodPost, "/access-requests/"+r.ID+"/approve", map[string]any{})
		assert.Equal(t, http.StatusForbidden, res.statusCode, "%s can't approve", role)
		res = e.as(t, role, http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{})
		assert.Equal(t, http.StatusForbidden, res.statusCode)
	}
	res = e.as(t, "viewer", http.MethodPost, "/access-requests/"+r.ID+"/withdraw", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "only the requester withdraws")

	// Members see only their own; owners and admins see the workspace's.
	e.requestAccess(t, "viewer", "")
	assert.Len(t, e.listRequests(t, "member", ""), 1)
	assert.Len(t, e.listRequests(t, "viewer", ""), 1)
	assert.Len(t, e.listRequests(t, "admin", "?status=pending"), 2)
	assert.Empty(t, e.listRequests(t, "admin", "?mine=true"))

	// The hourly budget.
	_, err := app.pool.Exec(t.Context(), `INSERT INTO access_requests (workspace_id, vault_id, requester_id, status)
		SELECT $1, $2, $3, 'withdrawn' FROM generate_series(1, 20)`, e.ws, e.vault, e.people["member"].id)
	require.NoError(t, err)
	res = e.as(t, "member", http.MethodPost, "/access-requests/"+r.ID+"/withdraw", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "member", http.MethodPost, "/access-requests", map[string]any{"vaultId": e.locked})
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode, string(res.body))
}

// Reject with a reason, withdraw, and ask again: every transition, each
// audited, and a decided request can't be decided again.
func TestAccessRequests_RejectWithdrawAndAskAgain(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "")
	res := e.as(t, "owner", http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{"reason": "use staging"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var rejected dto.AccessRequestResponse
	decodeData(t, res.body, &rejected)
	assert.Equal(t, "rejected", rejected.Status)
	assert.Equal(t, "use staging", rejected.RejectionReason)
	assert.False(t, e.canOpen(t, "member"))
	mails := app.accessMail.To(e.people["member"].email)
	require.Len(t, mails, 1)
	assert.Equal(t, "use staging", mails[0].Reason)

	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve", map[string]any{})
	assert.Equal(t, http.StatusConflict, res.statusCode, "already decided")
	res = e.as(t, "member", http.MethodPost, "/access-requests/"+r.ID+"/withdraw", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode)

	again := e.requestAccess(t, "member", "please")
	res = e.as(t, "member", http.MethodPost, "/access-requests/"+again.ID+"/withdraw", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+again.ID+"/approve", map[string]any{})
	assert.Equal(t, http.StatusConflict, res.statusCode, "withdrawn")
	res = e.as(t, "admin", http.MethodPost, "/access-requests/00000000-0000-4000-8000-000000000000/approve", map[string]any{})
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	var actions []string
	rows, err := app.pool.Query(t.Context(), `SELECT action FROM audit_logs WHERE resource_type = 'access_request' ORDER BY created_at`)
	require.NoError(t, err)
	for rows.Next() {
		var a string
		require.NoError(t, rows.Scan(&a))
		actions = append(actions, a)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"access.requested", "access.rejected", "access.requested", "access.withdrawn"}, actions)
}

// Two admins acting on one request at once: exactly one wins.
func TestAccessRequests_ConcurrentDecisions(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "")
	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i, role := range []string{"owner", "admin"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path := "/api/v1/access-requests/" + r.ID + "/approve"
			if i == 1 {
				path = "/api/v1/access-requests/" + r.ID + "/reject"
			}
			statuses[i] = rawPost(t.Context(), app.server.URL+path, e.people[role].token, e.ws)
		}()
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, statuses)
	var grants int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1`, e.people["member"].id).Scan(&grants))
	assert.LessOrEqual(t, grants, 1)
}

// Approving when the requester already has access (granted directly
// meanwhile) records the approval without a second grant; approving for
// someone who left is refused.
func TestAccessRequests_ApproveEdgeCases(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "")
	app.grantVault(t, e.people["owner"].token, e.ws, e.locked, e.people["member"].id, nil)
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var grants int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, e.people["member"].id).Scan(&grants))
	assert.Equal(t, 1, grants)
	var approvedReq dto.AccessRequestResponse
	decodeData(t, res.body, &approvedReq)
	assert.Nil(t, approvedReq.GrantExpiresAt, "records the permanent access they already had")

	v := e.requestAccess(t, "viewer", "")
	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/leave", nil, withBearer(e.people["viewer"].token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+v.ID+"/approve", map[string]any{})
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, string(res.body))
	var status string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT status FROM access_requests WHERE id = $1`, v.ID).Scan(&status))
	assert.Equal(t, "pending", status, "the refused approval rolled back")
	assert.Empty(t, e.listRequests(t, "admin", "?status=pending"), "nobody can act on a pending request from someone who left")
}

// rawPost posts an empty JSON body as a workspace member and returns the
// status, or -1 if the request failed. No assertions, so goroutines may
// call it.
func rawPost(ctx context.Context, url, token, workspaceID string) int {
	return rawCall(ctx, http.MethodPost, url, token, workspaceID, "{}")
}

// rawCall sends one request and returns only its status (-1 if it failed),
// so it can run in a goroutine without asserting there.
func rawCall(ctx context.Context, method, url, token, workspaceID, body string) int {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader([]byte(body)))
	if err != nil {
		return -1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-Id", workspaceID)
	resp, err := app.client.Do(req)
	if err != nil {
		return -1
	}
	defer resp.Body.Close()
	return resp.StatusCode
}
