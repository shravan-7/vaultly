# ADR 017 — Atomic refresh-token rotation (the Transactor seam)

**Status:** Accepted
**Date:** 2026-07-15
**Context:** API Service

> **Revision (2026-12-05), ADR-025.** Decision 3 kept the replay path's
> revoke-all outside a transaction because it was a single write. Replay now
> ends every session through `SessionRevoker`, which is two writes (refresh
> tokens and the access-token cutoff) inside its own `RunInTx`. `RunInTx` also
> gained join semantics: a nested call enlists in the caller's transaction
> instead of opening a second one.

## Context

SECURITY.md §3.2 step 3 mandates that refresh-token rotation revoke the old
token and issue its replacement **"within the same transaction."** ADR-013
revived the reuse-detection invariant and collapsed rotation into one deep
method — `RefreshTokenService.Rotate` over a narrow `RefreshTokenStore` — but
left the rotation itself non-atomic: `Rotate` called `RevokeRefreshToken` then
`Issue` as two independent store calls, with no transaction.

ADR-013 framed this as "deferred hardening ... parity with the prior
implementation." Re-derivation showed that framing was wrong. The spec names a
transaction explicitly; shipping without it is a **live spec violation**, in the
same class as the reuse-detection defect ADR-013 itself had just revived — and
ADR-013's own Decision 2 rejected "preserve broken behaviour" for that defect
on the grounds it would "codify the spec violation behind a new interface."
Three decisions later it did exactly that for atomicity, labelling it "parity."
The reasoning that made reuse detection non-deferrable made atomic rotation
non-deferrable too.

Two facts made this the right moment, not just the right thing:

