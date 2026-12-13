//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// versionEnv is a secret with three versions: v1 {username, password},
// v2 {username, password changed, notes added}, v3 {password changed again,
// username removed}.
type versionEnv struct {
	permEnv
	v1, v2, v3 dto.SecretVersionResponse
}

func newVersionEnv(t *testing.T) versionEnv {
	t.Helper()
	e := versionEnv{permEnv: newPermEnv(t)}
	patch := func(fields map[string]string) {
		res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+e.secret, map[string]any{"fields": fields})
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	}
	// permEnv's secret is a password secret with only a password: v1.
	patch(map[string]string{"username": "ada", "password": "pw-two-aaaaaaaa", "notes": "rotated once"})
	patch(map[string]string{"password": "pw-three-bbbbbbb", "notes": "rotated once"})
	byNumber := map[int]dto.SecretVersionResponse{}
	all := e.versions(t, "owner", "")
	for i := range all {
		byNumber[all[i].VersionNumber] = all[i]
	}
	require.Len(t, byNumber, 3)
	e.v1, e.v2, e.v3 = byNumber[1], byNumber[2], byNumber[3]
	return e
}

func (e permEnv) versions(t *testing.T, role, query string) []dto.SecretVersionResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions"+query, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var out []dto.SecretVersionResponse
	decodeData(t, res.body, &out)
	return out
}

func (e permEnv) compare(t *testing.T, role, from, to string, reveal bool) (dto.VersionComparisonResponse, response) {
	t.Helper()
	q := "?from=" + from + "&to=" + to
	if reveal {
		q += "&reveal=true"
	}
	res := e.as(t, role, http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/compare"+q, nil)
	var out dto.VersionComparisonResponse
	if res.statusCode == http.StatusOK {
		decodeData(t, res.body, &out)
	}
	return out, res
}

func statuses(c *dto.VersionComparisonResponse) map[string]string {
	out := map[string]string{}
	for i := range c.Fields {
		out[c.Fields[i].Name] = c.Fields[i].Status
	}
	return out
}

func auditCount(t *testing.T, action string) int {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs WHERE action = $1`, action).Scan(&n))
	return n
}

// Two versions compare field by field, with no values in the response until
// revealed; each comparison is audited once.
func TestVersionCompare_MaskedAndRevealed(t *testing.T) {
	e := newVersionEnv(t)

	masked, res := e.compare(t, "owner", e.v1.ID, e.v3.ID, false)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.False(t, masked.Revealed)
	assert.Equal(t, map[string]string{"password": "changed", "notes": "added"}, statuses(&masked))
	assert.Equal(t, 1, masked.From.VersionNumber)
	assert.Equal(t, 3, masked.To.VersionNumber)
	for _, secretValue := range []string{"hunter2-hunter2", "pw-two-aaaaaaaa", "pw-three-bbbbbbb", "rotated once"} {
		assert.NotContains(t, string(res.body), secretValue, "no values until revealed")
	}
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
	for _, f := range masked.Fields {
		assert.Nilf(t, f.From, "%s", f.Name)
		assert.Nilf(t, f.To, "%s", f.Name)
	}

	revealed, res := e.compare(t, "owner", e.v1.ID, e.v2.ID, true)
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.True(t, revealed.Revealed)
	assert.Equal(t, map[string]string{"password": "changed", "notes": "added", "username": "added"}, statuses(&revealed))
	for _, f := range revealed.Fields {
		switch f.Name {
		case "password":
			require.NotNil(t, f.From)
			require.NotNil(t, f.To)
			assert.Equal(t, "hunter2-hunter2", *f.From)
			assert.Equal(t, "pw-two-aaaaaaaa", *f.To)
		case "notes":
			assert.Nil(t, f.From, "an added field has no value on the old side")
			require.NotNil(t, f.To)
		}
	}

	// A removed field, and the same version against itself.
	removed, _ := e.compare(t, "owner", e.v2.ID, e.v3.ID, false)
	assert.Equal(t, "removed", statuses(&removed)["username"])
	same, res := e.compare(t, "owner", e.v2.ID, e.v2.ID, false)
	require.Equal(t, http.StatusOK, res.statusCode)
	for name, st := range statuses(&same) {
		assert.Equalf(t, "unchanged", st, name)
	}

	// Audited once each, as one event naming both versions: not as two views.
	assert.Equal(t, 4, auditCount(t, "secret.versions_compared"))
	assert.Zero(t, auditCount(t, "secret.version_viewed"))
	var meta []byte
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata FROM audit_logs WHERE action = 'secret.versions_compared' ORDER BY created_at, id LIMIT 1`).Scan(&meta))
	var m map[string]any
	require.NoError(t, json.Unmarshal(meta, &m))
	assert.EqualValues(t, 1, m["fromVersion"])
	assert.EqualValues(t, 3, m["toVersion"])
	assert.Equal(t, false, m["revealed"])
	assert.NotContains(t, string(meta), "hunter2")
}

