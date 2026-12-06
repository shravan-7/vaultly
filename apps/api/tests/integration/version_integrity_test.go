//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A secret's history can't be rolled back or rewritten behind the app's back
// (ADR-039): versions are immutable apart from their label, can't be deleted
// on their own, and the current version is always the newest.
func TestVersionIntegrity_HistoryCantBeRewritten(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	ctx := t.Context()
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_v1"}})
	res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": "sk_v2"}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	ids := versionIDs(t, s.ID)
	require.Len(t, ids, 2)

	// Roll back by repointing the secret at v1: refused at commit.
	_, err := app.pool.Exec(ctx, `UPDATE secrets SET current_version_id = $1 WHERE id = $2`, ids[0], s.ID)
	require.ErrorContains(t, err, "newest version")

	// Rewrite history: renumber, swap the blob, backdate, delete.
	for name, sql := range map[string]string{
		"renumber": `UPDATE secret_versions SET version_number = version_number + 10 WHERE id = $1`,
		"blob":     `UPDATE secret_versions SET fields_enc = 'v2:AAAA' WHERE id = $1`,
		"backdate": `UPDATE secret_versions SET created_at = created_at - interval '1 day' WHERE id = $1`,
		"delete":   `DELETE FROM secret_versions WHERE id = $1`,
	} {
		_, err = app.pool.Exec(ctx, sql, ids[0])
		require.ErrorContainsf(t, err, "immutable", "%s must be refused", name)
	}

	// A newer version slipped in without becoming current: refused at commit.
	_, err = app.pool.Exec(ctx, `INSERT INTO secret_versions (id, secret_id, workspace_id, version_number, fields_enc, created_by)
		SELECT $1, secret_id, workspace_id, 3, fields_enc, created_by FROM secret_versions WHERE id = $2`, uuid.New(), ids[1])
	require.ErrorContains(t, err, "newest version")

	// The label is the one thing that can change.
	_, err = app.pool.Exec(ctx, `UPDATE secret_versions SET version_label = 'pre-rotation' WHERE id = $1`, ids[0])
	require.NoError(t, err)

	// Everything still reads as it should: v2 current, both versions intact.
	revealed, _ := e.reveal(t, s.ID)
	assert.Equal(t, "sk_v2", revealed.Fields["key"])
	assert.Equal(t, 2, revealed.CurrentVersionNumber)

	// Restoring v1 the app's way appends v3, which is allowed.
	res = e.do(t, http.MethodPost, "/"+s.ID+"/versions/"+ids[0]+"/restore", nil)
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	revealed, _ = e.reveal(t, s.ID)
	assert.Equal(t, "sk_v1", revealed.Fields["key"])
	assert.Equal(t, 3, revealed.CurrentVersionNumber)

	// Versions go with their secret (a cascade is allowed).
	_, err = app.pool.Exec(ctx, `DELETE FROM secrets WHERE id = $1`, s.ID)
	require.NoError(t, err)
	assert.Empty(t, versionIDs(t, s.ID))
}
