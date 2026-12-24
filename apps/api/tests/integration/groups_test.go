//go:build integration

package integration

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e *accessEnv) ok(t *testing.T, method, path string, body any) {
	t.Helper()
	res := e.as(t, "owner", method, path, body)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s %s: %s", method, path, res.body)
}

func (e *accessEnv) newGroup(t *testing.T, name string) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/groups", map[string]any{"name": name})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var g dto.GroupResponse
	decodeData(t, res.body, &g)
	return "/groups/" + g.ID
}

// opens is the status role gets for a vault's secrets.
func (e *accessEnv) opens(t *testing.T, role, vault string) int {
	t.Helper()
	return e.as(t, role, http.MethodGet, "/vaults/"+vault+"/secrets", nil).statusCode
}

func (e *accessEnv) grants(t *testing.T, vault string) []dto.VaultGrantResponse {
	t.Helper()
	res := e.as(t, "owner", http.MethodGet, "/vaults/"+vault+"/access", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.VaultAccessResponse
	decodeData(t, res.body, &out)
	return out.Grants
}

func (e *accessEnv) memberLinks(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM share_links WHERE created_by = $1 AND revoked_at IS NULL`, e.people["member"].id).Scan(&n))
	return n
}

func (e *accessEnv) shareStaging(t *testing.T) {
	t.Helper()
	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "1h"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
}

func TestGroups_OpenAndClose(t *testing.T) {
	e := newAccessEnv(t)
	g := e.newGroup(t, "Backend")
	member := e.people["member"].id

	// The order doesn't matter: the vault first, or the person first.
	e.ok(t, http.MethodPut, g+"/vaults/"+e.locked, nil)
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.locked))
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	assert.Equal(t, http.StatusOK, e.opens(t, "member", e.locked))
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.vault))
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	assert.Equal(t, http.StatusOK, e.opens(t, "member", e.vault))
	assert.Equal(t, http.StatusForbidden, e.opens(t, "viewer", e.vault))
	// Twice is once.
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)

	got := e.grants(t, e.vault)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].Group)
	assert.Equal(t, "Backend", got[0].Group.Name)

	res := e.as(t, "owner", http.MethodGet, g, nil)
	var detail dto.GroupDetailResponse
	decodeData(t, res.body, &detail)
	assert.Equal(t, 1, detail.MemberCount)
	assert.Len(t, detail.Vaults, 2)

	e.shareStaging(t)
	e.ok(t, http.MethodDelete, g+"/vaults/"+e.vault, nil)
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.vault))
	assert.Zero(t, e.memberLinks(t), "their links into it end")

	e.ok(t, http.MethodDelete, g+"/members/"+member, nil)
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.locked))

	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodDelete, g, nil)
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.locked))
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodGet, g, nil).statusCode)
	e.newGroup(t, "Backend") // the name is free again
}

// Someone keeps a vault, and their links into it, while anything opens it.
func TestGroups_NextToOtherAccess(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"].id
	one, two := e.newGroup(t, "One"), e.newGroup(t, "Two")
	for _, g := range []string{one, two} {
		e.ok(t, http.MethodPut, g+"/members/"+member, nil)
		e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	}
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, member, nil)
	assert.Len(t, e.grants(t, e.vault), 3)
	e.shareStaging(t)

	own := "/vaults/" + e.vault + "/access/" + member
	for _, end := range []string{one, own} {
		e.ok(t, http.MethodDelete, end, nil)
		assert.Equal(t, http.StatusOK, e.opens(t, "member", e.vault), end)
		assert.Equal(t, 1, e.memberLinks(t), end)
	}
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodDelete, own, nil).statusCode,
		"access through a group isn't ended one person at a time")
	e.ok(t, http.MethodDelete, two+"/members/"+member, nil)
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.vault))
	assert.Zero(t, e.memberLinks(t))
}

// A grant that ends while a group still opens the vault doesn't show an end.
func TestGroups_ExpiryNextToAGroup(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"].id
	soon := time.Now().Add(24 * time.Hour)
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, member, &soon)
	get := func() dto.VaultResponse {
		res := e.as(t, "member", http.MethodGet, "/vaults/"+e.vault, nil)
		var v dto.VaultResponse
		decodeData(t, res.body, &v)
		return v
	}
	require.NotNil(t, get().AccessExpiresAt)
	g := e.newGroup(t, "Backend")
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	assert.Nil(t, get().AccessExpiresAt)
	e.ok(t, http.MethodDelete, g, nil)
	assert.NotNil(t, get().AccessExpiresAt)
}

// A dormant link doesn't wake up when a group opens the vault again.
func TestGroups_DontWakeOldLinks(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"].id
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, member, nil)
	e.shareStaging(t)
	_, err := app.pool.Exec(t.Context(),
		`UPDATE vault_memberships SET expires_at = created_at + interval '1 microsecond' WHERE user_id = $1`, member)
	require.NoError(t, err)
	require.Equal(t, 1, e.memberLinks(t))
	g := e.newGroup(t, "Backend")
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	assert.Zero(t, e.memberLinks(t))
}

func TestGroups_LeavingAndRoles(t *testing.T) {
	e := newAccessEnv(t)
	g := e.newGroup(t, "Backend")
	member, viewer := e.people["member"].id, e.people["viewer"].id
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodPut, g+"/members/"+viewer, nil)

	inGroup := func() int {
		var n int
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM group_members`).Scan(&n))
		return n
	}
	// An admin needs no group, and doesn't fall back into one.
	e.ok(t, http.MethodPatch, "/workspaces/"+e.ws+"/members/"+member+"/role", map[string]any{"role": "admin"})
	assert.Equal(t, 1, inGroup())
	e.ok(t, http.MethodPatch, "/workspaces/"+e.ws+"/members/"+member+"/role", map[string]any{"role": "member"})
	assert.Equal(t, http.StatusForbidden, e.opens(t, "member", e.vault))

	e.ok(t, http.MethodDelete, "/workspaces/"+e.ws+"/members/"+viewer, nil)
	assert.Zero(t, inGroup())
	app.addMember(t, e.ws, viewer, "viewer")
	assert.Equal(t, http.StatusForbidden, e.opens(t, "viewer", e.vault), "coming back starts with nothing")
}

