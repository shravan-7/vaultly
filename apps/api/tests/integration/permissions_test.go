//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// permEnv is a workspace with one person per role, a vault and a secret
// the owner created.
type permEnv struct {
	ws     string
	vault  string
	secret string
	people map[string]person // by role
}

func newPermEnv(t *testing.T) permEnv {
	t.Helper()
	app.resetTables(t)
	e := permEnv{people: map[string]person{}}
	for _, role := range []string{"owner", "admin", "member", "viewer"} {
		e.people[role] = app.newPerson(t)
		// These tests are about roles: everyone has re-verified (Slice 4.4).
		app.reverify(t, e.people[role].token)
	}
	owner := e.people["owner"]
	e.ws = app.createWorkspace(t, owner.token, "Acme").ID
	for _, role := range []string{"admin", "member", "viewer"} {
		app.addMember(t, e.ws, e.people[role].id, role)
	}
	e.vault = app.createVault(t, owner.token, e.ws, map[string]string{"name": "Production"}).ID
	// Members and viewers open only vaults they're granted (Slice 3.1).
	for _, role := range []string{"member", "viewer"} {
		app.grantVault(t, owner.token, e.ws, e.vault, e.people[role].id, nil)
	}
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "password", "label": "Prod DB", "fields": map[string]string{"password": "hunter2-hunter2"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	e.secret = s.ID
	return e
}

func (e permEnv) as(t *testing.T, role, method, path string, body any) response {
	t.Helper()
	return app.do(t, method, "/api/v1"+path, body, withBearer(e.people[role].token), withWorkspace(e.ws))
}

// secretFor creates a fresh secret (as the owner) for an action that
// changes it, so each role acts on its own.
func (e permEnv) secretFor(t *testing.T) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "api_key", "label": "Key " + uuid.NewString()[:8], "fields": map[string]string{"key": "k"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s.ID
}

func (e permEnv) versionID(t *testing.T) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var versions []dto.SecretVersionResponse
	decodeData(t, res.body, &versions)
	require.NotEmpty(t, versions)
	return versions[0].ID
}

