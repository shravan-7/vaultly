//go:build integration

package integration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/api/middleware"
)

// secretEnv is a signed-in user with a workspace and a vault.
type secretEnv struct {
	token, ws, vault string
}

func newSecretEnv(t *testing.T) secretEnv {
	t.Helper()
	token := app.signedInUser(t)
	ws := app.createWorkspace(t, token, "Acme "+uuid.NewString()[:8])
	vault := app.createVault(t, token, ws.ID, map[string]string{"name": "Production"})
	return secretEnv{token: token, ws: ws.ID, vault: vault.ID}
}

func (e secretEnv) path(suffix string) string {
	return "/api/v1/vaults/" + e.vault + "/secrets" + suffix
}

func (e secretEnv) do(t *testing.T, method, suffix string, body any) response {
	t.Helper()
	return app.do(t, method, e.path(suffix), body, withBearer(e.token), withWorkspace(e.ws))
}

func (e secretEnv) create(t *testing.T, body map[string]any) dto.SecretResponse {
	t.Helper()
	res := e.do(t, http.MethodPost, "", body)
	require.Equalf(t, http.StatusCreated, res.statusCode, "create secret: %s", res.body)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s
}

func (e secretEnv) reveal(t *testing.T, id string) (dto.SecretResponse, response) {
	t.Helper()
	res := e.do(t, http.MethodGet, "/"+id+"?reveal=true", nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "reveal: %s", res.body)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s, res
}

func (e secretEnv) fieldsEnc(t *testing.T, id string) []string {
	t.Helper()
	rows, err := app.pool.Query(t.Context(),
		`SELECT fields_enc FROM secret_versions WHERE secret_id = $1 ORDER BY version_number`, id)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var enc string
		require.NoError(t, rows.Scan(&enc))
		out = append(out, enc)
	}
	return out
}

