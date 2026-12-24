//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// The dashboard (Slice 7.5).

func (e *accessEnv) dashboard(t *testing.T, role string) dto.DashboardResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/dashboard", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.DashboardResponse
	decodeData(t, res.body, &out)
	return out
}

// pageTotal is a listing's meta.total, as the page it comes from shows it.
func (e *accessEnv) pageTotal(t *testing.T, role, path string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var meta struct {
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(res.body, &meta))
	return meta.Meta.Total
}

// visibleSecrets sums the vault list's secret counts, as the vaults page
// shows them.
func (e *accessEnv) visibleSecrets(t *testing.T, role string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults?perPage=100", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var vaults []dto.VaultResponse
	decodeData(t, res.body, &vaults)
	n := 0
	for i := range vaults {
		if vaults[i].SecretCount != nil {
			n += *vaults[i].SecretCount
		}
	}
	return n
}

func (e *accessEnv) expiringListed(t *testing.T, role string) int {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/secrets/expiring?limit=50", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out []dto.ExpiringSecretResponse
	decodeData(t, res.body, &out)
	return len(out)
}

// newDashboardEnv: the member and the viewer hold Staging, not Production.
// Both secrets expire this week; a trashed one doesn't count. The owner
// shared from Production and the member from Staging. The member and the
// viewer each asked for Production.
func newDashboardEnv(t *testing.T) accessEnv {
	t.Helper()
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, nil)
	app.grantVault(t, owner, e.ws, e.vault, e.people["viewer"].id, nil)
	inDays(t, e.secret, 3)
	inDays(t, e.lockedSecret, 2)

	trashed := e.secretFor(t)
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/secrets/"+trashed, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	e.shareLocked(t, "owner")
	res = e.as(t, "member", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	e.requestAccess(t, "member", "")
	e.requestAccess(t, "viewer", "")
	return e
}

// Each role's counts: what they can see, and whose requests are counted.
func TestDashboard_CountsPerRole(t *testing.T) {
	e := newDashboardEnv(t)
	two, one := 2, 1
	want := map[string]dto.DashboardResponse{
		"owner":  {Vaults: 2, Secrets: 2, ExpiringSoon: 2, PendingRequests: 2, RequestsScope: "queue", ActiveShareLinks: &two},
		"admin":  {Vaults: 2, Secrets: 2, ExpiringSoon: 2, PendingRequests: 2, RequestsScope: "queue", ActiveShareLinks: &two},
		"member": {Vaults: 2, Secrets: 1, ExpiringSoon: 1, PendingRequests: 1, RequestsScope: "mine", ActiveShareLinks: &one},
		"viewer": {Vaults: 2, Secrets: 1, ExpiringSoon: 1, PendingRequests: 1, RequestsScope: "mine", ActiveShareLinks: nil},
	}
	for role, w := range want {
		assert.Equal(t, w, e.dashboard(t, role), role)
	}
}

// Every count is the number the page it links to shows.
func TestDashboard_MatchesThePages(t *testing.T) {
	e := newDashboardEnv(t)
	for _, role := range []string{"owner", "admin", "member", "viewer"} {
		d := e.dashboard(t, role)
		assert.Equal(t, e.pageTotal(t, role, "/vaults"), d.Vaults, role+" vaults")
		assert.Equal(t, e.visibleSecrets(t, role), d.Secrets, role+" secrets")
		assert.Equal(t, e.expiringListed(t, role), d.ExpiringSoon, role+" expiring")
		assert.Equal(t, e.pageTotal(t, role, "/access-requests?status=pending"), d.PendingRequests, role+" requests")
		if d.ActiveShareLinks != nil {
			assert.Equal(t, e.pageTotal(t, role, "/share-links?status=active"), *d.ActiveShareLinks, role+" links")
		}
	}
	// The viewer has no share-links page to match.
	res := e.as(t, "viewer", http.MethodGet, "/share-links", nil)
	assert.Equal(t, http.StatusForbidden, res.statusCode)
}

