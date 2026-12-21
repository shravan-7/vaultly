//go:build integration

package integration

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// Instance administration (Slice 9.3, ADR-071).

// adminEnv is an empty instance's first account (the admin, with a second
// factor) and a second person.
type adminEnv struct {
	a      *testApp
	admin  person
	person person
}

func newAdminEnv(t *testing.T) *adminEnv {
	t.Helper()
	a := app
	a.truncateAll(t)
	a.resetTables(t)
	return &adminEnv{a: a, admin: a.newPerson(t), person: a.newPerson(t)}
}

func (e *adminEnv) call(t *testing.T, p *person, method, path string) response {
	t.Helper()
	return e.a.authed(t, p.token, method, "/admin"+path, nil)
}

// raw makes a request with no assertions, for use off the test's
// goroutine; the caller checks the outcome in the database.
func (e *adminEnv) raw(token, method, path string) {
	req, err := http.NewRequestWithContext(context.Background(), method, e.a.server.URL+"/api/v1/admin"+path, http.NoBody)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if res, err := e.a.client.Do(req); err == nil {
		_ = res.Body.Close()
	}
}

// instanceLog is the instance audit log's actions and actors, newest first.
func (e *adminEnv) instanceLog(t *testing.T) []dto.InstanceAuditEntryResponse {
	t.Helper()
	res := e.call(t, &e.admin, http.MethodGet, "/audit")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.InstanceAuditListResponse
	decodeData(t, res.body, &out)
	return out.Entries
}

func (e *adminEnv) me(t *testing.T, p *person) dto.UserResponse {
	t.Helper()
	var me dto.UserResponse
	decodeData(t, e.a.authed(t, p.token, http.MethodGet, "/users/me", nil).body, &me)
	return me
}

func TestAdmin_FirstAccountAndGate(t *testing.T) {
	e := newAdminEnv(t)
	assert.True(t, e.me(t, &e.admin).IsInstanceAdmin, "the instance's first account is its admin")
	assert.False(t, e.me(t, &e.person).IsInstanceAdmin)

	res := e.call(t, &e.person, http.MethodGet, "/users")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "forbidden")

	// An admin without two-factor is sent to set it up first.
	_, err := e.a.pool.Exec(t.Context(), `UPDATE users SET email_otp_enabled = false WHERE id = $1`, e.admin.id)
	require.NoError(t, err)
	res = e.call(t, &e.admin, http.MethodGet, "/users")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "two_factor_required")
	e.a.giveSecondFactor(t, e.admin.id)

	res = e.call(t, &e.admin, http.MethodGet, "/users")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var list dto.AdminUserListResponse
	decodeData(t, res.body, &list)
	assert.Equal(t, 2, list.Total)
	require.Len(t, list.Users, 2)
	assert.Equal(t, e.person.email, list.Users[0].Email, "newest first")
	assert.Equal(t, []string{"password"}, list.Users[0].SignInMethods)
	assert.True(t, list.Users[0].EmailOTPEnabled)
	assert.NotNil(t, list.Users[0].LastSeenAt)
	assert.True(t, list.Users[1].IsInstanceAdmin)
	assert.NotContains(t, string(res.body), "password_hash")

	res = e.call(t, &e.admin, http.MethodGet, "/users?q="+strings.Split(e.person.email, "@")[0])
	decodeData(t, res.body, &list)
	assert.Equal(t, 1, list.Total, "searches by address")
	res = e.call(t, &e.admin, http.MethodGet, "/users?q=%25")
	decodeData(t, res.body, &list)
	assert.Equal(t, 0, list.Total, "% matches itself, not everything")
}

