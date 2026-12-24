//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// atHand is the labels of role's favorites and of what they opened last.
func (e *accessEnv) atHand(t *testing.T, role string) (favorites, recent []string) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/secrets/at-hand", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var got dto.SecretsAtHandResponse
	decodeData(t, res.body, &got)
	for i := range got.Favorites {
		favorites = append(favorites, got.Favorites[i].Label)
	}
	for i := range got.Recent {
		recent = append(recent, got.Recent[i].Label)
	}
	return favorites, recent
}

func TestSecretsAtHand(t *testing.T) {
	e := newAccessEnv(t)
	put := func(role, secret string) int {
		return e.as(t, role, http.MethodPut, "/secrets/"+secret+"/favorite", nil).statusCode
	}
	e.grantMember(t, e.vault)
	assert.Equal(t, http.StatusOK, put("member", e.secret))
	assert.Equal(t, http.StatusOK, put("member", e.secret), "twice is once")
	assert.Equal(t, http.StatusNotFound, put("member", e.lockedSecret), "a vault they can't open")
	other := e.newSecret(t, e.vault, "Another")

	open := func(id string) {
		res := e.as(t, "member", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+id+"?reveal=true", nil)
		require.Equal(t, http.StatusOK, res.statusCode)
	}
	open(other)
	open(e.secret)
	open(e.secret)
	favorites, recent := e.atHand(t, "member")
	assert.Equal(t, []string{"Staging DB"}, favorites)
	assert.Equal(t, []string{"Staging DB", "Another"}, recent)
	favorites, recent = e.atHand(t, "owner")
	assert.Empty(t, favorites, "they are the member's own")
	assert.Empty(t, recent)

	// Neither names a secret they can no longer open, or one in the trash.
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+other, nil).statusCode)
	_, recent = e.atHand(t, "member")
	assert.Equal(t, []string{"Staging DB"}, recent)
	access := "/vaults/" + e.vault + "/access/" + e.people["member"].id
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, access, nil).statusCode)
	favorites, recent = e.atHand(t, "member")
	assert.Empty(t, favorites)
	assert.Empty(t, recent)
	e.grantMember(t, e.vault)
	favorites, _ = e.atHand(t, "member")
	assert.Equal(t, []string{"Staging DB"}, favorites, "kept for when it's back")

	require.Equal(t, http.StatusOK, e.as(t, "member", http.MethodDelete, "/secrets/"+e.secret+"/favorite", nil).statusCode)
	favorites, _ = e.atHand(t, "member")
	assert.Empty(t, favorites)
}

func TestSecretFavorites_LimitAndLeaving(t *testing.T) {
	e := newAccessEnv(t)
	e.grantMember(t, e.vault)
	member := e.people["member"].id
	_, err := app.pool.Exec(t.Context(), `
		WITH made AS (
			INSERT INTO secrets (id, workspace_id, vault_id, type, label, created_by, environment_tag)
			SELECT gen_random_uuid(), $1, $2, 'password', 'S' || n, $3, 'other' FROM generate_series(1, 50) n
			RETURNING id)
		INSERT INTO secret_favorites (workspace_id, user_id, secret_id) SELECT $1, $3, id FROM made`, e.ws, e.vault, member)
	require.NoError(t, err)
	res := e.as(t, "member", http.MethodPut, "/secrets/"+e.secret+"/favorite", nil)
	assert.Equal(t, http.StatusUnprocessableEntity, res.statusCode)

	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+member, nil).statusCode)
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM secret_favorites`).Scan(&n))
	assert.Zero(t, n)
}

func TestSecretOneTimeKey(t *testing.T) {
	e := newAccessEnv(t)
	create := func(key string) response {
		return e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
			"type": "password", "label": "Login " + key, "fields": map[string]string{"password": "p", "oneTimeKey": key},
		})
	}
	assert.Equal(t, http.StatusBadRequest, create("123456").statusCode)
	res := create("jbsw y3dp ehpk 3pxp")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	res = e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+s.ID+"?reveal=true", nil)
	decodeData(t, res.body, &s)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", s.Fields["oneTimeKey"])
}
