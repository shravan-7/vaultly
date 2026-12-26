//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/migrations"
)

// grantVault grants userID access to a vault through the API, as someone
// who manages access.
func (a *testApp) grantVault(t *testing.T, token, workspaceID, vaultID, userID string, expiresAt *time.Time) {
	t.Helper()
	body := map[string]any{"userId": userID}
	if expiresAt != nil {
		body["expiresAt"] = expiresAt.UTC().Format(time.RFC3339)
	}
	res := a.do(t, http.MethodPost, "/api/v1/vaults/"+vaultID+"/access", body, withBearer(token), withWorkspace(workspaceID))
	require.Equalf(t, http.StatusCreated, res.statusCode, "grant: %s", res.body)
}

// accessEnv is a workspace with one person per role and two vaults with a
// secret each: Production, which nobody has been granted, and Staging.
type accessEnv struct {
	permEnv
	locked       string // Production
	lockedSecret string
	tagged       string
}

func newAccessEnv(t *testing.T) accessEnv {
	t.Helper()
	app.resetTables(t)
	e := accessEnv{permEnv: permEnv{people: map[string]person{}}}
	for _, role := range []string{"owner", "admin", "member", "viewer"} {
		e.people[role] = app.newPerson(t)
		app.reverify(t, e.people[role].token) // about roles, not Slice 4.4
	}
	owner := e.people["owner"]
	e.ws = app.createWorkspace(t, owner.token, "Acme").ID
	for _, role := range []string{"admin", "member", "viewer"} {
		app.addMember(t, e.ws, e.people[role].id, role)
	}
	e.locked = app.createVault(t, owner.token, e.ws, map[string]string{"name": "Production"}).ID
	e.vault = app.createVault(t, owner.token, e.ws, map[string]string{"name": "Staging"}).ID
	e.tagged = "prod-only"
	create := func(vault, label string, tags []string) string {
		res := e.as(t, "owner", http.MethodPost, "/vaults/"+vault+"/secrets", map[string]any{
			"type": "password", "label": label, "tags": tags, "fields": map[string]string{"password": "hunter2-hunter2"},
		})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var s dto.SecretResponse
		decodeData(t, res.body, &s)
		return s.ID
	}
	e.lockedSecret = create(e.locked, "Prod DB", []string{e.tagged})
	e.secret = create(e.vault, "Staging DB", []string{"shared"})
	return e
}

// The routes inside a vault, by name. Each answers 403 vault_access_denied
// when the caller can't open the vault, whatever their role.
func vaultRoutes(vault, secret, version string) map[string]struct{ method, path string } {
	sp := "/vaults/" + vault + "/secrets"
	return map[string]struct{ method, path string }{
		"list secrets":     {http.MethodGet, sp},
		"secret metadata":  {http.MethodGet, sp + "/" + secret},
		"reveal":           {http.MethodGet, sp + "/" + secret + "?reveal=true"},
		"create secret":    {http.MethodPost, sp},
		"edit secret":      {http.MethodPatch, sp + "/" + secret},
		"trash secret":     {http.MethodDelete, sp + "/" + secret},
		"restore secret":   {http.MethodPost, sp + "/" + secret + "/restore"},
		"share secret":     {http.MethodPost, sp + "/" + secret + "/share"},
		"version list":     {http.MethodGet, sp + "/" + secret + "/versions"},
		"version metadata": {http.MethodGet, sp + "/" + secret + "/versions/" + version},
		"reveal a version": {http.MethodGet, sp + "/" + secret + "/versions/" + version + "?reveal=true"},
		"restore version":  {http.MethodPost, sp + "/" + secret + "/versions/" + version + "/restore"},
		"label version":    {http.MethodPatch, sp + "/" + secret + "/versions/" + version + "/label"},
	}
}

// bodies the write routes need to get past validation, so a 403 is about
// access and not a bad request.
var vaultRouteBodies = map[string]any{
	"create secret": map[string]any{"type": "password", "label": "New", "fields": map[string]string{"password": "p"}},
	"edit secret":   map[string]any{"description": "edited"},
	"share secret":  map[string]any{"ttl": "1h"},
	"label version": map[string]any{"label": "x"},
}

