package mock

import "context"

// Transactor is a no-op service.Transactor for service-layer tests: it runs fn
// directly against the in-memory stores, with no transaction.
//
// It deliberately cannot model rollback — the in-memory stores mutate in place
// and have no transaction semantics. Atomicity is a property of the postgres
// adapter (the real transactor) and is covered by the integration tests in
// package postgres, not here. Service-layer tests assert the wiring — that the
// right writes happen inside RunInTx — not the rollback guarantee itself.
type Transactor struct{}

// NewTransactor returns a no-op Transactor.
func NewTransactor() Transactor {
	return Transactor{}
}

// RunInTx runs fn immediately, with no transaction wrapping.
func (Transactor) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
