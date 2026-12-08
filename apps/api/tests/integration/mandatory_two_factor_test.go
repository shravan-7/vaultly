//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
)

// Two-factor authentication is mandatory for owners and admins (Slice 4.5,
// ADR-052).

// An admin without a second factor is stopped at the workspace's routes,
// header-scoped and by path, but not at their account or their two-factor
// settings; members and viewers aren't affected. Turning on two-factor lets
// the admin in.
func TestMandatoryTwoFactor_GatePerRole(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	people := map[string]person{}
	for _, role := range []string{"admin", "member", "viewer"} {
		people[role] = app.newPlainPerson(t)
		app.addMember(t, ws, people[role].id, role)
	}
	scoped := func(p person) response {
		return app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(p.token), withWorkspace(ws))
	}
	byPath := func(p person) response {
		return app.do(t, http.MethodGet, "/api/v1/workspaces/"+ws+"/members", nil, withBearer(p.token))
	}

	admin := people["admin"]
	for _, res := range []response{scoped(admin), byPath(admin)} {
		assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
		requireErrorCode(t, res.body, "two_factor_required")
	}
	for _, path := range []string{"/users/me", "/auth/2fa", "/workspaces"} {
		res := app.authed(t, admin.token, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusOK, res.statusCode, "%s stays open: %s", path, res.body)
	}
	for _, role := range []string{"member", "viewer"} {
		assert.Equal(t, http.StatusOK, scoped(people[role]).statusCode, role)
		assert.Equal(t, http.StatusOK, byPath(people[role]).statusCode, role)
	}
	assert.Equal(t, http.StatusOK, scoped(owner).statusCode, "the owner has a second factor")

	app.enableTOTP(t, &admin)
	assert.Equal(t, http.StatusOK, scoped(admin).statusCode)
	assert.Equal(t, http.StatusOK, byPath(admin).statusCode)
}

// Whoever creates a workspace owns it, so without a second factor they're
// stopped at it straight away. Anyone can still leave a workspace.
func TestMandatoryTwoFactor_NewOwnerAndLeaving(t *testing.T) {
	p := app.newPlainPerson(t)
	ws := app.createWorkspace(t, p.token, "Mine").ID
	res := app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(p.token), withWorkspace(ws))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "two_factor_required")

	owner := app.newPerson(t)
	other := app.createWorkspace(t, owner.token, "Theirs").ID
	admin := app.newPlainPerson(t)
	app.addMember(t, other, admin.id, "admin")
	res = app.authed(t, admin.token, http.MethodPost, "/workspaces/"+other+"/leave", map[string]any{})
	assert.Equal(t, http.StatusOK, res.statusCode, "leaving stays open: %s", res.body)
}

// Promoting someone without a second factor to admin works, and tells the
// promoter they must turn it on; the members list shows who has it.
func TestMandatoryTwoFactor_Promotion(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	plain, secured := app.newPlainPerson(t), app.newPerson(t)
	app.addMember(t, ws, plain.id, "member")
	app.addMember(t, ws, secured.id, "member")

	promote := func(p person) dto.MemberRoleChangedResponse {
		res := app.authed(t, owner.token, http.MethodPatch, "/workspaces/"+ws+"/members/"+p.id+"/role", map[string]string{"role": "admin"})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		var out dto.MemberRoleChangedResponse
		decodeData(t, res.body, &out)
		return out
	}
	got := promote(plain)
	assert.Equal(t, "admin", got.Role)
	assert.True(t, got.TwoFactorRequired)
	assert.False(t, got.TwoFactorEnabled)
	got = promote(secured)
	assert.False(t, got.TwoFactorRequired)
	assert.True(t, got.TwoFactorEnabled)

	res := app.listMembers(t, owner.token, ws, "")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var members []dto.MemberResponse
	decodeData(t, res.body, &members)
	has := map[string]bool{}
	for _, m := range members {
		has[m.UserID] = m.TwoFactorEnabled
	}
	assert.Equal(t, map[string]bool{owner.id: true, plain.id: false, secured.id: true}, has)
}

// An owner or admin can't turn off their last second factor (409); with
// another one on, or once they're only a member, they can.
func TestMandatoryTwoFactor_LastFactorStays(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	admin := app.newPlainPerson(t)
	app.addMember(t, ws, admin.id, "admin")
	secret, _ := app.enableTOTP(t, &admin)

	disable := func(step time.Duration) response {
		return app.authed(t, admin.token, http.MethodPost, "/auth/2fa/totp/disable",
			map[string]string{"password": testPassword, "code": totpCode(t, secret, step)})
	}
	res := disable(30 * time.Second)
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	assert.Contains(t, string(res.body), "must keep two-factor authentication on")

	// Email codes too: then the authenticator can go.
	app.enableEmailCodes(t, &admin)
	res = disable(30 * time.Second)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var changed dto.TwoFactorChangedResponse
	decodeData(t, res.body, &changed)
	admin.token = changed.Session.AccessToken

	// The last one stays while they're an admin, and goes once they aren't.
	res = app.authed(t, admin.token, http.MethodPost, "/auth/2fa/email/disable", map[string]string{"password": testPassword, "code": "000000"})
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	res = app.authed(t, owner.token, http.MethodPatch, "/workspaces/"+ws+"/members/"+admin.id+"/role", map[string]string{"role": "member"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	code := app.emailCodeFor(t, admin.id, admin.email, func() response {
		return app.authed(t, admin.token, http.MethodPost, "/auth/2fa/email/code", nil)
	})
	res = app.authed(t, admin.token, http.MethodPost, "/auth/2fa/email/disable", map[string]string{"password": testPassword, "code": code})
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}
