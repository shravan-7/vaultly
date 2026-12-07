//go:build integration

package integration

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// Grant expiry (Slice 3.3, ADR-046).

// expireNow makes userID's unrevoked grant to vault run out, as if it had
// been given with a very short expiry.
func expireNow(t *testing.T, userID, vaultID string) {
	t.Helper()
	tag, err := app.pool.Exec(t.Context(), `UPDATE vault_memberships SET expires_at = created_at + interval '1 millisecond'
		WHERE user_id = $1 AND vault_id = $2 AND revoked_at IS NULL`, userID, vaultID)
	require.NoError(t, err)
	require.EqualValues(t, 1, tag.RowsAffected())
}

// runExpiryJob runs the vault_access:expire job once.
func runExpiryJob(t *testing.T) {
	t.Helper()
	require.NoError(t, app.vaultAccess.ExpireGrants(context.Background()))
}

func (e *accessEnv) shareLocked(t *testing.T, role string) dto.CreatedShareLinkResponse {
	t.Helper()
	res := e.as(t, role, http.MethodPost, "/vaults/"+e.locked+"/secrets/"+e.lockedSecret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	return link
}

func countAudit(t *testing.T, action, resourceID string) int {
	t.Helper()
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = $1 AND resource_id = $2`, action, resourceID).Scan(&n))
	return n
}

// The job ends a run-out grant: the grant is revoked, the person's links
// into the vault are revoked, the request that made it is expired, the
// system records vault.access_expired, and the person is told once. They
// can then ask again.
func TestGrantExpiry_JobEndsTheGrant(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	r := e.requestAccess(t, "member", "")
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	link := e.shareLocked(t, "member")
	expireNow(t, member.id, e.locked)
	assert.False(t, e.canOpen(t, "member"), "access ends at expiry, before any job")

	runExpiryJob(t)
	runExpiryJob(t)

	var unrevoked int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL`, member.id).Scan(&unrevoked))
	assert.Zero(t, unrevoked)
	mine := e.listRequests(t, "member", "")
	require.Len(t, mine, 1)
	assert.Equal(t, "expired", mine[0].Status)

	assert.Equal(t, 1, countAudit(t, service.AuditVaultAccessExpired, e.locked), "one event, however often the job runs")
	var actorNull bool
	var requestID string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT actor_id IS NULL, metadata->>'accessRequestId' FROM audit_logs WHERE action = $1`,
		service.AuditVaultAccessExpired).Scan(&actorNull, &requestID))
	assert.True(t, actorNull, "the system ends it")
	assert.Equal(t, r.ID, requestID)

	var reason string
	var linkActorNull bool
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'reason', actor_id IS NULL FROM audit_logs WHERE action = 'share_link.revoked' AND resource_id = $1`,
		link.ID).Scan(&reason, &linkActorNull))
	assert.Equal(t, service.ShareRevokedVaultAccessExpired, reason)
	assert.True(t, linkActorNull)

	emails := app.expiryMail.To(member.email)
	require.Len(t, emails, 1, "told once")
	assert.Equal(t, service.VaultAccessEmailEnded, emails[0].Kind)
	assert.Equal(t, "Production", emails[0].VaultName)
	assert.Equal(t, "Acme", emails[0].WorkspaceName)

	e.requestAccess(t, "member", "still need it")
}

// Approving a new request before the job reaches the old, run-out grant
// expires that grant and its request then and there.
func TestGrantExpiry_RegrantBeforeTheJob(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	first := e.requestAccess(t, "member", "")
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+first.ID+"/approve",
		map[string]any{"expiresAt": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	expireNow(t, member.id, e.locked)

	second := e.requestAccess(t, "member", "again")
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+second.ID+"/approve", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	statuses := map[string]string{}
	for _, r := range e.listRequests(t, "member", "") {
		statuses[r.ID] = r.Status
	}
	assert.Equal(t, map[string]string{first.ID: "expired", second.ID: "approved"}, statuses)
	assert.Equal(t, 1, countAudit(t, service.AuditVaultAccessExpired, e.locked))
	assert.True(t, e.canOpen(t, "member"))
	runExpiryJob(t)
	assert.True(t, e.canOpen(t, "member"), "the job leaves the new, permanent grant alone")
	assert.Empty(t, app.expiryMail.To(member.email), "access was given straight back: nothing to tell")
}

// insertGrant gives userID a grant to vaultID that was made `age` ago and
// ends in `left`, bypassing the API (which can't backdate a grant).
func (e *accessEnv) insertGrant(t *testing.T, userID, vaultID string, age, left time.Duration) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(), `INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by, created_at, expires_at)
		VALUES ($1, $2, $3, $4, now() - make_interval(secs => $5), now() + make_interval(secs => $6))`,
		e.ws, vaultID, userID, e.people["owner"].id, age.Seconds(), left.Seconds())
	require.NoError(t, err)
}