// All five types end to end: created encrypted, listed without values,
// revealed only on request, never cached.
func TestSecrets_AllTypesEncryptedAndRevealed(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	cases := map[string]map[string]string{
		"password":      {"username": "admin", "password": "pw-plain-1", "url": "https://x.test", "notes": "n"},
		"api_key":       {"service": "Stripe", "key": "sk_live_plain_2", "environment": "production"},
		"env_file":      {"environment": "staging", "content": "DB_URL=postgres://plain_3\nX=1"},
		"ssh_key":       {"privateKey": "-----BEGIN KEY-----plain_4", "publicKey": "ssh-ed25519 AAA", "host": "10.0.0.1", "username": "ubuntu"},
		"db_credential": {"host": "db.test", "port": "5432", "database": "app", "username": "u", "password": "plain_5", "sslMode": "require"},
	}
	ids := map[string]string{}
	for typ, fields := range cases {
		s := e.create(t, map[string]any{
			"type": typ, "label": typ + " secret", "tags": []string{"Ops", "ops", typ},
			"environmentTag": "production", "fields": fields,
		})
		assert.Equal(t, typ, s.Type)
		assert.Nil(t, s.Fields, "create never echoes values")
		assert.Equal(t, 1, s.CurrentVersionNumber)
		assert.Equal(t, "active", s.Status)
		assert.Equal(t, []string{"ops", typ}, s.Tags, "tags are lowercased and deduplicated")
		ids[typ] = s.ID

		// At rest: one "v2:k1:" + base64(nonce || ciphertext || tag) blob,
		// naming the master key that sealed it (ADR-058), no plaintext.
		blobs := e.fieldsEnc(t, s.ID)
		require.Len(t, blobs, 1)
		body, versionBound := strings.CutPrefix(blobs[0], "v2:")
		require.True(t, versionBound, "new blobs are bound to their version (ADR-038)")
		body, keyed := strings.CutPrefix(body, "k1:")
		require.True(t, keyed, "the blob names its master key")
		raw, err := base64.StdEncoding.DecodeString(body)
		require.NoError(t, err)
		assert.Greater(t, len(raw), 12+16)
		for _, v := range fields {
			if len(v) < 6 {
				continue // too short to be meaningful against random bytes
			}
			assert.NotContains(t, blobs[0], v)
			assert.False(t, bytes.Contains(raw, []byte(v)), "plaintext %q in ciphertext", v)
		}
	}

	// The list is metadata only.
	res := e.do(t, http.MethodGet, "", nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	for _, v := range cases {
		for _, plain := range v {
			if strings.Contains(plain, "plain") {
				assert.NotContains(t, string(res.body), plain, "values never appear in a list")
			}
		}
	}
	var list struct {
		Data []map[string]any    `json:"data"`
		Meta struct{ Total int } `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &list))
	assert.Equal(t, 5, list.Meta.Total)
	for _, item := range list.Data {
		assert.Nil(t, item["fields"])
	}

	// Without reveal, a single GET is metadata only too.
	res = e.do(t, http.MethodGet, "/"+ids["api_key"], nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.NotContains(t, string(res.body), "sk_live_plain_2")

	for typ, fields := range cases {
		s, res := e.reveal(t, ids[typ])
		assert.Equal(t, "no-store", res.header.Get("Cache-Control"), "revealed values are never cached")
		for k, v := range fields {
			assert.Equalf(t, v, s.Fields[k], "%s.%s", typ, k)
		}
	}

	// Counts follow.
	vaultRes := app.do(t, http.MethodGet, "/api/v1/vaults/"+e.vault, nil, withBearer(e.token), withWorkspace(e.ws))
	var vault dto.VaultResponse
	decodeData(t, vaultRes.body, &vault)
	require.NotNil(t, vault.SecretCount)
	assert.Equal(t, 5, *vault.SecretCount)
	assert.Equal(t, 5, app.listWorkspaces(t, e.token)[0].SecretCount)
}

// Editing values appends a version (history kept); metadata-only edits and
// identical values don't. Expiry can be set and cleared.
func TestSecrets_UpdateVersioningAndExpiry(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{
		"type": "api_key", "label": "Stripe",
		"fields": map[string]string{"service": "Stripe", "key": "sk_v1"},
	})

	patch := func(body map[string]any) dto.SecretResponse {
		res := e.do(t, http.MethodPatch, "/"+s.ID, body)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
		var out dto.SecretResponse
		decodeData(t, res.body, &out)
		return out
	}

	got := patch(map[string]any{"label": "Stripe prod", "tags": []string{"billing"}, "environmentTag": "production"})
	assert.Equal(t, 1, got.CurrentVersionNumber)
	assert.Equal(t, "Stripe prod", got.Label)
	assert.Equal(t, []string{"billing"}, got.Tags)

	got = patch(map[string]any{"fields": map[string]string{"service": "Stripe", "key": "sk_v1"}})
	assert.Equal(t, 1, got.CurrentVersionNumber, "identical values don't version")

	got = patch(map[string]any{"fields": map[string]string{"service": "Stripe", "key": "sk_v2"}})
	assert.Equal(t, 2, got.CurrentVersionNumber)
	assert.Len(t, e.fieldsEnc(t, s.ID), 2, "the old version is kept")
	revealed, _ := e.reveal(t, s.ID)
	assert.Equal(t, "sk_v2", revealed.Fields["key"])

	expiry := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	got = patch(map[string]any{"expiresAt": expiry.Format(time.RFC3339)})
	require.NotNil(t, got.ExpiresAt)
	assert.Equal(t, expiry.Format(time.RFC3339), *got.ExpiresAt)
	got = patch(map[string]any{"expiresAt": nil})
	assert.Nil(t, got.ExpiresAt, "explicit null clears it")

	for _, body := range []map[string]any{
		{},
		{"expiresAt": "2001-01-01T00:00:00Z"},
		{"fields": map[string]string{"password": "wrong type"}},
		{"tags": []string{"bad tag"}},
	} {
		res := e.do(t, http.MethodPatch, "/"+s.ID, body)
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%v: %s", body, res.body)
	}
}

// Concurrent edits serialize on the secret's row lock: every edit gets its
// own consecutive version number, none fails.
func TestSecrets_ConcurrentEditsGetConsecutiveVersions(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	s := e.create(t, map[string]any{
		"type": "password", "label": "Shared", "fields": map[string]string{"password": "v0"},
	})

	const parallel = 10
	statuses := make(chan int, parallel)
	var wg sync.WaitGroup
	for i := range parallel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{"fields": map[string]string{"password": fmt.Sprintf("v%d", i+1)}})
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, app.server.URL+e.path("/"+s.ID), bytes.NewReader(body))
			if err != nil {
				statuses <- 0
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+e.token)
			req.Header.Set(middleware.HeaderWorkspaceID, e.ws)
			resp, err := app.client.Do(req)
			if err != nil {
				statuses <- 0
				return
			}
			_ = resp.Body.Close()
			statuses <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)
	for code := range statuses {
		assert.Equal(t, http.StatusOK, code)
	}

	var numbers []int
	rows, err := app.pool.Query(t.Context(), `SELECT version_number FROM secret_versions WHERE secret_id = $1 ORDER BY 1`, s.ID)
	require.NoError(t, err)
	for rows.Next() {
		var n int
		require.NoError(t, rows.Scan(&n))
		numbers = append(numbers, n)
	}
	rows.Close()
	want := make([]int, parallel+1)
	for i := range want {
		want[i] = i + 1
	}
	assert.Equal(t, want, numbers)
}

func TestSecrets_TrashRestoreAndFilters(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	a := e.create(t, map[string]any{"type": "api_key", "label": "Stripe", "tags": []string{"billing"}, "environmentTag": "production", "fields": map[string]string{"key": "k"}})
	e.create(t, map[string]any{"type": "password", "label": "Admin", "description": "billing portal", "environmentTag": "staging", "fields": map[string]string{"password": "p"}})

	total := func(query string) int {
		res := e.do(t, http.MethodGet, query, nil)
		require.Equalf(t, http.StatusOK, res.statusCode, "%s: %s", query, res.body)
		var out struct{ Meta struct{ Total int } }
		require.NoError(t, json.Unmarshal(res.body, &out))
		return out.Meta.Total
	}
	assert.Equal(t, 2, total(""))
	assert.Equal(t, 1, total("?type=api_key"))
	assert.Equal(t, 1, total("?environmentTag=staging"))
	assert.Equal(t, 1, total("?environment_tag=production"))
	assert.Equal(t, 1, total("?tags=billing"))
	assert.Equal(t, 2, total("?search=BILLING"), "label, description or tag")

	res := e.do(t, http.MethodDelete, "/"+a.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Equal(t, 1, total(""), "trash hides it")
	assert.Equal(t, 1, total("?status=trashed"))
	res = e.do(t, http.MethodPatch, "/"+a.ID, map[string]any{"label": "x"})
	assert.Equal(t, http.StatusNotFound, res.statusCode, "no edits in the trash")

	res = e.do(t, http.MethodPost, "/"+a.ID+"/restore", nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, 2, total(""))

	res = e.do(t, http.MethodGet, "?status=deleted", nil)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
}

func TestSecrets_Isolation(t *testing.T) {
	app.resetTables(t)
	alice := newSecretEnv(t)
	bob := newSecretEnv(t)
	s := alice.create(t, map[string]any{"type": "password", "label": "Alice's", "fields": map[string]string{"password": "alice-only"}})

	// Bob naming Alice's workspace: 403.
	res := app.do(t, http.MethodGet, alice.path("/"+s.ID+"?reveal=true"), nil, withBearer(bob.token), withWorkspace(alice.ws))
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	assert.NotContains(t, string(res.body), "alice-only")

	// Bob through his own workspace, Alice's vault: 404.
	res = app.do(t, http.MethodGet, alice.path("/"+s.ID+"?reveal=true"), nil, withBearer(bob.token), withWorkspace(bob.ws))
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	// Bob through his own vault, Alice's secret id: 404.
	res = bob.do(t, http.MethodGet, "/"+s.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	res = bob.do(t, http.MethodPatch, "/"+s.ID, map[string]any{"label": "mine"})
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	res = bob.do(t, http.MethodDelete, "/"+s.ID, nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)

	// A deleted vault takes its secrets with it.
	res = app.do(t, http.MethodDelete, "/api/v1/vaults/"+alice.vault, nil, withBearer(alice.token), withWorkspace(alice.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	res = alice.do(t, http.MethodGet, "/"+s.ID+"?reveal=true", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	assert.Equal(t, 0, app.listWorkspaces(t, alice.token)[0].SecretCount, "secrets in a deleted vault don't count")
}

func TestSecrets_Validation(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	for _, body := range []map[string]any{
		{"type": "note", "label": "x", "fields": map[string]string{}},
		{"type": "password", "label": "x"},
		{"type": "password", "label": "x", "fields": map[string]string{"username": "u"}},
		{"type": "password", "label": "x", "fields": map[string]string{"password": "p", "extra": "1"}},
		{"type": "password", "label": "", "fields": map[string]string{"password": "p"}},
		{"type": "password", "label": "x", "environmentTag": "prod", "fields": map[string]string{"password": "p"}},
	} {
		res := e.do(t, http.MethodPost, "", body)
		assert.Equalf(t, http.StatusBadRequest, res.statusCode, "%v: %s", body, res.body)
		requireErrorCode(t, res.body, "validation_error")
	}

	// Bodies are capped at 1 MiB.
	huge := map[string]any{"type": "env_file", "label": "big", "fields": map[string]string{"content": strings.Repeat("a", 2<<20)}}
	res := e.do(t, http.MethodPost, "", huge)
	assert.Equal(t, http.StatusRequestEntityTooLarge, res.statusCode)
	requireErrorCode(t, res.body, "request_too_large")
}