// Comparing needs reveal_secrets; the restore preview needs edit_secrets;
// versions of another secret are refused.
func TestVersionCompare_Permissions(t *testing.T) {
	e := newVersionEnv(t)
	for role, want := range map[string]int{"owner": 200, "admin": 200, "member": 200, "viewer": 403} {
		_, res := e.compare(t, role, e.v1.ID, e.v3.ID, false)
		assert.Equalf(t, want, res.statusCode, "%s compares: %s", role, res.body)
		res = e.as(t, role, http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+e.v1.ID+"/restore-preview", nil)
		assert.Equalf(t, want, res.statusCode, "%s previews: %s", role, res.body)
	}
	assert.Equal(t, 3, auditCount(t, "secret.versions_compared"), "a refused comparison isn't recorded")

	other := e.secretAs(t, "owner", map[string]any{"label": "Other"})
	otherVersions := e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+other.ID+"/versions", nil)
	var ov []dto.SecretVersionResponse
	decodeData(t, otherVersions.body, &ov)
	_, res := e.compare(t, "owner", e.v1.ID, ov[0].ID, false)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "another secret's version")
	res = e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+ov[0].ID+"/restore-preview", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	_, res = e.compare(t, "owner", "nope", e.v1.ID, false)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// The preview names the fields a restore would change, never values, and
// restoring marks the new version with the one it copied.
func TestVersionCompare_PreviewAndRestoreMarkers(t *testing.T) {
	e := newVersionEnv(t)
	preview := func(id string) (dto.RestorePreviewResponse, response) {
		res := e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+id+"/restore-preview", nil)
		var out dto.RestorePreviewResponse
		if res.statusCode == http.StatusOK {
			decodeData(t, res.body, &out)
		}
		return out, res
	}
	p, res := preview(e.v1.ID)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	changes := map[string]string{}
	for _, c := range p.Changes {
		changes[c.Name] = c.Status
	}
	// Current is v3 {password, notes}; v1 is {password}: restoring v1 changes the
	// password and drops the notes.
	assert.Equal(t, map[string]string{"password": "changed", "notes": "removed"}, changes)
	assert.Equal(t, 1, p.Source.VersionNumber)
	assert.Equal(t, 3, p.Current.VersionNumber)
	for _, secretValue := range []string{"hunter2-hunter2", "pw-two-aaaaaaaa", "pw-three-bbbbbbb"} {
		assert.NotContains(t, string(res.body), secretValue, "names only")
	}
	// v2 would also bring back the removed username.
	p, _ = preview(e.v2.ID)
	changes = map[string]string{}
	for _, c := range p.Changes {
		changes[c.Name] = c.Status
	}
	assert.Equal(t, map[string]string{"password": "changed", "username": "added"}, changes)

	_, res = preview(e.v3.ID)
	assert.Equal(t, http.StatusConflict, res.statusCode, "the current version has nothing to restore")

	// Restore v1: the new version says where it came from; edits don't.
	res = e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+e.v1.ID+"/restore", nil)
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	all := e.versions(t, "viewer", "")
	require.Len(t, all, 4)
	assert.Equal(t, 4, all[0].VersionNumber)
	require.NotNil(t, all[0].RestoredFromVersionNumber)
	assert.Equal(t, 1, *all[0].RestoredFromVersionNumber)
	require.NotNil(t, all[0].RestoredFromVersionID)
	assert.Equal(t, e.v1.ID, *all[0].RestoredFromVersionID)
	for _, v := range all[1:] {
		assert.Nilf(t, v.RestoredFromVersionID, "v%d was made by an edit", v.VersionNumber)
	}
}