// About an hour before a grant ends, its holder is warned, once. A grant
// that was short to begin with isn't warned of. Changing the expiry re-arms
// the warning.
func TestGrantExpiry_Warning(t *testing.T) {
	e := newAccessEnv(t)
	member, viewer := e.people["member"], e.people["viewer"]
	e.insertGrant(t, member.id, e.locked, 3*time.Hour, 40*time.Minute)
	app.grantVault(t, e.people["owner"].token, e.ws, e.locked, viewer.id, ptrTime(time.Now().Add(40*time.Minute)))
	e.insertGrant(t, member.id, e.vault, time.Hour, 3*time.Hour)

	runExpiryJob(t)
	runExpiryJob(t)

	emails := app.expiryMail.To(member.email)
	require.Len(t, emails, 1, "warned once, and only of the grant ending within the hour")
	assert.Equal(t, service.VaultAccessEmailEnding, emails[0].Kind)
	assert.Equal(t, e.locked, emails[0].VaultID.String())
	assert.WithinDuration(t, time.Now().Add(40*time.Minute), emails[0].ExpiresAt, time.Minute)
	assert.Empty(t, app.expiryMail.To(viewer.email), "a grant that was short on purpose isn't warned of")

	// Extending re-arms it; shortening back into the hour warns again.
	res := e.as(t, "admin", http.MethodPatch, "/vaults/"+e.locked+"/access/"+member.id,
		map[string]any{"expiresAt": time.Now().Add(5 * time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	runExpiryJob(t)
	assert.Len(t, app.expiryMail.To(member.email), 1)
	res = e.as(t, "admin", http.MethodPatch, "/vaults/"+e.locked+"/access/"+member.id,
		map[string]any{"expiresAt": time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	runExpiryJob(t)
	assert.Len(t, app.expiryMail.To(member.email), 2)
}

func ptrTime(t time.Time) *time.Time { return &t }

// Owners and admins extend, shorten or make permanent a live grant; it is
// audited, and a grant an approval made carries its new expiry to the
// request.
func TestGrantExpiry_Change(t *testing.T) {
	e := newAccessEnv(t)
	member, viewer := e.people["member"], e.people["viewer"]
	r := e.requestAccess(t, "member", "")
	soon := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": soon.Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	path := "/vaults/" + e.locked + "/access/" + member.id

	later := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	res = e.as(t, "owner", http.MethodPatch, path, map[string]any{"expiresAt": later.Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var g dto.VaultGrantResponse
	decodeData(t, res.body, &g)
	require.NotNil(t, g.ExpiresAt)
	assert.Equal(t, later.Format(time.RFC3339), *g.ExpiresAt)
	assert.Equal(t, member.email, g.Email)
	mine := e.listRequests(t, "member", "")
	require.Len(t, mine, 1)
	require.NotNil(t, mine[0].GrantExpiresAt)
	assert.Equal(t, later.Format(time.RFC3339), *mine[0].GrantExpiresAt, "the request shows when access now ends")

	var prev, next string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT metadata->>'previousExpiresAt', metadata->>'expiresAt' FROM audit_logs WHERE action = $1`,
		service.AuditVaultAccessChanged).Scan(&prev, &next))
	assert.Equal(t, soon.Format(time.RFC3339), prev)
	assert.Equal(t, later.Format(time.RFC3339), next)

	res = e.as(t, "admin", http.MethodPatch, path, map[string]any{"expiresAt": nil})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	decodeData(t, res.body, &g)
	assert.Nil(t, g.ExpiresAt, "null makes it permanent")

	// Refusals.
	for name, c := range map[string]struct {
		role   string
		path   string
		body   map[string]any
		status int
	}{
		"a member can't":        {"member", path, map[string]any{"expiresAt": nil}, http.StatusForbidden},
		"expiresAt is required": {"admin", path, map[string]any{}, http.StatusBadRequest},
		"not in the past":       {"admin", path, map[string]any{"expiresAt": time.Now().Add(-time.Hour).Format(time.RFC3339)}, http.StatusBadRequest},
		"no grant":              {"admin", "/vaults/" + e.locked + "/access/" + viewer.id, map[string]any{"expiresAt": nil}, http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			got := e.as(t, c.role, http.MethodPatch, c.path, c.body)
			assert.Equal(t, c.status, got.statusCode, string(got.body))
		})
	}

	// A grant that has run out can't be brought back by changing it.
	app.grantVault(t, e.people["owner"].token, e.ws, e.locked, viewer.id, ptrTime(time.Now().Add(time.Hour)))
	expireNow(t, viewer.id, e.locked)
	res = e.as(t, "admin", http.MethodPatch, "/vaults/"+e.locked+"/access/"+viewer.id, map[string]any{"expiresAt": nil})
	assert.Equal(t, http.StatusNotFound, res.statusCode, string(res.body))
	assert.False(t, e.canOpen(t, "viewer"))
}

// Several workers running the job at once end each grant once and send each
// email once.
func TestGrantExpiry_ConcurrentRuns(t *testing.T) {
	e := newAccessEnv(t)
	owner := e.people["owner"]
	vaults := make([]string, 0, 6)
	vaults = append(vaults, e.locked, e.vault)
	for i := range 4 {
		vaults = append(vaults, app.createVault(t, owner.token, e.ws, map[string]string{"name": "Extra " + string(rune('A'+i))}).ID)
	}
	holders := []person{e.people["member"], e.people["viewer"]}
	for _, v := range vaults {
		for _, p := range holders {
			app.grantVault(t, owner.token, e.ws, v, p.id, ptrTime(time.Now().Add(time.Hour)))
			expireNow(t, p.id, v)
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = app.vaultAccess.ExpireGrants(context.Background())
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	var events int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = $1`, service.AuditVaultAccessExpired).Scan(&events))
	assert.Equal(t, len(vaults)*len(holders), events, "each grant ended once")
	for _, p := range holders {
		assert.Len(t, app.expiryMail.To(p.email), len(vaults), "one email per grant")
	}
}

// The job (grant, then links) racing a removal or a promotion of people
// with dormant links deadlocks neither: every path locks
// grants before links.
func TestGrantExpiry_JobRacesRemovalAndPromotion(t *testing.T) {
	for round := range 5 {
		e := newAccessEnv(t)
		// Two members, each with a link from a grant that has run out: one
		// is removed and the other promoted while the job runs.
		e.people["other"] = app.newPerson(t)
		app.addMember(t, e.ws, e.people["other"].id, "member")
		member, other := e.people["member"], e.people["other"]
		for _, p := range []string{"member", "other"} {
			app.grantVault(t, e.people["owner"].token, e.ws, e.locked, e.people[p].id, nil)
			e.shareLocked(t, p)
			expireNow(t, e.people[p].id, e.locked)
		}

		var wg sync.WaitGroup
		var jobErr error
		var removed, promoted int
		owner := e.people["owner"].token
		base := app.server.URL + "/api/v1/workspaces/" + e.ws + "/members/"
		wg.Add(3)
		go func() { defer wg.Done(); jobErr = app.vaultAccess.ExpireGrants(context.Background()) }()
		go func() {
			defer wg.Done()
			removed = rawCall(t.Context(), http.MethodDelete, base+member.id, owner, e.ws, "")
		}()
		go func() {
			defer wg.Done()
			promoted = rawCall(t.Context(), http.MethodPatch, base+other.id+"/role", owner, e.ws, `{"role":"admin"}`)
		}()
		wg.Wait()
		require.NoError(t, jobErr, "round %d", round)
		require.Equal(t, http.StatusOK, removed, "round %d: remove", round)
		require.Equal(t, http.StatusOK, promoted, "round %d: promote", round)
	}
}