// The role check comes first: a role without the permission hears
// "forbidden" even for a vault it can't open.
var roleRefusals = map[string][]string{
	"reveal":           {"viewer"},
	"reveal a version": {"viewer"},
	"create secret":    {"viewer"},
	"edit secret":      {"viewer"},
	"trash secret":     {"member", "viewer"},
	"restore secret":   {"member", "viewer"},
	"share secret":     {"viewer"},
	"restore version":  {"viewer"},
	"label version":    {"viewer"},
}

func (e *accessEnv) firstVersion(t *testing.T, vault, secret string) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodGet, "/vaults/"+vault+"/secrets/"+secret+"/versions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var versions []dto.SecretVersionResponse
	decodeData(t, res.body, &versions)
	require.NotEmpty(t, versions)
	return versions[len(versions)-1].ID
}

// expectLocked checks every vault route answers role with 403: forbidden
// where the role lacks the permission, vault_access_denied otherwise.
func (e *accessEnv) expectLocked(t *testing.T, role, vault, secret string) {
	t.Helper()
	version := e.firstVersion(t, vault, secret)
	routes := vaultRoutes(vault, secret, version)
	for name := range routes {
		r := routes[name]
		t.Run(fmt.Sprintf("%s/%s", name, role), func(t *testing.T) {
			res := e.as(t, role, r.method, r.path, vaultRouteBodies[name])
			require.Equalf(t, http.StatusForbidden, res.statusCode, "%s %s: %s", r.method, r.path, res.body)
			want := "vault_access_denied"
			if contains(roleRefusals[name], role) {
				want = "forbidden"
			}
			requireErrorCode(t, res.body, want)
		})
	}
}

