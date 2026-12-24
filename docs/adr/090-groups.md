# ADR 090 — Groups

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access), ADR-046 (expiry), ADR-042 (removing people)

## Context

Vaults were given to one person at a time. Someone joining a team needed a grant for each of its
vaults, and someone leaving it had to lose each of them.

## Decision

1. **A group is people and vaults.** Everyone in it can open every vault in it, as their own role
   allows. Owners and admins manage groups. Members, viewers and service accounts can be in them;
   owners and admins open every vault anyway.
2. **A group's access is held as each person's own grant,** a `vault_memberships` row with a
   `group_id`, written and ended with the change to the group. Everything that reads grants
   (`can_open_vault`, the overview, the export) covers it without knowing about groups.
   The alternative was to join through the group at each check. That is one more path to get wrong
   in every query that decides who sees a secret, and it leaves no record of who could open what, when.
3. **Someone can hold several grants for a vault:** one of their own and one through each group. They
   can open it while any lasts. Share links they made into it end only when the last does.
4. **A grant through a group is ended in the group.** Revoking someone's own grant doesn't touch it, and
   the pages that list grants link to the group instead of offering to revoke.
5. **A group's grants don't expire.** Access for a time stays a grant of one's own.
6. **Leaving the workspace, or becoming an admin, takes someone out of its groups.** Coming back, or
   being demoted, starts with nothing, as for their own grants.
7. **Locks go membership, group, who is in it, grants, share links.** Someone being removed while
   their group gets a vault ends with nothing, whichever comes first.

## Consequences

- A group of 50 people with 40 vaults is 2,000 rows. Changes write them in one statement.
- An end date shows only when every grant for the vault has one, and is the latest. The "ends soon" and
  "ended" emails aren't sent while a group keeps the vault open.
- Each change to a group is audited on the group (`group.*`), not once per person and vault.
- Rolling back migration 000060 ends the access groups gave.
