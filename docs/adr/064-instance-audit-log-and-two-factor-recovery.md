# ADR 064 — The instance audit log, and two-factor recovery by the operator

**Status:** Accepted
**Date:** 2026-12-18
**Context:** API, operator tooling (Slice 7.4)
**Builds on:** ADR-035 (append-only audit log), ADR-039 (the owner/app role split), ADR-049 (two-factor), ADR-052 (owners and admins need two-factor), ADR-058 (`migrate rotate-keys`)

## Context

Someone who has lost their authenticator and their backup codes can't sign
in, and a self-hosted instance has no support desk. Two-factor belongs to
the account, not to a workspace: anyone can invite anyone, so a workspace
owner or admin must never be able to strip someone's second factor. The
operator already holds the instance's keys and database, so recovery is
theirs. It needs a record, but it belongs to no workspace, and the audit
log is per workspace (ADR-035).

## Decision

1. **An instance audit log.** `instance_audit_logs` (migration 000038)
   records what the operator, and later instance admins (Slice 9.3), do to
   accounts: an actor label (and an admin's user id, when there is one),
   the action, the target account and its email at the time, and metadata.
   A trigger refuses `UPDATE`, `DELETE` and `TRUNCATE` for every role, the
   owner included. The app role may only `SELECT` it (`app-role.sql`); the
   operator's commands write it as the owner. Slice 9.3 will write it from
   the app through an owner-defined function, not by granting the app
   `INSERT`.
2. **`migrate reset-2fa -email ...`**, run as the owner like `rotate-keys`.
   It shows the account and what will be turned off, and asks the operator
   to type the address back (`-yes` skips it). In one transaction it turns
   off the authenticator and email codes, deletes the backup codes, ends
   every session (which also retires pending email changes, ADR-062),
   records the reset in the instance log with "operator (migrate
   reset-2fa)" as the actor, and records a system `user.two_factor_reset`
   event in each of the person's workspaces, so their owners see it. It
   then emails the person, when the command has Redis, `APP_WEB_URL` and
   the master key; otherwise it says to tell them directly.
3. **Owners and admins set it up again at once.** Nothing new: the gate
   from ADR-052 sends anyone who must have two-factor and hasn't to set
   it up before anything else.
4. **Identity is checked out of band.** The command can't know who asked.
   The docs (SECURITY.md §4.4, SELF_HOSTING.md §11) tell the operator to
   confirm the request through a channel they already trust first.

## Consequences

- Whoever can run `migrate` as the owner can turn anyone's two-factor
  off. That person can already read the database and the keys; the log
  makes it visible, and the owner can't erase the entry.
- The instance log has no retention yet; 10.4's retention will cover it.