// Every vault route, for members and viewers without a grant, with an
// expired grant and with a revoked one; owners and admins open everything.
func TestVaultAccess_RoutesWithoutAGrant(t *testing.T) {
	e := newAccessEnv(t)
	for _, role := range []string{"member", "viewer"} {
		e.expectLocked(t, role, e.locked, e.lockedSecret)
	}
	for _, role := range []string{"owner", "admin"} {
		res := e.as(t, role, http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"?reveal=true", nil)
		assert.Equalf(t, http.StatusOK, res.statusCode, "%s opens every vault: %s", role, res.body)
	}

	// Expired: a grant whose time has passed stops working at once, with no
	// job involved.
	member := e.people["member"]
	_, err := app.pool.Exec(t.Context(), `INSERT INTO vault_memberships
		(workspace_id, vault_id, user_id, granted_by, created_at, expires_at)
		VALUES ($1, $2, $3, $4, now() - interval '2 hours', now() - interval '1 hour')`,
		e.ws, e.locked, member.id, e.people["owner"].id)
	require.NoError(t, err)
	e.expectLocked(t, "member", e.locked, e.lockedSecret)

	// Granting again replaces the expired grant; then revoking locks again.
	app.grantVault(t, e.people["admin"].token, e.ws, e.locked, member.id, nil)
	res := e.as(t, "member", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "admin", http.MethodDelete, "/vaults/"+e.locked+"/access/"+member.id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	e.expectLocked(t, "member", e.locked, e.lockedSecret)

	// A vault id from outside the workspace is still not found.
	other := app.createWorkspace(t, e.people["owner"].token, "Elsewhere").ID
	foreign := app.createVault(t, e.people["owner"].token, other, map[string]string{"name": "Foreign"}).ID
	res = e.as(t, "member", http.MethodGet, "/vaults/"+foreign+"/secrets", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
}

// With a grant, a member and a viewer get exactly what their role allows,
// as without vault access (the permission matrix test covers the rest).
func TestVaultAccess_GrantOpensTheVault(t *testing.T) {
	e := newAccessEnv(t)
	until := time.Now().Add(24 * time.Hour)
	for _, role := range []string{"member", "viewer"} {
		app.grantVault(t, e.people["admin"].token, e.ws, e.locked, e.people[role].id, &until)
	}
	res := e.as(t, "member", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "viewer", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "viewer", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"?reveal=true", nil)
	require.Equal(t, http.StatusForbidden, res.statusCode, "a grant never widens a role")
	requireErrorCode(t, res.body, "forbidden")

	var v dto.VaultResponse
	decodeData(t, e.as(t, "member", http.MethodGet, "/vaults/"+e.locked, nil).body, &v)
	assert.Equal(t, "granted", v.Access)
	require.NotNil(t, v.AccessExpiresAt)
	require.NotNil(t, v.SecretCount)
	assert.Equal(t, 1, *v.SecretCount)
}

// Locked vaults are listed by name with no contents, and nothing
// workspace-wide leaks from them: tags, share links, secret counts.
func TestVaultAccess_LockedVaultsLeakNothing(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"]
	app.grantVault(t, owner.token, e.ws, e.vault, e.people["member"].id, nil)
	// A link into the locked vault, made by the member while they had access.
	app.grantVault(t, owner.token, e.ws, e.locked, e.people["member"].id, nil)
	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"/share", map[string]any{"ttl": "1h"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodDelete, "/vaults/"+e.locked+"/access/"+e.people["member"].id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	var list vaultList
	res = e.as(t, "member", http.MethodGet, "/vaults", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	require.NoError(t, json.Unmarshal(res.body, &list))
	require.Len(t, list.Data, 2)
	byName := map[string]dto.VaultResponse{}
	for _, v := range list.Data {
		byName[v.Name] = v
	}
	assert.Equal(t, "none", byName["Production"].Access)
	assert.Nil(t, byName["Production"].SecretCount)
	assert.NotContains(t, string(res.body), `"secretCount":1,"access":"none"`)
	assert.Equal(t, "granted", byName["Staging"].Access)
	assert.Nil(t, byName["Staging"].AccessExpiresAt, "permanent")

	var single dto.VaultResponse
	res = e.as(t, "member", http.MethodGet, "/vaults/"+e.locked, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &single)
	assert.Equal(t, "none", single.Access)
	assert.Nil(t, single.SecretCount)

	res = e.as(t, "member", http.MethodGet, "/tags", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), e.tagged)
	assert.Contains(t, string(res.body), "shared")
	res = e.as(t, "admin", http.MethodGet, "/tags", nil)
	assert.Contains(t, string(res.body), e.tagged, "admins see every vault's tags")

	res = e.as(t, "member", http.MethodGet, "/share-links?status=all", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), e.lockedSecret)

	var ws dto.WorkspaceResponse
	decodeData(t, app.do(t, http.MethodGet, "/api/v1/workspaces/"+e.ws, nil, withBearer(e.people["member"].token)).body, &ws)
	assert.Equal(t, 2, ws.VaultCount)
	assert.Equal(t, 1, ws.SecretCount, "only the secrets the member can open")

	// Renaming answers with the counts too.
	res = app.authed(t, e.people["owner"].token, http.MethodPatch, "/workspaces/"+e.ws, map[string]string{"name": "Renamed"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &ws)
	assert.Equal(t, "Renamed", ws.Name)
	assert.Equal(t, 2, ws.VaultCount)
	assert.Equal(t, 2, ws.SecretCount, "owners open every vault")
}

// Only owners and admins manage access, and the rules for whom.
func TestVaultAccess_ManagingGrants(t *testing.T) {
	e := newAccessEnv(t)
	member, viewer := e.people["member"], e.people["viewer"]
	path := "/vaults/" + e.locked + "/access"
	for _, role := range []string{"member", "viewer"} {
		res := e.as(t, role, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusForbidden, res.statusCode)
		requireErrorCode(t, res.body, "forbidden")
		res = e.as(t, role, http.MethodPost, path, map[string]any{"userId": viewer.id})
		assert.Equal(t, http.StatusForbidden, res.statusCode)
	}
	res := e.as(t, "owner", http.MethodPost, path, map[string]any{"userId": e.people["admin"].id})
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode, "admins open every vault already")
	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"userId": app.newPerson(t).id})
	assert.Equal(t, http.StatusNotFound, res.statusCode, "not a member")
	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"userId": member.id, "expiresAt": time.Now().Add(-time.Hour).Format(time.RFC3339)})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "an expiry in the past")

	app.grantVault(t, e.people["admin"].token, e.ws, e.locked, member.id, nil)
	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"userId": member.id})
	assert.Equal(t, http.StatusConflict, res.statusCode, "one live grant per person per vault")
	_, err := app.pool.Exec(t.Context(), `INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by)
		VALUES ($1, $2, $3, $3)`, e.ws, e.locked, member.id)
	require.Error(t, err, "the database refuses a second unrevoked grant")

	var access dto.VaultAccessResponse
	res = e.as(t, "admin", http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &access)
	require.Len(t, access.FullAccess, 2)
	assert.Equal(t, "owner", access.FullAccess[0].Role)
	require.Len(t, access.Grants, 1)
	assert.Equal(t, member.email, access.Grants[0].Email)
	assert.Nil(t, access.Grants[0].ExpiresAt)

	res = e.as(t, "admin", http.MethodDelete, path+"/"+viewer.id, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "nothing to revoke")

	var actions []string
	rows, err := app.pool.Query(t.Context(), `SELECT action FROM audit_logs WHERE action LIKE 'vault.access_%' ORDER BY created_at`)
	require.NoError(t, err)
	for rows.Next() {
		var a string
		require.NoError(t, rows.Scan(&a))
		actions = append(actions, a)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"vault.access_granted"}, actions)
}

