# ADR 099 — What a disabled account left behind stops too

**Status:** Accepted
**Date:** 2026-12-25
**Context:** API Service / Database
**Builds on:** ADR-044 (vault access), ADR-071 (instance administration), ADR-092 (secret requests)

## Context

Disabling an account ended its sessions and tokens at once. But it left the person's memberships as they
were, so links they had made and invites they had sent still worked. Whoever disables an account wants it
out, above all when someone else may have used it.

## Decision

1. **A disabled account opens no vault.** `can_open_vault` says so (migration 000071). Share links and links
   to send a secret already ask it about their maker, so they stop with the account.
2. **Its invites can't be accepted.** They answer as if they didn't exist.
3. **Whoever sends an invite again becomes its sender.** So another admin can keep one going.
4. **It gets no more emails about its workspaces.** They can name vaults and secrets.
5. **Enabling the account gives it all back,** except what has ended meanwhile. Nothing is revoked, because
   disabling is meant to be undone.

## Consequences

- The access check reads the account too, by its primary key.
- Service accounts and webhooks belong to the workspace, not to who made them, so they keep working. After a
  break-in, an owner or admin should look through them.
- An account that has to go for good should be removed from its workspaces as well. That revokes its links
  and invites.
