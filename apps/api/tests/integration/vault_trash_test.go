//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func backdateDeletion(t *testing.T, table, id string, ago time.Duration) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(), `UPDATE `+table+` SET deleted_at = now() - make_interval(secs => $2) WHERE id = $1`, id, ago.Seconds())
	require.NoError(t, err)
}

// ADR-085: a deleted vault waits in the trash, where owners and admins see it
// and can bring it back whole.
func TestVaultTrash_Restore(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	kept := e.create(t, map[string]any{"type": "api_key", "label": "Kept", "fields": map[string]string{"key": "k"}}).ID
	call := func(method, path string) response {
		return app.do(t, method, "/api/v1"+path, nil, withBearer(e.token), withWorkspace(e.ws))
	}

	require.Equal(t, http.StatusOK, call(http.MethodDelete, "/vaults/"+e.vault).statusCode)
	res := call(http.MethodGet, "/vaults/deleted")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var list []struct {
		ID          string  `json:"id"`
		SecretCount int     `json:"secretCount"`
		DeletedAt   *string `json:"deletedAt"`
	}
	decodeData(t, res.body, &list)
	require.Len(t, list, 1)
	assert.Equal(t, e.vault, list[0].ID)
	assert.Equal(t, 1, list[0].SecretCount)
	assert.NotNil(t, list[0].DeletedAt)

	res = call(http.MethodPost, "/vaults/"+e.vault+"/restore")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	revealed, _ := e.reveal(t, kept)
	assert.Equal(t, "k", revealed.Fields["key"])
	assert.Equal(t, http.StatusNotFound, call(http.MethodPost, "/vaults/"+e.vault+"/restore").statusCode, "it isn't deleted")
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE action = 'vault.restored' AND resource_id = $1`, e.vault))

	// Its name may be taken by then.
	var name string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT name FROM vaults WHERE id = $1`, e.vault).Scan(&name))
	require.Equal(t, http.StatusOK, call(http.MethodDelete, "/vaults/"+e.vault).statusCode)
	app.createVault(t, e.token, e.ws, map[string]string{"name": name})
	assert.Equal(t, http.StatusConflict, call(http.MethodPost, "/vaults/"+e.vault+"/restore").statusCode)

	// Someone else's workspace holds no such vault.
	other := app.signedInUser(t)
	ws := app.createWorkspace(t, other, "Other")
	res = app.do(t, http.MethodPost, "/api/v1/vaults/"+e.vault+"/restore", nil, withBearer(other), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}

// Members and viewers can't see the vault trash, or restore from it.
func TestVaultTrash_Roles(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault, nil).statusCode)
	for _, who := range []string{"member", "viewer"} {
		assert.Equal(t, http.StatusForbidden, e.as(t, who, http.MethodGet, "/vaults/deleted", nil).statusCode, who)
		assert.Equal(t, http.StatusForbidden, e.as(t, who, http.MethodPost, "/vaults/"+e.vault+"/restore", nil).statusCode, who)
	}
	assert.Equal(t, http.StatusOK, e.as(t, "admin", http.MethodPost, "/vaults/"+e.vault+"/restore", nil).statusCode)
}

// Past the retention a deleted vault goes for good, with its secrets,
// versions and grants; one inside it, and a live one, stay.
func TestVaultTrash_Purge(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	mk := func(name string) string {
		return app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": name}).ID
	}
	due, recent, live := mk("Due"), mk("Recent"), mk("Live")
	for _, v := range []string{due, recent, live} {
		res := e.as(t, "owner", http.MethodPost, "/vaults/"+v+"/secrets", map[string]any{"type": "api_key", "label": "Key", "fields": map[string]string{"key": "k"}})
		require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
		res = e.as(t, "owner", http.MethodPost, "/vaults/"+v+"/access", map[string]any{"userId": e.people["member"].id})
		require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	}
	for v, ago := range map[string]time.Duration{due: thirtyDays + time.Hour, recent: thirtyDays - time.Hour} {
		require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+v, nil).statusCode)
		backdateDeletion(t, "vaults", v, ago)
	}

	require.NoError(t, newTrashPurge(t, asAppRole(t)).PurgeTrashedSecrets(t.Context()), "as the worker's role")

	for v, want := range map[string]int{due: 0, recent: 1, live: 1} {
		assert.Equal(t, want, countWhere(t, `SELECT count(*) FROM vaults WHERE id = $1`, v))
		assert.Equal(t, want, countWhere(t, `SELECT count(*) FROM secrets WHERE vault_id = $1`, v))
		assert.Equal(t, want, countWhere(t, `SELECT count(*) FROM vault_memberships WHERE vault_id = $1`, v))
	}
	assert.Equal(t, 4, countWhere(t, `SELECT count(*) FROM secret_versions`), "versions go with their secrets")
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE action = 'vault.purged' AND resource_id = $1 AND metadata->>'secretCount' = '1'`, due))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM audit_logs WHERE action = 'secret.purged'`))
	assert.Equal(t, http.StatusNotFound, e.as(t, "owner", http.MethodPost, "/vaults/"+due+"/restore", nil).statusCode)
}

