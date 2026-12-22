package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/service"
)

// txKey is the context key under which the active transaction is stashed by
// RunInTx and read by tx-aware stores. It is an unexported struct type so the
// key cannot be forged outside this package — the transaction stays an internal
// detail of the postgres adapter; the service layer and the in-memory mock
// never see a transaction.
type txKey struct{}

// withTx returns ctx carrying tx, so store calls made with the returned context
// enlist in the transaction.
func withTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// txFromContext reports the transaction stashed on ctx, if any.
func txFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}

// transactor is the postgres adapter for service.Transactor. It begins a real
// transaction over the pool, propagates it through the context, and commits or
// rolls back.
type transactor struct {
	pool *database.Pool
}

// NewTransactor returns a service.Transactor backed by the given pool.
func NewTransactor(pool *database.Pool) service.Transactor {
	return &transactor{pool: pool}
}

// RunInTx executes fn inside a single transaction. fn receives a context that
// carries the transaction, so any tx-aware store call it makes enlists in it.
// The transaction commits iff fn returns nil; any error or panic rolls back.
//
// If ctx already carries a transaction, fn joins it: no new BEGIN, and the
// outermost RunInTx alone commits or rolls back. An error from fn propagates
// to that outer call, which rolls the whole thing back (ADR-025).
//
// The committed flag keeps Rollback from being called after a successful
// Commit (which would return ErrTxClosed) — every error path is therefore
// explicit rather than discarded, satisfying errcheck without suppression.
func (t *transactor) RunInTx(ctx context.Context, fn func(context.Context) error) (err error) {
	if _, inTx := txFromContext(ctx); inTx {
		return fn(ctx)
	}

	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		// fn failed or panicked, or Commit failed: roll back. A rollback error
		// is real but must not mask the error already in flight — surface it
		// only when none is. ErrTxClosed is benign (the transaction already
		// ended, e.g. after a failed Commit the server has rolled back).
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) && err == nil {
			err = fmt.Errorf("rollback transaction: %w", rbErr)
		}
	}()

	hooked, afterCommit := service.WithAfterCommit(ctx)
	if fnErr := fn(withTx(hooked, tx)); fnErr != nil {
		return fnErr
	}

	commitErr := tx.Commit(ctx)
	if commitErr != nil {
		return fmt.Errorf("commit transaction: %w", commitErr)
	}

	committed = true
	afterCommit()
	return nil
}
