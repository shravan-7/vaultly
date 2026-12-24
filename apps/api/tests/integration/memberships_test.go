//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// person is a registered, signed-in user.
type person struct {
	id    string
	email string
	token string
}

// newPerson is a verified, signed-in person with a second factor (email
// codes), so they can own or administer a workspace (Slice 4.5).
func (a *testApp) newPerson(t *testing.T) person {
	t.Helper()
	p := a.newUnverifiedPerson(t)
	a.markVerified(t, p.email)
	return p
}

// newPlainPerson is a verified, signed-in person without a second factor:
// for the two-factor tests themselves, and to test the Slice 4.5 gate.
func (a *testApp) newPlainPerson(t *testing.T) person {
	t.Helper()
	p := a.newPlainUnverifiedPerson(t)
	a.markVerified(t, p.email)
	return p
}

// newUnverifiedPerson is a signed-in person who hasn't verified their
// email: they can't act in workspaces (Slice 4.1). They have a second
// factor, like newPerson.
func (a *testApp) newUnverifiedPerson(t *testing.T) person {
	t.Helper()
	p := a.newPlainUnverifiedPerson(t)
	a.giveSecondFactor(t, p.id)
	return p
}

func (a *testApp) newPlainUnverifiedPerson(t *testing.T) person {
	t.Helper()
	email := uniqueEmail()
	u := a.register(t, email)
	token, _ := a.login(t, email, testPassword)
	return person{id: u.ID, email: email, token: token}
}

// giveSecondFactor turns email codes on directly, keeping the person's
// session: owners and admins need a second factor (Slice 4.5), and most
// tests aren't about setting one up. Signing in again, or re-verifying,
// then takes an emailed code (login and reverify handle it).
func (a *testApp) giveSecondFactor(t *testing.T, userID string) {
	t.Helper()
	_, err := a.pool.Exec(t.Context(), `UPDATE users SET email_otp_enabled = true WHERE id = $1`, userID)
	require.NoError(t, err)
}

// emailCodeFor has a code emailed for purpose (via send) and returns it,
// with the send pacing cleared so tests can ask as often as they like.
func (a *testApp) emailCodeFor(t *testing.T, userID, email string, send func() response) string {
	t.Helper()
	a.cooldown.Clear()
	require.NoError(t, a.redis.Del(t.Context(), "mfa:emailsends:"+userID).Err())
	res := send()
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	return a.lastCode(t, email)
}

// addMember seeds a live membership directly: invitations arrive in
// Slice 2.5.
func (a *testApp) addMember(t *testing.T, workspaceID, userID, role string) {
	t.Helper()
	_, err := a.pool.Exec(t.Context(),
		`INSERT INTO workspace_memberships (workspace_id, user_id, role) VALUES ($1, $2, $3)`,
		workspaceID, userID, role)
	require.NoError(t, err)
}

