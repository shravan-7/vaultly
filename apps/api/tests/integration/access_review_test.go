//go:build integration

package integration

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// Access review (Slice 3.4).

func (e *accessEnv) overview(t *testing.T, role, query string) (out dto.VaultAccessOverviewResponse, total int) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vault-access"+query, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &out)
	var meta struct {
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &meta))
	return out, meta.Meta.Total
}

// accessReviewEnv: the member holds Production for a day (by approval) and
// Staging permanently; the viewer holds Staging until next week.
func newAccessReviewEnv(t *testing.T) accessEnv {
	t.Helper()
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	r := e.requestAccess(t, "member", "")
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, nil)
	app.grantVault(t, owner, e.ws, e.vault, e.people["viewer"].id, ptrTime(time.Now().Add(30*24*time.Hour)))
	return e
}

// Owners and admins see every live grant, with the full-access roles, and
// filter by vault, person and upcoming expiry.
func TestAccessReview_OverviewFilters(t *testing.T) {
	e := newAccessReviewEnv(t)
	member, viewer := e.people["member"], e.people["viewer"]

	all, total := e.overview(t, "admin", "")
	assert.Equal(t, 3, total)
	require.Len(t, all.Grants, 3)
	assert.Len(t, all.FullAccess, 2, "the owner and the admin")
	assert.Equal(t, "Production", all.Grants[0].VaultName, "by vault name")
	require.NotNil(t, all.Grants[0].AccessRequestID, "the approval is linked")
	assert.Nil(t, all.Grants[1].AccessRequestID, "a direct grant has none")

	byVault, _ := e.overview(t, "owner", "?vaultId="+e.vault)
	assert.Len(t, byVault.Grants, 2)
	byPerson, _ := e.overview(t, "owner", "?userId="+member.id)
	assert.Len(t, byPerson.Grants, 2)
	expiring, _ := e.overview(t, "owner", "?expiring=7d")
	require.Len(t, expiring.Grants, 1)
	assert.Equal(t, member.id, expiring.Grants[0].UserID)
	both, _ := e.overview(t, "owner", "?vaultId="+e.vault+"&userId="+viewer.id)
	require.Len(t, both.Grants, 1)
	assert.NotNil(t, both.Grants[0].ExpiresAt)

	paged, total := e.overview(t, "owner", "?perPage=1&page=2")
	assert.Equal(t, 3, total)
	assert.Len(t, paged.Grants, 1)

	// A grant that ran out, or a revoked one, isn't listed.
	expireNow(t, member.id, e.locked)
	_, total = e.overview(t, "owner", "")
	assert.Equal(t, 2, total)

	for _, q := range []string{"?vaultId=nope", "?expiring=7", "?expiring=0d", "?expiring=400d"} {
		res := e.as(t, "owner", http.MethodGet, "/vault-access"+q, nil)
		assert.Equal(t, http.StatusBadRequest, res.statusCode, q)
	}
}

