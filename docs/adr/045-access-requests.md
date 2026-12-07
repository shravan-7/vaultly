# ADR 045 — Access requests

**Status:** Accepted
**Date:** 2026-12-07
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access grants), ADR-040 (email delivery)

## Context

After Slice 3.1, members and viewers open only the vaults they've been
granted, and only owners and admins grant. Someone who needs a vault had no
way to ask inside the product. PRD §11 describes a request and approval
workflow.

## Decision

1. **A request records who asked and who decided; the grant decides
   access.** `access_requests` (migration 000021) holds the requester, the
   vault, an optional message, the status and the decision. Approval creates
   a grant (ADR-044) in the same transaction, and the grant points back at
   the request (`vault_memberships.access_request_id`). Revoking a grant
   directly doesn't rewrite the request's history.

2. **States.** The request starts `pending`. From there it becomes
   `approved`, `rejected` or `withdrawn`. An `approved` request becomes
   `expired` when its time-limited grant runs out (Slice 3.3, ADR-046). The PRD's
   separate `ACTIVE` state is folded into `approved`: a permanent approval
   simply has no expiry. `withdrawn` is added to the existing
   `access_request_status` enum.

3. **Races.** Each transition is a guarded update (`WHERE status =
   'pending'`), so two reviewers acting at once can't both win. The loser
   gets 409. A partial unique index keeps one pending request per person per
   vault.

   Approval works in this order:
   1. It locks the requester's membership and grant, in the
      membership-then-grant order of ADR-044 §6, and makes the grant.
   2. Only then does it store the decision, so the request records the
      access that was actually given. Someone who already had access keeps
      their existing grant, and the request records that grant's expiry, not
      the one asked for.

   If another reviewer decided first, the guarded update fails and
   everything rolls back, grant included. A requester who left in the
   meantime gets 422, which also rolls back.

4. **Who.** Any member or viewer may ask for a vault they can't open.
   Owners and admins can open every vault, so they never need to ask (422).
   Owners and admins (`manage_vault_access`) see the workspace's requests
   and decide. Everyone else sees only their own, and only the requester can
   withdraw.

5. **Email, without the requester's words.** Requests use the sealed outbox
   (ADR-040), queued after commit. A failure to queue an email is logged, and
   the decision stands:
   - every owner and admin is told of a new request;
   - the requester is told of an approval (with the expiry) or a rejection
     (with the admin's reason).

   The requester's message never goes in an email. Admins read it in the
   app, so the feature can't be used to send arbitrary text from Vaultly's
   address. Vault and workspace names, set by the workspace's admins, are
   capped in length, as invitations do (ADR-043).

6. **A per-person budget** of 20 new requests an hour, counted in the
   database, stops anyone using requests to flood admins' inboxes. It is a
   soft cap: the count isn't locked, so a burst of parallel requests can go
   slightly over. The one-pending-per-vault index still bounds the total.

7. **Dropped: "requests against expired secrets are blocked"** (PRD §11.2).
   A request is for a vault, not a secret. A vault whose secrets have all
   expired is still a vault someone may need.

8. **Audit:** `access.requested` (with the message), `access.approved`
   (`expiresAt`, `grantCreated`), `access.rejected` (`reason`) and
   `access.withdrawn`. Each is recorded on the request, with the vault and
   the requester in its metadata. The grant itself is also recorded as
   `vault.access_granted`, with `accessRequestId`.

## Consequences

- Pending requests from someone who has left the workspace stay in the table
  but are left out of the queue, since nobody can act on them.
- Slice 3.3's expiry job can find the request behind an expiring grant
  through `access_request_id`.