func TestGroups_Refusals(t *testing.T) {
	e := newAccessEnv(t)
	g := e.newGroup(t, "Backend")
	missing := "00000000-0000-4000-8000-000000000001"
	member := e.people["member"].id
	for _, role := range []string{"member", "viewer"} {
		for _, r := range [][2]string{
			{http.MethodGet, "/groups"},
			{http.MethodGet, g},
			{http.MethodDelete, g},
			{http.MethodPut, g + "/members/" + member},
			{http.MethodDelete, g + "/members/" + member},
			{http.MethodPut, g + "/vaults/" + e.vault},
			{http.MethodDelete, g + "/vaults/" + e.vault},
		} {
			assert.Equal(t, http.StatusForbidden, e.as(t, role, r[0], r[1], nil).statusCode, "%s %v", role, r)
		}
		for method, path := range map[string]string{http.MethodPost: "/groups", http.MethodPatch: g} {
			assert.Equal(t, http.StatusForbidden, e.as(t, role, method, path, map[string]any{"name": "x"}).statusCode)
		}
	}
	name := func(n string) map[string]any { return map[string]any{"name": n} }
	assert.Equal(t, http.StatusConflict, e.as(t, "admin", http.MethodPost, "/groups", name("backend")).statusCode)
	assert.Equal(t, http.StatusBadRequest, e.as(t, "admin", http.MethodPost, "/groups", name("  ")).statusCode)
	assert.Equal(t, http.StatusUnprocessableEntity, e.as(t, "owner", http.MethodPut, g+"/members/"+e.people["admin"].id, nil).statusCode)
	for _, path := range []string{g + "/members/" + missing, g + "/vaults/" + missing, "/groups/" + missing + "/members/" + member} {
		assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodPut, path, nil).statusCode, path)
	}

	// Another workspace's owner finds none of it, and can't mix the two.
	other := app.newPerson(t)
	ws := app.createWorkspace(t, other.token, "Other").ID
	res := app.do(t, http.MethodGet, "/api/v1"+g, nil, withBearer(other.token), withWorkspace(ws))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	theirs := app.createVault(t, other.token, ws, map[string]string{"name": "Theirs"}).ID
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodPut, g+"/vaults/"+theirs, nil).statusCode)
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodPut, g+"/members/"+other.id, nil).statusCode)
}