// Losing a grant takes its vault's secrets, expiring secrets and the
// person's links into it off their dashboard; a decided request leaves the
// queue.
func TestDashboard_FollowsChanges(t *testing.T) {
	e := newDashboardEnv(t)
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	none := 0
	d := e.dashboard(t, "member")
	assert.Equal(t, 0, d.Secrets)
	assert.Equal(t, 0, d.ExpiringSoon)
	assert.Equal(t, &none, d.ActiveShareLinks, "the link into the vault they lost")
	assert.Equal(t, 2, d.Vaults, "every vault is still listed, locked")

	pending := e.listRequests(t, "admin", "?status=pending")
	require.NotEmpty(t, pending)
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+pending[0].ID+"/reject", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 1, e.dashboard(t, "admin").PendingRequests)
}

// Someone outside the workspace gets nothing.
func TestDashboard_OutsiderRefused(t *testing.T) {
	e := newAccessEnv(t)
	stranger := app.newPerson(t)
	res := app.do(t, http.MethodGet, "/api/v1/dashboard", nil, withBearer(stranger.token), withWorkspace(e.ws))
	assert.NotEqual(t, http.StatusOK, res.statusCode)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, res.statusCode)
}

func (e *accessEnv) attention(t *testing.T, role string) dto.DashboardAttentionResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/dashboard/attention", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.DashboardAttentionResponse
	decodeData(t, res.body, &out)
	return out
}

func dueLabels(a *dto.DashboardAttentionResponse) []string {
	out := make([]string, len(a.Due))
	for i := range a.Due {
		out[i] = a.Due[i].Label
	}
	return out
}

// What needs doing: only in the vaults someone can open, the nearest to today
// first, and their own first for those who don't run the workspace.
func TestDashboardAttention_Due(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, nil)
	assert.Empty(t, e.attention(t, "owner").Due)

	add := func(role, label string, extra map[string]any) string {
		body := map[string]any{"type": "password", "label": label, "fields": map[string]string{"password": "a-long-enough-one"}}
		for k, v := range extra {
			body[k] = v
		}
		res := e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secrets", body)
		require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
		var s dto.SecretResponse
		decodeData(t, res.body, &s)
		return s.ID
	}
	overdue := add("owner", "Overdue", map[string]any{"rotateEveryDays": 30})
	_, err := app.pool.Exec(t.Context(), `UPDATE secrets SET rotated_at = now() - interval '31 days' WHERE id = $1`, overdue)
	require.NoError(t, err)
	inDays(t, add("owner", "Soon", nil), 3)
	inDays(t, add("member", "Theirs", nil), 5)
	inDays(t, add("owner", "Later", nil), 20)
	add("owner", "On time", map[string]any{"rotateEveryDays": 30})
	inDays(t, e.lockedSecret, 2)
	res := e.as(t, "owner", http.MethodPost, "/vaults/"+e.vault+"/secrets", map[string]any{
		"type": "secure_note", "label": "Note", "fields": map[string]string{"content": "not a credential"},
	})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))

	all := e.attention(t, "owner")
	assert.Equal(t, []string{"Overdue", "Prod DB", "Soon", "Theirs"}, dueLabels(&all))
	assert.Equal(t, 4, all.DueTotal)
	assert.NotNil(t, all.Due[0].RotationDueAt)
	assert.Nil(t, all.Due[0].ExpiresAt)
	// The two the workspace starts with, and five of the six added.
	assert.Equal(t, dto.SecretUpkeep{Reminded: 2, Overdue: 1, Credentials: 7, Planned: 6}, all.Upkeep)

	theirs := e.attention(t, "member")
	assert.Equal(t, []string{"Theirs", "Overdue", "Soon"}, dueLabels(&theirs), "not the vault they can't open")
	assert.True(t, theirs.Due[0].Mine)
	assert.False(t, theirs.Due[1].Mine)
	assert.Nil(t, theirs.Departures, "the audit log isn't theirs to read")

	viewer := e.attention(t, "viewer")
	assert.Empty(t, viewer.Due)
	assert.Equal(t, dto.SecretUpkeep{}, viewer.Upkeep)
}

