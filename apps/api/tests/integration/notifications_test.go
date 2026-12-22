//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/service"
)

// The notification center (Slice 10.1, ADR-073).

type notificationItem struct {
	ID        string
	Kind      string
	Workspace *dto.NotificationWorkspace
	Data      service.NotificationData
	ReadAt    *string
}

type notificationList struct {
	Data []notificationItem
	Meta dto.NotificationMeta
	raw  string
}

// ofKind are the notifications of one kind, newest first.
func (l *notificationList) ofKind(kind service.NotificationKind) []notificationItem {
	var out []notificationItem
	for i := range l.Data {
		if l.Data[i].Kind == string(kind) {
			out = append(out, l.Data[i])
		}
	}
	return out
}

func (a *testApp) notificationsOf(t *testing.T, p person, query string) *notificationList {
	t.Helper()
	res := a.authed(t, p.token, http.MethodGet, "/users/me/notifications"+query, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	l := &notificationList{raw: string(res.body)}
	require.NoError(t, json.Unmarshal(res.body, l))
	return l
}

// only is p's one notification of kind.
func (a *testApp) only(t *testing.T, p person, kind service.NotificationKind) notificationItem {
	t.Helper()
	l := a.notificationsOf(t, p, "")
	got := l.ofKind(kind)
	require.Len(t, got, 1, l.raw)
	return got[0]
}

func (a *testApp) setNotificationEmail(t *testing.T, p person, kind service.NotificationKind, on bool) response {
	t.Helper()
	return a.authed(t, p.token, http.MethodPut, "/users/me/notification-preferences", map[string]any{"kind": kind, "email": on})
}

func (a *testApp) muteEmail(t *testing.T, p person, kind service.NotificationKind) {
	t.Helper()
	res := a.setNotificationEmail(t, p, kind, false)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}

// A request reaches the owner and admins, never the requester or others,
// without the message they wrote; deciding it settles it for every
// reviewer and tells the requester.
func TestNotifications_AccessRequest(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "my private reason")
	for _, role := range []string{"owner", "admin"} {
		n := app.only(t, e.people[role], service.NotifyAccessRequested)
		require.NotNil(t, n.Workspace)
		assert.Equal(t, dto.NotificationWorkspace{ID: e.ws, Name: "Acme"}, *n.Workspace)
		assert.Equal(t, "Production", n.Data.VaultName)
		assert.Equal(t, e.people["member"].email, n.Data.PersonEmail)
		require.NotNil(t, n.Data.RequestID)
		assert.Equal(t, r.ID, n.Data.RequestID.String())
		assert.Nil(t, n.ReadAt)
	}
	assert.NotContains(t, app.notificationsOf(t, e.people["admin"], "").raw, "my private reason")
	assert.Empty(t, app.notificationsOf(t, e.people["member"], "").Data)
	assert.Empty(t, app.notificationsOf(t, e.people["viewer"], "").Data)

	res := e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{"reason": "not this one"})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	for _, role := range []string{"owner", "admin"} {
		assert.NotNil(t, app.only(t, e.people[role], service.NotifyAccessRequested).ReadAt, "%s has nothing left to review", role)
	}
	n := app.only(t, e.people["member"], service.NotifyAccessDecided)
	assert.Equal(t, "rejected", n.Data.Decision)
	assert.Equal(t, "not this one", n.Data.Reason)

	// Approved, with when it ends.
	r = e.requestAccess(t, "member", "")
	res = e.as(t, "owner", http.MethodPost, "/access-requests/"+r.ID+"/approve",
		map[string]any{"expiresAt": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	l := app.notificationsOf(t, e.people["member"], "")
	decided := l.ofKind(service.NotifyAccessDecided)
	require.Len(t, decided, 2)
	assert.Equal(t, "approved", decided[0].Data.Decision, "newest first")
	assert.NotNil(t, decided[0].Data.ExpiresAt)

	// Withdrawing settles it too.
	r = e.requestAccess(t, "viewer", "")
	res = e.as(t, "viewer", http.MethodPost, "/access-requests/"+r.ID+"/withdraw", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Zero(t, app.notificationsOf(t, e.people["owner"], "").Meta.Unread)
}

// A refused decision tells nobody: the notification and the event are one
// transaction.
func TestNotifications_NothingFromARefusal(t *testing.T) {
	e := newAccessEnv(t)
	r := e.requestAccess(t, "member", "")
	res := e.as(t, "viewer", http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{})
	require.Equal(t, http.StatusForbidden, res.statusCode)
	assert.Empty(t, app.notificationsOf(t, e.people["member"], "").Data)
	assert.Equal(t, 1, app.notificationsOf(t, e.people["owner"], "").Meta.Unread)
}

// Reading: one by one, all at once, only one's own; the unread filter,
// count and paging.
func TestNotifications_Reading(t *testing.T) {
	e := newAccessEnv(t)
	owner, admin := e.people["owner"], e.people["admin"]
	e.requestAccess(t, "member", "")
	e.requestAccess(t, "viewer", "")

	l := app.notificationsOf(t, owner, "?perPage=1")
	require.Len(t, l.Data, 1)
	assert.Equal(t, 2, l.Meta.Total)
	assert.Equal(t, 2, l.Meta.Unread)
	assert.Equal(t, e.people["viewer"].email, l.Data[0].Data.PersonEmail)
	id := l.Data[0].ID

	res := app.authed(t, admin.token, http.MethodPost, "/users/me/notifications/"+id+"/read", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode, "someone else's isn't there")
	res = app.authed(t, owner.token, http.MethodPost, "/users/me/notifications/"+uuid.NewString()+"/read", nil)
	assert.Equal(t, http.StatusNotFound, res.statusCode)
	for range 2 { // again is fine
		res = app.authed(t, owner.token, http.MethodPost, "/users/me/notifications/"+id+"/read", nil)
		assert.Equal(t, http.StatusNoContent, res.statusCode, string(res.body))
	}
	l = app.notificationsOf(t, owner, "?unread=true")
	require.Len(t, l.Data, 1)
	assert.NotEqual(t, id, l.Data[0].ID)
	assert.Equal(t, 1, l.Meta.Total)

	res = app.authed(t, owner.token, http.MethodPost, "/users/me/notifications/read-all", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var out map[string]int
	decodeData(t, res.body, &out)
	assert.Equal(t, 1, out["read"])
	l = app.notificationsOf(t, owner, "")
	assert.Zero(t, l.Meta.Unread)
	assert.Len(t, l.Data, 2)
	assert.Equal(t, 2, app.notificationsOf(t, admin, "").Meta.Unread, "the admin's are their own")

	res = app.do(t, http.MethodGet, "/api/v1/users/me/notifications", nil)
	assert.Equal(t, http.StatusUnauthorized, res.statusCode)
}

// The email is each person's choice, per kind; the notification always comes.
func TestNotifications_EmailPreferences(t *testing.T) {
	e := newAccessEnv(t)
	owner, admin, member := e.people["owner"], e.people["admin"], e.people["member"]

	res := app.authed(t, owner.token, http.MethodGet, "/users/me/notification-preferences", nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var prefs []dto.NotificationPreferenceResponse
	decodeData(t, res.body, &prefs)
	require.Len(t, prefs, len(service.NotificationKinds()))
	for _, p := range prefs {
		assert.True(t, p.Email, "%s is on until turned off", p.Kind)
		assert.Equal(t, p.Kind == string(service.NotifyTwoFactorReset), p.Required, p.Kind)
	}

	app.muteEmail(t, owner, service.NotifyAccessRequested)
	r := e.requestAccess(t, "member", "")
	assert.Empty(t, app.accessMail.To(owner.email))
	assert.Len(t, app.accessMail.To(admin.email), 1, "only the owner turned it off")
	app.only(t, owner, service.NotifyAccessRequested)

	app.muteEmail(t, member, service.NotifyAccessDecided)
	res = e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/approve", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Empty(t, app.accessMail.To(member.email))
	app.only(t, member, service.NotifyAccessDecided)

	// Back on.
	res = app.setNotificationEmail(t, owner, service.NotifyAccessRequested, true)
	require.Equal(t, http.StatusOK, res.statusCode)
	e.requestAccess(t, "viewer", "")
	assert.Len(t, app.accessMail.To(owner.email), 1)

	// The two-factor reset email is a safeguard: it can't be turned off.
	res = app.setNotificationEmail(t, owner, service.NotifyTwoFactorReset, false)
	assert.Equal(t, http.StatusBadRequest, res.statusCode, string(res.body))
	res = app.setNotificationEmail(t, owner, "made_up", false)
	assert.Equal(t, http.StatusBadRequest, res.statusCode)
	res = app.authed(t, owner.token, http.MethodPut, "/users/me/notification-preferences", map[string]any{"kind": "role_changed"})
	assert.Equal(t, http.StatusBadRequest, res.statusCode, "email must be said")
}

// A grant ending, then ended: one notification each, however often the job
// runs.
func TestNotifications_GrantExpiry(t *testing.T) {
	e := newAccessEnv(t)
	member := e.people["member"]
	e.insertGrant(t, member.id, e.locked, 3*time.Hour, 30*time.Minute)
	app.muteEmail(t, member, service.NotifyAccessExpiring)

	runExpiryJob(t)
	runExpiryJob(t)
	n := app.only(t, member, service.NotifyAccessExpiring)
	assert.False(t, n.Data.Ended)
	assert.Equal(t, "Production", n.Data.VaultName)
	require.NotNil(t, n.Data.ExpiresAt)

	expireNow(t, member.id, e.locked)
	runExpiryJob(t)
	runExpiryJob(t)
	l := app.notificationsOf(t, member, "")
	require.Len(t, l.Data, 2)
	assert.True(t, l.Data[0].Data.Ended)
	assert.Empty(t, app.expiryMail.To(member.email), "turned off")
}

// A secret expiring tells whoever is emailed about it, once, without its
// label.
func TestNotifications_SecretExpiry(t *testing.T) {
	e := newPermEnv(t)
	s := e.secretAs(t, "member", map[string]any{"label": "Prod root password", "expiresAt": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)})
	inDays(t, s.ID, 3)
	app.muteEmail(t, e.people["admin"], service.NotifySecretExpiring)
	runSecretExpiryJob(t)
	runSecretExpiryJob(t)

	for _, role := range []string{"owner", "admin", "member"} {
		n := app.only(t, e.people[role], service.NotifySecretExpiring)
		require.NotNil(t, n.Data.SecretID, role)
		assert.Equal(t, s.ID, n.Data.SecretID.String())
		assert.NotContains(t, app.notificationsOf(t, e.people[role], "").raw, "Prod root password")
	}
	assert.Empty(t, app.notificationsOf(t, e.people["viewer"], "").Data)
	assert.Equal(t, 1, warningsTo(e.people["owner"].email))
	assert.Zero(t, warningsTo(e.people["admin"].email), "turned off")
}

// A role change tells the person in the app and by email; setting the same
// role tells nobody. A transfer tells the new owner.
func TestNotifications_RoleChange(t *testing.T) {
	e := newMgmtEnv(t)
	member := e.people["member"]
	require.Equal(t, http.StatusOK, e.changeRole(t, "owner", "member", "member").statusCode)
	assert.Empty(t, app.notificationsOf(t, member, "").ofKind(service.NotifyRoleChanged))

	require.Equal(t, http.StatusOK, e.changeRole(t, "owner", "member", "admin").statusCode)
	n := app.only(t, member, service.NotifyRoleChanged)
	assert.Equal(t, "admin", n.Data.Role)
	assert.Equal(t, "member", n.Data.PreviousRole)
	assert.Equal(t, e.people["owner"].email, n.Data.PersonEmail)
	mails := app.roleMail.To(member.email)
	require.Len(t, mails, 1)
	assert.Equal(t, service.RoleChangeEmail{To: member.email, WorkspaceName: "Acme", From: service.RoleMember, Role: service.RoleAdmin}, mails[0])

	app.muteEmail(t, member, service.NotifyRoleChanged)
	res := app.do(t, http.MethodPost, "/api/v1/workspaces/"+e.ws+"/transfer",
		map[string]string{"userId": member.id, "password": testPassword}, withBearer(e.people["owner"].token))
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	l := app.notificationsOf(t, member, "")
	changed := l.ofKind(service.NotifyRoleChanged)
	require.Len(t, changed, 2)
	assert.Equal(t, "owner", changed[0].Data.Role)
	assert.Len(t, app.roleMail.To(member.email), 1, "turned off since")
	assert.Empty(t, app.notificationsOf(t, e.people["owner"], "").ofKind(service.NotifyRoleChanged), "they did it themselves")
}

// Leaving a workspace takes its notifications along; the rest stay.
func TestNotifications_GoWithTheMembership(t *testing.T) {
	e := newMgmtEnv(t)
	viewer := e.people["viewer"]
	other := app.newPerson(t)
	ws := app.createWorkspace(t, other.token, "Elsewhere").ID
	require.Equal(t, http.StatusCreated, app.invite(t, other, ws, viewer.email, "member").statusCode)
	require.Equal(t, http.StatusOK, e.changeRole(t, "owner", "viewer", "member").statusCode)
	require.Len(t, app.notificationsOf(t, viewer, "").Data, 2)

	res := app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws+"/members/"+viewer.id, nil, withBearer(e.people["owner"].token))
	require.Less(t, res.statusCode, 300, string(res.body))
	l := app.notificationsOf(t, viewer, "")
	require.Len(t, l.Data, 1)
	assert.Equal(t, string(service.NotifyWorkspaceInvited), l.Data[0].Kind)
}

func (a *testApp) byInviteID(t *testing.T, p person, action, id string) response {
	t.Helper()
	return a.authed(t, p.token, http.MethodPost, "/invites/"+action, map[string]string{"inviteId": id})
}

// An invitation reaches someone with an account in the app, and they can
// accept it from there: with its email turned off, that's the only way.
func TestNotifications_Invitation(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	invitee := app.newPerson(t)
	app.muteEmail(t, invitee, service.NotifyWorkspaceInvited)

	res := app.invite(t, owner, ws, strings.ToUpper(invitee.email), "viewer")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	assert.NotContains(t, string(res.body), "account", "the inviter isn't told whether there is one")
	_, emailed := app.invites.Last(strings.ToUpper(invitee.email))
	assert.False(t, emailed, "turned off")
	n := app.only(t, invitee, service.NotifyWorkspaceInvited)
	assert.Equal(t, "Acme", n.Workspace.Name)
	assert.Equal(t, "viewer", n.Data.Role)
	require.NotNil(t, n.Data.InviteID)
	id := n.Data.InviteID.String()

	// Nobody else can use the id: not even the inviter, who can list it.
	stranger := app.newPerson(t)
	for _, p := range []person{stranger, owner} {
		assert.Equal(t, http.StatusNotFound, app.byInviteID(t, p, "inspect", id).statusCode)
		assert.Equal(t, http.StatusNotFound, app.byInviteID(t, p, "accept", id).statusCode)
	}
	assert.Equal(t, http.StatusNotFound, app.byInviteID(t, invitee, "accept", uuid.NewString()).statusCode)
	assert.Equal(t, http.StatusBadRequest, app.byInviteID(t, invitee, "accept", "nonsense").statusCode)
	assert.Equal(t, http.StatusBadRequest, app.authed(t, invitee.token, http.MethodPost, "/invites/accept", map[string]string{}).statusCode)

	// Sending it again replaces the notification.
	res = app.authed(t, owner.token, http.MethodPost, "/workspaces/"+ws+"/invites/"+id+"/resend", map[string]any{})
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Equal(t, 1, app.notificationsOf(t, invitee, "").Meta.Unread)

	res = app.byInviteID(t, invitee, "inspect", id)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	var view dto.InviteViewResponse
	decodeData(t, res.body, &view)
	assert.Equal(t, "Acme", view.WorkspaceName)
	assert.True(t, view.ForYou)
	res = app.byInviteID(t, invitee, "accept", id)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Zero(t, app.notificationsOf(t, invitee, "").Meta.Unread, "accepted")
	assert.Equal(t, http.StatusNotFound, app.byInviteID(t, invitee, "accept", id).statusCode, "single use")
}

// An account that hasn't proven its address learns nothing of an invite to
// it: the email alone goes out. A canceled invite can't be accepted by id.
func TestNotifications_InvitationNeedsAProvenAddress(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	squatter := app.newUnverifiedPerson(t)
	res := app.invite(t, owner, ws, squatter.email, "member")
	require.Equal(t, http.StatusCreated, res.statusCode, string(res.body))
	var inv dto.InviteResponse
	decodeData(t, res.body, &inv)
	_, emailed := app.invites.Last(squatter.email)
	assert.True(t, emailed)
	assert.Empty(t, app.notificationsOf(t, squatter, "").Data)
	assert.Equal(t, http.StatusNotFound, app.byInviteID(t, squatter, "inspect", inv.ID).statusCode)
	assert.Equal(t, http.StatusNotFound, app.byInviteID(t, squatter, "accept", inv.ID).statusCode)

	invitee := app.newPerson(t)
	res = app.invite(t, owner, ws, invitee.email, "member")
	require.Equal(t, http.StatusCreated, res.statusCode)
	decodeData(t, res.body, &inv)
	res = app.authed(t, owner.token, http.MethodDelete, "/workspaces/"+ws+"/invites/"+inv.ID, nil)
	require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	assert.Zero(t, app.notificationsOf(t, invitee, "").Meta.Unread)
	assert.Equal(t, http.StatusNotFound, app.byInviteID(t, invitee, "accept", inv.ID).statusCode)
}

// A two-factor reset waits in the app for the next sign-in, about the
// account and no workspace.
func TestNotifications_TwoFactorReset(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)
	app.createWorkspace(t, p.token, "Acme")
	_, err := app.twoFactorReset().Reset(t.Context(), p.email, "operator")
	require.NoError(t, err)
	// A token minted in the reset's own second is refused (ADR-024).
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	p.token, _ = app.login(t, p.email, testPassword)
	n := app.only(t, p, service.NotifyTwoFactorReset)
	assert.Nil(t, n.Workspace)
	_, told := app.mail.Last(service.AccountEmailTwoFactorReset, p.email)
	assert.True(t, told)
}

// The worker's purge deletes what's over 90 days old, read or not.
func TestNotifications_PurgeJob(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)
	for _, age := range []string{"91 days", "89 days"} {
		_, err := app.pool.Exec(t.Context(), `INSERT INTO notifications (user_id, kind, created_at)
			VALUES ($1, 'two_factor_reset', now() - $2::text::interval)`, p.id, age)
		require.NoError(t, err)
	}
	client := startWorker(t)
	_, err := client.EnqueueContext(t.Context(), jobs.NewPurgeNotificationsTask())
	require.NoError(t, err)
	left := func() (n, old int) {
		require.NoError(t, app.pool.QueryRow(context.Background(),
			`SELECT count(*), count(*) FILTER (WHERE created_at < now() - interval '90 days') FROM notifications WHERE user_id = $1`, p.id).Scan(&n, &old))
		return n, old
	}
	require.Eventually(t, func() bool { _, old := left(); return old == 0 }, 10*time.Second, 100*time.Millisecond)
	n, _ := left()
	assert.Equal(t, 1, n)
}