// The app role can't point the purge at something deleted a moment ago.
func TestVaultTrash_CantBeBackdated(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	pool := asAppRole(t)
	for table, id := range map[string]string{"vaults": e.vault, "workspaces": e.ws} {
		_, err := pool.Exec(t.Context(), `UPDATE `+table+` SET deleted_at = now() - interval '400 days' WHERE id = $1`, id)
		require.NoError(t, err)
		_, err = pool.Exec(t.Context(), `UPDATE `+table+` SET deleted_at = now() - interval '400 days' WHERE id = $1`, id)
		require.NoError(t, err)
		var at time.Time
		require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT deleted_at FROM `+table+` WHERE id = $1`, id).Scan(&at))
		assert.WithinDuration(t, time.Now(), at, time.Minute, table)
	}
	_, err := pool.Exec(t.Context(), `DELETE FROM vaults WHERE id = $1`, e.vault)
	require.ErrorContains(t, err, "permission denied")
	for _, sql := range []string{
		`SELECT purge_deleted_vaults(interval '1 hour', 10)`, `SELECT purge_deleted_vaults(NULL, 10)`,
		`SELECT purge_deleted_vaults(interval '1 month -31 days', 10)`, `SELECT purge_deleted_vaults(interval '30 days', 0)`,
	} {
		_, err = pool.Exec(t.Context(), sql)
		require.Error(t, err, sql)
	}
	var n int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT purge_deleted_vaults(interval '1 day', 10)`).Scan(&n))
	assert.Zero(t, n)
	var publicExec bool
	require.NoError(t, app.pool.QueryRow(t.Context(), `
		SELECT EXISTS (SELECT 1 FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		               WHERE p.proname = 'purge_deleted_vaults' AND a.grantee = 0)`).Scan(&publicExec))
	assert.False(t, publicExec)
}

// A deleted workspace comes back whole for its owner, and nobody else; past
// the retention its vaults go, and only its record is left.
func TestWorkspaceTrash(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	deleted := func() (ids []string) {
		res := app.authed(t, owner, http.MethodGet, "/workspaces/deleted", nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var list []struct {
			ID string `json:"id"`
		}
		decodeData(t, res.body, &list)
		for _, w := range list {
			ids = append(ids, w.ID)
		}
		return ids
	}
	drop := func() {
		res := app.authed(t, owner, http.MethodDelete, "/workspaces/"+e.ws, nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	}
	restore := func(token string) int {
		return app.authed(t, token, http.MethodPost, "/workspaces/"+e.ws+"/restore", nil).statusCode
	}
	assert.Empty(t, deleted())
	assert.Equal(t, http.StatusNotFound, restore(owner), "it isn't deleted")
	drop()
	assert.Equal(t, []string{e.ws}, deleted())
	assert.Equal(t, http.StatusNotFound, restore(e.people["admin"].token), "only its owner")
	require.Equal(t, http.StatusOK, restore(owner))
	assert.Equal(t, http.StatusOK, e.as(t, "admin", http.MethodGet, "/vaults/"+e.vault, nil).statusCode, "with its members and vaults")

	drop()
	backdateDeletion(t, "workspaces", e.ws, thirtyDays+time.Hour)
	assert.Empty(t, deleted())
	assert.Equal(t, http.StatusNotFound, restore(owner), "too late, even before the night's purge")
	history := countWhere(t, `SELECT count(*) FROM audit_logs WHERE workspace_id = $1`, e.ws)
	require.NoError(t, newTrashPurge(t, app.pool).PurgeTrashedSecrets(t.Context()))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM vaults WHERE workspace_id = $1`, e.ws))
	assert.Greater(t, countWhere(t, `SELECT count(*) FROM audit_logs WHERE workspace_id = $1`, e.ws), history)
}

// Restoring brings no share link back: not from a deletion, and not from one
// made before deletions revoked them.
func TestVaultTrash_LinksStayRevoked(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	share := func() {
		res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "24h"})
		require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	}
	live := func() int {
		return countWhere(t, `SELECT count(*) FROM share_links WHERE workspace_id = $1 AND revoked_at IS NULL`, e.ws)
	}
	cycles := map[string]struct{ remove, restore func() response }{
		"vault": {
			func() response { return e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault, nil) },
			func() response { return e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/restore", nil) },
		},
		"workspace": {
			func() response { return app.authed(t, owner, http.MethodDelete, "/workspaces/"+e.ws, nil) },
			func() response { return app.authed(t, owner, http.MethodPost, "/workspaces/"+e.ws+"/restore", nil) },
		},
	}
	for name, c := range cycles {
		share()
		require.Equal(t, 1, live(), name)
		require.Equal(t, http.StatusOK, c.remove().statusCode, name)
		assert.Zero(t, live(), "%s: deleting revokes", name)
		_, err := app.pool.Exec(t.Context(), `UPDATE share_links SET revoked_at = NULL WHERE workspace_id = $1`, e.ws)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, c.restore().statusCode, name)
		assert.Zero(t, live(), "%s: so does restoring", name)
	}
}

// Restoring a workspace takes a second factor and recent re-verification, as
// deleting it does, and lets nobody in whose account is gone.
func TestWorkspaceTrash_RestoreIsGuarded(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	owner, member := e.people["owner"], e.people["member"]
	require.Equal(t, http.StatusCreated, e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/access", map[string]any{"userId": member.id}).statusCode)
	admin := e.people["admin"]
	require.Equal(t, http.StatusCreated, app.authed(t, admin.token, http.MethodPost, "/workspaces/"+e.ws+"/invites", map[string]any{"email": uniqueEmail(), "role": "member"}).statusCode)
	require.Equal(t, http.StatusOK, app.authed(t, owner.token, http.MethodDelete, "/workspaces/"+e.ws, nil).statusCode)
	_, err := app.pool.Exec(t.Context(), `UPDATE users SET deleted_at = now() WHERE id = $1`, admin.id)
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `UPDATE users SET deleted_at = now() WHERE id = $1`, member.id)
	require.NoError(t, err)

	plain := app.newPlainPerson(t)
	res := app.authed(t, plain.token, http.MethodPost, "/workspaces/"+e.ws+"/restore", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	assert.Contains(t, string(res.body), "two_factor_required")
	notRecent := app.newPerson(t)
	res = app.authed(t, notRecent.token, http.MethodPost, "/workspaces/"+e.ws+"/restore", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	assert.Contains(t, string(res.body), "reverification_required")

	require.Equal(t, http.StatusOK, app.authed(t, owner.token, http.MethodPost, "/workspaces/"+e.ws+"/restore", nil).statusCode)
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM workspace_memberships WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL`, e.ws, member.id))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM vault_memberships WHERE workspace_id = $1 AND user_id = $2 AND revoked_at IS NULL`, e.ws, member.id))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM workspace_invites WHERE workspace_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`, e.ws))
	assert.Equal(t, 2, countWhere(t, `SELECT count(*) FROM workspace_memberships WHERE workspace_id = $1 AND removed_at IS NULL`, e.ws))
}

