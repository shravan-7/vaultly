//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// mgmtEnv is a workspace with two people in each non-owner role, so every
// role can act on someone else of its own role too.
type mgmtEnv struct {
	permEnv
}

var mgmtPeople = []string{"admin2", "member2", "viewer2"}

func newMgmtEnv(t *testing.T) mgmtEnv {
	t.Helper()
	e := mgmtEnv{newPermEnv(t)}
	for _, name := range mgmtPeople {
		e.people[name] = app.newPerson(t)
		app.reverify(t, e.people[name].token) // about roles, not Slice 4.4
		app.addMember(t, e.ws, e.people[name].id, name[:len(name)-1])
	}
	return e
}

// roleOf is name's live role, or "" if they aren't a live member.
func (e mgmtEnv) roleOf(t *testing.T, name string) string {
	t.Helper()
	var role string
	err := app.pool.QueryRow(t.Context(),
		`SELECT coalesce((SELECT role::text FROM workspace_memberships
		  WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL), '')`,
		e.ws, e.people[name].id).Scan(&role)
	require.NoError(t, err)
	return role
}

func (e mgmtEnv) setRole(t *testing.T, name, role string) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(),
		`UPDATE workspace_memberships SET role = $3 WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL`,
		e.ws, e.people[name].id, role)
	require.NoError(t, err)
}

func (e mgmtEnv) changeRole(t *testing.T, caller, target, role string) response {
	t.Helper()
	return app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+e.people[target].id+"/role",
		map[string]string{"role": role}, withBearer(e.people[caller].token))
}

func (e mgmtEnv) remove(t *testing.T, caller, target string) response {
	t.Helper()
	return app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws+"/members/"+e.people[target].id, nil,
		withBearer(e.people[caller].token))
}

func (e mgmtEnv) leave(t *testing.T, who string) response {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/leave", nil, withBearer(e.people[who].token))
}

// shareAs creates a share link of the env's secret as who.
func (e mgmtEnv) shareAs(t *testing.T, who string) dto.CreatedShareLinkResponse {
	t.Helper()
	res := e.as(t, who, http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "24h"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	return link
}

// auditMeta returns the metadata of the workspace's events with action, oldest first.
func (e mgmtEnv) auditMeta(t *testing.T, action string) []map[string]any {
	t.Helper()
	rows, err := app.pool.Query(t.Context(),
		`SELECT metadata FROM audit_logs WHERE workspace_id = $1 AND action = $2 ORDER BY created_at, id`, e.ws, action)
	require.NoError(t, err)
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var raw []byte
		require.NoError(t, rows.Scan(&raw))
		m := map[string]any{}
		require.NoError(t, json.Unmarshal(raw, &m))
		out = append(out, m)
	}
	require.NoError(t, rows.Err())
	return out
}

// Every caller role × target role × new role (#92): the owner sets any
// non-owner to admin, member or viewer; an admin moves only members and
// viewers, and only between member and viewer; members and viewers change
// nothing. Refusals are 403 and leave the role alone.
func TestMembers_ChangeRoleMatrix(t *testing.T) {
	e := newMgmtEnv(t)
	type key struct{ caller, target, to string }
	allowed := map[key]bool{}
	for _, target := range []string{"admin", "member", "viewer"} {
		for _, to := range []string{"admin", "member", "viewer"} {
			allowed[key{"owner", target, to}] = true
		}
	}
	for _, target := range []string{"member", "viewer"} {
		for _, to := range []string{"member", "viewer"} {
			allowed[key{"admin", target, to}] = true
		}
	}

	for _, caller := range []string{"owner", "admin", "member", "viewer"} {
		for _, target := range []string{"owner", "admin2", "member2", "viewer2"} {
			targetRole := target
			if target != "owner" {
				targetRole = target[:len(target)-1]
			}
			for _, to := range []string{"admin", "member", "viewer"} {
				res := e.changeRole(t, caller, target, to)
				if allowed[key{caller, targetRole, to}] {
					require.Equalf(t, http.StatusOK, res.statusCode, "%s sets %s to %s: %s", caller, target, to, res.body)
					var m dto.MemberResponse
					decodeData(t, res.body, &m)
					assert.Equal(t, to, m.Role)
					assert.Equal(t, to, e.roleOf(t, target))
					e.setRole(t, target, targetRole)
					continue
				}
				assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s sets %s to %s: %s", caller, target, to, res.body)
				assert.Equal(t, targetRole, e.roleOf(t, target))
			}
		}
	}

	// Only real changes are audited, with the old and new role.
	before := len(e.auditMeta(t, "member.role_changed"))
	res := e.changeRole(t, "owner", "member2", "member")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	require.Len(t, e.auditMeta(t, "member.role_changed"), before, "a no-op isn't audited")
	res = e.changeRole(t, "admin", "member2", "viewer")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	events := e.auditMeta(t, "member.role_changed")
	require.Len(t, events, before+1)
	last := events[len(events)-1]
	assert.Equal(t, "member", last["from"])
	assert.Equal(t, "viewer", last["to"])
	assert.Equal(t, e.people["member2"].email, last["email"])
}

