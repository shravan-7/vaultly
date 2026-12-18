//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
	"github.com/shravan-7/vaultly/internal/service"
)

// Account self-service (Slice 7.2, ADR-062).

func pgUUID(t *testing.T, id string) pgtype.UUID {
	t.Helper()
	var u pgtype.UUID
	require.NoError(t, u.Scan(id))
	return u
}

// auditCount counts a workspace's events with action.
func (a *testApp) auditCount(t *testing.T, workspaceID, action string) int {
	t.Helper()
	var n int
	require.NoError(t, a.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM audit_logs WHERE workspace_id = $1 AND action = $2`, workspaceID, action).Scan(&n))
	return n
}

func TestAccount_ChangeName(t *testing.T) {
	e := newPermEnv(t)
	m := e.people["member"]

	res := app.authed(t, m.token, http.MethodPatch, "/users/me", map[string]string{"fullName": "  Ada Lovelace  "})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var me dto.UserResponse
	decodeData(t, res.body, &me)
	assert.Equal(t, "Ada Lovelace", me.FullName)
	assert.Equal(t, 1, app.auditCount(t, e.ws, service.AuditUserNameChanged))

	// The same name again changes and records nothing.
	res = app.authed(t, m.token, http.MethodPatch, "/users/me", map[string]string{"fullName": "Ada Lovelace"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 1, app.auditCount(t, e.ws, service.AuditUserNameChanged))

	res = app.authed(t, m.token, http.MethodPatch, "/users/me", map[string]string{"fullName": "   "})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
}

func TestAccount_ChangePassword(t *testing.T) {
	e := newPermEnv(t)
	m := e.people["member"]
	const fresh = "a-brand-new-password-42"

	// A second session, which the change must end.
	_, otherRefresh := app.login(t, m.email, testPassword)

	app.expireReverification(t, m.id)
	res := app.authed(t, m.token, http.MethodPost, "/users/me/password", map[string]string{"newPassword": fresh})
	require.Equal(t, http.StatusForbidden, res.statusCode, "needs re-verification: %s", res.body)
	requireErrorCode(t, res.body, "reverification_required")

	app.reverify(t, m.token)
	res = app.authed(t, m.token, http.MethodPost, "/users/me/password", map[string]string{"newPassword": "short"})
	require.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))

	since := app.mailCount()
	res = app.authed(t, m.token, http.MethodPost, "/users/me/password", map[string]string{"newPassword": fresh})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// This browser gets a fresh session...
	var session dto.LoginResponse
	decodeData(t, res.body, &session)
	require.NotEmpty(t, session.AccessToken)
	require.NotNil(t, res.refreshCookie())
	assert.Equal(t, http.StatusOK, app.getMe(t, session.AccessToken).statusCode)
	// ...and every other one ends, the old access token included.
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, m.token).statusCode)
	res = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(otherRefresh))
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)

	// The new password works, the old one doesn't.
	assert.Equal(t, http.StatusUnauthorized, app.loginAttempt(t, m.email, testPassword).statusCode)
	assert.Equal(t, http.StatusOK, app.loginAttempt(t, m.email, fresh).statusCode)

	_, notified := app.mail.Last(service.AccountEmailPasswordChanged, m.email)
	assert.True(t, notified, "the owner is told")
	assert.Greater(t, app.mailCount(), since)
	assert.Equal(t, 1, app.auditCount(t, e.ws, service.AuditUserPasswordChanged))
}

func TestAccount_ChangeEmail(t *testing.T) {
	e := newPermEnv(t)
	m := e.people["member"]
	newEmail := uniqueEmail()

	app.expireReverification(t, m.id)
	res := app.authed(t, m.token, http.MethodPost, "/users/me/email", map[string]string{"email": newEmail})
	require.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	app.reverify(t, m.token)

	// Refusals: the current address, and one another account uses.
	res = app.authed(t, m.token, http.MethodPost, "/users/me/email", map[string]string{"email": m.email})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.authed(t, m.token, http.MethodPost, "/users/me/email", map[string]string{"email": e.people["viewer"].email})
	assert.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "email_taken")

	app.cooldown.Clear()
	since := app.mailCount()
	res = app.authed(t, m.token, http.MethodPost, "/users/me/email", map[string]string{"email": newEmail})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	tokens := app.tokensSince(since, service.AccountEmailEmailChange)
	require.Len(t, tokens, 1)
	link, ok := app.mail.Last(service.AccountEmailEmailChange, newEmail)
	require.True(t, ok, "the link goes to the new address")

	// Nothing changes until it's followed.
	var me dto.UserResponse
	decodeData(t, app.getMe(t, m.token).body, &me)
	assert.Equal(t, m.email, me.Email)

	res = app.do(t, http.MethodPost, "/api/v1/auth/email-change/confirm", map[string]string{"token": link.Token})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	decodeData(t, app.getMe(t, m.token).body, &me)
	assert.Equal(t, newEmail, me.Email, "the session carries on with the new address")
	assert.True(t, me.EmailVerified)
	notice, told := app.mail.Last(service.AccountEmailEmailChanged, m.email)
	require.True(t, told, "the old address is told")
	assert.Equal(t, newEmail, notice.NewEmail)
	assert.Equal(t, 1, app.auditCount(t, e.ws, service.AuditUserEmailChanged))

	// Sign-in moves to the new address; the link works once.
	assert.Equal(t, http.StatusUnauthorized, app.loginAttempt(t, m.email, testPassword).statusCode)
	res = app.do(t, http.MethodPost, "/api/v1/auth/email-change/confirm", map[string]string{"token": link.Token})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
}

func TestAccount_Delete(t *testing.T) {
	e := newPermEnv(t)
	m := e.people["member"]

	// The member owns a workspace of their own, alone, and has made a share
	// link and a version in the shared one.
	own := app.createWorkspace(t, m.token, "Side project")
	locked := app.createVault(t, e.people["owner"].token, e.ws, map[string]string{"name": "Locked"}).ID
	res0 := e.as(t, "member", http.MethodPost, "/access-requests", map[string]any{"vaultId": locked})
	require.Equal(t, http.StatusCreated, res0.statusCode, string(res0.body))
	link := mgmtEnv{e}.shareAs(t, "member")
	res := e.as(t, "member", http.MethodPatch, "/vaults/"+e.vault+"/secrets/"+e.secret,
		map[string]any{"fields": map[string]string{"password": "rotated-by-member"}})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// The owner can't delete their account while others share the workspace.
	res = app.authed(t, e.people["owner"].token, http.MethodDelete, "/users/me", nil)
	require.Equal(t, http.StatusConflict, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "owns_shared_workspace")
	assert.Contains(t, string(res.body), "Acme")

	app.expireReverification(t, m.id)
	res = app.authed(t, m.token, http.MethodDelete, "/users/me", nil)
	require.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	app.reverify(t, m.token)

	res = app.authed(t, m.token, http.MethodDelete, "/users/me", nil)
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))

	// A tombstone: the row stays with nothing that identifies or admits.
	var email, name string
	var deleted, hasPassword bool
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT email::text, full_name, deleted_at IS NOT NULL, password_hash IS NOT NULL FROM users WHERE id = $1`, m.id).
		Scan(&email, &name, &deleted, &hasPassword))
	assert.True(t, deleted)
	assert.Empty(t, email)
	assert.Equal(t, "Deleted user", name)
	assert.False(t, hasPassword)

	// Signed out everywhere, and can't sign in.
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, m.token).statusCode)
	assert.Equal(t, http.StatusUnauthorized, app.loginAttempt(t, m.email, testPassword).statusCode)

	// Out of the shared workspace, with their link revoked, and recorded
	// under their address as it was.
	assert.Empty(t, mgmtEnv{e}.roleOf(t, "member"))
	assert.Equal(t, http.StatusGone, publicGet(t, link.Token, "").statusCode)
	var actor string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT actor_email FROM audit_logs WHERE workspace_id = $1 AND action = $2`, e.ws, service.AuditUserDeleted).Scan(&actor))
	assert.Equal(t, m.email, actor)

	// Their grant ended and their pending request was withdrawn.
	var liveGrants, pending int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM vault_memberships WHERE user_id = $1 AND revoked_at IS NULL AND workspace_id = $2`, m.id, e.ws).Scan(&liveGrants))
	assert.Zero(t, liveGrants)
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM access_requests WHERE requester_id = $1 AND status = 'pending'`, m.id).Scan(&pending))
	assert.Zero(t, pending)
	// Its sessions are gone, not just revoked.
	var sessionsLeft int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM refresh_tokens WHERE user_id = $1`, m.id).Scan(&sessionsLeft))
	assert.Zero(t, sessionsLeft)

	// The workspace they owned alone went with them.
	var wsDeleted bool
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT deleted_at IS NOT NULL FROM workspaces WHERE id = $1`, own.ID).Scan(&wsDeleted))
	assert.True(t, wsDeleted)

	// What they made stays, shown as "Deleted user".
	versions := e.versions(t, "owner", "")
	require.NotEmpty(t, versions)
	assert.Equal(t, "Deleted user", versions[0].CreatedByEmail)

	_, told := app.mail.Last(service.AccountEmailAccountDeleted, m.email)
	assert.True(t, told)

	// The address is free again.
	app.register(t, m.email)
}

// An account made with Google keeps signing in with Google after its
// email changes: the link is to the provider's subject, not the address
// (ADR-053).
func TestAccount_ChangeEmail_KeepsGoogleSignIn(t *testing.T) {
	app.resetTables(t)
	id := googleIdentity(uniqueEmail())
	id.Subject = "sub-keeps-" + id.Email
	session, _ := app.signInWithGoogle(t, id)

	app.reverify(t, session.AccessToken)
	app.cooldown.Clear()
	newEmail := uniqueEmail()
	res := app.authed(t, session.AccessToken, http.MethodPost, "/users/me/email", map[string]string{"email": newEmail})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	link, ok := app.mail.Last(service.AccountEmailEmailChange, newEmail)
	require.True(t, ok)
	res = app.do(t, http.MethodPost, "/api/v1/auth/email-change/confirm", map[string]string{"token": link.Token})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	// Google still reports the old address; the subject finds the account.
	again, _ := app.signInWithGoogle(t, id)
	assert.Equal(t, session.User.ID, again.User.ID)
	assert.Equal(t, newEmail, again.User.Email)
}

// A pending email change dies with the sessions: whoever changes or resets
// the password suspects someone else had the account, and a link that
// person asked for must not outlive that. The current address hears of
// the request before anything changes.
func TestAccount_EmailChangeEndsWithTheSessions(t *testing.T) {
	e := newPermEnv(t)
	m := e.people["member"]
	attacker := uniqueEmail()

	app.cooldown.Clear()
	res := app.authed(t, m.token, http.MethodPost, "/users/me/email", map[string]string{"email": attacker})
	require.Equal(t, http.StatusAccepted, res.statusCode, string(res.body))
	link, ok := app.mail.Last(service.AccountEmailEmailChange, attacker)
	require.True(t, ok)
	warned, ok := app.mail.Last(service.AccountEmailEmailChangeRequested, m.email)
	require.True(t, ok, "the current address is told at once")
	assert.Equal(t, attacker, warned.NewEmail)

	// The owner notices and resets the password.
	token := app.requestResetToken(t, m.email)
	res = app.do(t, http.MethodPost, "/api/v1/auth/password-reset/confirm", map[string]string{
		"token": token, "password": "a-brand-new-password-42",
	})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))

	res = app.do(t, http.MethodPost, "/api/v1/auth/email-change/confirm", map[string]string{"token": link.Token})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "the link died with the sessions: %s", res.body)
}

// A closed instance whose only account is deleted can be set up again: a
// tombstone isn't an account.
func TestAccount_DeletingTheLastAccountReopensSetup(t *testing.T) {
	app.truncateAll(t)
	app.resetTables(t)
	app.setSignup(t, service.SignupRules{Mode: service.SignupClosed})
	p := app.newPlainPerson(t)

	app.reverify(t, p.token)
	res := app.authed(t, p.token, http.MethodDelete, "/users/me", nil)
	require.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))

	assert.True(t, app.instance(t).SetupRequired)
	require.Equal(t, http.StatusCreated, app.tryRegister(t, uniqueEmail()).statusCode)
}

// Deleting an account holds the owner's workspaces FOR UPDATE before
// checking that nobody else is in them; joining takes FOR SHARE on the
// workspace, so a join waits for the deletion to finish (and then finds
// the workspace gone) instead of slipping in between.
func TestAccount_DeleteLocksOutJoins(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	joiner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Solo")
	ctx := t.Context()

	deleting, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = deleting.Rollback(ctx) }()
	require.NoError(t, sqlc.New(deleting).LockOwnedWorkspaces(ctx, pgUUID(t, owner.id)))

	joining, err := app.pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = joining.Rollback(ctx) }()
	_, err = joining.Exec(ctx, `SET LOCAL lock_timeout = '300ms'`)
	require.NoError(t, err)
	_, err = sqlc.New(joining).AddWorkspaceMembership(ctx, sqlc.AddWorkspaceMembershipParams{
		WorkspaceID: pgUUID(t, ws.ID), UserID: pgUUID(t, joiner.id), Role: sqlc.WorkspaceRoleMember,
	})
	require.Error(t, err, "the join must wait for the deletion")
	assert.Contains(t, err.Error(), "lock timeout")
}