// Members and viewers can't see the overview or export, only their own.
func TestAccessReview_RoleRestrictions(t *testing.T) {
	e := newAccessReviewEnv(t)
	for _, role := range []string{"member", "viewer"} {
		for _, path := range []string{"/vault-access", "/vault-access/export"} {
			res := e.as(t, role, http.MethodGet, path, nil)
			assert.Equal(t, http.StatusForbidden, res.statusCode, role+" "+path)
		}
	}

	res := e.as(t, "member", http.MethodGet, "/vault-access/mine", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var mine dto.MyAccessResponse
	decodeData(t, res.body, &mine)
	assert.False(t, mine.FullAccess)
	require.Len(t, mine.Grants, 2)
	for _, g := range mine.Grants {
		assert.Equal(t, e.people["member"].id, g.UserID, "only their own")
	}

	res = e.as(t, "admin", http.MethodGet, "/vault-access/mine", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &mine)
	assert.True(t, mine.FullAccess)
	assert.Empty(t, mine.Grants)
}

// The export is CSV of the filtered grants, defused against formulas, and
// audited.
func TestAccessReview_Export(t *testing.T) {
	e := newAccessReviewEnv(t)
	res := e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault, map[string]any{"name": "=HYPERLINK(1)"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	res = e.as(t, "admin", http.MethodGet, "/vault-access/export?vaultId="+e.vault, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Contains(t, res.header.Get("Content-Type"), "text/csv")
	assert.Contains(t, res.header.Get("Content-Disposition"), "vault-access-")
	rows, err := csv.NewReader(strings.NewReader(string(res.body))).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 3, "a header and two grants")
	assert.Equal(t, "vault", rows[0][0])
	assert.Equal(t, "'=HYPERLINK(1)", rows[1][0], "formulas are defused")

	var rowsMeta, vaultMeta string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'rows', metadata->>'vaultId' FROM audit_logs WHERE action = $1`,
		service.AuditVaultAccessExported).Scan(&rowsMeta, &vaultMeta))
	assert.Equal(t, "2", rowsMeta)
	assert.Equal(t, e.vault, vaultMeta)
}

// The audit log filters the access events by type, by vault and by person.
func TestAccessReview_AuditFilters(t *testing.T) {
	e := newAccessReviewEnv(t)
	member := e.people["member"]
	list := func(query string) []dto.AuditLogResponse {
		t.Helper()
		res := e.as(t, "owner", http.MethodGet, "/audit-logs"+query, nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		var out []dto.AuditLogResponse
		decodeData(t, res.body, &out)
		return out
	}
	actions := func(entries []dto.AuditLogResponse) map[string]int {
		out := map[string]int{}
		for _, e := range entries {
			out[e.Action]++
		}
		return out
	}

	assert.Equal(t, map[string]int{"vault.access_granted": 3}, actions(list("?resourceType=vault_access")))
	assert.Equal(t, map[string]int{"access.requested": 1, "access.approved": 1},
		actions(list("?resourceType=access_request")))
	byPerson := actions(list("?subjectId=" + member.id))
	assert.Equal(t, 2, byPerson["vault.access_granted"])
	assert.Equal(t, 1, byPerson["access.approved"])
	byVault := actions(list("?vaultId=" + e.locked))
	assert.Equal(t, 1, byVault["vault.access_granted"])
	assert.Equal(t, 1, byVault["access.requested"])
	assert.Equal(t, 1, byVault["vault.created"])
	assert.Zero(t, actions(list("?vaultId=" + e.vault))["access.requested"])
}

// Several people get several vaults in one go. Who can open one already keeps
// what they have, and a wrong id grants nothing at all.
func TestAccessReview_GrantMany(t *testing.T) {
	e := newAccessReviewEnv(t)
	member, viewer, admin := e.people["member"].id, e.people["viewer"].id, e.people["admin"].id
	grant := func(role string, body map[string]any) response {
		return e.as(t, role, http.MethodPost, "/vault-access", body)
	}
	both := []string{e.vault, e.locked}

	for _, bad := range []struct {
		body map[string]any
		code int
	}{
		{map[string]any{"userIds": []string{viewer}, "vaultIds": []string{e.locked, uuid.NewString()}}, http.StatusNotFound},
		{map[string]any{"userIds": []string{viewer, uuid.NewString()}, "vaultIds": both}, http.StatusNotFound},
		{map[string]any{"userIds": []string{}, "vaultIds": both}, http.StatusBadRequest},
		{map[string]any{"userIds": []string{"nope"}, "vaultIds": both}, http.StatusBadRequest},
		{map[string]any{"userIds": []string{viewer}, "vaultIds": both, "expiresAt": "2020-01-01T00:00:00Z"}, http.StatusBadRequest},
	} {
		res := grant("owner", bad.body)
		assert.Equal(t, bad.code, res.statusCode, string(res.body))
	}
	_, total := e.overview(t, "owner", "")
	require.Equal(t, 3, total, "none of those granted anything")
	assert.Equal(t, http.StatusForbidden, grant("member", map[string]any{"userIds": []string{viewer}, "vaultIds": both}).statusCode)

	res := grant("admin", map[string]any{"userIds": []string{viewer, member, admin, viewer}, "vaultIds": both})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var done dto.GrantManyResponse
	decodeData(t, res.body, &done)
	assert.Equal(t, dto.GrantManyResponse{Granted: 1, Already: 5}, done, "only the viewer was missing one")

	byPerson, total := e.overview(t, "owner", "?sort=person")
	assert.Equal(t, 4, total)
	people := make([]string, 0, total)
	for _, g := range byPerson.Grants {
		people = append(people, g.UserID)
	}
	assert.Equal(t, people[0], people[1])
	assert.Equal(t, people[2], people[3])
	assert.NotEqual(t, people[0], people[2])
	assert.Equal(t, http.StatusBadRequest, e.as(t, "owner", http.MethodGet, "/vault-access?sort=x", nil).statusCode)
}

// The people who decide can look back at what was decided.
func TestAccessRequests_Decided(t *testing.T) {
	e := newAccessReviewEnv(t)
	waiting := e.requestAccess(t, "viewer", "")
	list := func(role string) (out []dto.AccessRequestResponse) {
		res := e.as(t, role, http.MethodGet, "/access-requests?decided=true", nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		decodeData(t, res.body, &out)
		return out
	}
	require.Len(t, list("owner"), 1, "the one still waiting isn't decided")
	assert.Empty(t, list("viewer"), "nobody else's")

	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+waiting.ID+"/reject", map[string]any{"reason": "Ask in January"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decided := list("owner")
	require.Len(t, decided, 2)
	assert.Equal(t, waiting.ID, decided[0].ID, "the last decision first")
	assert.Equal(t, "Ask in January", decided[0].RejectionReason)
}
