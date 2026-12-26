//go:build integration

package integration

import (
	"context"
	"net/http"
	"regexp"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queries notes the names of the queries the app sends, while asked to.
var queries queryLog

type queryLog struct {
	mu    sync.Mutex
	on    bool
	names []string
}

var queryName = regexp.MustCompile(`^-- name: (\w+)`)

func (q *queryLog) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	if m := queryName.FindStringSubmatch(d.SQL); q.on && m != nil {
		q.names = append(q.names, m[1])
	}
	return ctx
}

func (*queryLog) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// during returns the queries do sent.
func (q *queryLog) during(do func()) []string {
	set := func(on bool) []string {
		q.mu.Lock()
		defer q.mu.Unlock()
		sent := q.names
		q.on, q.names = on, nil
		return sent
	}
	set(true)
	do()
	return set(false)
}

// Every request pays for what admits it, so that stays at two queries: who it
// is, and the workspace with their role. A new gate should use what they read.
func TestRequest_IsAdmittedWithTwoQueries(t *testing.T) {
	e := newPermEnv(t)
	for _, role := range []string{"owner", "member"} { // an owner must have two factors too
		var res response
		sent := queries.during(func() { res = e.as(t, role, http.MethodGet, "/tags", nil) })
		require.Equal(t, http.StatusOK, res.statusCode)
		assert.Equal(t, []string{"CheckAccessToken", "GetWorkspaceForUser", "ListWorkspaceTags"}, sent, role)

		sent = queries.during(func() {
			res = e.as(t, role, http.MethodGet, "/vaults/"+e.vault+"/secrets/"+e.secret+"?reveal=true", nil)
		})
		require.Equal(t, http.StatusOK, res.statusCode)
		assert.Equal(t, []string{
			"CheckAccessToken", "GetWorkspaceForUser", "GetVaultAccess", "GetSecretWithVersion", "InsertAuditLog",
		}, sent, role)
	}
}

// A token whose account is gone is refused, though the check that reads the
// account finds the row.
func TestRequest_DeletedAccountIsRefused(t *testing.T) {
	e := newPermEnv(t)
	_, err := app.pool.Exec(t.Context(), `UPDATE users SET deleted_at = now() WHERE id = $1`, e.people["member"].id)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, e.as(t, "member", http.MethodGet, "/tags", nil).statusCode)
	assert.Equal(t, http.StatusOK, e.as(t, "owner", http.MethodGet, "/tags", nil).statusCode)
}