// Every row of the permission matrix (#90, ADR-042), for every role, over
// HTTP: allowed actions succeed, refused ones are 403 forbidden.
func TestPermissions_MatrixOverHTTP(t *testing.T) {
	e := newPermEnv(t)
	version := e.versionID(t)
	sp := func(s string) string { return "/vaults/" + e.vault + "/secrets" + s }

	type action struct {
		name    string
		allowed []string // roles; the rest must get 403
		ok      int      // the status an allowed call returns
		do      func(t *testing.T, role string) response
	}
	all := []string{"owner", "admin", "member", "viewer"}
	editors := []string{"owner", "admin", "member"}
	admins := []string{"owner", "admin"}
	get := func(path string) func(*testing.T, string) response {
		return func(t *testing.T, role string) response { return e.as(t, role, http.MethodGet, path, nil) }
	}
	actions := []action{
		{"list vaults", all, http.StatusOK, get("/vaults")},
		{"get vault", all, http.StatusOK, get("/vaults/" + e.vault)},
		{"list secrets", all, http.StatusOK, get(sp(""))},
		{"secret metadata", all, http.StatusOK, get(sp("/" + e.secret))},
		{"tags", all, http.StatusOK, get("/tags")},
		{"version list", all, http.StatusOK, get(sp("/" + e.secret + "/versions"))},
		{"version metadata", all, http.StatusOK, get(sp("/" + e.secret + "/versions/" + version))},
		{"reveal", editors, http.StatusOK, get(sp("/" + e.secret + "?reveal=true"))},
		{"reveal a version", editors, http.StatusOK, get(sp("/" + e.secret + "/versions/" + version + "?reveal=true"))},
		{"create secret", editors, http.StatusCreated, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPost, sp(""), map[string]any{
				"type": "password", "label": "By " + role, "fields": map[string]string{"password": "p"},
			})
		}},
		{"edit secret", editors, http.StatusOK, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPatch, sp("/"+e.secret), map[string]any{"description": "edited by " + role})
		}},
		{"label a version", editors, http.StatusOK, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPatch, sp("/"+e.secret+"/versions/"+version+"/label"), map[string]any{"label": role})
		}},
		{"restore a version", editors, http.StatusCreated, func(t *testing.T, role string) response {
			// A fresh secret with two versions, so its first is an old one.
			id := e.secretFor(t)
			first := e.as(t, "owner", http.MethodGet, sp("/"+id+"/versions"), nil)
			var versions []dto.SecretVersionResponse
			decodeData(t, first.body, &versions)
			require.Len(t, versions, 1)
			edit := e.as(t, "owner", http.MethodPatch, sp("/"+id), map[string]any{"fields": map[string]string{"key": "k2"}})
			require.Equal(t, http.StatusOK, edit.statusCode, string(edit.body))
			return e.as(t, role, http.MethodPost, sp("/"+id+"/versions/"+versions[0].ID+"/restore"), nil)
		}},
		{"trash secret", admins, http.StatusOK, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodDelete, sp("/"+e.secretFor(t)), nil)
		}},
		{"restore from trash", admins, http.StatusOK, func(t *testing.T, role string) response {
			id := e.secretFor(t)
			require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, sp("/"+id), nil).statusCode)
			return e.as(t, role, http.MethodPost, sp("/"+id+"/restore"), nil)
		}},
		{"create vault", admins, http.StatusCreated, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPost, "/vaults", map[string]string{"name": "Vault by " + role})
		}},
		{"rename vault", admins, http.StatusOK, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPatch, "/vaults/"+e.vault, map[string]string{"description": "by " + role})
		}},
		{"delete vault", admins, http.StatusOK, func(t *testing.T, role string) response {
			v := app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Doomed " + uuid.NewString()[:8]})
			return e.as(t, role, http.MethodDelete, "/vaults/"+v.ID, nil)
		}},
		{"create share link", editors, http.StatusCreated, func(t *testing.T, role string) response {
			return e.as(t, role, http.MethodPost, sp("/"+e.secret+"/share"), map[string]any{"ttl": "1h"})
		}},
		{"list share links", editors, http.StatusOK, get("/share-links")},
		{"audit log", admins, http.StatusOK, get("/audit-logs")},
		{"audit actors", admins, http.StatusOK, get("/audit-logs/actors")},
		{"audit export", admins, http.StatusOK, get("/audit-logs/export")},
	}

	for _, a := range actions {
		for _, role := range all {
			t.Run(fmt.Sprintf("%s/%s", a.name, role), func(t *testing.T) {
				res := a.do(t, role)
				if contains(a.allowed, role) {
					assert.Equalf(t, a.ok, res.statusCode, "%s may %s: %s", role, a.name, res.body)
					return
				}
				assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s may not %s: %s", role, a.name, res.body)
				requireErrorCode(t, res.body, "forbidden")
			})
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Renaming and deleting the workspace belong to the owner alone
// (manage_workspace): admins, members and viewers get 403. These routes take
// the workspace from the path.
func TestPermissions_WorkspaceRenameAndDeleteAreOwnerOnly(t *testing.T) {
	e := newPermEnv(t)
	wsPath := "/api/v1/workspaces/" + e.ws
	for _, role := range []string{"admin", "member", "viewer"} {
		p := e.people[role]
		res := app.do(t, http.MethodPatch, wsPath, map[string]string{"name": "By " + role}, withBearer(p.token))
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s may not rename: %s", role, res.body)
		requireErrorCode(t, res.body, "forbidden")
		res = app.do(t, http.MethodDelete, wsPath, nil, withBearer(p.token))
		assert.Equalf(t, http.StatusForbidden, res.statusCode, "%s may not delete: %s", role, res.body)
		requireErrorCode(t, res.body, "forbidden")
	}
	owner := e.people["owner"]
	res := app.do(t, http.MethodPatch, wsPath, map[string]string{"name": "Acme Corp"}, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodDelete, wsPath, nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// A refused reveal decrypts nothing and records nothing: no secret.viewed
// row for the viewer.
func TestPermissions_RefusedRevealLeavesNoTrace(t *testing.T) {
	e := newPermEnv(t)
	res := e.as(t, "viewer", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"?reveal=true", nil)
	require.Equal(t, http.StatusForbidden, res.statusCode)
	assert.NotContains(t, string(res.body), "hunter2")

	var views int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'secret.viewed' AND actor_id = $1`, e.people["viewer"].id).Scan(&views))
	assert.Zero(t, views)
}

// A member sees and revokes only the share links they created; an admin
// sees and revokes everyone's.
func TestPermissions_MembersOwnTheirShareLinks(t *testing.T) {
	e := newPermEnv(t)
	share := func(role string) string {
		res := e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "1h"})
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var link dto.CreatedShareLinkResponse
		decodeData(t, res.body, &link)
		return link.ID
	}
	ownersLink, membersLink := share("owner"), share("member")

	listed := func(role string) []string {
		res := e.as(t, role, http.MethodGet, "/share-links?status=all", nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		var links []dto.ShareLinkResponse
		decodeData(t, res.body, &links)
		ids := make([]string, len(links))
		for i := range links {
			ids[i] = links[i].ID
		}
		return ids
	}
	assert.ElementsMatch(t, []string{membersLink}, listed("member"))
	assert.ElementsMatch(t, []string{ownersLink, membersLink}, listed("admin"))

	res := e.as(t, "member", http.MethodDelete, "/share-links/"+ownersLink, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "someone else's link is not a member's to see or revoke")
	res = e.as(t, "member", http.MethodDelete, "/share-links/"+membersLink, nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "admin", http.MethodDelete, "/share-links/"+ownersLink, nil)
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}
