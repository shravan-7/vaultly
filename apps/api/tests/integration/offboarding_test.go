//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

type knownPage struct {
	Data []dto.KnownSecretResponse `json:"data"`
	Meta dto.KnownSecretsMeta      `json:"meta"`
}

func (e *accessEnv) known(t *testing.T, role, personID string) knownPage {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/audit-logs/actors/"+personID+"/secrets", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out knownPage
	require.NoError(t, json.Unmarshal(res.body, &out))
	return out
}

// What to change when someone leaves (ADR-087): each secret they opened,
// wrote or exported, until someone else gives it a new value.
func TestKnownSecrets(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	grant := func(vault string) {
		res := e.as(t, "owner", http.MethodPost, "/vaults/"+vault+"/access", map[string]any{"userId": member.id})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	}
	grant(e.vault)
	grant(e.locked)
	do := func(role, method, path string, body any, status int) response {
		res := e.as(t, role, method, path, body)
		require.Equal(t, status, res.statusCode, string(res.body))
		return res
	}
	staging, prod := "/vaults/"+e.vault+"/secrets", "/vaults/"+e.locked+"/secrets"

	// Looking at a secret's page isn't having its value.
	do("member", http.MethodGet, staging+"/"+e.secret, nil, http.StatusOK)
	assert.Empty(t, e.known(t, "owner", member.id).Data)

	do("member", http.MethodGet, staging+"/"+e.secret+"?field=password", nil, http.StatusOK)
	do("member", http.MethodGet, prod+"/"+e.lockedSecret+"?reveal=true", nil, http.StatusOK)
	res := do("member", http.MethodPost, staging, map[string]any{
		"type": "password", "label": "Written", "fields": map[string]string{"password": "typed-by-them"},
	}, http.StatusCreated)
	var written dto.SecretResponse
	decodeData(t, res.body, &written)

	page := e.known(t, "admin", member.id)
	require.Len(t, page.Data, 3)
	assert.Equal(t, 3, page.Meta.ToChange)
	assert.Equal(t, 3, page.Meta.Total)
	assert.Equal(t, "Written", page.Data[0].Label, "the latest first")
	assert.Equal(t, "Staging", page.Data[0].VaultName)

	// They leave; the list stays. A new value ticks a secret off, a new
	// label doesn't, and the trash is said.
	do("owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+member.id, nil, http.StatusOK)
	do("owner", http.MethodPatch, prod+"/"+e.lockedSecret, map[string]any{"fields": map[string]string{"password": "a-new-value"}}, http.StatusOK)
	do("owner", http.MethodPatch, staging+"/"+e.secret, map[string]any{"label": "Renamed"}, http.StatusOK)
	do("owner", http.MethodDelete, staging+"/"+written.ID, nil, http.StatusOK)
	page = e.known(t, "owner", member.id)
	require.Len(t, page.Data, 3)
	assert.Equal(t, 2, page.Meta.ToChange)
	byLabel := map[string]dto.KnownSecretResponse{}
	for _, s := range page.Data {
		byLabel[s.Label] = s
	}
	assert.True(t, byLabel["Prod DB"].Changed)
	assert.False(t, byLabel["Renamed"].Changed)
	assert.True(t, byLabel["Written"].Trashed)
	assert.True(t, page.Data[2].Changed, "changed ones come last")

	// Bringing back the value they had puts it on the list again.
	var versions []dto.SecretVersionResponse
	decodeData(t, do("owner", http.MethodGet, prod+"/"+e.lockedSecret+"/versions", nil, http.StatusOK).body, &versions)
	first := versions[len(versions)-1]
	do("owner", http.MethodPost, prod+"/"+e.lockedSecret+"/versions/"+first.ID+"/restore", nil, http.StatusCreated)
	assert.Equal(t, 3, e.known(t, "owner", member.id).Meta.ToChange)

	// Nor does typing it again, or changing only what isn't secret.
	set := func(fields map[string]string) {
		do("owner", http.MethodPatch, prod+"/"+e.lockedSecret, map[string]any{"fields": fields}, http.StatusOK)
	}
	set(map[string]string{"password": "newer-still"})
	assert.Equal(t, 2, e.known(t, "owner", member.id).Meta.ToChange)
	set(map[string]string{"password": "hunter2-hunter2", "username": "root"})
	assert.Equal(t, 3, e.known(t, "owner", member.id).Meta.ToChange)
	set(map[string]string{"password": "hunter2-hunter2", "username": "someone"})
	assert.Equal(t, 3, e.known(t, "owner", member.id).Meta.ToChange)

	// Every hidden value has to be new, in one edit or several.
	custom := func(password, pin string) {
		do("owner", http.MethodPatch, prod+"/"+e.lockedSecret, map[string]any{
			"fields":       map[string]string{"password": password},
			"customFields": []map[string]any{{"name": "PIN", "value": pin, "hidden": true}},
		}, http.StatusOK)
	}
	custom("hunter2-hunter2", "1111-2222")
	viewer := e.people["viewer"]
	_, err := app.pool.Exec(t.Context(), `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id)
		VALUES ($1, $2, 'v', 'secret.viewed', 'secret', $3)`, e.ws, viewer.id, e.lockedSecret)
	require.NoError(t, err)
	custom("changed-first", "1111-2222")
	assert.Equal(t, 1, e.known(t, "owner", viewer.id).Meta.ToChange, "the PIN is still the one they knew")
	custom("changed-first", "3333-4444")
	assert.Equal(t, 0, e.known(t, "owner", viewer.id).Meta.ToChange)

	// An export holds everything that was in the vault at the time.
	admin := e.people["admin"]
	assert.Empty(t, e.known(t, "owner", admin.id).Data)
	record := func(action string, actor *string) {
		_, err := app.pool.Exec(t.Context(), `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id, metadata)
			VALUES ($1, $2, 'a', $3, 'vault', $4, '{"exportId":"x1"}')`, e.ws, actor, action, e.locked)
		require.NoError(t, err)
	}
	record("vault.exported", &admin.id)
	page = e.known(t, "owner", admin.id)
	require.Len(t, page.Data, 1)
	assert.Equal(t, e.lockedSecret, page.Data[0].ID)

	// What changed between asking and building is in the file.
	custom("before-the-build", "5555-6666")
	assert.Equal(t, 0, e.known(t, "owner", admin.id).Meta.ToChange)
	record("vault.export_built", nil)
	assert.Equal(t, 1, e.known(t, "owner", admin.id).Meta.ToChange)

	// Whoever makes a share link can open it.
	do("admin", http.MethodPost, staging+"/"+e.secret+"/share", map[string]any{"ttl": "1h"}, http.StatusCreated)
	assert.Equal(t, 2, e.known(t, "owner", admin.id).Meta.ToChange)

	// Marked done by hand, it's off the list until they have the value again.
	theirs := e.known(t, "owner", member.id).Meta.ToChange
	done := func(role, secret string) int {
		return e.as(t, role, http.MethodPost, "/audit-logs/actors/"+admin.id+"/secrets/"+secret+"/done", nil).statusCode
	}
	assert.Equal(t, http.StatusForbidden, done("viewer", e.secret))
	assert.Equal(t, http.StatusNotFound, done("owner", written.ID), "they never had that one")
	assert.Equal(t, http.StatusForbidden, done("admin", e.secret), "not one's own list")
	assert.Equal(t, http.StatusOK, done("owner", e.secret))
	assert.Equal(t, http.StatusOK, done("owner", e.secret), "twice is fine")
	page = e.known(t, "owner", admin.id)
	assert.Equal(t, 1, page.Meta.ToChange)
	require.Len(t, page.Data, 2)
	assert.True(t, page.Data[1].MarkedDone)
	assert.Equal(t, theirs, e.known(t, "owner", member.id).Meta.ToChange, "someone else's list isn't touched")
	assert.False(t, page.Data[1].Changed)
	do("admin", http.MethodGet, staging+"/"+e.secret+"?reveal=true", nil, http.StatusOK)
	assert.Equal(t, 2, e.known(t, "owner", admin.id).Meta.ToChange)

	// A vault in the trash can come back, and its values still work.
	app.reverify(t, e.people["owner"].token)
	do("owner", http.MethodDelete, "/vaults/"+e.locked, nil, http.StatusOK)
	page = e.known(t, "owner", admin.id)
	assert.Equal(t, 2, page.Meta.ToChange)
	for _, s := range page.Data {
		assert.Equal(t, s.ID == e.lockedSecret, s.VaultTrashed, s.Label)
	}

	// For those who read the audit log only, and nobody from elsewhere.
	assert.Equal(t, http.StatusForbidden, e.as(t, "viewer", http.MethodGet, "/audit-logs/actors/"+admin.id+"/secrets", nil).statusCode)
	other := app.newPerson(t)
	ws2 := app.createWorkspace(t, other.token, "Elsewhere")
	res = app.do(t, http.MethodGet, "/api/v1/audit-logs/actors/"+member.id+"/secrets", nil, withBearer(other.token), withWorkspace(ws2.ID))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), "Prod DB")
}

