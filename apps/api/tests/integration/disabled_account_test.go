//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// What a disabled account left behind stops with it (ADR-099): its share links,
// its links to send a secret, its invites, and the emails about its workspaces.
func TestDisabledAccount_NothingItMadeWorks(t *testing.T) {
	e := newAccessEnv(t)
	owner, admin := e.people["owner"], e.people["admin"]
	invitee := app.verifiedPerson(t)

	res := e.as(t, "admin", http.MethodPost, "/vaults/"+e.vault+"/secrets/"+e.secret+"/share", map[string]any{"ttl": "7d"})
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var link dto.CreatedShareLinkResponse
	decodeData(t, res.body, &link)
	request := e.ask(t, "admin")
	require.Equal(t, http.StatusCreated, app.invite(t, admin, e.ws, invitee.email, "member").statusCode)
	invite := app.inviteToken(t, invitee.email)

	disable := func(on bool) {
		t.Helper()
		_, err := app.pool.Exec(t.Context(),
			`UPDATE users SET disabled_at = CASE WHEN $2 THEN now() END WHERE id = $1`, admin.id, on)
		require.NoError(t, err)
	}
	muted := func() []uuid.UUID {
		t.Helper()
		ids, err := postgres.NewNotificationStore(&database.Pool{Pool: app.pool}).EmailMuted(t.Context(),
			service.NotifySecretExpiring, []uuid.UUID{uuid.MustParse(admin.id), uuid.MustParse(owner.id)})
		require.NoError(t, err)
		return ids
	}
	require.Equal(t, http.StatusOK, publicGet(t, link.Token, "").statusCode)
	require.Equal(t, http.StatusOK, inspectRequest(t, request.Token).statusCode)
	assert.Empty(t, muted())

	disable(true)
	assert.Equal(t, http.StatusGone, publicGet(t, link.Token, "").statusCode)
	assert.Equal(t, http.StatusGone, publicGet(t, link.Token, "?reveal=true").statusCode)
	assert.Equal(t, http.StatusGone, inspectRequest(t, request.Token).statusCode)
	assert.Equal(t, http.StatusGone, sendSecret(t, request.Token, map[string]string{"key": "k"}))
	assert.Equal(t, http.StatusNotFound, app.acceptInvite(t, invitee, invite).statusCode)
	assert.Equal(t, []uuid.UUID{uuid.MustParse(admin.id)}, muted())

	// Enabled again, what hasn't ended works.
	disable(false)
	assert.Equal(t, http.StatusOK, publicGet(t, link.Token, "").statusCode)
	assert.Equal(t, http.StatusOK, inspectRequest(t, request.Token).statusCode)

	// Someone else can stand behind the invite by sending it again.
	disable(true)
	var open []dto.InviteResponse
	decodeData(t, app.do(t, http.MethodGet, "/api/v1/workspaces/"+e.ws+"/invites", nil, withBearer(owner.token)).body, &open)
	require.Len(t, open, 1)
	res = app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/invites/"+open[0].ID+"/resend", nil, withBearer(owner.token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, http.StatusOK, app.acceptInvite(t, invitee, app.inviteToken(t, invitee.email)).statusCode)
}
