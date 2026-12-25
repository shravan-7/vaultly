//go:build integration

package integration

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/operator"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// A workspace whose owner's account is disabled goes to one of its members,
// for whoever runs the server (ADR-100).
func TestTakeOver_OwnerGone(t *testing.T) {
	e := newMgmtEnv(t)
	db := &database.Pool{Pool: app.pool}
	audit, tx, members := postgres.NewAuditStore(db), postgres.NewTransactor(db), postgres.NewMembershipStore(db)
	svc := service.NewTakeoverService(service.NewMemberService(&service.MemberDeps{
		Workspaces: service.NewWorkspaceService(postgres.NewWorkspaceStore(db), members, audit, tx),
		Members:    members, Links: postgres.NewShareLinkStore(db), Invites: postgres.NewInviteStore(db),
		Grants: postgres.NewVaultGrantStore(db), Audit: audit, Tx: tx,
		Notifications: service.NewNotificationService(postgres.NewNotificationStore(db), nil),
	}), postgres.NewUserStore(db))
	var slug string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT slug FROM workspaces WHERE id = $1`, e.ws).Scan(&slug))
	run := func(email string) error {
		return operator.TransferWorkspace(t.Context(), svc, slug, email, true, nil, io.Discard)
	}

	_, err := app.pool.Exec(t.Context(), `UPDATE users SET disabled_at = now() WHERE id = $1`, e.people["owner"].id)
	require.NoError(t, err)
	require.ErrorIs(t, run(app.newPerson(t).email), service.ErrNewOwnerNotMember)
	require.ErrorIs(t, run("nobody@example.com"), operator.ErrNoAccount)

	member := e.people["member"]
	require.NoError(t, run(member.email))
	owner, owners := e.ownerOf(t)
	assert.Equal(t, member.id, owner)
	assert.Equal(t, 1, owners)
	assert.Equal(t, "owner", e.roleOf(t, "member"))
	assert.Equal(t, "admin", e.roleOf(t, "owner"))
	require.NoError(t, run(member.email), "again changes nothing")

	// The log says who did it, and it holds one transfer.
	var actor, to string
	require.NoError(t, app.pool.QueryRow(t.Context(), `SELECT actor_email, metadata->>'toEmail' FROM audit_logs
		WHERE workspace_id = $1 AND action = 'workspace.ownership_transferred'`, e.ws).Scan(&actor, &to))
	assert.Equal(t, operator.TransferWorkspaceActor, actor)
	assert.Equal(t, member.email, to)

	// The new owner can do what the old one could, and let them go.
	res := app.do(t, http.MethodPatch, "/api/v1/workspaces/"+e.ws, map[string]string{"name": "Ours"}, withBearer(member.token))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
	res = app.do(t, http.MethodDelete, "/api/v1/workspaces/"+e.ws+"/members/"+e.people["owner"].id, nil, withBearer(member.token))
	assert.Equal(t, http.StatusOK, res.statusCode, string(res.body))
}
