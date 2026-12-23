//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// Slice 9.1 through the API: preview writes nothing, the import creates
// the good rows in one go, audited once, and only for those who may edit.

func (e permEnv) secretCount(t *testing.T) int {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM secrets WHERE vault_id = $1`, e.vault).Scan(&n))
	return n
}

func TestImport_EnvVariables(t *testing.T) {
	e := newPermEnv(t)
	before := e.secretCount(t)
	body := map[string]any{
		"format": "env", "envMode": "variables",
		"content": "# app\nDATABASE_URL=postgres://db/app\nSTRIPE_KEY=\"sk_import_1\"\nnot a line\nEMPTY=\n",
	}

	res := e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/imports/preview", body)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.NotContains(t, string(res.body), "sk_import_1", "a preview names, never shows, values")
	var plan dto.ImportPlanResponse
	decodeData(t, res.body, &plan)
	require.Len(t, plan.Planned, 2)
	assert.Equal(t, dto.ImportPlannedResponse{
		Row: 2, Label: "DATABASE_URL", Type: "api_key", Fields: []string{"key"}, CustomFields: []string{}, Tags: []string{},
	}, plan.Planned[0])
	assert.Equal(t, []dto.ImportProblemResponse{
		{Row: 4, Reason: "isn't NAME=value"}, {Row: 5, Label: "EMPTY", Reason: "the value is empty"},
	}, plan.Problems)
	assert.Nil(t, plan.Created)
	assert.Equal(t, before, e.secretCount(t), "nothing written")

	res = e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/imports", body)
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	decodeData(t, res.body, &plan)
	require.NotNil(t, plan.Created)
	assert.Equal(t, 2, *plan.Created)
	assert.Equal(t, before+2, e.secretCount(t))

	var events, created int
	var meta string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*), max(metadata::text) FROM audit_logs WHERE action = 'vault.imported' AND resource_id = $1`, e.vault).
		Scan(&events, &meta))
	assert.Equal(t, 1, events)
	assert.JSONEq(t, `{"format": "env", "created": 2, "skipped": 2}`, meta)
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'secret.created' AND metadata->>'vaultId' = $1`, e.vault).Scan(&created))
	assert.Equal(t, before, created, "one event for the import, not one per secret")

	// The values are there, encrypted like any other secret.
	var secretID string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT id FROM secrets WHERE vault_id = $1 AND label = 'STRIPE_KEY'`, e.vault).Scan(&secretID))
	res = e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+secretID+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	var sec dto.SecretResponse
	decodeData(t, res.body, &sec)
	assert.Equal(t, "sk_import_1", sec.Fields["key"])
}

func TestImport_RefusesAndLimits(t *testing.T) {
	e := newPermEnv(t)
	path := "/vaults/" + e.vault + "/imports"
	ok := map[string]any{"format": "env", "content": "A=1\n"}

	res := e.as(t, "viewer", http.MethodPost, path+"/preview", ok)
	assert.Equal(t, http.StatusForbidden, res.statusCode, "needs edit_secrets")
	res = e.as(t, "viewer", http.MethodPost, path+"/preview", map[string]any{"format": "bitwarden", "content": "not read"})
	assert.Equal(t, http.StatusForbidden, res.statusCode, "refused before the file is read")

	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"format": "bitwarden", "content": `{"encrypted": true}`})
	require.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "encrypted")

	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"format": "lastpass", "content": "x"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode)

	res = e.as(t, "owner", http.MethodPost, path, map[string]any{"format": "env", "envMode": "variables", "content": "EMPTY=\n"})
	require.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "nothing in the file can be imported")

	// A CSV: headers first, then the mapping is required to import.
	csv := map[string]any{"format": "csv", "content": "Name,Key\nStripe,sk_1\n"}
	res = e.as(t, "owner", http.MethodPost, path+"/preview", csv)
	require.Equal(t, http.StatusOK, res.statusCode)
	var plan dto.ImportPlanResponse
	decodeData(t, res.body, &plan)
	assert.Equal(t, []string{"Name", "Key"}, plan.Headers)
	res = e.as(t, "owner", http.MethodPost, path, csv)
	require.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "mapping")
	csv["mapping"] = map[string]any{"type": "api_key", "label": "Name", "fields": map[string]string{"key": "Key"}}
	res = e.as(t, "owner", http.MethodPost, path, csv)
	assert.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)

	// Bigger than an import may be: refused before it's read.
	big := map[string]any{"format": "env", "content": "A=" + strings.Repeat("a", 9<<20)}
	res = e.as(t, "owner", http.MethodPost, path+"/preview", big)
	assert.Equal(t, http.StatusRequestEntityTooLarge, res.statusCode)
	requireErrorCode(t, res.body, "request_too_large")
}
