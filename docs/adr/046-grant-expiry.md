# ADR 046 — Grant expiry

**Status:** Accepted
**Date:** 2026-12-07
**Context:** API Service / Worker / Web
**Builds on:** ADR-044 (vault access grants), ADR-045 (access requests), ADR-040 (email delivery)

## Context

A grant can be time-limited (ADR-044). Access already ends at the instant
`expires_at` passes, because `can_open_vault()` checks it on every request.
Until this slice nothing happened around that moment:

- the expired grant kept its row unrevoked;
- the share links its holder made slept rather than ended;
- the request that made the grant still read `approved`;
- nobody was told.

Admins also had no way to extend a grant short of revoking it and granting
again.

## Decision

1. **The job is housekeeping, not the boundary.** The worker runs
   `vault_access:expire` every minute (`CRON_VAULT_ACCESS_SCHEDULE`). A
   stalled worker delays the cleanup and the emails, never the lockout.

2. **Expiring a grant**, in one transaction per batch of 100:
   - revoke the grant;
   - revoke its holder's still-usable share links into the vault
     (`share_link.revoked`, `reason: vault_access_expired`);
   - move the request that made it (`access_request_id`) from `approved` to
     `expired`;
   - record `vault.access_expired` with the system as actor (no `actor_id`).

   The "access ended" email is queued after the batch commits.

   Approving or granting again before the job gets there expires the old
   grant the same way, in that transaction, without the email: the person
   is getting access back.

3. **Once each, even with overlapping runs.** Due grants are locked with
   `FOR UPDATE SKIP LOCKED`. Two workers split the work and never share a
   grant, and a grant an admin is changing right now is left for the next
   run. Warnings are claimed by a guarded update that sets `warned_at`
   (migration 000022), so each grant is warned of once. Emails go out after
   the claim commits: at most once. An email that fails to queue is logged
   and not retried.

   The job locks a grant, then its holder's share links. Removing a member,
   leaving and changing a role used to lock the links first and the grants
   after, which could deadlock against the job. They now lock the person's
   grants right after their membership, so every path takes membership,
   then grants, then links.

4. **The warning.** About an hour before a grant ends, its holder is
   emailed once. Grants that never lasted more than an hour aren't warned
   of: they were short on purpose, and the warning would arrive with the
   grant. Only live members of live vaults are warned or told.

5. **Changing a grant.** `PATCH /vaults/:id/access/:userId` with
   `{ "expiresAt": time | null }` extends or shortens a live grant, or makes
   it permanent. The field is required, so an empty body can't make a grant
   permanent by accident. It locks the membership, then the grant (the
   order of ADR-044 §6) and re-arms the warning.

   A grant that has already run out can't be changed (404). Its access
   ended, and giving it back is a new grant, which also keeps sleeping
   share links from waking. When a request made the grant, the request's
   `grant_expires_at` follows the change, so the requester sees when access
   now ends. Audited as `vault.access_changed` with `expiresAt` and
   `previousExpiresAt`.

6. **Emails** (sealed outbox, ADR-040) name the vault and workspace (capped
   in length) and link to the vault. Before expiry it opens; after, its
   locked page offers "Request again".

## Consequences

- The web app counts down the last hour ("Expires in 45 min"). A vault page
  left open re-checks just after its grant ends and locks itself.
- `vault_memberships` gains `warned_at` and a partial index on `expires_at`
  for unrevoked grants, which serves both of the job's scans.
- The job keeps no asynq retention: it runs every minute and is cheap when
  nothing is due.