// Someone who left is listed while a value they had is in use, and not if
// they come back.
func TestDashboardAttention_DeparturesAndHealth(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	app.grantVault(t, e.people["owner"].token, e.ws, e.vault, member.id, nil)
	path := "/vaults/" + e.vault + "/secrets/" + e.secret
	res := e.as(t, "member", http.MethodGet, path+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Empty(t, e.attention(t, "admin").Departures, "they're still here")

	for _, role := range []string{"member", "viewer"} { // the viewer knew nothing
		res = e.as(t, "owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+e.people[role].id, nil)
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	}
	left := e.attention(t, "admin").Departures
	require.Len(t, left, 1)
	assert.Equal(t, member.id, left[0].UserID)
	assert.Equal(t, 1, left[0].ToChange)

	e.patchSecret(t, e.secret, map[string]any{"fields": map[string]string{"password": "a-new-value"}})
	assert.Equal(t, []dto.DepartureResponse{}, e.attention(t, "admin").Departures, "nothing left to change")

	assert.Nil(t, e.attention(t, "admin").HealthCheckedAt)
	res = e.as(t, "admin", http.MethodGet, "/secrets/health", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.NotNil(t, e.attention(t, "admin").HealthCheckedAt)
	assert.Nil(t, e.attention(t, "owner").HealthCheckedAt, "each person's own check")
}

func (e *accessEnv) activity(t *testing.T, role, query string) dto.DashboardActivityResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/dashboard/activity"+query, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.DashboardActivityResponse
	decodeData(t, res.body, &out)
	return out
}

// Days are the reader's own, and each entry is counted on one of them.
func TestDashboardActivity(t *testing.T) {
	e := newAccessEnv(t)
	before := e.activity(t, "owner", "?days=7")
	require.Len(t, before.Days, 7)
	require.Len(t, e.activity(t, "admin", "").Days, 30)
	assert.Equal(t, time.Now().UTC().Format(time.DateOnly), before.Days[6].Date)

	log := func(action string, at time.Time) {
		_, err := app.pool.Exec(t.Context(),
			`INSERT INTO audit_logs (workspace_id, action, resource_type, created_at) VALUES ($1, $2, 'secret', $3)`, e.ws, action, at)
		require.NoError(t, err)
	}
	// Half past eleven at night in New York three days ago: a day later in UTC.
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	y, m, d := time.Now().In(ny).Date()
	night := time.Date(y, m, d-3, 23, 30, 0, 0, ny)
	for _, action := range []string{"secret.viewed", "secret.version_viewed", "secret.copied", "secret.updated", "secret.version_restored", "share_link.created", "secret.expired"} {
		log(action, night)
	}
	for _, revealed := range []bool{true, false} {
		_, err := app.pool.Exec(t.Context(),
			`INSERT INTO audit_logs (workspace_id, action, resource_type, metadata, created_at)
			 VALUES ($1, 'secret.versions_compared', 'secret', jsonb_build_object('revealed', $2::bool), $3)`, e.ws, revealed, night)
		require.NoError(t, err)
	}
	log("secret.viewed", time.Date(y, m, d-7, 23, 30, 0, 0, ny))
	log("secret.viewed", time.Date(y, m, d-20, 12, 0, 0, 0, ny))

	got := e.activity(t, "owner", "?days=7&timeZone=America/New_York")
	day := got.Days[3]
	assert.Equal(t, night.Format(time.DateOnly), day.Date)
	assert.Equal(t, dto.ActivityCount{Opened: 4, Changed: 2, Shared: 1}, day.ActivityCount,
		"a copy and a comparison that showed values, and not the one that didn't")
	assert.Equal(t, dto.ActivityCount{Opened: 1}, got.Previous, "the week before, and nothing older")

	utc := e.activity(t, "owner", "?days=7")
	for _, day := range utc.Days {
		if day.Date == night.UTC().Format(time.DateOnly) {
			assert.Equal(t, 4, day.Opened)
		}
	}

	for _, bad := range []string{"?days=8", "?timeZone=Mars/Olympus", "?timeZone=Local", "?timeZone=../../etc/passwd"} {
		res := e.as(t, "owner", http.MethodGet, "/dashboard/activity"+bad, nil)
		assert.Equal(t, http.StatusBadRequest, res.statusCode, bad)
	}
	for _, role := range []string{"member", "viewer"} {
		res := e.as(t, role, http.MethodGet, "/dashboard/activity", nil)
		assert.Equal(t, http.StatusForbidden, res.statusCode, role)
	}
}

func (e *accessEnv) upcoming(t *testing.T, role string) (events []string, out dto.DashboardUpcomingResponse) {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/dashboard/upcoming", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &out)
	for i := range out.Events {
		ev := &out.Events[i]
		events = append(events, ev.Kind+" "+ev.Label)
	}
	return events, out
}

func TestDashboardUpcoming(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	in := func(days int) *time.Time {
		at := time.Now().Add(time.Duration(days) * 24 * time.Hour)
		return &at
	}
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, in(10))
	app.grantVault(t, owner, e.ws, e.vault, e.people["viewer"].id, in(40))
	inDays(t, e.secret, 3)
	inDays(t, e.lockedSecret, 5)
	due := e.secretFor(t)
	_, err := app.pool.Exec(t.Context(),
		`UPDATE secrets SET rotate_every_days = 30, rotated_at = now() - interval '10 days', expires_at = now() - interval '1 day', label = 'To change' WHERE id = $1`, due)
	require.NoError(t, err)

	all, res := e.upcoming(t, "admin")
	require.Len(t, all, 4)
	assert.Equal(t, "change To change", all[3], "past its expiry, it isn't expiring any more")
	assert.Equal(t, "access_ends", res.Events[2].Kind)
	assert.Equal(t, e.people["member"].id, res.Events[2].SubjectID)
	assert.Equal(t, dto.UpcomingTotals{Expires: 2, Change: 1, AccessEnds: 1}, res.Totals)

	theirs, res := e.upcoming(t, "member")
	assert.Len(t, theirs, 3, "not the vault they can't open")
	assert.Equal(t, 1, res.Totals.AccessEnds)

	_, res = e.upcoming(t, "viewer")
	assert.Equal(t, dto.UpcomingTotals{Expires: 1, Change: 1}, res.Totals, "not when someone else's access ends")
}

func (e *accessEnv) insights(t *testing.T) dto.DashboardInsightsResponse {
	t.Helper()
	res := e.as(t, "owner", http.MethodGet, "/dashboard/insights", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.DashboardInsightsResponse
	decodeData(t, res.body, &out)
	return out
}

// opened logs that someone opened n different secrets some days ago.
func (e *accessEnv) opened(t *testing.T, actorID string, n, daysAgo int) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(),
		`INSERT INTO audit_logs (workspace_id, actor_id, action, resource_type, resource_id, created_at)
		 SELECT $1, $2, 'secret.viewed', 'secret', gen_random_uuid(), now() - make_interval(days => $3) FROM generate_series(1, $4)`,
		e.ws, actorID, daysAgo, n)
	require.NoError(t, err)
}