// Revoking a grant revokes the person's still-usable links into that vault
// (and only that vault); removing a member revokes all their grants.
func TestVaultAccess_RevokeEndsLinksAndRemovalEndsGrants(t *testing.T) {
	e := newAccessEnv(t)
	owner, member := e.people["owner"], e.people["member"]
	app.grantVault(t, owner.token, e.ws, e.locked, member.id, nil)
	app.grantVault(t, owner.token, e.ws, e.vault, member.id, nil)
	share := func(vault, secret string) string {
		res := e.as(t, "member", http.MethodPost, "/vaults/"+vault+"/secrets/"+secret+"/share", map[string]any{"ttl": "1h"})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var link dto.CreatedShareLinkResponse
		decodeData(t, res.body, &link)
		return link.ID
	}
	intoLocked, intoOther := share(e.locked, e.lockedSecret), share(e.vault, e.secret)

	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.locked+"/access/"+member.id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	revoked := func(id string) bool {
		var at *time.Time
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT revoked_at FROM share_links WHERE id = $1`, id).Scan(&at))
		return at != nil
	}
	assert.True(t, revoked(intoLocked))
	assert.False(t, revoked(intoOther))
	var reason string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'reason' FROM audit_logs WHERE action = 'share_link.revoked' AND resource_id = $1`, intoLocked).Scan(&reason))
	assert.Equal(t, "vault_access_revoked", reason)
	var count int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT (metadata->>'revokedShareLinks')::int FROM audit_logs WHERE action = 'vault.access_revoked'`).Scan(&count))
	assert.Equal(t, 1, count)

	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws+"/members/"+member.id, nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var live int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, member.id).Scan(&live))
	assert.Zero(t, live)
}

// An admin demoted to member keeps only the vaults they've been granted,
// and their links into the others end.
func TestVaultAccess_DemotedAdminLosesUngrantedVaults(t *testing.T) {
	e := newAccessEnv(t)
	admin := e.people["admin"]
	share := func(vault, secret string) string {
		res := e.as(t, "admin", http.MethodPost, "/vaults/"+vault+"/secrets/"+secret+"/share", map[string]any{"ttl": "1h"})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var link dto.CreatedShareLinkResponse
		decodeData(t, res.body, &link)
		return link.ID
	}
	intoLocked, intoStaging := share(e.locked, e.lockedSecret), share(e.vault, e.secret)
	res := app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+admin.id+"/role",
		map[string]string{"role": "member"}, withBearer(e.people["owner"].token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	// No grants at all: both vaults are closed now, and both links end.
	var open int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM share_links WHERE id IN ($1, $2) AND revoked_at IS NULL`, intoLocked, intoStaging).Scan(&open))
	assert.Zero(t, open)
	res = e.as(t, "admin", http.MethodGet, "/vaults/"+e.locked+"/secrets", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "vault_access_denied")
}

