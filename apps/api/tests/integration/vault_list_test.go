//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

func (e *accessEnv) vaultsAs(t *testing.T, role, query string) []dto.VaultResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults"+query, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var got []dto.VaultResponse
	decodeData(t, res.body, &got)
	return got
}

func vaultIDs(vaults []dto.VaultResponse) []string {
	out := make([]string, len(vaults))
	for i := range vaults {
		out[i] = vaults[i].ID
	}
	return out
}

// The list says who can open a vault, what's expiring and when it last
// changed, to whoever may know (ADR-096).
func TestVaultList_WhatEachHolds(t *testing.T) {
	e := newAccessEnv(t)
	e.grantMember(t, e.vault)
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET expires_at = now() + interval '3 days' WHERE id = $1`, e.secret)
	require.NoError(t, err)

	find := func(role, id string) dto.VaultResponse {
		for _, v := range e.vaultsAs(t, role, "?perPage=100") {
			if v.ID == id {
				return v
			}
		}
		t.Fatalf("%s doesn't see vault %s", role, id)
		return dto.VaultResponse{}
	}
	runs := 0
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM workspace_memberships WHERE workspace_id = $1 AND removed_at IS NULL AND role IN ('owner', 'admin')`, e.ws).Scan(&runs))

	open := find("owner", e.vault)
	require.NotNil(t, open.PeopleCount)
	assert.Equal(t, runs+1, *open.PeopleCount, "whoever runs the workspace, and the member")
	require.NotNil(t, open.ExpiringCount)
	assert.Equal(t, 1, *open.ExpiringCount)
	assert.NotNil(t, open.ChangedAt)

	mine := find("member", e.vault)
	assert.Nil(t, mine.PeopleCount, "who can open a vault is for owners and admins")
	require.NotNil(t, mine.ExpiringCount)
	assert.Equal(t, 1, *mine.ExpiringCount)

	locked := find("member", e.locked)
	assert.Equal(t, "none", locked.Access)
	assert.Nil(t, locked.SecretCount)
	assert.Nil(t, locked.PeopleCount)
	assert.Nil(t, locked.ExpiringCount)
	assert.Nil(t, locked.ChangedAt)
	assert.Nil(t, locked.Pinned)
}

// The order can't give away what a locked vault holds: without access it
// sorts as an empty one does.
func TestVaultList_SortsAndPins(t *testing.T) {
	e := newAccessEnv(t)
	e.grantMember(t, e.vault)
	_, err := app.pool.Exec(t.Context(), `
		UPDATE secrets SET updated_at = now() + interval '1 hour', expires_at = now() + interval '1 day' WHERE vault_id = $1`, e.locked)
	require.NoError(t, err)

	for _, sort := range []string{"changed", "expiring"} {
		assert.Equalf(t, e.locked, e.vaultsAs(t, "owner", "?sort="+sort)[0].ID, "%s, for the owner", sort)
	}
	assert.Equal(t, e.vault, e.vaultsAs(t, "member", "?sort=changed")[0].ID, "changed last, of those they can open")
	byName := vaultIDs(e.vaultsAs(t, "member", "?sort=name"))
	assert.Equal(t, byName, vaultIDs(e.vaultsAs(t, "member", "?sort=expiring")), "nothing they can open is expiring")
	assert.Equal(t, http.StatusBadRequest, e.as(t, "member", http.MethodGet, "/vaults?sort=size", nil).statusCode)

	last := byName[len(byName)-1]
	pin := func(role, method, id string) int {
		return e.as(t, role, method, "/vaults/"+id+"/pin", nil).statusCode
	}
	require.Equal(t, http.StatusOK, pin("owner", http.MethodPut, last))
	require.Equal(t, http.StatusOK, pin("owner", http.MethodPut, last), "twice is once")
	pinned := e.vaultsAs(t, "owner", "?sort=name")
	assert.Equal(t, last, pinned[0].ID)
	assert.True(t, *pinned[0].Pinned)
	assert.Equal(t, byName, vaultIDs(e.vaultsAs(t, "owner", "")), "by name alone unless a sort is asked for")
	assert.Equal(t, byName, vaultIDs(e.vaultsAs(t, "member", "?sort=name")), "pins are each person's own")
	require.Equal(t, http.StatusOK, pin("owner", http.MethodDelete, last))
	assert.Equal(t, byName, vaultIDs(e.vaultsAs(t, "owner", "?sort=name")))

	assert.Equal(t, http.StatusNotFound, pin("member", http.MethodPut, e.locked), "a vault they can't open")
	require.Equal(t, http.StatusOK, pin("member", http.MethodPut, e.vault))

	// Leaving the workspace deletes them.
	member := e.people["member"].id
	require.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+member, nil).statusCode)
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT count(*) FROM vault_pins WHERE user_id = $1`, member).Scan(&n))
	assert.Zero(t, n)
}

func TestVaultPins_Limit(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"].id
	_, err := app.pool.Exec(t.Context(), `
		WITH made AS (
			INSERT INTO vaults (workspace_id, name, description, color, created_by)
			SELECT $1, 'Pinned ' || n, '', '#6366f1', $2 FROM generate_series(1, 50) n RETURNING id)
		INSERT INTO vault_pins (workspace_id, user_id, vault_id) SELECT $1, $2, id FROM made`, e.ws, owner)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnprocessableEntity, e.as(t, "owner", http.MethodPut, "/vaults/"+e.vault+"/pin", nil).statusCode)
}
