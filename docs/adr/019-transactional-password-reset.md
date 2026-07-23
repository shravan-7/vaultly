# ADR 019 — Transactional password reset (the Transactor seam, second site)

**Status:** Accepted
**Date:** 2026-07-23
**Context:** API Service

## Context

`UserService.ResetPassword` runs a four-write cascade: update the user's
password, mark the consumed reset token used, revoke the user's remaining reset
tokens, and revoke all refresh tokens (ending every session, per SECURITY.md
§3.5). Until this ADR the four writes were independent store calls, and every
failure after the password change was swallowed with `logger.Warn` — the password
still changed. That is the exact class of defect ADR-017 closed for refresh-token
rotation, where a crash or issue-error between two writes could leave the system
in an inconsistent state.

The concrete failure modes:

- The process dies after `UpdateUserPassword` but before `MarkUsed`. The reset
  token stays valid and can be redeemed again — by an attacker who intercepted
  the emailed link — to change the password a second time.
- The refresh-token revocation fails. Per SECURITY.md §3.5 a password change must
  invalidate every session; with the failure swallowed, active refresh tokens
  keep working against the new password.

ADR-017 anticipated this. Its "Out of scope" named it directly:

> `userStore` / `singleUseTokenStore` adopting the `queries(ctx)` resolver —
> they have no tx caller today; adopt when they join a transaction.

`ResetPassword` is that transaction. This ADR closes ADR-017's deferred item.

## Decision

Make the password-reset cascade atomic by reusing the `service.Transactor` seam
ADR-017 introduced — no new abstraction. Four decisions:

1. **Make `userStore` and `singleUseTokenStore` tx-aware.** Both now hold the
   pool and resolve `queries(ctx)` per call — a transaction-bound `sqlc.New(tx)`
   when the context carries one (inside `RunInTx`), else the pool-bound
   `sqlc.New(pool)`. This is the `refreshTokenStore` pattern verbatim; their
   `service.UserStore` / `service.SingleUseTokenStore` interfaces are unchanged.
   The transaction stays an internal detail of the postgres adapter; the service
   and the in-memory mock never see one.

2. **Add a `Transactor` dependency to `UserService`.** `NewUserService` gains a
   `tx Transactor` argument, alongside the existing `Transactor` on
   `RefreshTokenService`. In production both receive the same
   `postgres.NewTransactor(db)` — one transactor, two consumers — so a future
   operation spanning both services could share it. Touches `cmd/api/main.go`
   (wiring now lives in a `newServices` helper) and the two test helpers.

3. **Wrap the four writes in `RunInTx`; reads and the hash stay outside.** Inside
   the transaction: `UpdateUserPassword` → `MarkUsed` → `RevokeAllForUser(reset)`
   → `RevokeAllForUser(refresh)`. The refresh revoke forwards the tx context to
   the already-tx-aware `refreshTokenStore`, so it enlists in the same
   transaction. Outside: the opaque-token hash, the `GetActiveByHash` lookup, and
   the (slow, memory-hard) Argon2id `Hash`. They make no writes, and running
   Argon2id while holding a transaction open would pin a connection for tens of
   milliseconds for no benefit — the same reasoning ADR-017 applied to keeping
   the read lookup out of the rotation tx.

4. **Failures roll back; they are no longer swallowed.** Every write inside the
   tx returns its error; `RunInTx` rolls back on any non-nil return. This is the
   intended behavior change: previously a token-mark or revocation failure was
   logged and the password still changed; now such a failure rolls back the
   password change too. That *is* the atomicity requested — a password change
   never lands without its token invalidation and session revocation.

## Consequences

- **The spec violation is closed.** Password reset is atomic: a crash or
  write-error anywhere in the cascade rolls back, so a changed password is never
  left with a still-valid reset token or lingering sessions (SECURITY.md §3.5).
- **All three stores are now tx-aware.** ADR-017's deferred item is satisfied;
  the `queries(ctx)` resolver is uniform across `userStore`,
  `singleUseTokenStore`, and `refreshTokenStore`.
- **The rollback guarantee is tested.** `TestResetPassword_RollsBackAcrossStores`
  in `internal/repository/postgres/transactor_test.go` drives the real
  `UserService.ResetPassword` against Postgres, forces the session-revocation
  write to fail, and asserts the password is unchanged and the reset token still
  active — proving the earlier writes (across `userStore` and
  `singleUseTokenStore`) rolled back in the same transaction.
- **Behavior change: swallowed failures now fail the reset.** A revocation that
  could not complete now returns an error to the caller instead of silently
  succeeding with a partial state. Operationally this is correct: the previous
  "succeed anyway" path was the defect. Callers already surface service errors
  through `httperr.FromService` (ADR-016).
- **Trade-off: the tx is implicit.** Same as ADR-017 — a reader of a store call
  inside `RunInTx` cannot see the transaction on the call itself; it rides on the
  context. Accepted as the idiomatic pgx pattern and bounded to the unexported
  `queries(ctx)` helper.
- **`NewUserService` gained a `Transactor` argument.** Touches `main.go` and the
  service/handler test helpers.

## Alternatives considered

- **Keep swallowing failures (status quo).** Rejected: that *is* the defect. A
  password change paired with a live reset token or unrevoked sessions is the
  security gap this ADR exists to close.
- **Wrap only the password update + token mark, leave revocation best-effort.**
  Rejected: SECURITY.md §3.5 names session revocation as part of a password
  change, so a partial transaction would re-introduce the same class of
  inconsistency this ADR removes — just at a different seam.
- **Transaction lifecycle on the stores / explicit `pgx.Tx` params.** Rejected
  for the same reasons as ADR-017: it fattens the narrow store ports and forces
  the in-memory mock to fake transactions it cannot honour.
- **`SELECT ... FOR UPDATE` on the reset token row.** Out of scope: that addresses
  concurrent-use of one reset token (a race), a different threat from the
  partial-write consistency this ADR targets.

## Out of scope

- **`VerifyEmail` has the same swallow-on-failure shape** (`VerifyUserEmail` +
  `MarkUsed`, with `MarkUsed` failures logged and ignored). It is lower severity
  — a verification re-use is idempotent against an already-verified email — and
  out of scope for this ADR. It is the natural next site for the same treatment.
- **`SELECT ... FOR UPDATE`** for concurrent-use robustness (see above).

## References

- `docs/SECURITY.md` §3.5 (Token Revocation — "User changes password")
- [ADR 017 — Atomic refresh rotation](017-atomic-refresh-rotation.md) — the
  `Transactor` seam; this ADR closes its deferred "adopt `queries(ctx)` in
  `userStore` / `singleUseTokenStore`" item
- [ADR 013 — UserRepository segregation](013-user-repository-segregation.md) —
  the narrow stores this ADR makes tx-aware
- [ADR 018 — Argon2id password hashing](018-argon2id-password-hashing.md) — the
  slow `Hash` that motivates keeping it outside the tx
- Port: `apps/api/internal/service/{transactor,user}.go`; tx-aware stores
  `internal/repository/postgres/{user_store,single_use_token_store}.go`;
  integration test `internal/repository/postgres/transactor_test.go`
