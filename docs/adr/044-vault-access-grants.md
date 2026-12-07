# ADR 044 — Vault access grants

**Status:** Accepted
**Date:** 2026-12-07
**Context:** API Service / Web
**Extends:** ADR-042 (workspace role permissions)

## Context

Until Milestone 3, every member of a workspace could open every vault in it.
The role matrix (ADR-042) decided what someone may do, but not where. PRD §3
calls for per-vault access: members and viewers reach only the vaults they've
been given, and owners and admins manage who has what, permanently or for a
limited time. Access requests (3.2), expiry housekeeping (3.3) and the
access review (3.4) all build on the same grant.

## Decision

1. **Roles stay the ceiling; vaults narrow them.** Owners and admins open
   every vault, so they never hold grants (granting to one is 422). Members
   and viewers open a vault only with a live grant: a `vault_memberships`
   row that is unrevoked and whose `expires_at` (if any) hasn't passed. A
   grant never widens a role: a viewer with a grant still can't reveal. The
   roles that open every vault are those with the new `manage_vault_access`
   permission (owner, admin).

2. **One access predicate, in the database.** `can_open_vault(vault_id,
   user_id)` (migration 000020) is the rule. It checks the person's live
   membership: owner or admin, or a live grant. The service's per-request
   check uses it, and so does every workspace-wide read that could otherwise
   reveal a locked vault's contents:
   - the vault list (`access` per vault, and `secretCount` hidden when it's
     `none`);
   - tags;
   - the share link list;
   - the workspace's `secretCount`;
   - the public share link lookup and view: a link serves its secret only
     while its creator can still open the vault. A link therefore never
     outlives its creator's access, even when a time-limited grant runs out
     and no job has run yet.

   Expiry is part of the predicate, so access ends at the instant
   `expires_at` passes. 3.3's job only cleans up and sends email; a stalled
   worker can delay those, never the lockout.

3. **`openVault` guards everything inside a vault.** It is `requirePermission`
   plus the access check. Every secret, version and share-link action on a
   vault calls it in place of the old vault lookup:
   - the role check runs first (`forbidden`);
   - a vault outside the workspace is still `404 not_found` (ADR-031);
   - a vault the caller can see but not open is `403 vault_access_denied`.

   The integration suite runs every vault route for each role, with no
   grant, an expired grant and a revoked grant, as the backstop.

4. **One unrevoked grant per person per vault, enforced by the database.**
   The unique index covers `revoked_at IS NULL`. It can't include expiry
   (Postgres refuses `now()` in an index predicate), so granting again over
   an expired but uncleaned grant revokes it in the same transaction. Rows
   are never deleted, and a guard trigger lets only `expires_at` and
   `revoked_at` change; a revoked grant is final.

5. **Losing access ends the person's share links into the vault.** A link
   would otherwise keep serving a secret on behalf of someone who can no
   longer open it. The share link is revoked in the same transaction, with a
   `share_link.revoked` event giving the reason:
   - revoking a grant: `vault_access_revoked`, for links into that vault;
   - removing a member, or a member leaving: their links and all their
     grants (Slice 2.6's removal path);
   - demoting an owner or admin to member or viewer: `role_changed`, for
     links into the vaults the new role can't open (`can_open_vault`, read
     after the role change in the same transaction).

6. **Races are closed with row locks, in one order: membership, then
   grant.** Granting, revoking, role changes and member removal all take
   them in that order, so a grant can't land on someone being removed.
   Creating a share link takes both as share locks in the same order, then
   re-checks `can_open_vault` under them before inserting. A concurrent
   revoke, removal or demotion either waits and then revokes the new link,
   or committed first and the creation fails with `vault_access_denied`.

7. **Nobody loses access on deploy.** The migration grants every live member
   and viewer a permanent grant to every live vault, with the owner as
   granter. New vaults start with no grants.

8. **Audit.** Each event is recorded on the vault:
   - `vault.access_granted`: who, and the expiry;
   - `vault.access_revoked`: who, and how many share links went with it.

   Member removal records `revokedVaultGrants`.

## Consequences

- Granting is explicit work for admins: someone joining a workspace sees the
  vault list but opens nothing until granted. 3.2's access requests make
  that self-service.
- Each request inside a vault runs one more indexed query (the access check
  replaces the vault lookup, so the count is unchanged).
- A promotion to owner or admin revokes the person's grants
  (`revokedVaultGrants` on `member.role_changed`), so a later demotion
  starts from none rather than silently restoring old access.
- The web app mirrors the permission (`manage_vault_access`). It treats a
  `403 vault_access_denied` on an open page as "access ended": it refreshes
  the vault and says "You no longer have access to this vault".