// The migration's backfill: every live member and viewer gets a permanent
// grant to every live vault, so nobody loses access on deploy. Admins and
// owners get none (they open everything), and deleted vaults or removed
// members get none.
func TestVaultAccess_MigrationBackfill(t *testing.T) {
	e := newAccessEnv(t)
	removed := app.newPerson(t)
	app.addMember(t, e.ws, removed.id, "member")
	_, err := app.pool.Exec(t.Context(), `UPDATE workspace_memberships SET removed_at = now() WHERE user_id = $1`, removed.id)
	require.NoError(t, err)
	deleted := app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Gone"}).ID
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+deleted, nil).statusCode)

	raw, err := migrations.FS.ReadFile("000020_vault_memberships.up.sql")
	require.NoError(t, err)
	sql := string(raw)
	start := strings.Index(sql, "INSERT INTO vault_memberships")
	require.Positive(t, start, "the migration has its backfill")
	backfill := sql[start:]
	_, err = app.pool.Exec(t.Context(), backfill)
	require.NoError(t, err)

	rows, err := app.pool.Query(t.Context(), `SELECT g.vault_id::text, g.user_id::text, g.granted_by::text, g.expires_at IS NULL
		FROM vault_memberships g ORDER BY g.user_id, g.vault_id`)
	require.NoError(t, err)
	got := map[string]bool{}
	for rows.Next() {
		var vault, user, by string
		var permanent bool
		require.NoError(t, rows.Scan(&vault, &user, &by, &permanent))
		assert.Equal(t, e.people["owner"].id, by)
		assert.True(t, permanent)
		got[vault+"/"+user] = true
	}
	require.NoError(t, rows.Err())
	want := map[string]bool{}
	for _, role := range []string{"member", "viewer"} {
		for _, v := range []string{e.locked, e.vault} {
			want[v+"/"+e.people[role].id] = true
		}
	}
	assert.Equal(t, want, got)
	res := e.as(t, "viewer", http.MethodGet, "/vaults/"+e.locked+"/secrets", nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// A link never serves more than its creator can open: once their grant
// expires, their links stop working at once, with no job involved.
func TestVaultAccess_LinksEndWhenTheGrantExpires(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	app.grantVault(t, e.people["owner"].token, e.ws, e.locked, member.id, nil)
	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, withShareToken(link.Token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// The grant runs out (as if granted with a short expiry an hour ago).
	_, err := app.pool.Exec(t.Context(), `UPDATE vault_memberships SET expires_at = created_at + interval '1 millisecond'
		WHERE user_id = $1 AND vault_id = $2 AND revoked_at IS NULL`, member.id, e.locked)
	require.NoError(t, err)
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, withShareToken(link.Token))
	assert.Equal(t, http.StatusGone, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), "hunter2")

	// Access given back, by a new grant or a promotion, doesn't wake the
	// dormant link: sharing again is a new act.
	app.grantVault(t, e.people["admin"].token, e.ws, e.locked, member.id, nil)
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, withShareToken(link.Token))
	assert.Equal(t, http.StatusGone, res.statusCode, string(res.body))
	var reason string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'reason' FROM audit_logs WHERE action = 'share_link.revoked' AND resource_id = $1`, link.ID).Scan(&reason))
	assert.Equal(t, "vault_access_expired", reason)
}

// Promotion ends links that only slept because the creator's grant had
// expired; otherwise opening every vault would wake them.
func TestVaultAccess_PromotionDoesNotWakeDormantLinks(t *testing.T) {
	e := newAccessEnv(t)
	owner, member := e.people["owner"], e.people["member"]
	app.grantVault(t, owner.token, e.ws, e.locked, member.id, nil)
	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	_, err := app.pool.Exec(t.Context(), `UPDATE vault_memberships SET expires_at = created_at + interval '1 millisecond'
		WHERE user_id = $1 AND revoked_at IS NULL`, member.id)
	require.NoError(t, err)

	res = app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+member.id+"/role",
		map[string]string{"role": "admin"}, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodGet, "/api/v1/share?reveal=true", nil, withShareToken(link.Token))
	assert.Equal(t, http.StatusGone, res.statusCode, string(res.body))
}

// Becoming an admin opens every vault, so the person's grants end rather
// than lie in wait for a later demotion.
func TestVaultAccess_PromotionEndsGrants(t *testing.T) {
	e := newAccessEnv(t)
	owner, member := e.people["owner"], e.people["member"]
	app.grantVault(t, owner.token, e.ws, e.locked, member.id, nil)
	setRole := func(role string) {
		res := app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws+"/members/"+member.id+"/role",
			map[string]string{"role": role}, withBearer(owner.token))
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}
	setRole("admin")
	var live int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, member.id).Scan(&live))
	assert.Zero(t, live)
	setRole("member")
	res := e.as(t, "member", http.MethodGet, "/vaults/"+e.locked+"/secrets", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "vault_access_denied")
}
