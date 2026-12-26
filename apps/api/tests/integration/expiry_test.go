//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/jobs"
)

func (e secretEnv) status(t *testing.T, id string) string {
	t.Helper()
	res := e.do(t, http.MethodGet, "/"+id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s.Status
}

func storedStatus(t *testing.T, id string) string {
	t.Helper()
	var status string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT status FROM secrets WHERE id = $1`, id).Scan(&status))
	return status
}

// Slice 1.6: a secret past its expiry reads as expired at once, the daily job
// (on a real asynq worker) persists it, and expired secrets stay readable.
func TestExpiry_EffectiveStatusAndDailyJob(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	due := e.create(t, map[string]any{"type": "api_key", "label": "Due", "expiresAt": soon, "fields": map[string]string{"key": "k-due"}})
	later := e.create(t, map[string]any{"type": "api_key", "label": "Later", "expiresAt": soon, "fields": map[string]string{"key": "k"}})
	never := e.create(t, map[string]any{"type": "api_key", "label": "Never", "fields": map[string]string{"key": "k"}})

	// Time passes for one of them.
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET expires_at = now() - interval '1 minute' WHERE id = $1`, due.ID)
	require.NoError(t, err)

	assert.Equal(t, "expired", e.status(t, due.ID), "past its expiry it reads as expired before the job runs")
	assert.Equal(t, "active", storedStatus(t, due.ID))
	assert.Equal(t, "active", e.status(t, later.ID))

	total := func(query string) int {
		res := e.do(t, http.MethodGet, query, nil)
		require.Equal(t, http.StatusOK, res.statusCode)
		var out struct{ Meta struct{ Total int } }
		require.NoError(t, json.Unmarshal(res.body, &out))
		return out.Meta.Total
	}
	assert.Equal(t, 1, total("?status=expired"), "the status filter uses the effective status")
	assert.Equal(t, 2, total("?status=active"))
	assert.Equal(t, 3, total(""), "expired secrets are still listed")

	// The daily job persists it.
	client := startWorker(t)
	_, err = client.EnqueueContext(t.Context(), jobs.NewExpireSecretsTask())
	require.NoError(t, err)
	require.Eventually(t, func() bool { return storedStatus(t, due.ID) == "expired" }, 10*time.Second, 100*time.Millisecond)
	assert.Equal(t, "active", storedStatus(t, later.ID))
	assert.Equal(t, "active", storedStatus(t, never.ID))

	// ...and records it as a system event, in the same transaction.
	var (
		actorID    *string
		actorEmail string
		label      string
	)
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT actor_id::text, actor_email, resource_label FROM audit_logs WHERE action = 'secret.expired' AND resource_id = $1`,
		due.ID).Scan(&actorID, &actorEmail, &label))
	assert.Nil(t, actorID)
	assert.Equal(t, "system", actorEmail)
	assert.Equal(t, "Due", label)

	// Expired secrets remain readable.
	revealed, _ := e.reveal(t, due.ID)
	assert.Equal(t, "k-due", revealed.Fields["key"])

	// A new expiry date re-opens it.
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	res := e.do(t, http.MethodPatch, "/"+due.ID, map[string]any{"expiresAt": future})
	require.Equal(t, http.StatusOK, res.statusCode)
	assert.Equal(t, "active", e.status(t, due.ID))
}

func TestTags_WorkspaceAutocomplete(t *testing.T) {
	app.resetTables(t)
	e := newSecretEnv(t)
	e.create(t, map[string]any{"type": "password", "label": "A", "tags": []string{"billing", "prod"}, "fields": map[string]string{"password": "p"}})
	e.create(t, map[string]any{"type": "password", "label": "B", "tags": []string{"billing"}, "fields": map[string]string{"password": "p"}})
	trashed := e.create(t, map[string]any{"type": "password", "label": "C", "tags": []string{"gone"}, "fields": map[string]string{"password": "p"}})
	res := e.do(t, http.MethodDelete, "/"+trashed.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode)

	res = app.do(t, http.MethodGet, "/api/v1/tags", nil, withBearer(e.token), withWorkspace(e.ws))
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var tags []dto.TagResponse
	decodeData(t, res.body, &tags)
	assert.Equal(t, []dto.TagResponse{{Tag: "billing", SecretCount: 2}, {Tag: "prod", SecretCount: 1}}, tags,
		"most used first; trashed secrets' tags don't count")

	other := newSecretEnv(t)
	res = app.do(t, http.MethodGet, "/api/v1/tags", nil, withBearer(other.token), withWorkspace(other.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &tags)
	assert.Empty(t, tags, "tags are per workspace")
}

// More than one transaction's worth expire in one run, each with its record.
func TestExpiry_ManyAtOnce(t *testing.T) {
	e := newPermEnv(t)
	var env strings.Builder
	for i := range 600 {
		fmt.Fprintf(&env, "KEY_%d=value\n", i)
	}
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/imports", map[string]any{
		"format": "env", "envMode": "variables", "content": env.String(),
	})
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET expires_at = now() - interval '1 minute' WHERE label LIKE 'KEY_%'`)
	require.NoError(t, err)

	require.NoError(t, app.secretExpiry.ExpireDueSecrets(t.Context()))

	var expired, events, secrets int
	require.NoError(t, app.pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM secrets WHERE status = 'expired'),
		       count(*), count(DISTINCT resource_id) FROM audit_logs WHERE action = 'secret.expired'`).Scan(&expired, &events, &secrets))
	assert.Equal(t, []int{600, 600, 600}, []int{expired, events, secrets})
}