func TestAdmin_DisableAndEnable(t *testing.T) {
	e := newAdminEnv(t)
	path := "/users/" + e.person.id

	res := e.call(t, &e.admin, http.MethodPost, path+"/disable")
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "reverification_required")
	e.a.reverify(t, e.admin.token)

	res = e.call(t, &e.admin, http.MethodPost, path+"/disable")
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))

	// Out at once: the token they hold, their sessions, and signing in.
	res = e.a.authed(t, e.person.token, http.MethodGet, "/users/me", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
	var live int
	require.NoError(t, e.a.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, e.person.id).Scan(&live))
	assert.Zero(t, live)
	res = e.a.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": e.person.email, "password": testPassword})
	assert.Equal(t, http.StatusForbidden, res.statusCode)
	requireErrorCode(t, res.body, "account_disabled")
	e.a.clearLoginFailures(t, e.person.email)
	// No session can be made for them by any path.
	store := postgres.NewRefreshTokenStore(&database.Pool{Pool: e.a.pool})
	_, err := store.CreateRefreshToken(t.Context(), uuid.MustParse(e.person.id), uuid.New(), "not-a-real-hash", time.Now().Add(time.Hour), nil, "")
	require.ErrorIs(t, err, service.ErrAccountDisabled)

	res = e.call(t, &e.admin, http.MethodPost, path+"/disable")
	assert.Equal(t, http.StatusConflict, res.statusCode, "already disabled")
	res = e.call(t, &e.admin, http.MethodPost, "/users/"+e.admin.id+"/disable")
	assert.Equal(t, http.StatusForbidden, res.statusCode, "not yourself")

	res = e.call(t, &e.admin, http.MethodPost, path+"/enable")
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))
	res = e.a.do(t, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": e.person.email, "password": testPassword})
	assert.Equal(t, http.StatusOK, res.statusCode, "signs in again")

	log := e.instanceLog(t)
	require.GreaterOrEqual(t, len(log), 2)
	assert.Equal(t, service.AuditUserEnabled, log[0].Action)
	assert.Equal(t, service.AuditUserDisabled, log[1].Action)
	assert.Equal(t, "instance admin "+e.admin.email, log[1].Actor)
	assert.Equal(t, e.person.email, log[1].TargetEmail)
}

func TestAdmin_AdminsAreProtected(t *testing.T) {
	e := newAdminEnv(t)
	e.a.reverify(t, e.admin.token)
	path := "/users/" + e.person.id

	res := e.call(t, &e.admin, http.MethodPut, path+"/admin")
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))
	res = e.call(t, &e.person, http.MethodGet, "/users")
	assert.Equal(t, http.StatusOK, res.statusCode, "a promoted admin has the area")

	// Another admin can't be disabled or reset: demote them first.
	res = e.call(t, &e.admin, http.MethodPost, path+"/disable")
	assert.Equal(t, http.StatusConflict, res.statusCode)
	res = e.call(t, &e.admin, http.MethodPost, path+"/two-factor-reset")
	assert.Equal(t, http.StatusConflict, res.statusCode)
	// Nobody demotes themselves, so the acting admin stays.
	res = e.call(t, &e.admin, http.MethodDelete, "/users/"+e.admin.id+"/admin")
	assert.Equal(t, http.StatusForbidden, res.statusCode)

	res = e.call(t, &e.admin, http.MethodDelete, path+"/admin")
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))
	res = e.call(t, &e.person, http.MethodGet, "/users")
	assert.Equal(t, http.StatusForbidden, res.statusCode)

	// Append-only, even across tests: the newest two are this test's.
	log := e.instanceLog(t)
	require.GreaterOrEqual(t, len(log), 2)
	assert.Equal(t, service.AuditUserAdminRevoked, log[0].Action)
	assert.Equal(t, service.AuditUserAdminGranted, log[1].Action)

	// The log's function takes nobody's word: only a live admin is an actor.
	_, err := e.a.pool.Exec(t.Context(), `SELECT record_instance_admin_action($1, 'user.disabled', $1, '{}')`, e.person.id)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not an instance admin")
}