// Nobody changes their own role or removes themselves, owner is never a
// target role, and someone who isn't a member is 404.
func TestMembers_RefusedRoleChanges(t *testing.T) {
	e := newMgmtEnv(t)
	for _, who := range []string{"owner", "admin", "member", "viewer"} {
		res := e.changeRole(t, who, who, "viewer")
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s changes own role: %s", who, res.body)
		res = e.remove(t, who, who)
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s removes self: %s", who, res.body)
	}
	assert.Equal(t, "owner", e.roleOf(t, "owner"))

	res := e.changeRole(t, "owner", "admin", "owner")
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	assert.Equal(t, "admin", e.roleOf(t, "admin"))
	res = e.changeRole(t, "owner", "admin", "superuser")
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	outsider := app.newPerson(t)
	e.people["outsider"] = outsider
	res = e.changeRole(t, "owner", "outsider", "viewer")
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	res = e.remove(t, "owner", "outsider")
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	// An outsider can't act on the workspace at all.
	res = e.changeRole(t, "outsider", "member", "viewer")
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	res = e.leave(t, "outsider")
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
}

// Every caller role × target role for removal: the owner removes anyone but
// themselves, an admin only members and viewers.
func TestMembers_RemoveMatrix(t *testing.T) {
	e := newMgmtEnv(t)
	allowed := map[[2]string]bool{
		{"owner", "admin"}: true, {"owner", "member"}: true, {"owner", "viewer"}: true,
		{"admin", "member"}: true, {"admin", "viewer"}: true,
	}
	for _, caller := range []string{"owner", "admin", "member", "viewer"} {
		for _, target := range []string{"owner", "admin2", "member2", "viewer2"} {
			targetRole := target
			if target != "owner" {
				targetRole = target[:len(target)-1]
			}
			res := e.remove(t, caller, target)
			if allowed[[2]string{caller, targetRole}] {
				require.Equalf(t, http.StatusOK, res.statusCode, "%s removes %s: %s", caller, target, res.body)
				assert.Empty(t, e.roleOf(t, target))
				app.addMember(t, e.ws, e.people[target].id, targetRole) // back for the next caller
				continue
			}
			assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s removes %s: %s", caller, target, res.body)
			assert.Equal(t, targetRole, e.roleOf(t, target))
		}
	}
}