// The history finds versions by label and date.
func TestVersionCompare_Filters(t *testing.T) {
	e := newVersionEnv(t)
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+e.v2.ID+"/label", map[string]any{"versionLabel": "Pre-rotation"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	got := e.versions(t, "viewer", "?q=ROTATION")
	require.Len(t, got, 1, "a label contains the query, ignoring case")
	assert.Equal(t, 2, got[0].VersionNumber)
	assert.Empty(t, e.versions(t, "viewer", "?q=nothing-like-it"))
	assert.Len(t, e.versions(t, "viewer", ""), 3, "no filter: the whole history")
	assert.Empty(t, e.versions(t, "viewer", "?q=%25"), "wildcards are literal")

	assert.Len(t, e.versions(t, "viewer", "?from=2000-01-01"), 3)
	assert.Empty(t, e.versions(t, "viewer", "?from=2999-01-01"), "nothing from the future")
	assert.Empty(t, e.versions(t, "viewer", "?to=2000-01-01"), "nothing from before it existed")
	assert.Len(t, e.versions(t, "viewer", "?to=2999-12-31T00:00:00Z"), 3)
	assert.Len(t, e.versions(t, "viewer", "?from=2000-01-01T00:00:00Z&to=2999-01-01&q=pre"), 1, "filters combine")
	res = e.as(t, "viewer", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions?from=yesterday", nil)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

// At the database, as the app role: a restore marker can't be changed, can't
// point at another secret's version, and a secret deleted with restored
// versions takes them all with it.
func TestVersionCompare_DatabaseGuards(t *testing.T) {
	e := newVersionEnv(t)
	ctx := t.Context()
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/versions/"+e.v1.ID+"/restore", nil)
	require.Equal(t, http.StatusCreated, res.statusCode)
	other := e.secretAs(t, "owner", map[string]any{"label": "Other"})

	conn := appRoleConn(t)
	asApp := func(sql string, args ...any) error {
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, args...)
			return err
		})
	}
	restored := e.versions(t, "owner", "")[0]
	require.NotNil(t, restored.RestoredFromVersionID)

	require.Error(t, asApp(`UPDATE secret_versions SET restored_from_version_id = NULL WHERE id = $1`, restored.ID),
		"the marker is immutable like the rest of a version")
	require.Error(t, asApp(`UPDATE secret_versions SET restored_from_version_id = $2 WHERE id = $1`, e.v2.ID, e.v1.ID),
		"so is a version made by an edit")
	require.NoError(t, asApp(`UPDATE secret_versions SET version_label = 'still allowed' WHERE id = $1`, restored.ID),
		"the label still can change")

	var ownerOf, workspaceOf string
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT created_by, workspace_id FROM secret_versions WHERE id = $1`, restored.ID).Scan(&ownerOf, &workspaceOf))
	err := asApp(`INSERT INTO secret_versions (secret_id, workspace_id, version_number, fields_enc, created_by, restored_from_version_id)
		VALUES ($1, $2, 99, 'x', $3, $4)`, other.ID, workspaceOf, ownerOf, e.v1.ID)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr, "a restore source from another secret is refused")
	assert.Equal(t, "23503", pgErr.Code)
	assert.Equal(t, "secret_versions_restored_from_fk", pgErr.ConstraintName)

	// Deleting the secret takes its restored versions too (a NO ACTION FK, so
	// nothing is left referencing a deleted row).
	_, err = app.pool.Exec(ctx, `DELETE FROM secrets WHERE id = $1`, e.secret)
	require.NoError(t, err)
	var n int
	require.NoError(t, app.pool.QueryRow(ctx, `SELECT count(*) FROM secret_versions WHERE secret_id = $1`, e.secret).Scan(&n))
	assert.Zero(t, n)
}

// appRoleConn logs in as the production app role (see app_role_test.go).
func appRoleConn(t *testing.T) *pgx.Conn {
	t.Helper()
	ctx := t.Context()
	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, string(script))
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `ALTER ROLE vaultly_app PASSWORD 'integration-test-only'`)
	require.NoError(t, err)
	cfg := app.pool.Config().ConnConfig.Copy()
	cfg.User, cfg.Password = "vaultly_app", "integration-test-only"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
