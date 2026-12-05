package service

import "context"

// Transactor runs a function within a single database transaction.
//
// The transaction is committed when fn returns nil and rolled back otherwise
// (including on a panic). It is the seam through which a service-layer
// operation that spans multiple writes expresses atomicity: the caller wraps
// its writes in RunInTx, and the adapter (postgres) owns BEGIN/COMMIT/ROLLBACK
// and propagates the transaction through the context so every store call made
// inside fn enlists in it.
//
// This is the codebase's first transaction boundary. It exists because
// refresh-token rotation must revoke the old token and issue its replacement
// within one transaction (SECURITY.md §3.2 step 3 — "within the same
// transaction"); previously those were two independent store calls, so a crash
// or issue-error between them could leave a user with a revoked token and no
// replacement. Future multi-write operations (e.g. vault creation paired with
// an audit-log row) reuse the same seam.
//
// Nesting joins: if ctx already carries a transaction, RunInTx runs fn inside
// it rather than starting a second one, and the outermost call alone commits
// or rolls back (ADR-025). This lets a self-contained operation such as
// SessionRevoker.RevokeAllForUser be atomic when called on its own and still
// enlist in a larger cascade (password reset) when called from one.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}
