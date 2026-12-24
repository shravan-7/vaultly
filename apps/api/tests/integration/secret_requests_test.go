//go:build integration

package integration

import (
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e *accessEnv) ask(t *testing.T, role string) dto.CreatedSecretRequestResponse {
	t.Helper()
	res := e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secret-requests", map[string]any{
		"type": "api_key", "label": "Stripe key", "message": "The live one", "ttl": "24h",
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var made dto.CreatedSecretRequestResponse
	decodeData(t, res.body, &made)
	return made
}

func sendSecret(t *testing.T, token string, fields map[string]string) int {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/secret-request", map[string]any{"fields": fields}, withShareToken(token)).statusCode
}

func inspectRequest(t *testing.T, token string) response {
	t.Helper()
	return app.do(t, http.MethodGet, "/api/v1/secret-request", nil, withShareToken(token))
}

func TestSecretRequest_AskAndReceive(t *testing.T) {
	e := newAccessEnv(t)
	e.grantMember(t, e.vault)
	made := e.ask(t, "member")
	assert.Equal(t, "/send#"+made.Token, made.Path)

	res := inspectRequest(t, made.Token)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
	assert.NotContains(t, string(res.body), e.people["member"].email, "who asks is named, their address isn't")
	var public dto.PublicSecretRequestResponse
	decodeData(t, res.body, &public)
	assert.Equal(t, "Stripe key", public.Label)
	assert.Equal(t, "The live one", public.Message)

	assert.Equal(t, http.StatusBadRequest, sendSecret(t, made.Token, map[string]string{"service": "Stripe"}), "no key")
	assert.Equal(t, http.StatusBadRequest, sendSecret(t, made.Token, map[string]string{"key": "k", "other": "x"}))

	// Two at once: one gets in.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = sendSecret(t, made.Token, map[string]string{"key": "sk_live_1"}) })
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusGone}, codes)
	assert.Equal(t, http.StatusGone, inspectRequest(t, made.Token).statusCode)

	var id, by string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT id::text, created_by::text FROM secrets WHERE label = 'Stripe key'`).Scan(&id, &by))
	assert.Equal(t, e.people["member"].id, by)
	res = e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+id+"?reveal=true", nil)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	assert.Equal(t, "sk_live_1", s.Fields["key"])

	var recorded, told int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs
		WHERE action IN ('secret.created', 'secret_request.answered') AND actor_id IS NULL AND actor_email = 'someone with the link'`).Scan(&recorded))
	assert.Equal(t, 2, recorded)
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM notifications WHERE kind = 'secret_received' AND user_id = $1`, e.people["member"].id).Scan(&told))
	assert.Equal(t, 1, told)
	assert.Len(t, app.receivedMail.To(e.people["member"].email), 1)
}

func TestSecretRequest_WhoMayAskSeeAndWithdraw(t *testing.T) {
	e := newAccessEnv(t)
	body := map[string]any{"type": "password", "label": "x", "ttl": "1h"}
	assert.Equal(t, http.StatusForbidden, e.as(t, "viewer", http.MethodPost, "/vaults/"+e.vault+"/secret-requests", body).statusCode)
	assert.Equal(t, http.StatusForbidden, e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secret-requests", body).statusCode)

	e.grantMember(t, e.vault)
	owners, members := e.ask(t, "owner"), e.ask(t, "member")
	list := func(role string) (ids []string) {
		res := e.as(t, role, http.MethodGet, "/secret-requests", nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		var got []dto.SecretRequestResponse
		decodeData(t, res.body, &got)
		for i := range got {
			ids = append(ids, got[i].ID)
		}
		return ids
	}
	assert.Equal(t, []string{members.ID, owners.ID}, list("owner"))
	assert.Equal(t, []string{members.ID}, list("member"))

	withdraw := func(role, id string) int {
		return e.as(t, role, http.MethodDelete, "/secret-requests/"+id, nil).statusCode
	}
	assert.Equal(t, http.StatusNotFound, withdraw("member", owners.ID))
	assert.Equal(t, http.StatusOK, withdraw("owner", owners.ID))
	assert.Equal(t, http.StatusNotFound, withdraw("owner", owners.ID), "once")
	assert.Equal(t, http.StatusGone, inspectRequest(t, owners.Token).statusCode)
	assert.Equal(t, http.StatusGone, sendSecret(t, owners.Token, map[string]string{"key": "k"}))
	assert.Equal(t, http.StatusNotFound, inspectRequest(t, "nonsense").statusCode)

	// Whoever asked can't add secrets to the vault any more: nor can their link.
	require.Equal(t, http.StatusOK, inspectRequest(t, members.Token).statusCode)
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil).statusCode)
	assert.Equal(t, http.StatusGone, inspectRequest(t, members.Token).statusCode)
	assert.Equal(t, http.StatusGone, sendSecret(t, members.Token, map[string]string{"key": "k"}))
}
