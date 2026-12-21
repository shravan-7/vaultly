# ADR 071 — Instance administration

**Status:** Accepted
**Date:** 2026-12-21
**Context:** API, web, operator tooling (Slice 9.3)
**Builds on:** ADR-035 (append-only audit log), ADR-039 (the owner/app role split), ADR-051 (re-verification), ADR-052 (owners and admins need two-factor), ADR-056 (self-hosted, first account), ADR-064 (the instance audit log and the operator's two-factor reset)

## Context

A self-hosted instance has accounts that belong to no workspace in
particular. Until now only the operator, with a shell and the database
owner's credentials, could help someone locked out (ADR-064), and nobody
could stop an account from signing in. Teams want that from the app,
without the people who do it gaining access to anyone's secrets.

## Decision

1. **An instance-admin flag on the account.** `users.is_instance_admin`
   (migration 000042). The instance's first live account is its admin,
   decided in the insert itself under the signup lock (ADR-056), so two
   first accounts can't both be; an instance upgraded to this release
   makes its earliest live account the admin. Admins promote and demote
   others. `migrate make-admin -email ...`, run as the owner, is the way
   back when none is left (the last one deleted their account); it also
   enables the account if it was disabled. Service accounts can be
   neither admins nor disabled (a check constraint).

2. **It grants nothing in a workspace.** The flag isn't read by the
   workspace or vault permission checks. An admin who isn't a member of a
   workspace can't see it, its vaults or its secrets. The admin area shows
   accounts (email, name, how they sign in, second factors, last seen,
   workspace names), the settings in effect and the worker's health.

3. **Protected like an owner.** The admin area is people-only, and needs
   two-factor on the admin's account (as ADR-052 asks of owners). Every
   change to an account needs a recent re-verification (ADR-051), and the
   web app asks for a typed confirmation before a two-factor reset. An
   admin can't act on their own account here, and can't disable or reset
   another admin: they demote them first, so it takes two recorded steps.
   Admin changes take a transaction-scoped advisory lock and read the
   actor and target again under it, so they run one at a time: a disable
   racing a promotion can't leave a disabled admin, and two admins demoting
   each other leave one.

4. **Disabling is immediate and total.** `users.disabled_at` is set in the
   same transaction that ends every session. The per-request revocation
   query refuses every access token of a disabled account, whenever it was
   issued; the refresh-token insert inserts nothing for one, so no way in
   (password, a provider, two-factor, the CLI, refresh) can make a
   session. Sign-in says the account is disabled only after the password
   or provider has proved who it is. Workspaces, memberships and secrets
   are left as they are.

5. **The instance audit log, written through a function.** The app role
   still may not `INSERT` into `instance_audit_logs`. It calls
   `record_instance_admin_action(actor, action, target, metadata)`, an
   owner-defined `SECURITY DEFINER` function with a fixed `search_path`,
   which refuses an actor who isn't a live, enabled instance admin and
   takes the actor's label and the target's email from `users` itself.
   The operator's commands keep inserting as the owner. A reset by an
   admin is recorded like the operator's, and each of the person's
   workspaces gets the system event with `by: instance admin`.

6. **Settings shown by allowlist.** The settings view is built from named
   fields (version, web address, sign-up mode and domains, sign-in
   providers, mail driver, sender and SMTP host, export storage and
   bucket, trash retention, active key id); no key, password, token,
   client secret or connection string is read. A unit test sets every
   secret field and checks none appears. The version comes from the image
   build (`-X .../buildinfo.Version`).

7. **Job health from the queue.** The API reads asynq's state in Redis
   through its own client: the running workers, each queue's backlog,
   retries, tasks that failed every retry and today's counts, and when
   each periodic job last ran and runs next. No task payload is read.

## Consequences

- Whoever is an instance admin can lock anyone else out, and an admin
  whose account is taken over can too; that's why two-factor and
  re-verification guard it, why another admin needs two steps, and why
  every act is in a log nobody can edit.
- An admin can see who has an account and which workspaces they're in.
  Workspace names aren't secret here; their contents stay closed.
- If every admin is deleted, the operator restores one with
  `migrate make-admin`.
- If every account is deleted, the instance is set up again by the next
  one to register, whatever the sign-up mode (ADR-056), and that account
  is its admin. There's nobody left for it to administer, but an operator
  who means to keep an instance closed should keep an account on it.
- The instance log still has no retention; 10.4's will cover it.