// Deleting an account deletes its notifications and preferences.
func TestNotifications_GoWithTheAccount(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	p := app.newPerson(t)
	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws, p.email, "member").statusCode)
	app.muteEmail(t, p, service.NotifyRoleChanged)
	app.reverify(t, p.token)
	res := app.authed(t, p.token, http.MethodDelete, "/users/me", nil)
	require.Less(t, res.statusCode, 300, string(res.body))
	var n int
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM notifications WHERE user_id = $1)
		+ (SELECT count(*) FROM notification_preferences WHERE user_id = $1)`, p.id).Scan(&n))
	assert.Zero(t, n)
}

// An account that's deleted leaves no name or address in what others were
// told (ADR-062), and its requests nothing to review.
func TestNotifications_DeletedAccountIsForgotten(t *testing.T) {
	e := newAccessEnv(t)
	admin, member := e.people["admin"], e.people["member"]
	e.requestAccess(t, "member", "")
	require.Equal(t, member.email, app.only(t, admin, service.NotifyAccessRequested).Data.PersonEmail)

	app.reverify(t, member.token)
	res := app.authed(t, member.token, http.MethodDelete, "/users/me", nil)
	require.Less(t, res.statusCode, 300, string(res.body))
	n := app.only(t, admin, service.NotifyAccessRequested)
	assert.Equal(t, "Deleted user", n.Data.PersonEmail)
	assert.NotNil(t, n.ReadAt, "withdrawn with the account")
	assert.NotContains(t, app.notificationsOf(t, admin, "").raw, member.email)
	var stored int
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT count(*) FROM notifications WHERE data::text ILIKE '%' || $1 || '%'`, member.email).Scan(&stored))
	assert.Zero(t, stored)
}