// An invite opens the vaults it names as the person joins (ADR-087).
func TestInvites_WithVaults(t *testing.T) {
	app.resetTables(t)
	owner, invitee := app.verifiedPerson(t), app.verifiedPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	vault := func(name string) string {
		return app.createVault(t, owner.token, ws.ID, map[string]string{"name": name}).ID
	}
	staging, gone, closed := vault("Staging"), vault("Gone"), vault("Closed")
	invite := func(body map[string]any) response {
		return app.do(t, http.MethodPost, "/api/v1/workspaces/"+ws.ID+"/invites", body, withBearer(owner.token))
	}
	days := 7

	elsewhere := app.createWorkspace(t, invitee.token, "Theirs")
	foreign := app.createVault(t, invitee.token, elsewhere.ID, map[string]string{"name": "Foreign"}).ID
	for name, c := range map[string]struct {
		body   map[string]any
		status int
	}{
		"an admin opens every vault": {map[string]any{"role": "admin", "vaultIds": []string{staging}}, http.StatusBadRequest},
		"another workspace's vault":  {map[string]any{"role": "member", "vaultIds": []string{staging, foreign}}, http.StatusNotFound},
		"no such length":             {map[string]any{"role": "member", "vaultIds": []string{staging}, "accessDays": 0}, http.StatusBadRequest},
		"not an id":                  {map[string]any{"role": "member", "vaultIds": []string{"x"}}, http.StatusBadRequest},
	} {
		c.body["email"] = "someone@example.com"
		res := invite(c.body)
		assert.Equal(t, c.status, res.statusCode, name+": "+string(res.body))
	}

	res := invite(map[string]any{"email": invitee.email, "role": "member", "vaultIds": []string{staging, gone}, "accessDays": days})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var inv dto.InviteResponse
	decodeData(t, res.body, &inv)
	require.Len(t, inv.Vaults, 2)
	assert.Equal(t, "Gone", inv.Vaults[0].Name)
	require.NotNil(t, inv.AccessDays)
	assert.Equal(t, days, *inv.AccessDays)

	// Resending keeps them; a vault deleted meanwhile is left out.
	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+ws.ID+"/invites/"+inv.ID+"/resend", nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.reverify(t, owner.token)
	res = app.do(t, http.MethodDelete, "/api/v1/vaults/"+gone, nil, withBearer(owner.token), withWorkspace(ws.ID))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	res = app.acceptInvite(t, invitee, app.inviteToken(t, invitee.email))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	as := func(path string) response {
		return app.do(t, http.MethodGet, "/api/v1"+path, nil, withBearer(invitee.token), withWorkspace(ws.ID))
	}
	assert.Equal(t, http.StatusOK, as("/vaults/"+staging+"/secrets").statusCode)
	assert.Equal(t, http.StatusForbidden, as("/vaults/"+closed+"/secrets").statusCode)

	var grantedBy string
	var ends time.Time
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT granted_by::text, expires_at FROM vault_memberships WHERE vault_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		staging, invitee.id).Scan(&grantedBy, &ends))
	assert.Equal(t, owner.id, grantedBy)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, days), ends, time.Hour)
}
