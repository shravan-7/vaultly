//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// secretAs creates a secret in the env's vault as the person in role.
func (e permEnv) secretAs(t *testing.T, role string, body map[string]any) dto.SecretResponse {
	t.Helper()
	if body["type"] == nil {
		body["type"], body["fields"] = "password", map[string]string{"password": "hunter2-hunter2"}
	}
	res := e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secrets", body)
	require.Equalf(t, http.StatusCreated, res.statusCode, "%s", res.body)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s
}

func (e permEnv) updateSecret(t *testing.T, id string, body map[string]any) response {
	t.Helper()
	return e.as(t, "owner", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+id, body)
}

func (e permEnv) getSecret(t *testing.T, role, id string) dto.SecretResponse {
	t.Helper()
	res := e.as(t, role, http.MethodGet, "/vaults/"+e.vault+"/secrets/"+id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var s dto.SecretResponse
	decodeData(t, res.body, &s)
	return s
}

// inDays moves a secret's expiry without arming or disarming its warning.
func inDays(t *testing.T, id string, days float64) {
	t.Helper()
	_, err := app.pool.Exec(t.Context(),
		`UPDATE secrets SET expires_at = now() + make_interval(secs => $2) WHERE id = $1`, id, days*86400)
	require.NoError(t, err)
}

func warnedAt(t *testing.T, id string) *time.Time {
	t.Helper()
	var at *time.Time
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT expiry_warned_at FROM secrets WHERE id = $1`, id).Scan(&at))
	return at
}

func runSecretExpiryJob(t *testing.T) {
	t.Helper()
	require.NoError(t, app.secretExpiry.ExpireDueSecrets(t.Context()))
}

func warningsTo(email string) int { return len(app.expiryWarnMail.To(email)) }

// A secret expiring within a week is warned of once, by email to the
// workspace's owners and admins and its creator; nobody else. Overlapping
// runs never send twice, and the email names no secret.
func TestExpiryWarning_RecipientsAndSingleClaim(t *testing.T) {
	e := newPermEnv(t)
	s := e.secretAs(t, "member", map[string]any{"label": "Prod root password", "expiresAt": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	require.Nil(t, warnedAt(t, s.ID), "a far-off expiry isn't warned of yet")
	inDays(t, s.ID, 3)

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { assert.NoError(t, app.secretExpiry.ExpireDueSecrets(t.Context())) })
	}
	wg.Wait()
	runSecretExpiryJob(t) // and again, later

	for _, role := range []string{"owner", "admin", "member"} {
		assert.Equalf(t, 1, warningsTo(e.people[role].email), "%s is warned exactly once", role)
	}
	assert.Zero(t, warningsTo(e.people["viewer"].email), "a viewer isn't")
	sent := app.expiryWarnMail.To(e.people["owner"].email)[0]
	assert.Equal(t, "Production", sent.VaultName)
	assert.NotEmpty(t, sent.WorkspaceName)
	assert.Equal(t, s.ID, sent.SecretID.String())
	assert.WithinDuration(t, time.Now().Add(72*time.Hour), sent.ExpiresAt, time.Minute)

	var events int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'secret.expiry_warned' AND resource_id = $1 AND actor_id IS NULL AND resource_label = $2`, s.ID, s.Label).Scan(&events))
	assert.Equal(t, 1, events, "one system event per secret")
	require.NotNil(t, warnedAt(t, s.ID))
}