// The app role can't move something live to where the purge would take it, and
// a vault whose export file is still stored waits for the export purge.
func TestVaultTrash_PurgeCantBeFed(t *testing.T) {
	app.resetTables(t)
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	old := app.createVault(t, owner, e.ws, map[string]string{"name": "Old"}).ID
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+old, nil).statusCode)
	backdateDeletion(t, "vaults", old, thirtyDays+time.Hour)
	otherWS := app.createWorkspace(t, owner, "Other").ID
	other := app.createVault(t, owner, otherWS, map[string]string{"name": "There"}).ID

	pool := asAppRole(t)
	for what, q := range map[string][]any{
		"a secret into a deleted vault":     {`UPDATE secrets SET vault_id = $1 WHERE id = $2`, old, e.secret},
		"a secret into another workspace's": {`UPDATE secrets SET vault_id = $1 WHERE id = $2`, other, e.secret},
		"a secret to another workspace":     {`UPDATE secrets SET workspace_id = $1 WHERE id = $2`, otherWS, e.secret},
		"a vault to another workspace":      {`UPDATE vaults SET workspace_id = $1 WHERE id = $2`, otherWS, e.vault},
	} {
		_, err := pool.Exec(t.Context(), q[0].(string), q[1:]...)
		require.Error(t, err, what)
	}
	_, err := pool.Exec(t.Context(), `UPDATE secrets SET vault_id = $1 WHERE id = $2`, e.locked, e.secret)
	require.NoError(t, err, "to a live vault of its own it may go")

	_, err = app.pool.Exec(t.Context(), `INSERT INTO vault_exports (workspace_id, vault_id, requested_by, format) VALUES ($1, $2, $3, 'env')`, e.ws, old, e.people["owner"].id)
	require.NoError(t, err)
	require.NoError(t, newTrashPurge(t, pool).PurgeTrashedSecrets(t.Context()))
	assert.Equal(t, 1, countWhere(t, `SELECT count(*) FROM vaults WHERE id = $1`, old))
	_, err = app.pool.Exec(t.Context(), `DELETE FROM vault_exports WHERE vault_id = $1`, old)
	require.NoError(t, err)
	require.NoError(t, newTrashPurge(t, pool).PurgeTrashedSecrets(t.Context()))
	assert.Zero(t, countWhere(t, `SELECT count(*) FROM vaults WHERE id = $1`, old))
}