1. **The first transaction in the codebase.** No `pgx.Tx` pattern existed (only
   sqlc's generated, uncalled `WithTx`). Whatever seam is chosen sets the
   precedent every future multi-write operation inherits.
2. **The cost had collapsed.** Before ADR-013, rotation was smeared across a
   17-method god-port; a transaction boundary would have sprawled. Now it is one
   method over one narrow store — the cheapest it will ever be.

## Decision

Introduce a service-layer `Transactor` port and propagate the transaction
through the context. Six decisions were locked (grilled to shared understanding
before code):

1. **Signature — `RunInTx(ctx, fn func(ctx) error) error`, error-only.**
   Out-parameters are captured by closure. Rejected: generic `RunInTx[T]` — one
   tx site today, one out-param; the type parameter widens the interface for a
   single consumer (the same YAGNI ADR-013 applied to generics).

2. **Scope — minimal; wrap only the two rotation writes.** `RunInTx` wraps
   `RevokeRefreshToken` + `Issue` (whose only store write is `CreateRefreshToken`;
   `opaquetoken.Generate` is pure CPU with no I/O, so holding the lock across it
   costs nothing). The read lookup and the malformed / not-found / expired
   branches stay outside (they make no writes). Rejected: whole-method tx —
   under READ COMMITTED it does not
   serialise concurrent rotations, so it is pure cost. `SELECT ... FOR UPDATE`
   would serialise (race-robust reuse detection) but is a separate feature;
   SECURITY.md §3.2 step 5 models the sequential replay case the current read
   already catches.

3. **Replay path — `RevokeAllForUser` stays outside the tx.** It is a single
   write, atomic on its own; wrapping it is cargo-cult transactionality that
   implies a multi-statement guarantee the branch cannot use.

4. **Mechanism — implicit context propagation.** `RunInTx` stashes the
   `pgx.Tx` on the context; tx-aware stores pull it off and build
   `sqlc.New(tx)`, else `sqlc.New(pool)`. The `RefreshTokenStore` interface is
   **unchanged**. Rejected: explicit `pgx.Tx` params — leaks a postgres type
   into the service port and forces the in-memory mock (which has no `pgx.Tx`)
   to accept a parameter it cannot honour, a lying interface.

5. **Store restructure — only `refreshTokenStore`.** It now holds the pool and
   resolves queries per call via a `queries(ctx)` method; `userStore` and
   `singleUseTokenStore` keep their pre-built queries until they join a tx. The
   context key (`txKey` / `withTx` / `txFromContext`) and the postgres
   `Transactor` impl are unexported in `package postgres` — the service and the
   mock never see a transaction.

6. **Testing — both tiers.** Tier 1 (mock): a recording transactor asserts
   `Rotate` wraps its writes in `RunInTx` and that the old token is revoked.
   Tier 2 (integration): `testcontainers-go` spins up a real Postgres, applies
   the embedded migrations, and proves a failed write rolls back (the old token
   stays valid) while a successful one commits. Rejected: abstracting the pool
   behind a fake-able interface — faking `pgx.Tx` is painful, widens the seam
   for one test, and still would not prove the two writes share one transaction.
   The rollback guarantee is not expressible through the mock; only a real
   database proves it.

## Consequences

- **The spec violation is closed.** Rotation is atomic: a crash or issue-error
  between revoke and issue rolls back, so a user is never left with a revoked
  token and no replacement (SECURITY.md §3.2 step 3).
- **The rollback guarantee is tested.** `internal/repository/postgres/transactor_test.go`
  exercises real `BEGIN` / `ROLLBACK` / `COMMIT` against Postgres — previously
  the property was asserted by nothing.
- **The first transaction pattern is established.** `service.Transactor` and the
  context-propagation mechanism are the reusable seam for every future
  multi-write operation (e.g. vault creation paired with an audit-log row).
- **The store interface is unchanged.** Zero store call sites change; the tx is
  an internal detail of the postgres adapter.
- **Trade-off: the tx is implicit.** A reader of `s.store.RevokeRefreshToken(ctx, …)`
  inside a `RunInTx` cannot see the transaction — it rides on the context.
  Accepted as the idiomatic pgx pattern and the price of keeping the port clean;
  bounded to one unexported helper.
- **Trade-off: `make ci` now spins up a Postgres container** (~2 s after the
  image is cached) for the integration test. Skipped cleanly when Docker is
  unavailable; CI has Docker.
- **`NewRefreshTokenService` gained a `Transactor` argument.** Touches
  `main.go` and the three test helpers that construct the service.

## Alternatives considered

- **Transaction lifecycle on the store (`BeginTx` / `Commit` / `Rollback`).**
  Rejected: fattens the narrow 4-method port ADR-013 carved; the mock would
  fake transactions it cannot honour. (Decision 4.)
- **A `RotateToken` store method doing revoke + create in one tx internally.**
  Rejected: the exact alternative ADR-013 Decision 6 rejected ("fattening the
  store adapter") — pushes rotation policy back into the adapter and
  re-implements it in the mock. (Decision 5.)
- **Explicit `pgx.Tx` params on store methods.** Rejected: couples the service
  port to a postgres type and lies to the mock. (Decision 4.)
- **Whole-method tx + `FOR UPDATE`.** Rejected for this PR: a different feature
  (race-robust reuse detection) needing a new sqlc query, beyond the atomicity
  mandate. (Decision 2.)

## Out of scope

- `SELECT ... FOR UPDATE` for race-robust (concurrent-use) reuse detection.
  SECURITY.md models sequential replay; the current read catches it. A separate
  hardening if the threat model expands.
- `userStore` / `singleUseTokenStore` adopting the `queries(ctx)` resolver —
  they have no tx caller today; adopt when they join a transaction.

## References

- `docs/SECURITY.md` §3.2 (Rotation flow, step 3)
- [ADR 013 — UserRepository segregation](013-user-repository-segregation.md) — rotation policy; its "deferred hardening" line is satisfied here
- [ADR 014 — JWT seam](014-jwt-seam.md) — consumer-side port precedent; also listed atomic rotation as deferred
- [ADR 016 — Handler error resolver](016-handler-error-resolver.md) — consumer-side port precedent
- Port: `apps/api/internal/service/transactor.go`; impls `repository/postgres/tx.go` and `repository/mock/transactor.go`; integration test `repository/postgres/transactor_test.go`