func TestDashboardInsights_BusyDays(t *testing.T) {
	e := newAccessEnv(t)
	assert.Empty(t, e.insights(t).BusyDays)

	// Usually 4 a day, then 41; one who always opens many; one who rarely
	// does, under and then over what's a lot for anyone.
	member, admin, viewer := e.people["member"].id, e.people["admin"].id, e.people["viewer"].id
	for _, ago := range []int{10, 20, 30} {
		e.opened(t, member, 4, ago)
		e.opened(t, admin, 40, ago)
	}
	e.opened(t, member, 41, 2)
	e.opened(t, admin, 60, 2)
	e.opened(t, viewer, 24, 3)

	got := e.insights(t).BusyDays
	require.Len(t, got, 1)
	assert.Equal(t, dto.BusyDay{
		ActorID: member, Name: got[0].Name, Date: time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly), Opened: 41, Usual: 4,
	}, got[0])

	e.opened(t, viewer, 1, 3)
	got = e.insights(t).BusyDays
	require.Len(t, got, 2)
	assert.Equal(t, viewer, got[1].ActorID)
	assert.Zero(t, got[1].Usual)
}

func TestDashboardInsights_UseAndReach(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"].token
	exec := func(sql string, args ...any) {
		_, err := app.pool.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	log := func(action, resource, id string, ago int) {
		exec(`INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id, resource_label, created_at)
		      VALUES ($1, $2, 'someone@example.com', $3, $4, $5, 'Payments', now() - make_interval(days => $6))`,
			e.ws, e.people["admin"].id, action, resource, id, ago)
	}
	old := e.secretFor(t)
	exec(`UPDATE secrets SET created_at = now() - interval '100 days' WHERE id = $1`, old)
	exec(`UPDATE secrets SET created_at = now() - interval '100 days' WHERE id = $1`, e.secret)

	// The log starts today, so it can't say what wasn't opened before.
	assert.Zero(t, e.insights(t).UnusedTotal)
	log("workspace.created", "workspace", e.ws, 100)
	// Both were made just now as far as the log knows, which is a use.
	assert.Zero(t, e.insights(t).UnusedTotal)

	unused := e.secretFor(t)
	res := e.as(t, "owner", http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"?reveal=true", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	exec(`WITH moved AS (SELECT set_config('vaultly.audit_purge', 'on', true))
	      DELETE FROM audit_logs USING moved WHERE workspace_id = $1 AND action = 'secret.created'`, e.ws)
	exec(`UPDATE secrets SET created_at = now() - interval '100 days' WHERE id = $1`, unused)
	log("vault.exported", "vault", e.vault, 3)

	in := e.insights(t)
	assert.Equal(t, 2, in.UnusedTotal, "the two nobody opened, and not the one just opened")
	require.Len(t, in.MostOpened, 1)
	assert.Equal(t, e.secret, in.MostOpened[0].ID)
	assert.Equal(t, 1, in.MostOpened[0].Opened)
	require.Len(t, in.Exports, 1)
	assert.True(t, in.Exports[0].First)
	log("vault.exported", "vault", e.vault, 20)
	assert.False(t, e.insights(t).Exports[0].First)

	// Whoever runs it opens every vault; a grant, or one through a group, adds one.
	before := e.insights(t).Vaults
	require.Len(t, before, 2)
	assert.Equal(t, []int{2, 2}, []int{before[0].People, before[1].People})
	app.grantVault(t, owner, e.ws, e.vault, e.people["member"].id, nil)
	after := e.insights(t)
	assert.Equal(t, e.vault, after.Vaults[0].ID)
	assert.Equal(t, 3, after.Vaults[0].People)
	assert.Equal(t, 2, after.VaultsTotal)

	for _, role := range []string{"member", "viewer"} {
		res := e.as(t, role, http.MethodGet, "/dashboard/insights", nil)
		assert.Equal(t, http.StatusForbidden, res.statusCode, role)
	}
}

func TestDashboardInsights_FirstOpens(t *testing.T) {
	e := newAccessEnv(t)
	res := e.as(t, "owner", http.MethodPost, "/service-accounts", map[string]any{"name": "ci-deploy", "role": "reader"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var account struct {
		ID string `json:"id"`
	}
	decodeData(t, res.body, &account)
	open := func(ago int) {
		_, err := app.pool.Exec(t.Context(),
			`INSERT INTO audit_logs (workspace_id, actor_id, action, resource_type, resource_id, created_at)
			 VALUES ($1, $2, 'secret.viewed', 'secret', $3, now() - make_interval(days => $4))`, e.ws, account.ID, e.secret, ago)
		require.NoError(t, err)
	}
	open(1)
	assert.Empty(t, e.insights(t).FirstOpens, "everything is new to a new account")

	for _, sql := range []string{
		`UPDATE service_accounts SET created_at = now() - interval '30 days' WHERE user_id = $1`,
		`UPDATE secrets SET created_at = now() - interval '30 days' WHERE id = (SELECT resource_id FROM audit_logs WHERE actor_id = $1 LIMIT 1)`,
	} {
		_, err := app.pool.Exec(t.Context(), sql, account.ID)
		require.NoError(t, err)
	}
	got := e.insights(t).FirstOpens
	require.Len(t, got, 1)
	assert.Equal(t, "ci-deploy", got[0].Name)
	assert.Equal(t, 1, got[0].Opened)

	open(20)
	assert.Empty(t, e.insights(t).FirstOpens, "it had opened it before")
}

// Every way to be shown a value counts, not only opening the secret.
func TestDashboardInsights_CountsEveryWayToSeeAValue(t *testing.T) {
	for _, action := range []string{"secret.viewed", "secret.version_viewed", "secret.copied", "secret.versions_compared"} {
		t.Run(action, func(t *testing.T) {
			e := newAccessEnv(t)
			exec := func(sql string, args ...any) {
				_, err := app.pool.Exec(t.Context(), sql, args...)
				require.NoError(t, err)
			}
			see := func(actorID, secretID string, revealed bool) {
				exec(`INSERT INTO audit_logs (workspace_id, actor_id, action, resource_type, resource_id, metadata, created_at)
				      VALUES ($1, $2, $3, 'secret', $4, jsonb_build_object('revealed', $5::bool), now() - interval '1 day')`,
					e.ws, actorID, action, secretID, revealed)
			}
			res := e.as(t, "owner", http.MethodPost, "/service-accounts", map[string]any{"name": "ci-deploy", "role": "reader"})
			require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
			var account struct {
				ID string `json:"id"`
			}
			decodeData(t, res.body, &account)
			exec(`UPDATE service_accounts SET created_at = now() - interval '100 days' WHERE user_id = $1`, account.ID)
			exec(`UPDATE secrets SET created_at = now() - interval '100 days' WHERE workspace_id = $1`, e.ws)
			exec(`WITH moved AS (SELECT set_config('vaultly.audit_purge', 'on', true))
			      DELETE FROM audit_logs USING moved WHERE workspace_id = $1 AND resource_type = 'secret'`, e.ws)
			exec(`INSERT INTO audit_logs (workspace_id, action, resource_type, created_at)
			      VALUES ($1, 'workspace.created', 'workspace', now() - interval '100 days')`, e.ws)
			unused := e.insights(t).UnusedTotal

			if action == "secret.versions_compared" {
				see(account.ID, e.secret, false)
				assert.Empty(t, e.insights(t).FirstOpens, "comparing without values shows none")
			}
			see(account.ID, e.secret, true)
			for range 25 {
				see(e.people["viewer"].id, uuid.NewString(), true)
			}
			in := e.insights(t)
			require.Len(t, in.FirstOpens, 1)
			require.Len(t, in.BusyDays, 1)
			assert.Equal(t, 25, in.BusyDays[0].Opened)
			require.Len(t, in.MostOpened, 1)
			assert.Equal(t, 1, in.MostOpened[0].Opened)
			assert.Equal(t, unused-1, in.UnusedTotal)
		})
	}
}