// A creator who can no longer open the vault isn't told; owners and admins
// still are.
func TestExpiryWarning_CreatorWhoLostAccessIsNotTold(t *testing.T) {
	e := newPermEnv(t)
	s := e.secretAs(t, "member", map[string]any{"label": "Mine", "expiresAt": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	inDays(t, s.ID, 2)
	res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.vault+"/access/"+e.people["member"].id, nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)

	runSecretExpiryJob(t)
	assert.Zero(t, warningsTo(e.people["member"].email), "the creator lost the vault")
	assert.Equal(t, 1, warningsTo(e.people["owner"].email))
	assert.Equal(t, 1, warningsTo(e.people["admin"].email))
}

// The arming rules: a date less than 7 days away is warned of at once (no
// email), a far one isn't; changing or clearing the date re-arms it; setting
// the same date again doesn't.
func TestExpiryWarning_ArmingRules(t *testing.T) {
	e := newPermEnv(t)
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

	soon := e.secretAs(t, "owner", map[string]any{"label": "Soon", "expiresAt": at(3 * 24 * time.Hour)})
	assert.NotNil(t, warnedAt(t, soon.ID), "set less than 7 days away: whoever set it knows")
	far := e.secretAs(t, "owner", map[string]any{"label": "Far", "expiresAt": at(30 * 24 * time.Hour)})
	assert.Nil(t, warnedAt(t, far.ID))
	never := e.secretAs(t, "owner", map[string]any{"label": "Never"})
	assert.Nil(t, warnedAt(t, never.ID))

	runSecretExpiryJob(t)
	assert.Zero(t, warningsTo(e.people["owner"].email), "an expiry set that close sends nothing")

	// Far date moved close: warned at once, no email. Moved far again: re-armed.
	require.Equal(t, http.StatusOK, e.updateSecret(t, far.ID, map[string]any{"expiresAt": at(2 * 24 * time.Hour)}).statusCode)
	assert.NotNil(t, warnedAt(t, far.ID))
	require.Equal(t, http.StatusOK, e.updateSecret(t, far.ID, map[string]any{"expiresAt": at(20 * 24 * time.Hour)}).statusCode)
	assert.Nil(t, warnedAt(t, far.ID), "a new date gets its own warning")

	// An edit that doesn't touch the date leaves the claim alone.
	inDays(t, far.ID, 3) // as time passing would
	runSecretExpiryJob(t)
	claimed := warnedAt(t, far.ID)
	require.NotNil(t, claimed)
	require.Equal(t, http.StatusOK, e.updateSecret(t, far.ID, map[string]any{"label": "Far, renamed"}).statusCode)
	require.NotNil(t, warnedAt(t, far.ID))
	assert.Equal(t, 1, warningsTo(e.people["owner"].email), "warned once")

	// Clearing the date re-arms (nothing to warn of); setting one again does.
	require.Equal(t, http.StatusOK, e.updateSecret(t, soon.ID, map[string]any{"expiresAt": nil}).statusCode)
	assert.Nil(t, warnedAt(t, soon.ID))
}

// Trashed secrets, and secrets in deleted vaults or workspaces, aren't
// warned of.
func TestExpiryWarning_SkipsTrashedAndDeleted(t *testing.T) {
	e := newPermEnv(t)
	far := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	trashed := e.secretAs(t, "owner", map[string]any{"label": "Trashed", "expiresAt": far})
	live := e.secretAs(t, "owner", map[string]any{"label": "Live", "expiresAt": far})
	for _, id := range []string{trashed.ID, live.ID} {
		inDays(t, id, 2)
	}
	_, err := app.pool.Exec(t.Context(),
		`UPDATE secrets SET status = 'trashed', deleted_at = now() WHERE id = $1`, trashed.ID)
	require.NoError(t, err)

	runSecretExpiryJob(t)
	assert.Nil(t, warnedAt(t, trashed.ID), "trashed: not claimed")
	assert.NotNil(t, warnedAt(t, live.ID))

	// A deleted vault, and a deleted workspace.
	other := newPermEnv(t)
	inVault := other.secretAs(t, "owner", map[string]any{"label": "In a deleted vault", "expiresAt": far})
	inDays(t, inVault.ID, 2)
	_, err = app.pool.Exec(t.Context(), `UPDATE vaults SET deleted_at = now() WHERE id = $1`, other.vault)
	require.NoError(t, err)
	third := newPermEnv(t)
	inWorkspace := third.secretAs(t, "owner", map[string]any{"label": "In a deleted workspace", "expiresAt": far})
	inDays(t, inWorkspace.ID, 2)
	_, err = app.pool.Exec(t.Context(), `UPDATE workspaces SET deleted_at = now() WHERE id = $1`, third.ws)
	require.NoError(t, err)

	runSecretExpiryJob(t)
	assert.Nil(t, warnedAt(t, inVault.ID))
	assert.Nil(t, warnedAt(t, inWorkspace.ID))
}

// Extending adds 30, 90 or 365 days to the later of now and the current
// expiry, reactivates an expired secret and re-arms the warning.
func TestExpiryWarning_Extend(t *testing.T) {
	e := newPermEnv(t)
	far := time.Now().Add(100 * 24 * time.Hour)
	s := e.secretAs(t, "owner", map[string]any{"label": "Extend me", "expiresAt": far.UTC().Format(time.RFC3339)})
	extend := func(role, id string, days int) response {
		return e.as(t, role, http.MethodPost, "/vaults/"+e.vault+"/secrets/"+id+"/extend", map[string]any{"days": days})
	}

	res := extend("owner", s.ID, 30)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	var got dto.SecretResponse
	decodeData(t, res.body, &got)
	until, err := time.Parse(time.RFC3339, *got.ExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, far.AddDate(0, 0, 30), until, time.Minute, "from the current expiry when that's later")

	// Expired: the job marks it, extending reopens it from now.
	_, err = app.pool.Exec(t.Context(), `UPDATE secrets SET expires_at = now() - interval '2 days' WHERE id = $1`, s.ID)
	require.NoError(t, err)
	runSecretExpiryJob(t)
	require.Equal(t, "expired", storedStatus(t, s.ID))
	res = extend("admin", s.ID, 90)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	decodeData(t, res.body, &got)
	assert.Equal(t, "active", got.Status, "extending makes an expired secret active again")
	until, err = time.Parse(time.RFC3339, *got.ExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 90), until, time.Minute, "from now when the expiry has passed")
	assert.Nil(t, warnedAt(t, s.ID), "re-armed for the new date")

	// No expiry yet: from now.
	none := e.secretAs(t, "owner", map[string]any{"label": "No expiry"})
	res = extend("owner", none.ID, 365)
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &got)
	until, _ = time.Parse(time.RFC3339, *got.ExpiresAt)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 365), until, time.Minute)

	assert.Equal(t, http.StatusBadRequest, extend("owner", s.ID, 7).statusCode, "only 30, 90 or 365")
	assert.Equal(t, http.StatusForbidden, extend("viewer", s.ID, 30).statusCode, "extending needs edit permission")
	assert.Equal(t, http.StatusNotFound, extend("owner", "00000000-0000-4000-8000-000000000000", 30).statusCode)

	var events int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE action = 'secret.expiry_extended' AND resource_id = $1`, s.ID).Scan(&events))
	assert.Equal(t, 2, events, "each extension is audited")
}

// Secrets that expire soon are flagged on the list and detail, filterable,
// and listed workspace-wide for the dashboard.
func TestExpiryWarning_ExpiringSoonListAndDashboard(t *testing.T) {
	e := newPermEnv(t)
	far := time.Now().Add(60 * 24 * time.Hour).UTC().Format(time.RFC3339)
	soon := e.secretAs(t, "owner", map[string]any{"label": "Soon", "expiresAt": far})
	later := e.secretAs(t, "owner", map[string]any{"label": "Later", "expiresAt": far})
	e.secretAs(t, "owner", map[string]any{"label": "Never"})
	gone := e.secretAs(t, "owner", map[string]any{"label": "Gone", "expiresAt": far})
	inDays(t, soon.ID, 2)
	inDays(t, later.ID, 20)
	inDays(t, gone.ID, -1)

	assert.True(t, e.getSecret(t, "viewer", soon.ID).ExpiringSoon)
	assert.False(t, e.getSecret(t, "viewer", later.ID).ExpiringSoon)
	assert.False(t, e.getSecret(t, "viewer", gone.ID).ExpiringSoon, "already expired is not 'soon'")

	res := e.as(t, "viewer", http.MethodGet, "/vaults/"+e.vault+"/secrets?status=expiring", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var list struct {
		Data []dto.SecretResponse
		Meta struct{ Total int }
	}
	require.NoError(t, json.Unmarshal(res.body, &list))
	require.Len(t, list.Data, 1)
	assert.Equal(t, soon.ID, list.Data[0].ID)
	assert.True(t, list.Data[0].ExpiringSoon)
	assert.Equal(t, 1, list.Meta.Total)

	res = e.as(t, "member", http.MethodGet, "/secrets/expiring", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var card []dto.ExpiringSecretResponse
	decodeData(t, res.body, &card)
	require.Len(t, card, 1)
	assert.Equal(t, soon.ID, card[0].ID)
	assert.Equal(t, "Production", card[0].VaultName)

	// Another workspace sees none of it.
	other := newSecretEnv(t)
	res = app.do(t, http.MethodGet, "/api/v1/secrets/expiring", nil, withBearer(other.token), withWorkspace(other.ws))
	require.Equal(t, http.StatusOK, res.statusCode)
	decodeData(t, res.body, &card)
	assert.Empty(t, card)
}