func TestAdmin_ResetTwoFactor(t *testing.T) {
	e := newAdminEnv(t)
	ws := e.a.createWorkspace(t, e.person.token, "Person's team")
	e.a.reverify(t, e.admin.token)

	res := e.call(t, &e.admin, http.MethodPost, "/users/"+e.person.id+"/two-factor-reset")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out dto.AdminTwoFactorResetResponse
	decodeData(t, res.body, &out)
	assert.True(t, out.EmailCodes)
	assert.True(t, out.Emailed)

	var on bool
	require.NoError(t, e.a.pool.QueryRow(t.Context(),
		`SELECT totp_enabled OR email_otp_enabled FROM users WHERE id = $1`, e.person.id).Scan(&on))
	assert.False(t, on)
	res = e.a.authed(t, e.person.token, http.MethodGet, "/users/me", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode, "signed out everywhere")
	_, mailed := e.a.mail.Last(service.AccountEmailTwoFactorReset, e.person.email)
	assert.True(t, mailed)

	log := e.instanceLog(t)
	require.NotEmpty(t, log)
	assert.Equal(t, service.AuditUserTwoFactorReset, log[0].Action)
	assert.Equal(t, "instance admin "+e.admin.email, log[0].Actor)
	var by string
	require.NoError(t, e.a.pool.QueryRow(t.Context(),
		`SELECT metadata->>'by' FROM audit_logs WHERE workspace_id = $1 AND action = $2`, ws.ID, service.AuditUserTwoFactorReset).Scan(&by))
	assert.Equal(t, "instance admin", by, "their workspace sees it")

	res = e.call(t, &e.admin, http.MethodPost, "/users/"+e.person.id+"/two-factor-reset")
	assert.Equal(t, http.StatusConflict, res.statusCode, "nothing left to reset")
	res = e.call(t, &e.admin, http.MethodPost, "/users/"+e.admin.id+"/two-factor-reset")
	assert.Equal(t, http.StatusForbidden, res.statusCode, "not your own")
}

func TestAdmin_ResendVerification(t *testing.T) {
	e := newAdminEnv(t)
	unverified := e.a.newUnverifiedPerson(t)
	before := len(e.a.mail.Sent())
	e.a.cooldown.Clear()

	res := e.call(t, &e.admin, http.MethodPost, "/users/"+unverified.id+"/verification")
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))
	assert.Len(t, e.a.mail.Sent(), before+1)
	res = e.call(t, &e.admin, http.MethodPost, "/users/"+e.person.id+"/verification")
	assert.Equal(t, http.StatusConflict, res.statusCode, "already verified")
	assert.Equal(t, service.AuditUserVerificationResent, e.instanceLog(t)[0].Action)
}

// Being an instance admin opens no workspace, vault or secret.
func TestAdmin_SeesNoSecrets(t *testing.T) {
	e := newAdminEnv(t)
	ws := e.a.createWorkspace(t, e.person.token, "Private")
	res := e.a.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(e.admin.token), withWorkspace(ws.ID))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	res = e.a.authed(t, e.admin.token, http.MethodGet, "/workspaces/"+ws.ID, nil)
	assert.NotEqual(t, http.StatusOK, res.statusCode)
}

func TestAdmin_Settings(t *testing.T) {
	e := newAdminEnv(t)
	res := e.call(t, &e.admin, http.MethodGet, "/settings")
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var s dto.InstanceSettingsResponse
	decodeData(t, res.body, &s)
	assert.Equal(t, "test", s.Version)
	assert.Contains(t, s.SignInProviders, "password")
	assert.Empty(t, s.Jobs.Error, "Redis is reachable")
}