func (a *testApp) listMembers(t *testing.T, token, workspaceID, query string) response {
	t.Helper()
	return a.do(t, http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/members"+query, nil, withBearer(token))
}

// Creating a workspace makes its creator the owner member, atomically.
func TestMemberships_CreatorIsTheOwnerMember(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	assert.Equal(t, "owner", ws.Role)

	var role string
	var invitedBy *uuid.UUID
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT role, invited_by FROM workspace_memberships WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL`,
		ws.ID, owner.id).Scan(&role, &invitedBy))
	assert.Equal(t, "owner", role)
	assert.Nil(t, invitedBy, "the creator wasn't invited")
}

// Access is decided by membership: a member sees the workspace with their
// role and can act in it; a non-member gets 403; a removed member gets 403
// on their next request.
func TestMemberships_DecideAccess(t *testing.T) {
	app.resetTables(t)
	owner, viewer, stranger := app.newPerson(t), app.newPerson(t), app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	app.createWorkspace(t, viewer.token, "Viewer's own")
	app.addMember(t, ws.ID, viewer.id, "viewer")

	// The viewer lists both workspaces, each with their real role.
	roles := map[string]string{}
	for _, w := range app.listWorkspaces(t, viewer.token) {
		roles[w.Name] = w.Role
	}
	assert.Equal(t, map[string]string{"Acme": "viewer", "Viewer's own": "owner"}, roles)

	// Workspace-scoped routes and the workspace itself open for members only.
	vaults := func(p person) int {
		return app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(p.token), withWorkspace(ws.ID)).statusCode
	}
	get := func(p person) int {
		return app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws.ID, nil, withBearer(p.token)).statusCode
	}
	assert.Equal(t, http.StatusOK, vaults(viewer))
	assert.Equal(t, http.StatusOK, get(viewer))
	assert.Equal(t, http.StatusForbidden, vaults(stranger))
	assert.Equal(t, http.StatusForbidden, get(stranger))
	assert.Empty(t, app.listWorkspaces(t, stranger.token))

	// Removal takes effect on the very next request.
	_, err := app.pool.Exec(t.Context(),
		`UPDATE workspace_memberships SET removed_at = now() WHERE workspace_id = $1 AND user_id = $2`, ws.ID, viewer.id)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, vaults(viewer))
	assert.Equal(t, http.StatusForbidden, get(viewer))
	for _, w := range app.listWorkspaces(t, viewer.token) {
		assert.NotEqual(t, ws.ID, w.ID, "a removed member no longer lists the workspace")
	}
}

// Only the owner renames or deletes the workspace, even before the full
// permission matrix (Slice 2.4).
func TestMemberships_OnlyTheOwnerRenamesOrDeletes(t *testing.T) {
	app.resetTables(t)
	owner, admin := app.newPerson(t), app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	app.addMember(t, ws.ID, admin.id, "admin")

	res := app.do(t, http.MethodPatch, "/api/v1/workspaces/"+ws.ID, map[string]string{"name": "Hijacked"}, withBearer(admin.token))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+ws.ID, nil, withBearer(admin.token))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))

	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+ws.ID, map[string]string{"name": "Acme Corp"}, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var renamed dto.WorkspaceResponse
	decodeData(t, res.body, &renamed)
	assert.Equal(t, "owner", renamed.Role)
}

// GET /workspaces/{id}/members: any member sees the live members, owner
// first; the role filter and pagination work; non-members get 403.
func TestMemberships_ListMembers(t *testing.T) {
	app.resetTables(t)
	owner, admin, viewer, gone, stranger := app.newPerson(t), app.newPerson(t), app.newPerson(t), app.newPerson(t), app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	app.addMember(t, ws.ID, viewer.id, "viewer")
	app.addMember(t, ws.ID, admin.id, "admin")
	app.addMember(t, ws.ID, gone.id, "member")
	_, err := app.pool.Exec(t.Context(),
		`UPDATE workspace_memberships SET removed_at = now() WHERE workspace_id = $1 AND user_id = $2`, ws.ID, gone.id)
	require.NoError(t, err)

	res := app.listMembers(t, viewer.token, ws.ID, "")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var members []dto.MemberResponse
	decodeData(t, res.body, &members)
	require.Len(t, members, 3, "removed members aren't listed")
	assert.Equal(t, owner.id, members[0].UserID, "the owner comes first")
	assert.Equal(t, "owner", members[0].Role)
	assert.Equal(t, owner.email, members[0].Email)
	assert.Equal(t, testFullName, members[0].FullName)
	assert.Equal(t, []string{viewer.id, admin.id}, []string{members[1].UserID, members[2].UserID}, "then by join time")

	res = app.listMembers(t, owner.token, ws.ID, "?role=admin")
	decodeData(t, res.body, &members)
	require.Len(t, members, 1)
	assert.Equal(t, admin.id, members[0].UserID)

	res = app.listMembers(t, owner.token, ws.ID, "?page=2&perPage=2")
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &members)
	assert.Len(t, members, 1)
	var env struct {
		Meta struct{ Total int } `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &env))
	assert.Equal(t, 3, env.Meta.Total)

	res = app.listMembers(t, owner.token, ws.ID, "?role=superuser")
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	requireErrorCode(t, res.body, "validation_error")

	res = app.listMembers(t, stranger.token, ws.ID, "")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	res = app.listMembers(t, stranger.token, uuid.NewString(), "")
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// The database keeps owner_id and the owner membership in agreement, keeps
// one live owner, and keeps memberships' identity and removals final,
// whatever the app does (migration 000018).
func TestMemberships_DatabaseInvariants(t *testing.T) {
	app.resetTables(t)
	owner, other := app.newPerson(t), app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	app.addMember(t, ws.ID, other.id, "admin")
	ctx := t.Context()

	inTx := func(sql string, args ...any) error {
		return pgx.BeginFunc(ctx, app.pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, args...)
			return err
		})
	}

	for name, sql := range map[string]string{
		"a second live owner":       `UPDATE workspace_memberships SET role = 'owner' WHERE workspace_id = $1 AND user_id = '` + other.id + `'`,
		"owner_id without the role": `UPDATE workspaces SET owner_id = '` + other.id + `' WHERE id = $1`,
		"demoting the owner":        `UPDATE workspace_memberships SET role = 'admin' WHERE workspace_id = $1 AND role = 'owner'`,
		"removing the owner":        `UPDATE workspace_memberships SET removed_at = now() WHERE workspace_id = $1 AND role = 'owner'`,
		"moving a membership":       `UPDATE workspace_memberships SET user_id = '` + owner.id + `' WHERE workspace_id = $1 AND user_id = '` + other.id + `'`,
	} {
		require.Errorf(t, inTx(sql, ws.ID), "%s must be refused", name)
	}

	// A consistent transfer (both sides, one transaction) is accepted at
	// commit; Slice 2.7 builds on this.
	require.NoError(t, pgx.BeginFunc(ctx, app.pool, func(tx pgx.Tx) error {
		for _, sql := range []string{
			`UPDATE workspace_memberships SET role = 'admin' WHERE workspace_id = $1 AND role = 'owner'`,
			`UPDATE workspace_memberships SET role = 'owner' WHERE workspace_id = $1 AND user_id = '` + other.id + `'`,
			`UPDATE workspaces SET owner_id = '` + other.id + `' WHERE id = $1`,
		} {
			if _, err := tx.Exec(ctx, sql, ws.ID); err != nil {
				return err
			}
		}
		return nil
	}))

	// A removed membership is final: rejoining is a new row.
	require.NoError(t, inTx(`UPDATE workspace_memberships SET removed_at = now() WHERE workspace_id = $1 AND user_id = '`+owner.id+`'`, ws.ID))
	require.Error(t, inTx(`UPDATE workspace_memberships SET removed_at = NULL WHERE workspace_id = $1 AND user_id = '`+owner.id+`'`, ws.ID))
	require.NoError(t, inTx(`INSERT INTO workspace_memberships (workspace_id, user_id, role) VALUES ($1, '`+owner.id+`', 'member')`, ws.ID))
}

