//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Slice 4.1: workspaces need a verified email. An unverified account can
// still sign in, see itself, list (no) workspaces, and ask for the email
// again; verifying lifts the gate at once, with the same token.
func TestVerificationGate(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	p := app.newUnverifiedPerson(t)
	app.addMember(t, ws, p.id, "member")

	as := func(method, path string, body any, scoped bool) response {
		opts := []requestOpt{withBearer(p.token)}
		if scoped {
			opts = append(opts, withWorkspace(ws))
		}
		return app.do(t, method, "/api/v1"+path, body, opts...)
	}

	// Open while unverified.
	for name, res := range map[string]response{
		"me":              as(http.MethodGet, "/users/me", nil, false),
		"list workspaces": as(http.MethodGet, "/workspaces", nil, false),
	} {
		assert.Equal(t, http.StatusOK, res.statusCode, name+": "+string(res.body))
	}
	app.cooldown.Clear()
	res := as(http.MethodPost, "/auth/email-verification/resend", nil, false)
	assert.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))

	// Gated, even where they're a member.
	for name, c := range map[string]struct {
		method, path string
		body         any
		scoped       bool
	}{
		"create workspace": {http.MethodPost, "/workspaces", map[string]string{"name": "Mine"}, false},
		"get workspace":    {http.MethodGet, "/workspaces/" + ws, nil, false},
		"members":          {http.MethodGet, "/workspaces/" + ws + "/members", nil, false},
		"leave":            {http.MethodPost, "/workspaces/" + ws + "/leave", nil, false},
		"vaults":           {http.MethodGet, "/vaults", nil, true},
		"audit log":        {http.MethodGet, "/audit-logs", nil, true},
		"access requests":  {http.MethodGet, "/access-requests", nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			got := as(c.method, c.path, c.body, c.scoped)
			assert.Equal(t, http.StatusForbidden, got.statusCode, string(got.body))
			requireErrorCode(t, got.body, "email_not_verified")
		})
	}

	// Verifying lifts it, without a new token.
	app.markVerified(t, p.email)
	res = as(http.MethodGet, "/vaults", nil, true)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = as(http.MethodPost, "/workspaces", map[string]string{"name": "Mine"}, false)
	assert.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
}