// A removed member is out on their very next request, and their share links
// stop working, with the audit saying why (#92).
func TestMembers_RemovalCutsAccessAndRevokesLinks(t *testing.T) {
	e := newMgmtEnv(t)
	link := e.shareAs(t, "member")
	other := e.shareAs(t, "admin")

	res := e.as(t, "member", http.MethodGet, "/vaults", nil)
	require.Equal(t, http.StatusOK, res.statusCode)

	res = e.remove(t, "admin", "member")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// The same, still-valid access token: refused on the next request.
	res = e.as(t, "member", http.MethodGet, "/vaults", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "workspace_access_denied")
	res = app.listMembers(t, e.people["member"].token, e.ws, "")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	// Whatever they try, they hear they're no longer a member, even for
	// requests that would be refused for another reason too.
	for _, res := range []response{
		e.changeRole(t, "member", "member", "owner"),
		e.remove(t, "member", "member"),
		e.leave(t, "member"),
	} {
		assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
		requireErrorCode(t, res.body, "workspace_access_denied")
	}
	for _, w := range app.listWorkspaces(t, e.people["member"].token) {
		assert.NotEqual(t, e.ws, w.ID, "the workspace is gone from their list")
	}

	res = app.do(t, http.MethodGet, "/api/v1/share", nil, withShareToken(link.Token))
	assert.Equal(t, http.StatusGone, res.statusCode, "their link is revoked: %s", res.body)
	res = app.do(t, http.MethodGet, "/api/v1/share", nil, withShareToken(other.Token))
	assert.Equal(t, http.StatusOK, res.statusCode, "others' links are untouched: %s", res.body)

	revoked := e.auditMeta(t, "share_link.revoked")
	require.Len(t, revoked, 1)
	assert.Equal(t, "member_removed", revoked[0]["reason"])
	assert.Equal(t, e.people["member"].id, revoked[0]["createdBy"])
	removed := e.auditMeta(t, "member.removed")
	require.Len(t, removed, 1)
	assert.Equal(t, "member", removed[0]["role"])
	assert.Equal(t, e.people["member"].email, removed[0]["email"])
	assert.EqualValues(t, 1, removed[0]["revokedShareLinks"])

	// Their secrets and history stay with the workspace.
	res = e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret, nil)
	assert.Equal(t, http.StatusOK, res.statusCode)
}

// Anyone but the owner can leave; leaving revokes their links like removal.
func TestMembers_Leave(t *testing.T) {
	e := newMgmtEnv(t)
	res := e.leave(t, "owner")
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	assert.Equal(t, "owner", e.roleOf(t, "owner"))

	link := e.shareAs(t, "admin")
	for _, who := range []string{"admin", "member", "viewer"} {
		res = e.leave(t, who)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s leaves: %s", who, res.body)
		assert.Empty(t, e.roleOf(t, who))
		res = e.as(t, who, http.MethodGet, "/vaults", nil)
		assert.Equal(t, http.StatusForbidden, res.statusCode)
	}
	res = e.leave(t, "member")
	assert.Equal(t, http.StatusForbidden, res.statusCode, "already gone: %s", res.body)

	res = app.do(t, http.MethodGet, "/api/v1/share", nil, withShareToken(link.Token))
	assert.Equal(t, http.StatusGone, res.statusCode)
	revoked := e.auditMeta(t, "share_link.revoked")
	require.Len(t, revoked, 1)
	assert.Equal(t, "member_left", revoked[0]["reason"])
	left := e.auditMeta(t, "member.left")
	require.Len(t, left, 3)
	assert.Equal(t, "admin", left[0]["role"])
	assert.EqualValues(t, 1, left[0]["revokedShareLinks"])
}

