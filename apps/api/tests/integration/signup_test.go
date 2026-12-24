//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/api/dto"
	"github.com/shravan-7/vaultly/internal/service"
)

// setSignup switches the instance's signup rules for one test, back to open
// after it (ADR-056).
func (a *testApp) setSignup(t *testing.T, rules service.SignupRules) {
	t.Helper()
	a.signup.SetRules(rules)
	t.Cleanup(func() { a.signup.SetRules(service.SignupRules{Mode: service.SignupOpen}) })
}

// tryRegister posts a registration and returns the response, whatever it is.
func (a *testApp) tryRegister(t *testing.T, email string) response {
	t.Helper()
	return a.do(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": email, "password": testPassword, "fullName": testFullName,
	})
}

func requireSignupRefused(t *testing.T, res response, code string) {
	t.Helper()
	require.Equalf(t, http.StatusForbidden, res.statusCode, "%s", res.body)
	assert.Contains(t, string(res.body), `"code":"`+code+`"`)
}

func (a *testApp) instance(t *testing.T) dto.InstanceResponse {
	t.Helper()
	res := a.do(t, http.MethodGet, "/api/v1/instance", nil)
	require.Equalf(t, http.StatusOK, res.statusCode, "%s", res.body)
	assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
	var out dto.InstanceResponse
	decodeData(t, res.body, &out)
	return out
}

// A closed instance admits its first account, so it can be set up, and then
// nobody else.
func TestSignup_ClosedAdmitsOnlyTheFirstAccount(t *testing.T) {
	app.truncateAll(t)
	app.resetTables(t)
	app.setSignup(t, service.SignupRules{Mode: service.SignupClosed})

	assert.Equal(t, dto.InstanceResponse{SignupMode: "closed", SetupRequired: true, ShareLinksEnabled: true, TrashRetentionDays: 30, IdleSignOutMinutes: 15}, app.instance(t))
	require.Equal(t, http.StatusCreated, app.tryRegister(t, uniqueEmail()).statusCode, "the first account")
	assert.Equal(t, dto.InstanceResponse{SignupMode: "closed", ShareLinksEnabled: true, TrashRetentionDays: 30, IdleSignOutMinutes: 15}, app.instance(t))

	requireSignupRefused(t, app.tryRegister(t, uniqueEmail()), "signup_closed")
}

// Concurrent "first" registrations on an empty closed instance: the signup
// lock admits exactly one.
func TestSignup_FirstAccountRace(t *testing.T) {
	app.truncateAll(t)
	app.resetTables(t)
	app.setSignup(t, service.SignupRules{Mode: service.SignupClosed})

	const n = 6
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			codes[i] = app.tryRegister(t, fmt.Sprintf("first-%d-%s", i, uniqueEmail())).statusCode
		})
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		} else {
			assert.Equal(t, http.StatusForbidden, c)
		}
	}
	assert.Equal(t, 1, created, "exactly one first account: %v", codes)
	var users int
	require.NoError(t, app.pool.QueryRow(t.Context(), "SELECT count(*) FROM users").Scan(&users))
	assert.Equal(t, 1, users)
}

// Invite-only: an email with a pending invitation registers; any other is
// refused, and so is one whose invitation was revoked.
func TestSignup_InviteOnly(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme")
	app.setSignup(t, service.SignupRules{Mode: service.SignupInvite})
	assert.Equal(t, "invite", app.instance(t).SignupMode)

	requireSignupRefused(t, app.tryRegister(t, uniqueEmail()), "signup_invite_required")

	invited := uniqueEmail()
	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, invited, "member").statusCode)
	require.Equal(t, http.StatusCreated, app.tryRegister(t, invited).statusCode)

	revoked := uniqueEmail()
	res := app.invite(t, owner, ws.ID, revoked, "member")
	require.Equal(t, http.StatusCreated, res.statusCode)
	_, err := app.pool.Exec(t.Context(), "UPDATE workspace_invites SET revoked_at = now() WHERE email = $1", revoked)
	require.NoError(t, err)
	requireSignupRefused(t, app.tryRegister(t, revoked), "signup_invite_required")

	expired := uniqueEmail()
	require.Equal(t, http.StatusCreated, app.invite(t, owner, ws.ID, expired, "member").statusCode)
	_, err = app.pool.Exec(t.Context(), "UPDATE workspace_invites SET expires_at = now() - interval '1 minute' WHERE email = $1", expired)
	require.NoError(t, err)
	requireSignupRefused(t, app.tryRegister(t, expired), "signup_invite_required")
}

// SIGNUP_ALLOWED_DOMAINS: only listed domains register, in any mode; the
// instance says there's a restriction but not which domains.
func TestSignup_AllowedDomains(t *testing.T) {
	app.resetTables(t)
	app.newPerson(t) // not the first account
	app.setSignup(t, service.SignupRules{Mode: service.SignupOpen, Domains: []string{"example.com"}})

	got := app.instance(t)
	assert.True(t, got.SignupDomainsRestricted)
	res := app.do(t, http.MethodGet, "/api/v1/instance", nil)
	assert.NotContains(t, string(res.body), "example.com", "the list isn't disclosed")

	require.Equal(t, http.StatusCreated, app.tryRegister(t, uniqueEmail()).statusCode, "uniqueEmail is @example.com")
	requireSignupRefused(t, app.tryRegister(t, "ada@elsewhere.org"), "signup_domain_not_allowed")
}

// Social sign-up follows the same rules; an existing account still signs in.
func TestSignup_SocialSignUpFollowsThePolicy(t *testing.T) {
	app.resetTables(t)
	existing := googleIdentity(uniqueEmail())
	app.signInWithGoogle(t, existing) // signs up while the instance is open

	app.setSignup(t, service.SignupRules{Mode: service.SignupClosed})
	b := &browser{}
	location := app.googleCallback(t, b, app.startGoogle(t, b), googleIdentity(uniqueEmail()))
	requireOAuthError(t, location, "/signin", "signup_closed")

	session, _ := app.signInWithGoogle(t, existing)
	assert.Equal(t, existing.Email, session.User.Email, "closing signup doesn't lock anyone out")
}