// A request nobody can review any more is settled, whatever ended it; one
// that still can be stays.
func TestNotifications_RequestsThatCantBeReviewed(t *testing.T) {
	unread := func(t *testing.T, e accessEnv, role string) int {
		t.Helper()
		return len(app.notificationsOf(t, e.people[role], "?unread=true").ofKind(service.NotifyAccessRequested))
	}
	t.Run("the requester is removed, then rejected", func(t *testing.T) {
		e := newAccessEnv(t)
		r := e.requestAccess(t, "member", "")
		e.requestAccess(t, "viewer", "")
		member := e.people["member"]
		res := e.as(t, "owner", http.MethodDelete, "/workspaces/"+e.ws+"/members/"+member.id, nil)
		require.Less(t, res.statusCode, 300, string(res.body))
		assert.Equal(t, 1, unread(t, e, "admin"), "the viewer's request still waits")

		res = e.as(t, "admin", http.MethodPost, "/access-requests/"+r.ID+"/reject", map[string]any{"reason": "gone"})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		assert.Empty(t, app.notificationsOf(t, member, "").Data, "they left: not theirs to hear about")
		assert.Empty(t, app.accessMail.To(member.email))
	})
	t.Run("the vault is deleted", func(t *testing.T) {
		e := newAccessEnv(t)
		e.requestAccess(t, "member", "")
		require.Equal(t, 1, unread(t, e, "admin"))
		res := e.as(t, "owner", http.MethodDelete, "/vaults/"+e.locked, nil)
		require.Less(t, res.statusCode, 300, string(res.body))
		assert.Zero(t, unread(t, e, "admin"))
	})
	t.Run("the reviewer is demoted", func(t *testing.T) {
		e := newAccessEnv(t)
		e.requestAccess(t, "member", "")
		res := e.as(t, "owner", http.MethodPatch, "/workspaces/"+e.ws+"/members/"+e.people["admin"].id+"/role", map[string]any{"role": "member"})
		require.Equal(t, http.StatusOK, res.statusCode, string(res.body))
		assert.Zero(t, unread(t, e, "admin"))
		assert.Equal(t, 1, unread(t, e, "owner"), "the owner still can")
	})
}