// Someone removed can be invited again; rejoining is a new membership row.
func TestMembers_RemovedUserCanRejoin(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	p := app.verifiedPerson(t)

	join := func(role string) {
		t.Helper()
		res := app.invite(t, owner, ws.ID, p.email, role)
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		res = app.acceptInvite(t, p, app.inviteToken(t, p.email))
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}
	join("member")
	res := app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws.ID+"/members/"+p.id, nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	join("viewer")

	var rows, live int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*), count(*) FILTER (WHERE removed_at IS NULL) FROM workspace_memberships
		 WHERE workspace_id = $1 AND user_id = $2`, ws.ID, p.id).Scan(&rows, &live))
	assert.Equal(t, 2, rows)
	assert.Equal(t, 1, live)
	res = app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(p.token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusOK, res.statusCode)
}

// Removing someone while they create a share link never leaves a live link
// behind: the link is either refused or revoked by the removal.
func TestMembers_RemovalRacesLinkCreation(t *testing.T) {
	e := newMgmtEnv(t)
	for i := 0; i < 10; i++ {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			app.server.URL+"/api/v1/vaults/"+e.vault+"/secrets/"+e.secret+"/share", strings.NewReader(`{"ttl":"24h"}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		withBearer(e.people["member"].token)(req)
		withWorkspace(e.ws)(req)
		done := make(chan struct{})
		go func() {
			defer close(done)
			// The outcome doesn't matter, only that no live link survives.
			if resp, doErr := app.client.Do(req); doErr == nil {
				_ = resp.Body.Close()
			}
		}()
		res := e.remove(t, "owner", "member")
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		<-done

		var live int
		require.NoError(t, app.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM share_links WHERE workspace_id = $1 AND created_by = $2 AND revoked_at IS NULL`,
			e.ws, e.people["member"].id).Scan(&live))
		require.Zero(t, live, "round %d", i)
		app.addMember(t, e.ws, e.people["member"].id, "member")
	}
}

// An invite is only as good as its sender's right to grant it (#92 review):
// a demoted admin's invites for roles they can no longer grant end, and a
// removed admin's invites all end, so nobody joins on their word.
func TestMembers_InvitesFollowTheSendersRights(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	admin := app.verifiedPerson(t)
	res := app.invite(t, owner, ws.ID, admin.email, "admin")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	require.Equal(t, http.StatusOK, app.acceptInvite(t, admin, app.inviteToken(t, admin.email)).statusCode)

	invitee := app.verifiedPerson(t)
	res = app.invite(t, admin, ws.ID, invitee.email, "member")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	token := app.inviteToken(t, invitee.email)

	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws.ID+"/members/"+admin.id, nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.acceptInvite(t, invitee, token)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "the removed admin's invite is void: %s", res.body)

	// Demotion: an admin demoted to member can't grant anything, so their
	// open invites end too.
	admin2 := app.verifiedPerson(t)
	res = app.invite(t, owner, ws.ID, admin2.email, "admin")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	require.Equal(t, http.StatusOK, app.acceptInvite(t, admin2, app.inviteToken(t, admin2.email)).statusCode)
	other := app.verifiedPerson(t)
	res = app.invite(t, admin2, ws.ID, other.email, "viewer")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+ws.ID+"/members/"+admin2.id+"/role",
		map[string]string{"role": "member"}, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.acceptInvite(t, other, app.inviteToken(t, other.email))
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
}

// Demoting an admin while they send an invite never leaves an invite they
// could no longer send: it is either refused or canceled by the demotion.
func TestMembers_DemotionRacesInviting(t *testing.T) {
	app.resetTables(t)
	owner := app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	admin := app.verifiedPerson(t)
	app.addMember(t, ws.ID, admin.id, "admin")
	setRole := func(role string) response {
		return app.do(t, http.MethodPatch, "/api/v1/workspaces/"+ws.ID+"/members/"+admin.id+"/role",
			map[string]string{"role": role}, withBearer(owner.token))
	}
	for i := 0; i < 8; i++ {
		body := strings.NewReader(`{"email":"race` + strconv.Itoa(i) + `@example.com","role":"viewer"}`)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			app.server.URL+"/api/v1/workspaces/"+ws.ID+"/invites", body)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		withBearer(admin.token)(req)
		done := make(chan struct{})
		go func() {
			defer close(done)
			if resp, doErr := app.client.Do(req); doErr == nil {
				_ = resp.Body.Close()
			}
		}()
		res := setRole("member")
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		<-done

		var open int
		require.NoError(t, app.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM workspace_invites WHERE workspace_id = $1 AND invited_by = $2
			   AND accepted_at IS NULL AND revoked_at IS NULL`, ws.ID, admin.id).Scan(&open))
		require.Zero(t, open, "round %d", i)
		res = setRole("admin")
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}
}
