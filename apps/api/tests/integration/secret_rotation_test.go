//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

func (e *accessEnv) patchSecret(t *testing.T, id string, body map[string]any) dto.SecretResponse {
	t.Helper()
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+id, body)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s
}

func backdate(t *testing.T, id, by string) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET rotated_at = now() - $2::interval WHERE id = $1`, id, by)
	require.NoError(t, err)
}

// Only a value the secret never had moves the date it's due to change.
func TestSecretRotation_WhatCounts(t *testing.T) {
	e := newAccessEnv(t)
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "env_file", "label": "Env", "rotateEveryDays": 30,
		"fields": map[string]string{"environment": "production", "content": "KEY=first-value\nPORT=8080"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	require.NotNil(t, s.RotationDueAt)
	backdate(t, s.ID, "40 days")
	before := e.patchSecret(t, s.ID, map[string]any{"label": "Env file"}).RotatedAt

	set := func(content string) string {
		return e.patchSecret(t, s.ID, map[string]any{"fields": map[string]string{"environment": "production", "content": content}}).RotatedAt
	}
	assert.Equal(t, before, set("# a comment\nKEY=first-value # and another\nPORT=8080"))
	after := set("KEY=second-value\nPORT=8080")
	assert.NotEqual(t, before, after, "one of its values is new")
	assert.Equal(t, after, set("KEY=first-value\nPORT=8080"), "back to one it had")

	s = e.patchSecret(t, s.ID, map[string]any{"rotateEveryDays": nil})
	assert.Nil(t, s.RotateEveryDays)
	assert.Nil(t, s.RotationDueAt)
	for _, days := range []int{0, 3651} {
		res = e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+s.ID, map[string]any{"rotateEveryDays": days})
		assert.Equal(t, http.StatusBadRequest, res.statusCode)
	}
}

// The daily job tells people once, until the values or the interval change.
func TestSecretRotation_Reminder(t *testing.T) {
	e := newAccessEnv(t)
	e.patchSecret(t, e.secret, map[string]any{"rotateEveryDays": 90})
	reminders := func() (n int) {
		require.NoError(t, app.secretExpiry.ExpireDueSecrets(t.Context()))
		for _, r := range app.expiryWarnMail.Rotations() {
			if r.SecretID.String() == e.secret {
				n++
			}
		}
		return n
	}
	assert.Zero(t, reminders(), "not due yet")
	backdate(t, e.secret, "91 days")
	assert.Equal(t, 2, reminders(), "the owner and the admin")
	assert.Equal(t, 2, reminders(), "once")
	n := app.only(t, e.people["admin"], service.NotifySecretRotationDue)
	assert.Equal(t, e.secret, n.Data.SecretID.String())
	var events int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'secret.rotation_due' AND resource_id = $1`, e.secret).Scan(&events))
	assert.Equal(t, 1, events)

	e.patchSecret(t, e.secret, map[string]any{"fields": map[string]string{"password": "brand-new"}})
	assert.Equal(t, 2, reminders(), "changed")
	backdate(t, e.secret, "91 days")
	assert.Equal(t, 4, reminders(), "due again")
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+e.secret, nil).statusCode)
}

func TestSecretHealth(t *testing.T) {
	e := newAccessEnv(t)
	health := func(role string) (map[string]dto.SecretHealthResponse, dto.SecretHealthMeta) {
		res := e.as(t, role, http.MethodGet, "/secrets/health", nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		assert.NotContains(t, string(res.body), "value-of", "no values")
		var list struct {
			Data []dto.SecretHealthResponse `json:"data"`
			Meta dto.SecretHealthMeta       `json:"meta"`
		}
		require.NoError(t, json.Unmarshal(res.body, &list))
		out := map[string]dto.SecretHealthResponse{}
		for _, s := range list.Data {
			out[s.Label] = s
		}
		return out, list.Meta
	}
	same := map[string]any{"fields": map[string]string{"password": "hG7#pQ2vLm9z-value-of"}}
	e.patchSecret(t, e.secret, same)
	second := e.newSecret(t, e.vault, "Second")
	e.patchSecret(t, second, same)
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret, same)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	weak := e.newSecret(t, e.vault, "Weak")
	e.patchSecret(t, weak, map[string]any{"fields": map[string]string{"password": "Password2026!"}, "rotateEveryDays": 30})
	backdate(t, weak, "400 days")
	backdate(t, second, "400 days")

	got, meta := health("owner")
	assert.Equal(t, 4, meta.Checked)
	assert.Equal(t, 4, meta.Total)
	assert.ElementsMatch(t, []string{e.secret, e.lockedSecret}, got["Second"].ReusedIn)
	assert.True(t, got["Second"].Old)
	assert.False(t, got["Second"].Weak)
	assert.True(t, got["Weak"].Weak)
	assert.True(t, got["Weak"].Overdue)
	assert.False(t, got["Weak"].Old, "it has an interval")
	assert.Empty(t, got["Weak"].ReusedIn)

	assert.Equal(t, 2, got["Second"].ReusedCount)
	var checked int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT (metadata->>'checked')::int FROM audit_logs WHERE action = 'secret.health_checked' AND workspace_id = $1`, e.ws).Scan(&checked))
	assert.Equal(t, 4, checked)

	// A member hears only of the vaults they can open; a viewer of nothing.
	got, meta = health("member")
	assert.Empty(t, got)
	assert.Zero(t, meta.Total)
	e.grantMember(t, e.vault)
	got, _ = health("member")
	assert.Equal(t, []string{e.secret}, got["Second"].ReusedIn, "not the one in a vault they can't open")
	assert.Equal(t, http.StatusForbidden, e.as(t, "viewer", http.MethodGet, "/secrets/health", nil).statusCode)
}

// Past one batch, nothing is missed or read twice, and a value they all share
// names only a few of them.
func TestSecretHealth_Many(t *testing.T) {
	e := newAccessEnv(t)
	const n = 250 // two batches
	ids := make([]string, 0, 100)
	for i := range 100 {
		ids = append(ids, e.newSecret(t, e.vault, "Same"))
		e.patchSecret(t, ids[i], map[string]any{"fields": map[string]string{"password": "hG7#pQ2vLm9z"}})
	}
	e.changed(t, "owner", e.vault, map[string]any{"action": "copy", "secretIds": ids, "toVaultId": e.vault})
	e.changed(t, "owner", e.vault, map[string]any{"action": "copy", "secretIds": ids[:n-200], "toVaultId": e.vault})

	res := e.as(t, "owner", http.MethodGet, "/secrets/health", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var list struct {
		Data []dto.SecretHealthResponse `json:"data"`
		Meta dto.SecretHealthMeta       `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &list))
	assert.Equal(t, n+2, list.Meta.Total)
	assert.Equal(t, n+2, list.Meta.Checked)
	seen := map[string]bool{}
	for _, s := range list.Data {
		assert.False(t, seen[s.ID])
		seen[s.ID] = true
		if s.Label == "Same" {
			assert.Equal(t, n-1, s.ReusedCount)
			assert.Len(t, s.ReusedIn, service.SecretReusedInMax)
			assert.NotContains(t, s.ReusedIn, s.ID)
		}
	}
	assert.GreaterOrEqual(t, len(seen), n)
}
