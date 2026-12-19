//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/export"
)

// Slice 9.2 through the API: a secure note, and custom fields on any type,
// revealed, edited, compared, shared and exported.

func (e secretEnv) revealed(t *testing.T, id, query string) dto.SecretResponse {
	t.Helper()
	res := e.do(t, http.MethodGet, "/"+id+"?reveal=true"+query, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var out dto.SecretResponse
	decodeData(t, res.body, &out)
	return out
}

func TestCustomFields_ThroughTheAPI(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)

	note := e.create(t, map[string]any{
		"type": "secure_note", "label": "Office safe",
		"fields":       map[string]string{"content": "Behind the painting."},
		"customFields": []map[string]any{{"name": "Combination", "value": "12-34-56", "hidden": true}},
	})
	assert.Equal(t, "secure_note", note.Type)
	assert.Nil(t, note.CustomFields, "values only on reveal")

	got := e.revealed(t, note.ID, "")
	assert.Equal(t, map[string]string{"content": "Behind the painting."}, got.Fields, "the list isn't a field")
	assert.Equal(t, []dto.CustomField{{Name: "Combination", Value: "12-34-56", Hidden: true}}, got.CustomFields)

	// A secret without custom fields reveals an empty list, not null.
	plain := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_1"}})
	none := e.revealed(t, plain.ID, "").CustomFields
	assert.NotNil(t, none)
	assert.Empty(t, none)

	// One field by name, custom ones included (what `vaultly get` asks for).
	one := e.revealed(t, note.ID, "&field=Combination")
	assert.Equal(t, map[string]string{"Combination": "12-34-56"}, one.Fields)
	assert.Nil(t, one.CustomFields, "not a claim that there are none")
	res := e.do(t, http.MethodGet, "/"+note.ID+"?reveal=true&field=$custom", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "never the raw list")

	// Editing the type's fields without customFields keeps them.
	res = e.do(t, http.MethodPatch, "/"+note.ID, map[string]any{"fields": map[string]string{"content": "In the cellar."}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, []dto.CustomField{{Name: "Combination", Value: "12-34-56", Hidden: true}}, e.revealed(t, note.ID, "").CustomFields)

	// customFields alone makes a version; [] clears them.
	res = e.do(t, http.MethodPatch, "/"+note.ID, map[string]any{"customFields": []map[string]any{
		{"name": "Combination", "value": "65-43-21", "hidden": true}, {"name": "Floor", "value": "B1"},
	}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)

	// Invalid ones name the field.
	res = e.do(t, http.MethodPatch, "/"+note.ID, map[string]any{"customFields": []map[string]any{{"name": "content", "value": "x"}}})
	require.Equal(t, http.StatusBadRequest, res.statusCode)
	assert.Contains(t, string(res.body), "customFields[0].name")

	// Compare: v1 has the combination, v3 changed it and added a floor.
	var versions []dto.SecretVersionResponse
	res = e.do(t, http.MethodGet, "/"+note.ID+"/versions", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &versions)
	require.Len(t, versions, 3)
	byNumber := map[int]string{}
	for _, v := range versions {
		byNumber[v.VersionNumber] = v.ID
	}
	res = e.do(t, http.MethodGet, "/"+note.ID+"/versions/compare?from="+byNumber[1]+"&to="+byNumber[3], nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var cmp dto.VersionComparisonResponse
	decodeData(t, res.body, &cmp)
	diffs := map[string]dto.FieldDiffResponse{}
	for _, d := range cmp.Fields {
		diffs[d.Name] = d
	}
	assert.Equal(t, "changed", diffs["content"].Status)
	assert.False(t, diffs["content"].Custom)
	assert.Equal(t, dto.FieldDiffResponse{Name: "Combination", Status: "changed", Custom: true, Hidden: true}, diffs["Combination"])
	assert.Equal(t, "added", diffs["Floor"].Status)
	assert.NotContains(t, diffs, "$custom")

	// A share link carries them.
	link := e.share(t, note.ID, map[string]any{"ttl": "24h"})
	res = publicGet(t, link.Token, "?reveal=true")
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var shared dto.PublicShareResponse
	decodeData(t, res.body, &shared)
	assert.Equal(t, "secure_note", *shared.SecretType)
	assert.Equal(t, "In the cellar.", shared.Fields["content"])
	assert.Equal(t, []dto.CustomField{{Name: "Combination", Value: "65-43-21", Hidden: true}, {Name: "Floor", Value: "B1"}}, shared.CustomFields)

	res = e.do(t, http.MethodPatch, "/"+note.ID, map[string]any{"customFields": []any{}})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Empty(t, e.revealed(t, note.ID, "").CustomFields)
}

// The encrypted export carries custom fields, apart from the type's own.
func TestCustomFields_Export(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.create(t, map[string]any{
		"type": "password", "label": "Admin", "fields": map[string]string{"password": "hunter2-export"},
		"customFields": []map[string]any{{"name": "PIN", "value": "4321", "hidden": true}},
	})
	app.reverify(t, e.token)
	created := e.requestExport(t, "zip")
	queued, ok := app.exportQueue.last()
	require.True(t, ok)
	mail := &exportMail{}
	require.NoError(t, exportWorker(mail).Build(t.Context(), queued))
	link, res := e.exportLink(t, created.ID)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	file := app.do(t, http.MethodGet, "/api/v1"+*link.Path, nil)
	require.Equal(t, http.StatusOK, file.statusCode)
	files, err := export.ReadEncryptedZip(file.body, mail.passwords[0].Password)
	require.NoError(t, err)
	var doc export.Document
	require.NoError(t, json.Unmarshal(files["secrets.json"], &doc))
	require.Len(t, doc.Secrets, 1)
	assert.NotContains(t, doc.Secrets[0].Fields, "$custom")
	assert.Equal(t, []export.CustomField{{Name: "PIN", Value: "4321", Hidden: true}}, doc.Secrets[0].CustomFields)
}
