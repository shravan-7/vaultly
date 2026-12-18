# ADR 062 — Account self-service and deletion as a tombstone

**Status:** Accepted
**Date:** 2026-12-18
**Context:** API, Web (Slice 7.2)
**Builds on:** ADR-035 (append-only audit log), ADR-039 (immutable versions), ADR-040 (account emails), ADR-051 (re-verification), ADR-053 (sign-in providers), ADR-056 (signup modes)

## Context

Until now a person could see their name and email but change neither, and
could change their password only through "forgot password". Nobody could
delete their account. Four changes were missing: the name, the password,
the email, and deletion.

Deletion is the hard one. The `users` row is referenced from everywhere:
vaults, secrets, secret versions (immutable, ADR-039), share links, grants,
access requests, invites and the audit log. Deleting the row would mean
cascading through records that are meant to last, or nulling foreign keys
that are `NOT NULL` by design. Keeping the row as it is would keep the
person's address and their ways of signing in.

An account also belongs to no workspace, while the audit log is per
workspace (ADR-035).

## Decision

1. **Name, password and email are the person's own to change.**
   `PATCH /users/me` sets the name. `POST /users/me/password` and
   `POST /users/me/email` need a recent re-verification (ADR-051), like
   deleting the account (`DELETE /users/me`). The name is not sensitive;
   the other three hand over or end the account.
2. **A password change ends every session**, this one included, and the
   response is a fresh sign-in for the caller (as two-factor changes do,
   ADR-049). The owner is emailed. An account made with Google or GitHub
   sets its first password the same way.
3. **An email change waits for the new address.** A link goes to the new
   address (`email_change_tokens`, migration 000036: single use, 24 hours,
   only its hash stored, a new request retires the old link). Following it
   sets the address, marks it verified, and tells the old address where the
   account went. A taken address is refused up front with
   `409 email_taken`; registration already says the same, so it reveals
   nothing new, and the person has to be signed in and re-verified to ask.
   The new address must pass `SIGNUP_ALLOWED_DOMAINS` (ADR-056); the
   signup mode doesn't apply to an account that exists. Sessions carry on,
   and Google and GitHub keep signing in: they're linked by the provider's
   subject, never by address (ADR-053).
   The current address is told as soon as a change is asked for, and the
   link dies with the sessions: anything that ends every session (a
   password change or reset, signing out everywhere, theft detection) also
   retires pending email-change links. Otherwise someone who briefly held
   a session could ask for a link to their own address and follow it after
   the owner had changed the password, then reset it to take the account.
   The new address must still pass `SIGNUP_ALLOWED_DOMAINS` when the link
   is followed.
4. **Deleting is a tombstone, not a row delete.** The row stays, so
   everything that points at it stays valid. In one transaction:
   - It is refused (`409 owns_shared_workspace`, naming them) while the
     person owns a workspace someone else belongs to. They transfer it
     first (Slice 2.7). The owner's workspaces are locked `FOR UPDATE`
     before the check, and joining a workspace takes `FOR SHARE` on it, so
     nobody can join between the check and the delete.
   - A workspace they own alone is deleted with the account, after their
     share links in it are revoked.
   - In every other workspace their membership ends as if they'd left
     (`user.deleted`), and their grants, share links and open invites end
     with it.
   - Their pending access requests are withdrawn, and every session ends.
   - Last, the row is erased: `deleted_at` set, email emptied, name set to
     "Deleted user", and the password, avatar, two-factor secrets, backup
     codes, linked providers, saved filters and pending links removed.
   The address is free to register again at once: the unique index on
   `users.email` only covers live rows. The old address is told.
5. **Everyone else sees "Deleted user".** Where a name is shown, the
   tombstone's name says it. Where only an email was shown (a version's
   author, who granted access) the query returns "Deleted user" for a
   tombstoned row. The audit log is the exception: its `actor_email` is a
   snapshot taken when the event was recorded, and stays.
6. **Account changes are audited in every workspace the person belongs to**
   (`user.password_changed`, `user.name_changed`, `user.email_changed`,
   `user.deleted`), actor the person, with the old and new values where
   they're not secret. The people who share secrets with someone see when
   that person's identity changes.

## Consequences

- No foreign key changes, and no history is rewritten: versions, share
  links and the audit log still name the account they always did.
- A deleted person can't be told apart from another deleted person in the
  app. The audit log, which keeps their address as recorded, can.
- Vault exports they asked for stay until the worker deletes them after 7
  days; only the requester could download them, and the requester can no
  longer sign in. One still being built reads as gone, so no email goes to
  the erased address.
- In a workspace they owned alone, their own membership row isn't ended:
  the workspace is deleted, which makes everything in it unreachable.
- Their refresh tokens are deleted, not only revoked, so the addresses and
  browsers their sessions recorded go too.
- An instance whose every account was deleted is set up again by the next
  sign-up: tombstones don't count as accounts (ADR-056).
- The instance operator can't undo a deletion. Backups can.

## Alternatives considered

- **Delete the row and cascade.** Rejected: it would delete versions and
  share links that are meant to last, and the audit log's `actor_id`
  would lose its target.
- **Keep the row and only block sign-in.** Rejected: the person asked to be
  removed; their address, name and credentials would stay.
- **A separate per-user audit log** for account events. Deferred: the
  instance audit log that Slice 7.4 adds is the natural home for events
  without a workspace; until then, the workspaces the person shares are
  who needs to know.
