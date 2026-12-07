//go:build integration

package integration

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// verify marks p's email verified, as following the emailed link would.
func (a *testApp) verify(t *testing.T, p person) {
	t.Helper()
	res := a.do(t, http.MethodPost, "/api/v1/auth/verify-email",
		map[string]string{"token": a.requestVerifyToken(t, p.email)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

func (a *testApp) verifiedPerson(t *testing.T) person {
	t.Helper()
	p := a.newUnverifiedPerson(t)
	a.verify(t, p)
	return p
}

func (a *testApp) invite(t *testing.T, by person, workspaceID, email, role string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/invites",
		map[string]string{"email": email, "role": role}, withBearer(by.token))
}

// inviteToken returns the token in the newest invitation emailed to `to`.
func (a *testApp) inviteToken(t *testing.T, to string) string {
	t.Helper()
	e, ok := a.invites.Last(to)
	require.Truef(t, ok, "no invitation emailed to %s", to)
	return e.Token
}

func (a *testApp) acceptInvite(t *testing.T, p person, token string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/invites/accept", map[string]string{"token": token}, withBearer(p.token))
}

// The whole round trip (Slice 2.5): the owner invites an address as viewer;
// the email goes out; the invitee inspects and accepts; they're a viewer
// member, the invite is spent, and the audit log has it all.
func TestInvites_InviteAndAccept(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	invitee := app.verifiedPerson(t)

	res := app.invite(t, owner, ws.ID, strings.ToUpper(invitee.email), "viewer")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var inv dto.InviteResponse
	decodeData(t, res.body, &inv)
	assert.Equal(t, "viewer", inv.Role)
	assert.NotContains(t, string(res.body), app.inviteToken(t, strings.ToUpper(invitee.email)), "the token travels only by email")

	sent, ok := app.invites.Last(strings.ToUpper(invitee.email))
	require.True(t, ok)
	assert.Equal(t, "Acme", sent.WorkspaceName)
	assert.Equal(t, owner.email, sent.InviterEmail)
	token := sent.Token

	// The open invite is listed for the owner.
	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID+"/invites", nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var open []dto.InviteResponse
	decodeData(t, res.body, &open)
	require.Len(t, open, 1)

	// The invitee sees what they're accepting; the address is masked.
	res = app.do(t, http.MethodPost, "/api/v1/invites/inspect", map[string]string{"token": token}, withBearer(invitee.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var view dto.InviteViewResponse
	decodeData(t, res.body, &view)
	assert.Equal(t, "Acme", view.WorkspaceName)
	assert.Equal(t, "viewer", view.Role)
	assert.True(t, view.ForYou, "the address matches case-insensitively")
	assert.NotContains(t, view.MaskedEmail, invitee.email[1:strings.Index(invitee.email, "@")])

	res = app.acceptInvite(t, invitee, token)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var accepted dto.AcceptInviteResponse
	decodeData(t, res.body, &accepted)
	assert.Equal(t, ws.ID, accepted.WorkspaceID)
	assert.Equal(t, "viewer", accepted.Role)

	roles := map[string]string{}
	for _, w := range app.listWorkspaces(t, invitee.token) {
		roles[w.ID] = w.Role
	}
	assert.Equal(t, "viewer", roles[ws.ID])

	var invitedBy string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT invited_by::text FROM workspace_memberships WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL`,
		ws.ID, invitee.id).Scan(&invitedBy))
	assert.Equal(t, owner.id, invitedBy)

	// Single-use.
	res = app.acceptInvite(t, invitee, token)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID+"/invites", nil, withBearer(owner.token))
	decodeData(t, res.body, &open)
	assert.Empty(t, open, "an accepted invite isn't open")

	var actions []string
	rows, err := app.pool.Query(t.Context(), `SELECT action FROM audit_logs WHERE workspace_id = $1 AND action LIKE 'member.%' ORDER BY created_at`, ws.ID)
	require.NoError(t, err)
	for rows.Next() {
		var a string
		require.NoError(t, rows.Scan(&a))
		actions = append(actions, a)
	}
	assert.Equal(t, []string{"member.invited", "member.joined"}, actions)
}

// Who may invite, and as what: admins can't invite admins, nobody invites
// owners, members and viewers can't invite, and inviters need a verified
// email.
func TestInvites_WhoMayInviteAsWhat(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	admin, member := app.verifiedPerson(t), app.verifiedPerson(t)
	app.addMember(t, ws.ID, admin.id, "admin")
	app.addMember(t, ws.ID, member.id, "member")

	cases := []struct {
		by     person
		role   string
		status int
	}{
		{owner, "admin", http.StatusCreated},
		{owner, "viewer", http.StatusCreated},
		{admin, "member", http.StatusCreated},
		{admin, "admin", http.StatusForbidden},
		{owner, "owner", http.StatusBadRequest},
		{member, "viewer", http.StatusForbidden},
	}
	for i, c := range cases {
		res := app.invite(t, c.by, ws.ID, fmt.Sprintf("who-%d-%s", i, uniqueEmail()), c.role)
		assert.Equalf(t, c.status, res.statusCode, "case %d: %s", i, res.body)
	}

	unverified := app.newUnverifiedPerson(t)
	app.addMember(t, ws.ID, unverified.id, "admin")
	res := app.invite(t, unverified, ws.ID, uniqueEmail(), "viewer")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "email_not_verified")

	res = app.invite(t, owner, ws.ID, "not an email", "viewer")
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// One open invite per address; members can't be re-invited; resending
// replaces the link; canceling kills it; an expired invite can be sent
// again.
func TestInvites_OpenInviteLifecycle(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	invitee := app.verifiedPerson(t)

	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, invitee.email, "member").statusCode)
	first := app.inviteToken(t, invitee.email)
	res := app.invite(t, owner, ws.ID, invitee.email, "viewer")
	assert.Equal(t, http.StatusConflict, res.statusCode, "one open invite per address")
	res = app.invite(t, owner, ws.ID, owner.email, "viewer")
	assert.Equal(t, http.StatusConflict, res.statusCode, "members can't be invited")

	var inv dto.InviteResponse
	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID+"/invites", nil, withBearer(owner.token))
	var open []dto.InviteResponse
	decodeData(t, res.body, &open)
	require.Len(t, open, 1)
	inv = open[0]

	// Resend: a new link; the old one stops working.
	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+ws.ID+"/invites/"+inv.ID+"/resend", nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	second := app.inviteToken(t, invitee.email)
	require.NotEqual(t, first, second)
	assert.Equal(t, http.StatusNotFound, app.acceptInvite(t, invitee, first).statusCode)

	// Cancel: the current link stops working too.
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws.ID+"/invites/"+inv.ID, nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, http.StatusNotFound, app.acceptInvite(t, invitee, second).statusCode)

	// An expired invite can't be accepted, and doesn't block a new one.
	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, invitee.email, "viewer").statusCode)
	third := app.inviteToken(t, invitee.email)
	_, err := app.pool.Exec(t.Context(), `UPDATE workspace_invites SET expires_at = now() - interval '1 minute' WHERE workspace_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`, ws.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, app.acceptInvite(t, invitee, third).statusCode)
	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, invitee.email, "viewer").statusCode)
	assert.Equal(t, http.StatusOK, app.acceptInvite(t, invitee, app.inviteToken(t, invitee.email)).statusCode)
}

// Only the invited address can accept, and only once it's verified.
func TestInvites_OnlyTheInvitedVerifiedAddressAccepts(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	invitee := app.newUnverifiedPerson(t) // not verified yet
	someoneElse := app.verifiedPerson(t)

	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, invitee.email, "member").statusCode)
	token := app.inviteToken(t, invitee.email)

	res := app.do(t, http.MethodPost, "/api/v1/invites/inspect", map[string]string{"token": token}, withBearer(someoneElse.token))
	require.Equal(t, http.StatusOK, res.statusCode)
	var view dto.InviteViewResponse
	decodeData(t, res.body, &view)
	assert.False(t, view.ForYou)

	res = app.acceptInvite(t, someoneElse, token)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "forbidden")

	res = app.acceptInvite(t, invitee, token)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "email_not_verified")

	app.verify(t, invitee)
	res = app.acceptInvite(t, invitee, token)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	res = app.do(t, http.MethodPost, "/api/v1/invites/inspect", map[string]string{"token": "not-a-token"}, withBearer(invitee.token))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// A workspace can send at most InvitesPerHour invite emails an hour.
func TestInvites_RateLimited(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme "+uniqueEmail())
	for i := range 20 {
		res := app.invite(t, owner, ws.ID, fmt.Sprintf("rate-%d-%s", i, uniqueEmail()), "viewer")
		require.Equalf(t, http.StatusCreated, res.statusCode, "invite %d: %s", i, res.body)
	}
	res := app.invite(t, owner, ws.ID, uniqueEmail(), "viewer")
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode)
	requireErrorCode(t, res.body, "rate_limit_exceeded")
}

// Refused invites (duplicates, members) cost nothing from the budget, and
// the per-person budget holds across workspaces: a second workspace doesn't
// buy more email.
func TestInvites_BudgetIsSpentOnlyOnSentInvitesAndPerPerson(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	first := app.createWorkspace(t, owner.token, "First "+uniqueEmail())
	second := app.createWorkspace(t, owner.token, "Second "+uniqueEmail())

	dup := uniqueEmail()
	require.Equal(t, http.StatusCreated, app.invite(t, owner, first.ID, dup, "viewer").statusCode)
	for range 25 {
		require.Equal(t, http.StatusConflict, app.invite(t, owner, first.ID, dup, "viewer").statusCode)
	}
	for i := range 19 {
		res := app.invite(t, owner, first.ID, fmt.Sprintf("a-%d-%s", i, uniqueEmail()), "viewer")
		require.Equalf(t, http.StatusCreated, res.statusCode, "refused duplicates must not have spent the budget (%d): %s", i, res.body)
	}
	// 20 sent from this person so far; 10 more are theirs to send anywhere.
	for i := range 10 {
		res := app.invite(t, owner, second.ID, fmt.Sprintf("b-%d-%s", i, uniqueEmail()), "viewer")
		require.Equalf(t, http.StatusCreated, res.statusCode, "invite %d: %s", i, res.body)
	}
	res := app.invite(t, owner, second.ID, uniqueEmail(), "viewer")
	assert.Equal(t, http.StatusTooManyRequests, res.statusCode, "the person's hourly budget is spent")
}

// The email is queued after the invite commits. If queueing fails, the
// caller is told, and the saved invite can be resent.
func TestInvites_EmailQueueFailureLeavesAResendableInvite(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	invitee := uniqueEmail()

	app.invites.Err = errors.New("redis down")
	res := app.invite(t, owner, ws.ID, invitee, "viewer")
	app.invites.Err = nil
	require.Equal(t, http.StatusInternalServerError, res.statusCode)
	assert.Contains(t, string(res.body), "Resend it")

	res = app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID+"/invites", nil, withBearer(owner.token))
	var open []dto.InviteResponse
	decodeData(t, res.body, &open)
	require.Len(t, open, 1)
	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+ws.ID+"/invites/"+open[0].ID+"/resend", nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 1, app.invites.Count(invitee))
}