// An invitation that ends without being canceled is settled too: its sender
// was demoted or removed, or it expired and was sent anew.
func TestNotifications_InvitationsThatEnded(t *testing.T) {
	for _, how := range []string{"demoted", "removed"} {
		t.Run("the inviter is "+how, func(t *testing.T) {
			e := newAccessEnv(t)
			admin, invitee := e.people["admin"], app.newPerson(t)
			require.Equal(t, http.StatusCreated, app.invite(t, admin, e.ws, invitee.email, "member").statusCode)
			require.Equal(t, 1, app.notificationsOf(t, invitee, "").Meta.Unread)
			path := "/workspaces/" + e.ws + "/members/" + admin.id
			var res response
			if how == "demoted" {
				res = e.as(t, "owner", http.MethodPatch, path+"/role", map[string]any{"role": "viewer"})
			} else {
				res = e.as(t, "owner", http.MethodDelete, path, nil)
			}
			require.Less(t, res.statusCode, 300, string(res.body))
			assert.Zero(t, app.notificationsOf(t, invitee, "").Meta.Unread)
		})
	}
	t.Run("it expired and was sent anew", func(t *testing.T) {
		app.resetTables(t)
		owner, invitee := app.newPerson(t), app.newPerson(t)
		ws := app.createWorkspace(t, owner.token, "Acme").ID
		require.Equal(t, http.StatusCreated, app.invite(t, owner, ws, invitee.email, "member").statusCode)
		_, err := app.pool.Exec(t.Context(), `UPDATE workspace_invites SET created_at = now() - interval '9 days', expires_at = now() - interval '1 day' WHERE workspace_id = $1`, ws)
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, app.invite(t, owner, ws, invitee.email, "member").statusCode)
		assert.Equal(t, 1, app.notificationsOf(t, invitee, "").Meta.Unread)
	})
}