// Someone removed while their group gets a vault ends with nothing.
func TestGroups_RemovedMeanwhile(t *testing.T) {
	e := newAccessEnv(t)
	for range 8 {
		p := app.newPerson(t)
		app.addMember(t, e.ws, p.id, "member")
		g := e.newGroup(t, "G"+p.id)
		e.ok(t, http.MethodPut, g+"/members/"+p.id, nil)
		var wg sync.WaitGroup
		codes := make([]int, 2)
		wg.Go(func() { codes[0] = e.as(t, "owner", http.MethodPut, g+"/vaults/"+e.vault, nil).statusCode })
		wg.Go(func() {
			codes[1] = e.as(t, "admin", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+p.id, nil).statusCode
		})
		wg.Wait()
		assert.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
		var n int
		require.NoError(t, app.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, p.id).Scan(&n))
		assert.Zero(t, n)
	}
}

func TestGroups_Audited(t *testing.T) {
	e := newAccessEnv(t)
	g := e.newGroup(t, "Backend")
	member := e.people["member"].id
	e.ok(t, http.MethodPatch, g, map[string]any{"name": "Platform"})
	e.ok(t, http.MethodPut, g+"/members/"+member, nil)
	e.ok(t, http.MethodPut, g+"/vaults/"+e.vault, nil)
	e.ok(t, http.MethodDelete, g+"/vaults/"+e.vault, nil)
	e.ok(t, http.MethodDelete, g+"/members/"+member, nil)
	e.ok(t, http.MethodDelete, g+"/members/"+member, nil) // nothing changed, nothing recorded
	e.ok(t, http.MethodDelete, g, nil)
	rows, err := app.pool.Query(t.Context(),
		`SELECT action FROM audit_logs WHERE resource_type = 'group' ORDER BY created_at, id`)
	require.NoError(t, err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var a string
		require.NoError(t, rows.Scan(&a))
		got = append(got, a)
	}
	assert.Equal(t, []string{
		"group.created", "group.renamed", "group.member_added", "group.vault_added",
		"group.vault_removed", "group.member_removed", "group.deleted",
	}, got)
}

// A removal that started first but had to wait for a group to get a vault ends
// a grant made after it started: it can't have ended before it began.
func TestGroups_RemovalThatWaited(t *testing.T) {
	e := newAccessEnv(t)
	ctx := t.Context()
	p := app.newPerson(t)
	app.addMember(t, e.ws, p.id, "member")
	g := e.newGroup(t, "Waiting")
	e.ok(t, http.MethodPut, g+"/members/"+p.id, nil)
	groupID := strings.TrimPrefix(g, "/groups/")

	tx, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `SELECT 1 FROM group_members WHERE group_id = $1 FOR UPDATE`, groupID)
	require.NoError(t, err)

	var wg sync.WaitGroup
	var code int
	wg.Go(func() {
		code = e.as(t, "owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+p.id, nil).statusCode
	})
	require.Eventually(t, func() bool {
		var waiting bool
		scanErr := app.pool.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query ILIKE '%group_members%')`).Scan(&waiting)
		return scanErr == nil && waiting
	}, 5*time.Second, 10*time.Millisecond, "the removal waits for the group")

	_, err = tx.Exec(ctx, `
		INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by, group_id, created_at)
		VALUES ($1, $2, $3, $4, $5, clock_timestamp())`, e.ws, e.vault, p.id, e.people["owner"].id, groupID)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))

	wg.Wait()
	assert.Equal(t, http.StatusOK, code)
	var n int
	require.NoError(t, app.pool.QueryRow(ctx,
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, p.id).Scan(&n))
	assert.Zero(t, n)
}