// When someone was last active and their groups are for those who manage
// members; another workspace's say nothing here.
func TestMemberships_LastActiveAndGroups(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"].id
	e.ok(t, http.MethodPut, e.newGroup(t, "Backend")+"/members/"+member, nil)
	_, err := app.pool.Exec(t.Context(), `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, created_at)
		VALUES ($1, $2, 'm@example.com', 'secret.viewed', 'secret', '2026-01-02T03:04:05Z')`, e.ws, member)
	require.NoError(t, err)
	elsewhere := app.createWorkspace(t, e.people["member"].token, "Elsewhere").ID

	list := func(role, ws string) map[string]dto.MemberResponse {
		res := app.authed(t, e.people[role].token, http.MethodGet, "/workspaces/"+ws+"/members", nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var all []dto.MemberResponse
		decodeData(t, res.body, &all)
		out := map[string]dto.MemberResponse{}
		for i := range all {
			out[all[i].UserID] = all[i]
		}
		return out
	}
	got := list("admin", e.ws)[member]
	require.NotNil(t, got.LastActiveAt)
	assert.Equal(t, "2026-01-02T03:04:05Z", *got.LastActiveAt)
	require.NotNil(t, got.Groups)
	assert.Equal(t, []string{"Backend"}, *got.Groups)
	assert.Empty(t, *list("admin", e.ws)[e.people["viewer"].id].Groups)

	got = list("member", e.ws)[member]
	assert.Nil(t, got.LastActiveAt, "not for a member, about themselves either")
	assert.Nil(t, got.Groups)
	assert.Empty(t, *list("member", elsewhere)[member].Groups, "groups of another workspace")

	res := app.authed(t, e.people["member"].token, http.MethodGet, "/workspaces", nil)
	var all []dto.WorkspaceResponse
	decodeData(t, res.body, &all)
	people := map[string]int{}
	for i := range all {
		require.NotNil(t, all[i].MemberCount)
		people[all[i].ID] = *all[i].MemberCount
	}
	assert.Equal(t, map[string]int{e.ws: len(e.people), elsewhere: 1}, people)
}
