//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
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

// Blobs sealed before ADR-038 (bound to the secret only) fail closed unless
// ALLOW_LEGACY_SECRET_BINDING is set (the suite's API runs with it off), and
// the reseal moves them to the version binding without changing the values.
func TestSealing_LegacyBlobsOpenAndReseal(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "password", "label": "Legacy", "fields": map[string]string{"password": "legacy-pw"}})
	ids := versionIDs(t, s.ID)
	require.Len(t, ids, 1)

	// Rewrite the version as the old code sealed it.
	plaintext, err := json.Marshal(map[string]string{"password": "legacy-pw"})
	require.NoError(t, err)
	legacy, err := app.cipher.Seal(plaintext, []byte("vaultly/secret/v1:"+s.ID))
	require.NoError(t, err)
	_, err = app.pool.Exec(t.Context(), `UPDATE secret_versions SET fields_enc = $1 WHERE id = $2`, legacy, ids[0])
	require.NoError(t, err)

	res := e.do(t, http.MethodGet, "/"+s.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusInternalServerError, res.statusCode,
		"a legacy blob doesn't open unless legacy binding is allowed")
	assert.NotContains(t, string(res.body), "legacy-pw")

	reseal := service.NewSecretResealService(
		postgres.NewSecretResealStore(&database.Pool{Pool: app.pool}), app.cipher, zap.NewNop(),
	)
	left, err := reseal.CountLegacy(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(1), left)

	n, err := reseal.ResealLegacy(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.True(t, strings.HasPrefix(e.fieldsEnc(t, s.ID)[0], "v2:"))
	left, err = reseal.CountLegacy(t.Context())
	require.NoError(t, err)
	assert.Zero(t, left)

	revealed, _ := e.reveal(t, s.ID)
	assert.Equal(t, "legacy-pw", revealed.Fields["password"], "the reseal kept the values, and they open")

	n, err = reseal.ResealLegacy(t.Context())
	require.NoError(t, err)
	assert.Zero(t, n, "idempotent")
}
