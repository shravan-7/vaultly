//go:build integration

package integration

import (
	"bytes"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// Two-factor recovery by the operator (Slice 7.4, ADR-064).

// sessionsAsOwner is a SessionRevoker on the owner's pool, as the command
// builds it.
func (a *testApp) sessionsAsOwner() *service.SessionRevoker {
	pool := &database.Pool{Pool: a.pool}
	access := service.NewAccessTokenService(postgres.NewAccessTokenStore(pool), zap.NewNop())
	return service.NewSessionRevoker(postgres.NewRefreshTokenStore(pool), access, postgres.NewTransactor(pool)).
		WithEmailChanges(postgres.NewAccountStore(pool))
}

// twoFactorReset is the reset `migrate reset-2fa` runs, on the owner's
// pool, emailing through the harness's mail mock.
func (a *testApp) twoFactorReset() *service.TwoFactorResetService {
	pool := &database.Pool{Pool: a.pool}
	tx := postgres.NewTransactor(pool)
	sessions := a.sessionsAsOwner()
	return service.NewTwoFactorResetService(&service.TwoFactorResetDeps{
		Users: postgres.NewUserStore(pool), Store: postgres.NewTwoFactorResetStore(pool),
		Workspaces: postgres.NewWorkspaceStore(pool), Sessions: sessions, Audit: postgres.NewAuditStore(pool),
		Tx:            tx,
		Emails:        service.NewAccountEmails(postgres.NewSingleUseTokenStore(pool), a.mail, a.cooldown, zap.NewNop()),
		Log:           zap.NewNop(),
		Notifications: a.notifications,
	})
}

func TestTwoFactorReset_TheCommand(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t) // email codes on
	ws := app.createWorkspace(t, owner.token, "Acme").ID
	other := app.newPerson(t)
	theirs := app.createWorkspace(t, other.token, "Elsewhere").ID
	app.addMember(t, theirs, owner.id, "member")

	var out bytes.Buffer
	err := operator.ResetTwoFactor(t.Context(), app.twoFactorReset(), owner.email, false,
		strings.NewReader("y\n"+strings.ToUpper(owner.email)+"\n"), &out)
	require.NoError(t, err, out.String())
	assert.Contains(t, out.String(), "email codes")
	assert.Contains(t, out.String(), "2 workspace audit log(s)")
	assert.Contains(t, out.String(), "Two-factor reset for "+owner.email)
	assert.Contains(t, out.String(), "They were emailed")

	// Off, and signed out everywhere.
	var totp, emailCodes bool
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT totp_enabled, email_otp_enabled FROM users WHERE id = $1`, owner.id).Scan(&totp, &emailCodes))
	assert.False(t, totp)
	assert.False(t, emailCodes)
	assert.Equal(t, http.StatusUnauthorized, app.getMe(t, owner.token).statusCode)
	_, told := app.mail.Last(service.AccountEmailTwoFactorReset, owner.email)
	assert.True(t, told)

	// The instance log names the operator; each workspace has a system event.
	var actor, target string
	require.NoError(t, app.pool.QueryRow(t.Context(),
		`SELECT actor_label, target_email FROM instance_audit_logs WHERE action = $1 AND target_user_id = $2`,
		service.AuditUserTwoFactorReset, owner.id).Scan(&actor, &target))
	assert.Equal(t, operator.ResetActor, actor)
	assert.Equal(t, owner.email, target)
	for _, w := range []string{ws, theirs} {
		var actorEmail string
		var actorID *string
		require.NoError(t, app.pool.QueryRow(t.Context(),
			`SELECT actor_email, actor_id::text FROM audit_logs WHERE workspace_id = $1 AND action = $2`,
			w, service.AuditUserTwoFactorReset).Scan(&actorEmail, &actorID))
		assert.Equal(t, "system", actorEmail)
		assert.Nil(t, actorID)
	}

	// The log is append-only for the owner too.
	_, err = app.pool.Exec(t.Context(), `UPDATE instance_audit_logs SET action = 'tampered'`)
	require.Error(t, err)
	_, err = app.pool.Exec(t.Context(), `DELETE FROM instance_audit_logs`)
	require.Error(t, err)
	_, err = app.pool.Exec(t.Context(), `TRUNCATE instance_audit_logs`)
	require.Error(t, err)
}

// Without a way to send email, the reset still happens, and the operator
// is told to let the person know.
func TestTwoFactorReset_WithoutEmail(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)
	pool := &database.Pool{Pool: app.pool}
	noEmail := service.NewTwoFactorResetService(&service.TwoFactorResetDeps{
		Users: postgres.NewUserStore(pool), Store: postgres.NewTwoFactorResetStore(pool),
		Workspaces: postgres.NewWorkspaceStore(pool), Sessions: app.sessionsAsOwner(), Audit: postgres.NewAuditStore(pool),
		Tx: postgres.NewTransactor(pool), Log: zap.NewNop(), // no Emails
	})
	var out bytes.Buffer
	require.NoError(t, operator.ResetTwoFactor(t.Context(), noEmail, p.email, true, strings.NewReader(""), &out))
	assert.Contains(t, out.String(), "tell them yourself")
	_, told := app.mail.Last(service.AccountEmailTwoFactorReset, p.email)
	assert.False(t, told)
}

// An upgraded instance (app-role.sql ran before migration 000038) doesn't
// leave the app able to write the instance log: the migration takes back
// what the default privileges granted.
func TestTwoFactorReset_MigrationRevokesTheDefaultGrant(t *testing.T) {
	ctx := t.Context()
	script, err := os.ReadFile("../../scripts/db/app-role.sql")
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, string(script))
	require.NoError(t, err)
	_, err = app.pool.Exec(ctx, `GRANT INSERT, UPDATE ON instance_audit_logs TO vaultly_app`) // as the defaults would
	require.NoError(t, err)

	migration, err := os.ReadFile("../../migrations/000038_instance_audit_log.up.sql")
	require.NoError(t, err)
	block := regexp.MustCompile(`(?s)DO \$\$.*?END \$\$;`).FindString(string(migration))
	require.NotEmpty(t, block, "the migration revokes the app's grants")
	_, err = app.pool.Exec(ctx, block)
	require.NoError(t, err)

	var canInsert, canUpdate bool
	require.NoError(t, app.pool.QueryRow(ctx,
		`SELECT has_table_privilege('vaultly_app', 'instance_audit_logs', 'INSERT'),
		        has_table_privilege('vaultly_app', 'instance_audit_logs', 'UPDATE')`).Scan(&canInsert, &canUpdate))
	assert.False(t, canInsert)
	assert.False(t, canUpdate)
}

// An owner signs in with the password alone, and is sent straight to set
// two-factor up again (Slice 4.5's gate).
func TestTwoFactorReset_OwnerMustSetItUpAgain(t *testing.T) {
	app.resetTables(t)
	owner := app.newPerson(t)
	ws := app.createWorkspace(t, owner.token, "Acme").ID

	_, err := app.twoFactorReset().Reset(t.Context(), owner.email, operator.ResetActor)
	require.NoError(t, err)

	// The reset's cutoff is at this second; a token minted in it reads as
	// revoked (ADR-024), so sign in from the next one.
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	token, _ := app.login(t, owner.email, testPassword) // no second step now
	res := app.do(t, http.MethodGet, "/api/v1/vaults", nil, withBearer(token), withWorkspace(ws))
	assert.Equal(t, http.StatusForbidden, res.statusCode, string(res.body))
	requireErrorCode(t, res.body, "two_factor_required")
}

func TestTwoFactorReset_Refusals(t *testing.T) {
	app.resetTables(t)
	p := app.newPerson(t)
	plain := app.newPlainPerson(t)
	svc := app.twoFactorReset()
	var out bytes.Buffer

	// Not confirmed out of band, or the wrong address typed back: nothing
	// changes.
	err := operator.ResetTwoFactor(t.Context(), svc, p.email, false, strings.NewReader("n\n"), &out)
	require.ErrorIs(t, err, operator.ErrNotConfirmed)
	err = operator.ResetTwoFactor(t.Context(), svc, p.email, false, strings.NewReader("y\nsomeone@else.test\n"), &out)
	require.ErrorIs(t, err, operator.ErrNotConfirmed)
	var emailCodes bool
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT email_otp_enabled FROM users WHERE id = $1`, p.id).Scan(&emailCodes))
	assert.True(t, emailCodes)
	assert.Equal(t, http.StatusOK, app.getMe(t, p.token).statusCode)

	err = operator.ResetTwoFactor(t.Context(), svc, plain.email, true, strings.NewReader(""), &out)
	require.ErrorContains(t, err, "has no two-factor")
	err = operator.ResetTwoFactor(t.Context(), svc, "nobody@example.test", true, strings.NewReader(""), &out)
	require.ErrorContains(t, err, "no account uses")
}