// Admin changes run one at a time: two admins demoting each other at once
// leave one, and a disable racing a promotion never leaves a disabled admin
// (review of #234).
func TestAdmin_ConcurrentChanges(t *testing.T) {
	e := newAdminEnv(t)
	e.a.reverify(t, e.admin.token)
	require.Equal(t, http.StatusNoContent, e.call(t, &e.admin, http.MethodPut, "/users/"+e.person.id+"/admin").statusCode)
	e.a.reverify(t, e.person.token)

	for range 5 {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); e.raw(e.admin.token, http.MethodDelete, "/users/"+e.person.id+"/admin") }()
		go func() { defer wg.Done(); e.raw(e.person.token, http.MethodDelete, "/users/"+e.admin.id+"/admin") }()
		wg.Wait()
		var admins int
		require.NoError(t, e.a.pool.QueryRow(t.Context(),
			`SELECT count(*) FROM users WHERE is_instance_admin AND disabled_at IS NULL AND deleted_at IS NULL`).Scan(&admins))
		require.Equal(t, 1, admins, "never zero")
		// Put both back for the next round.
		_, err := e.a.pool.Exec(t.Context(), `UPDATE users SET is_instance_admin = true WHERE id IN ($1, $2)`, e.admin.id, e.person.id)
		require.NoError(t, err)
	}

	third := e.a.newPerson(t)
	_, err := e.a.pool.Exec(t.Context(), `UPDATE users SET is_instance_admin = false WHERE id = $1`, e.person.id)
	require.NoError(t, err)
	for range 5 {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); e.raw(e.admin.token, http.MethodPost, "/users/"+third.id+"/disable") }()
		go func() { defer wg.Done(); e.raw(e.admin.token, http.MethodPut, "/users/"+third.id+"/admin") }()
		wg.Wait()
		var bad bool
		require.NoError(t, e.a.pool.QueryRow(t.Context(),
			`SELECT is_instance_admin AND disabled_at IS NOT NULL FROM users WHERE id = $1`, third.id).Scan(&bad))
		require.False(t, bad, "a disabled admin")
		_, err := e.a.pool.Exec(t.Context(), `UPDATE users SET is_instance_admin = false, disabled_at = NULL WHERE id = $1`, third.id)
		require.NoError(t, err)
	}

	res := e.call(t, &e.admin, http.MethodGet, "/users?page=99999999999")
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "a page past the bound")
	res = e.call(t, &e.admin, http.MethodGet, "/audit?cursor=99999999999999999.00000000-0000-0000-0000-000000000000")
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "a cursor out of range")
}

// The operator's `migrate make-admin`, on the owner's pool: a promotion, a
// no-op, and a disabled admin brought back.
func TestAdmin_OperatorGrant(t *testing.T) {
	e := newAdminEnv(t)
	pool := &database.Pool{Pool: e.a.pool}
	grant := &service.OperatorGrant{
		Users: postgres.NewUserStore(pool), Store: postgres.NewInstanceAdminStore(pool), Tx: postgres.NewTransactor(pool),
	}
	_, err := grant.Grant(t.Context(), e.person.email, "operator (test)")
	require.NoError(t, err)
	_, err = grant.Grant(t.Context(), e.person.email, "operator (test)")
	require.ErrorIs(t, err, service.ErrNoChange)

	_, err = e.a.pool.Exec(t.Context(), `UPDATE users SET disabled_at = now() WHERE id = $1`, e.person.id)
	require.NoError(t, err)
	_, err = grant.Grant(t.Context(), e.person.email, "operator (test)")
	require.NoError(t, err)
	var admin, disabled bool
	require.NoError(t, e.a.pool.QueryRow(t.Context(),
		`SELECT is_instance_admin, disabled_at IS NOT NULL FROM users WHERE id = $1`, e.person.id).Scan(&admin, &disabled))
	assert.True(t, admin)
	assert.False(t, disabled)

	log := e.instanceLog(t)
	require.GreaterOrEqual(t, len(log), 2)
	assert.Equal(t, "operator (test)", log[0].Actor)
	assert.Equal(t, map[string]any{"enabled": true, "wasAdmin": true}, log[0].Metadata)
	assert.Equal(t, map[string]any{"enabled": false, "wasAdmin": false}, log[1].Metadata)
}
