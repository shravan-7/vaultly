//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// versionIDs returns a secret's version ids, oldest first.
func versionIDs(t *testing.T, secretID string) []string {
	t.Helper()
	rows, err := app.pool.Query(t.Context(),
		`SELECT id::text FROM secret_versions WHERE secret_id = $1 ORDER BY version_number`, secretID)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		out = append(out, id)
	}
	return out
}

// Someone with database write access copies an old version's blob over the
// current one, hoping to roll a rotated credential back silently. The blob
// is bound to its own version (ADR-038), so the swap doesn't decrypt.
func TestSealing_BlobsDontMoveBetweenVersions(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_old"}})
	res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": "sk_rotated"}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	ids := versionIDs(t, s.ID)
	require.Len(t, ids, 2)

	_, err := app.pool.Exec(t.Context(), `UPDATE secret_versions
		SET fields_enc = (SELECT fields_enc FROM secret_versions WHERE id = $1) WHERE id = $2`, ids[0], ids[1])
	require.NoError(t, err)

	res = e.do(t, http.MethodGet, "/"+s.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusInternalServerError, res.statusCode, "the swapped blob must not open")
	assert.NotContains(t, string(res.body), "sk_old")
}

// A blob in the old secret-only binding (no "v2:" prefix), say pasted in
// from an old backup, is refused rather than opened (ADR-038).
func TestSealing_OldFormatBlobsAreRefused(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "Old", "fields": map[string]string{"password": "old-pw"}})
	ids := versionIDs(t, s.ID)
	require.Len(t, ids, 1)

	plaintext, err := json.Marshal(map[string]string{"password": "old-pw"})
	require.NoError(t, err)
	old, err := app.cipher.Seal(plaintext, []byte("vaultly/secret/v1:"+s.ID))
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `UPDATE secret_versions SET fields_enc = $1 WHERE id = $2`, old, ids[0])
	require.NoError(t, err)

	res := e.do(t, http.MethodGet, "/"+s.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusInternalServerError, res.statusCode)
	assert.NotContains(t, string(res.body), "old-pw")
}
