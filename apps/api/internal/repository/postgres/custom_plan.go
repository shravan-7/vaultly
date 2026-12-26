package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/database/sqlc"
)

// customPlan has Postgres plan its queries for the values they're sent with,
// each time. Otherwise, after five runs on a connection it may settle for one
// plan for any values. For a query with optional filters ("$1 IS NULL OR ...")
// that plan expects almost no rows, so it looks cheap and is slow: the share
// links took three times as long. Planning costs a millisecond or two, so it's
// only for queries like that.
type customPlan struct{ sqlc.DBTX }

func customPlanQueries(ctx context.Context, pool *database.Pool) *sqlc.Queries {
	if tx, ok := txFromContext(ctx); ok {
		return sqlc.New(customPlan{tx})
	}
	return sqlc.New(customPlan{pool})
}

// Query runs sql without a named prepared statement, whose plan would be kept.
func (c customPlan) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return c.DBTX.Query(ctx, sql, append([]any{pgx.QueryExecModeCacheDescribe}, args...)...)
}
