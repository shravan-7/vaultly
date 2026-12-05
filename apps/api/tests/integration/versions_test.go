//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e secretEnv) versions(t *testing.T, secretID string) []dto.SecretVersionResponse {
	t.Helper()
	res := e.do(t, http.MethodGet, "/"+secretID+"/versions", nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var out []dto.SecretVersionResponse
	decodeData(t, res.body, &out)
	return out
}

// Slice 1.5 end to end: history, viewing an old version, copy-on-restore,
// and labels.
func TestVersions_HistoryRestoreAndLabels(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "fields": map[string]string{"key": "sk_v1"}})
	for _, key := range []string{"sk_v2", "sk_v3"} {
		res := e.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"fields": map[string]string{"key": key}})
		require.Equal(t, http.StatusOK, res.statusCode)
	}

	history := e.versions(t, s.ID)
	require.Len(t, history, 3)
	assert.Equal(t, []int{3, 2, 1}, []int{history[0].VersionNumber, history[1].VersionNumber, history[2].VersionNumber})
	assert.True(t, history[0].IsCurrent)
	assert.False(t, history[2].IsCurrent)
	assert.Contains(t, history[0].CreatedByEmail, "@", "the creator is named")
	for _, v := range history {
		assert.Nil(t, v.Fields)
	}

	// View v1 without restoring it.
	v1 := history[2]
	res := e.do(t, http.MethodGet, "/"+s.ID+"/versions/"+v1.ID+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
	var viewed dto.SecretVersionResponse
	decodeData(t, res.body, &viewed)
	assert.Equal(t, "sk_v1", viewed.Fields["key"])
	current, _ := e.reveal(t, s.ID)
	assert.Equal(t, "sk_v3", current.Fields["key"], "viewing doesn't restore")

	// Restore v1: a new v4 with v1's values; v1-v3 untouched.
	before := e.fieldsEnc(t, s.ID)
	res = e.do(t, http.MethodPost, "/"+s.ID+"/versions/"+v1.ID+"/restore", nil)
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	var restored dto.RestoreVersionResponse
	decodeData(t, res.body, &restored)
	assert.Equal(t, 4, restored.NewVersionNumber)
	after := e.fieldsEnc(t, s.ID)
	require.Len(t, after, 4)
	assert.Equal(t, before, after[:3], "history is never rewritten")
	current, _ = e.reveal(t, s.ID)
	assert.Equal(t, "sk_v1", current.Fields["key"])
	assert.Equal(t, 4, current.CurrentVersionNumber)

	// Restoring the current version is a conflict.
	history = e.versions(t, s.ID)
	res = e.do(t, http.MethodPost, "/"+s.ID+"/versions/"+history[0].ID+"/restore", nil)
	assert.Equal(t, http.StatusConflict, res.statusCode)

	// Labels: set, clear, validate.
	res = e.do(t, http.MethodPatch, "/"+s.ID+"/versions/"+history[2].ID+"/label", map[string]string{"versionLabel": "pre-rotation"})
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	history = e.versions(t, s.ID)
	require.NotNil(t, history[2].VersionLabel)
	assert.Equal(t, "pre-rotation", *history[2].VersionLabel)
	res = e.do(t, http.MethodPatch, "/"+s.ID+"/versions/"+history[2].ID+"/label", map[string]string{"versionLabel": ""})
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Nil(t, e.versions(t, s.ID)[2].VersionLabel)
}

func TestVersions_Isolation(t *testing.T) {
	app.resetTables(t)
	alice := newSecretEnv(t)
	bob := newSecretEnv(t)
	s := alice.create(t, map[string]any{"type": "password", "label": "A", "fields": map[string]string{"password": "alice-v1"}})
	v := alice.versions(t, s.ID)[0]

	res := app.do(t, http.MethodGet, alice.path("/"+s.ID+"/versions"), nil, withBearer(bob.token), withWorkspace(alice.ws))
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	res = bob.do(t, http.MethodGet, "/"+s.ID+"/versions/"+v.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	assert.NotContains(t, string(res.body), "alice-v1")

	// A version id under another of Alice's own secrets: not found.
	other := alice.create(t, map[string]any{"type": "password", "label": "B", "fields": map[string]string{"password": "b"}})
	res = alice.do(t, http.MethodGet, "/"+other.ID+"/versions/"+v.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
}
