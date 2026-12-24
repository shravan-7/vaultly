//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ADR-098: what's named goes for good, all of it or nothing, once it has been
// in the trash for a day; the audit log says who did it.
func TestTrashDelete(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	mk := func(label string) string {
		return e.create(t, map[string]any{"type": "api_key", "label": label, "fields": map[string]string{"key": "k"}}).ID
	}
	old, recent, live := mk("Old"), mk("Recent"), mk("Live")
	e.trashAt(t, old, 25*time.Hour)
	e.trashAt(t, recent, 23*time.Hour)
	second := app.createVault(t, e.token, e.ws, map[string]string{"name": "Second"}).ID
	remove := func(secrets, vaults []string) response {
		return app.do(t, http.MethodPost, "/api/v1/trash/delete", map[string]any{"secretIds": secrets, "vaultIds": vaults},
			withBearer(e.token), withWorkspace(e.ws))
	}

	res := remove([]string{old}, nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "reverification_required")
	app.reverify(t, e.token)

	for name, ids := range map[string][]string{
		"one under a day": {old, recent}, "one not in the trash": {old, live},
		"one that isn't there": {old, "0199f0c2-7a51-7000-8000-000000000000"},
	} {
		res = remove(ids, nil)
		assert.Equalf(t, http.StatusConflict, res.statusCode, "%s: %s", name, res.body)
		assert.Truef(t, secretExists(t, old), "%s: nothing goes", name)
	}
	assert.Equal(t, http.StatusConflict, remove([]string{old}, []string{second}).statusCode, "a vault that isn't deleted")
	assert.Equal(t, http.StatusBadRequest, remove(nil, nil).statusCode)

	// Another workspace's owner can't, though it's old enough.
	other := app.signedInUser(t)
	ws := app.createWorkspace(t, other, "Other").ID
	app.reverify(t, other)
	res = app.do(t, http.MethodPost, "/api/v1/trash/delete", map[string]any{"secretIds": []string{old}}, withBearer(other), withWorkspace(ws))
	assert.Equal(t, http.StatusConflict, res.statusCode)

	res = remove([]string{old, old}, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.False(t, secretExists(t, old))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs a JOIN users u ON u.id = a.actor_id AND u.email = a.actor_email
		WHERE a.action = 'secret.purged' AND a.resource_id = $1 AND a.resource_label = 'Old' AND a.ip_address IS NOT NULL`, old))

	// A vault goes with all it holds.
	require.Equal(t, http.StatusOK, app.do(t, http.MethodDelete, "/api/v1/vaults/"+e.vault, nil, withBearer(e.token), withWorkspace(e.ws)).statusCode)
	assert.Equal(t, http.StatusConflict, remove(nil, []string{e.vault}).statusCode, "deleted just now")
	backdateDeletion(t, "vaults", e.vault, 25*time.Hour)
	res = remove(nil, []string{e.vault})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM vaults WHERE id = $1`, e.vault))
	assert.False(t, secretExists(t, live))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE action = 'secret.purged' AND resource_id = $1`, live))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE action = 'vault.purged' AND resource_id = $1 AND actor_id IS NOT NULL`, e.vault))
}

// A search for what expires looks as far ahead as it's asked to.
func TestSecretSearch_ExpiringDays(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	for label, days := range map[string]int{"Soon": 5, "Next month": 25, "Next season": 80} {
		e.create(t, map[string]any{
			"type": "api_key", "label": label, "fields": map[string]string{"key": "k"},
			"expiresAt": time.Now().Add(time.Duration(days) * 24 * time.Hour),
		})
	}
	found := func(query string) []string {
		res := app.do(t, http.MethodGet, "/api/v1/secrets/search?sort=expiry&"+query, nil, withBearer(e.token), withWorkspace(e.ws))
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var list []struct{ Label string }
		decodeData(t, res.body, &list)
		out := make([]string, len(list))
		for i := range list {
			out[i] = list[i].Label
		}
		return out
	}
	assert.Equal(t, []string{"Soon"}, found("status=expiring"))
	assert.Equal(t, []string{"Soon", "Next month"}, found("expiringDays=30"))
	assert.Equal(t, []string{"Soon", "Next month", "Next season"}, found("expiringDays=90"))
	res := app.do(t, http.MethodGet, "/api/v1/secrets/search?expiringDays=0", nil, withBearer(e.token), withWorkspace(e.ws))
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}
