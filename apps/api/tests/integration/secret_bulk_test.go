//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e *accessEnv) bulk(t *testing.T, role, vault string, body map[string]any) response {
	t.Helper()
	return e.as(t, role, http.MethodPost, "/vaults/"+vault+"/secrets/bulk", body)
}

// changed runs a bulk change that works and returns the secrets it names.
func (e *accessEnv) changed(t *testing.T, role, vault string, body map[string]any) []string {
	t.Helper()
	res := e.bulk(t, role, vault, body)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.BulkSecretsResponse
	decodeData(t, res.body, &out)
	return out.SecretIDs
}

func (e *accessEnv) newSecret(t *testing.T, vault, label string) string {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+vault+"/secrets", map[string]any{
		"type": "password", "label": label, "fields": map[string]string{"password": "value-of-" + label},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s.ID
}

func (e *accessEnv) grantMember(t *testing.T, vault string) {
	t.Helper()
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+vault+"/access", map[string]any{"userId": e.people["member"].id})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
}

// A secret moves with its history; its links end, and its old address finds it.
func TestSecretBulk_Move(t *testing.T) {
	e := newAccessEnv(t)
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+e.secret, map[string]any{"fields": map[string]string{"password": "second"}})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "1h"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)

	move := map[string]any{"action": "move", "secretIds": []string{e.secret, e.secret}, "toVaultId": e.locked}
	assert.Equal(t, []string{e.secret}, e.changed(t, "admin", e.vault, move))

	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret, nil).statusCode)
	res = e.as(t, "owner", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.secret+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "second")
	var versions []dto.SecretVersionResponse
	decodeData(t, e.as(t, "owner", http.MethodGet, "/vaults/"+e.locked+"/secrets/"+e.secret+"/versions", nil).body, &versions)
	assert.Len(t, versions, 2)
	assert.Equal(t, http.StatusGone, publicGet(t, link.Token, "").statusCode, "its link ended")

	// Found by id, by those who can open the vault it's in now.
	res = e.as(t, "owner", http.MethodGet, "/secrets/"+e.secret, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var found dto.SecretResponse
	decodeData(t, res.body, &found)
	assert.Equal(t, e.locked, found.VaultID)
	assert.Equal(t, http.StatusNotFound, e.as(t, "member", http.MethodGet, "/secrets/"+e.secret, nil).statusCode)
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodGet, "/secrets/"+uuid.NewString(), nil).statusCode)

	var from string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'fromVaultId' FROM audit_logs WHERE action = 'secret.moved' AND resource_id = $1`, e.secret).Scan(&from))
	assert.Equal(t, e.vault, from)
}

// All or none: one that can't be changed leaves the others as they were.
func TestSecretBulk_AllOrNone(t *testing.T) {
	e := newAccessEnv(t)
	second := e.newSecret(t, e.vault, "Second")
	res := e.bulk(t, "owner", e.vault, map[string]any{"action": "trash", "secretIds": []string{e.secret, second, e.lockedSecret}})
	assert.Equal(t, http.StatusNotFound, res.statusCode, "one is in another vault")
	assert.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+second, nil).statusCode)

	tags := make([]string, 20)
	for i := range tags {
		tags[i] = "t" + string(rune('a'+i))
	}
	res = e.bulk(t, "owner", e.vault, map[string]any{"action": "tag", "secretIds": []string{e.secret, second}, "addTags": tags})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the first already has one")
	assert.Contains(t, string(res.body), "Staging DB", "it says which")
	var s dto.SecretResponse
	decodeData(t, e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+second, nil).body, &s)
	assert.Empty(t, s.Tags)
}

func TestSecretBulk_TagExtendTrashRestore(t *testing.T) {
	e := newAccessEnv(t)
	both := []string{e.secret, e.newSecret(t, e.vault, "Second")}
	get := func(id string) (s dto.SecretResponse) {
		decodeData(t, e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+id, nil).body, &s)
		return s
	}
	assert.Len(t, e.changed(t, "owner", e.vault, map[string]any{
		"action": "tag", "secretIds": both, "addTags": []string{"Team-A"}, "removeTags": []string{"shared"},
	}), 2)
	assert.Equal(t, []string{"team-a"}, get(both[0]).Tags)
	assert.Equal(t, []string{"team-a"}, get(both[1]).Tags)
	e.changed(t, "owner", e.vault, map[string]any{"action": "extend", "secretIds": both, "days": 30})
	assert.NotNil(t, get(both[1]).ExpiresAt)
	e.changed(t, "owner", e.vault, map[string]any{"action": "trash", "secretIds": both})
	assert.Equal(t, "trashed", get(both[0]).Status)
	e.changed(t, "owner", e.vault, map[string]any{"action": "restore", "secretIds": both})
	assert.Equal(t, "active", get(both[0]).Status)
}

func TestSecretBulk_WhoMay(t *testing.T) {
	e := newAccessEnv(t)
	e.grantMember(t, e.vault)
	ids := []string{e.secret}
	status := func(role, vault string, body map[string]any) int { return e.bulk(t, role, vault, body).statusCode }
	other := e.newSecret(t, e.locked, "Other")

	for name, c := range map[string]struct {
		role, vault string
		body        map[string]any
		want        int
	}{
		"a member can't trash":         {"member", e.vault, map[string]any{"action": "trash", "secretIds": ids}, http.StatusForbidden},
		"or move":                      {"member", e.vault, map[string]any{"action": "move", "secretIds": ids, "toVaultId": e.locked}, http.StatusForbidden},
		"or copy where they can't go":  {"member", e.vault, map[string]any{"action": "copy", "secretIds": ids, "toVaultId": e.locked}, http.StatusForbidden},
		"or touch a vault they can't":  {"member", e.locked, map[string]any{"action": "tag", "secretIds": []string{other}, "addTags": []string{"NOT A TAG!"}}, http.StatusForbidden},
		"a viewer changes nothing":     {"viewer", e.vault, map[string]any{"action": "tag", "secretIds": ids, "addTags": []string{"x"}}, http.StatusForbidden},
		"no such vault to move to":     {"owner", e.vault, map[string]any{"action": "move", "secretIds": ids, "toVaultId": uuid.NewString()}, http.StatusNotFound},
		"nowhere to move to":           {"owner", e.vault, map[string]any{"action": "move", "secretIds": ids}, http.StatusBadRequest},
		"moving to where they are":     {"owner", e.vault, map[string]any{"action": "move", "secretIds": ids, "toVaultId": e.vault}, http.StatusBadRequest},
		"no secrets":                   {"owner", e.vault, map[string]any{"action": "trash", "secretIds": []string{}}, http.StatusBadRequest},
		"no tags":                      {"owner", e.vault, map[string]any{"action": "tag", "secretIds": ids}, http.StatusBadRequest},
		"no such length":               {"owner", e.vault, map[string]any{"action": "extend", "secretIds": ids, "days": 7}, http.StatusBadRequest},
		"no such action":               {"owner", e.vault, map[string]any{"action": "burn", "secretIds": ids}, http.StatusBadRequest},
		"a member can copy in a vault": {"member", e.vault, map[string]any{"action": "copy", "secretIds": ids, "toVaultId": e.vault}, http.StatusOK},
	} {
		assert.Equal(t, c.want, status(c.role, c.vault, c.body), name)
	}

	// Another workspace's vault is no place to put them.
	owner := e.people["owner"]
	ws2 := app.createWorkspace(t, owner.token, "Second")
	foreign := app.createVault(t, owner.token, ws2.ID, map[string]string{"name": "Foreign"}).ID
	assert.NotEqual(t, http.StatusOK, status("owner", e.vault, map[string]any{"action": "move", "secretIds": ids, "toVaultId": foreign}))
	assert.NotEqual(t, http.StatusOK, status("owner", e.vault, map[string]any{"action": "copy", "secretIds": ids, "toVaultId": foreign}))
}

// Whoever knew a secret knows its copies, and what a vault they exported held
// (ADR-087), wherever those are now.
func TestSecretBulk_WhatSomeoneKnows(t *testing.T) {
	e := newAccessEnv(t)
	member, admin := e.people["member"], e.people["admin"]
	e.grantMember(t, e.vault)
	require.Equal(t, http.StatusOK, e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"?reveal=true", nil).statusCode)
	_, err := app.pool.Exec(t.Context(), `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id)
		VALUES ($1, $2, 'a', 'vault.exported', 'vault', $3)`, e.ws, admin.id, e.vault)
	require.NoError(t, err)

	to := func(action, vault, secret, target string) string {
		return e.changed(t, "owner", vault, map[string]any{"action": action, "secretIds": []string{secret}, "toVaultId": target})[0]
	}
	duplicate := to("copy", e.vault, e.secret, e.locked)
	again := to("copy", e.locked, duplicate, e.locked)
	to("move", e.vault, e.secret, e.locked)
	known := func(personID string) map[string]bool {
		out := map[string]bool{}
		for _, s := range e.known(t, "owner", personID).Data {
			out[s.ID] = !s.Changed
		}
		return out
	}
	want := map[string]bool{e.secret: true, duplicate: true, again: true}
	assert.Equal(t, want, known(member.id))
	assert.Equal(t, want, known(admin.id), "not what was already in the vault it moved to")

	// The copy holds the old value until it gets one of its own.
	set := func(id, password string) {
		res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.locked+"/secrets/"+id, map[string]any{"fields": map[string]string{"password": password}})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}
	set(e.secret, "new-for-the-first")
	want[e.secret] = false
	assert.Equal(t, want, known(member.id))
	set(duplicate, "new-for-the-copy")
	set(duplicate, "hunter2-hunter2")
	assert.Equal(t, want, known(member.id), "back to the one they knew")

	// Purging the first one and the copy doesn't lose the thread.
	for _, id := range []string{e.secret, duplicate} {
		require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.locked+"/secrets/"+id, nil).statusCode)
	}
	_, err = app.pool.Exec(t.Context(), `UPDATE secrets SET deleted_at = now() - interval '400 days' WHERE deleted_at IS NOT NULL`)
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `SELECT purge_trashed_secrets('30 days', 100)`)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{again: true}, known(member.id))
	assert.Equal(t, map[string]bool{again: true}, known(admin.id))
}

// An import is on record once, not for each secret: whoever brought one in
// still knows the copy someone else made of it, once the first is purged.
func TestSecretBulk_CopyOfAnImport(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	e.grantMember(t, e.vault)
	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "password", "label": "Imported", "fields": map[string]string{"password": "brought-in"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	duplicate := e.changed(t, "owner", e.vault, map[string]any{"action": "copy", "secretIds": []string{s.ID}, "toVaultId": e.locked})[0]
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+s.ID, nil).statusCode)
	for _, q := range []string{
		`UPDATE secrets SET deleted_at = now() - interval '400 days' WHERE deleted_at IS NOT NULL`,
		`SELECT purge_trashed_secrets('30 days', 100)`,
		// As an import leaves it: no event for the secret itself.
		`SET session_replication_role = replica; DELETE FROM audit_logs WHERE action = 'secret.created' AND resource_id = '` + s.ID + `'; SET session_replication_role = DEFAULT`,
	} {
		_, err := app.pool.Exec(t.Context(), q)
		require.NoError(t, err, q)
	}
	known := e.known(t, "owner", member.id).Data
	require.Len(t, known, 1)
	assert.Equal(t, duplicate, known[0].ID)
	assert.False(t, known[0].Changed)
}
