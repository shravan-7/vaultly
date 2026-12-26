//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/repository/postgres"
	"github.com/shravan-7/vaultly/internal/service"
)

// lastQuery remembers the last query sent, to explain it.
type lastQuery struct {
	sql  string
	args []any
}

func (q *lastQuery) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	q.sql, q.args = d.SQL, d.Args
	return ctx
}

func (*lastQuery) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// oneConnPool has a single connection, so what a query leaves on it is there
// for the next.
func oneConnPool(ctx context.Context, t *testing.T, trace *lastQuery) *database.Pool {
	t.Helper()
	cfg := testPool.Config()
	cfg.MaxConns = 1
	if trace != nil {
		cfg.ConnConfig.Tracer = trace
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return &database.Pool{Pool: pool}
}

// An index on an expression is used only while the query has that very
// expression. If they drift apart nothing fails, and the filter reads the
// whole log.
func TestAuditFilters_UseTheirIndexes(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()
	for index, filter := range map[string]*service.AuditFilter{
		"audit_logs_about_vault_idx":  {VaultID: &id},
		"audit_logs_about_person_idx": {SubjectID: &id},
	} {
		t.Run(index, func(t *testing.T) {
			sent := &lastQuery{}
			_, err := postgres.NewAuditStore(oneConnPool(ctx, t, sent)).List(ctx, uuid.New(), filter, nil, 10)
			require.NoError(t, err)

			tx, err := testPool.Begin(ctx)
			require.NoError(t, err)
			defer func() { require.NoError(t, tx.Rollback(ctx)) }()
			// The table is nearly empty, so any index would do: only the ones
			// in question are left.
			_, err = tx.Exec(ctx, `SET LOCAL enable_seqscan = off;
				DROP INDEX audit_logs_workspace_time_idx, audit_logs_resource_idx, audit_logs_action_idx,
				           audit_logs_actor_time_idx, audit_logs_opened_idx, audit_logs_use_idx`)
			require.NoError(t, err)
			rows, err := tx.Query(ctx, "EXPLAIN "+sent.sql, sent.args...)
			require.NoError(t, err)
			lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
			require.NoError(t, err)
			plan := strings.Join(lines, "\n")
			assert.Contains(t, plan, index)
			assert.NotContains(t, plan, "Sort", "the index has the order too")
		})
	}
}

// Queries with many optional filters are planned for their values each time,
// so no plan for any values is kept (customPlan).
func TestFilteredLists_KeepNoPlan(t *testing.T) {
	ctx := context.Background()
	pool := oneConnPool(ctx, t, nil)
	links, audit := postgres.NewShareLinkStore(pool), postgres.NewAuditStore(pool)
	for range 7 { // Postgres decides after five
		_, err := links.List(ctx, uuid.New(), uuid.New(), nil, nil, "", "", 10, 0)
		require.NoError(t, err)
		_, err = audit.List(ctx, uuid.New(), &service.AuditFilter{}, nil, 10)
		require.NoError(t, err)
	}
	var kept int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM pg_prepared_statements
		WHERE statement LIKE '%name: ListShareLinks %' OR statement LIKE '%name: ListAuditLogs %'`, pgx.QueryExecModeSimpleProtocol).Scan(&kept))
	assert.Zero(t, kept)
}

// The list of who's in the log steps from person to person.
func TestAuditActors_EachOnceWithTheirNewestEmail(t *testing.T) {
	ctx := context.Background()
	users := postgres.NewUserStore(testPool)
	audit := postgres.NewAuditStore(testPool)
	workspaces := postgres.NewWorkspaceStore(testPool)
	suffix := uuid.NewString()[:8]
	person := func(name string) service.User {
		u, err := users.CreateUser(ctx, name+suffix+"@example.com", "x", name)
		require.NoError(t, err)
		return u
	}
	ada, bob, eve := person("ada"), person("bob"), person("eve")
	newWorkspace := func(owner uuid.UUID, slug string) uuid.UUID {
		var id uuid.UUID
		require.NoError(t, postgres.NewTransactor(testPool).RunInTx(ctx, func(ctx context.Context) error {
			ws, err := workspaces.Create(ctx, owner, slug, slug+suffix)
			if err != nil {
				return err
			}
			id = ws.ID
			_, err = postgres.NewMembershipStore(testPool).Add(ctx, ws.ID, owner, service.RoleOwner, nil)
			return err
		}))
		return id
	}
	ws, other := newWorkspace(ada.ID, "one"), newWorkspace(eve.ID, "two")

	actors, err := audit.Actors(ctx, ws)
	require.NoError(t, err)
	assert.Empty(t, actors)

	record := func(ws uuid.UUID, by *uuid.UUID) {
		require.NoError(t, audit.Record(ctx, &service.AuditEvent{WorkspaceID: ws, ActorID: by, Action: "secret.viewed", ResourceType: "secret"}))
	}
	record(ws, &ada.ID)
	record(ws, &bob.ID)
	_, err = testPool.Exec(ctx, "UPDATE users SET email = $1 WHERE id = $2", "new"+ada.Email, ada.ID)
	require.NoError(t, err)
	time.Sleep(time.Millisecond)
	record(ws, &ada.ID)
	record(ws, nil) // the system
	record(other, &eve.ID)

	actors, err = audit.Actors(ctx, ws)
	require.NoError(t, err)
	assert.ElementsMatch(t, []service.AuditActor{
		{ID: ada.ID, Email: "new" + ada.Email}, {ID: bob.ID, Email: bob.Email},
	}, actors)
}
