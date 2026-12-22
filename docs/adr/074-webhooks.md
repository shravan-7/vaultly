# ADR 074 — Webhooks: an outbox on the audit log, signed, kept off the private network

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API, worker, web, database (Slice 10.2)
**Builds on:** ADR-035 (audit log), ADR-051 (re-verification), ADR-058 (key rotation), ADR-073 (notifications)

## Context

Teams want to hear about what happens in a workspace in their own systems.
That means Vaultly making requests to URLs its users choose, from inside
the operator's network, without losing events or leaking anything.

## Decision

1. **The events are the audit log's.** A webhook subscribes to audit
   actions, chosen one by one; new actions in later versions aren't added
   by themselves. Everything worth telling is already recorded there, and
   its rows never hold a secret's value, so neither do the requests. They
   do hold names, addresses, IP addresses and secrets' labels.
2. **A trigger on `audit_logs` queues the deliveries**, one row per webhook,
   in the event's own transaction. An event and its deliveries commit or
   roll back together, and nothing that writes an audit entry can forget
   them, the database's own functions included.
   - The payload is built from the audit entry when it's sent, not copied.
   - Webhooks are soft-deleted: queueing must never fail an event's
     transaction because a webhook is being deleted.
3. **The worker polls that table** every two seconds rather than using
   asynq: Postgres already holds the queue, and Redis may lose one. Any
   number of workers can claim, each with 50 deliveries on their way at most.
   Of all those on their way, five may be one webhook's and ten one
   workspace's, and a slot that frees up is filled at once, so slow
   receivers hold up only their own. A claim is a two-minute lease.
   - Delivery is **at least once**, in no promised order. Every attempt
     for an event carries the same `webhook-id`.
   - Any 2xx is success. Anything else is retried after 30 s, 2 min,
     10 min, 30 min, 1 h, 3 h and 6 h (each ± 20%), then it has failed.
4. **A webhook that keeps failing is turned off**: when a delivery runs out
   of attempts and nothing has succeeded for three days, or at once on
   `410 Gone`. An answer from a URL replaced since doesn't count. What's
   queued is dropped, the owner and admins are notified
   (a new kind, `webhook_disabled`), and the audit log records it.
5. **Requests are signed as in the Standard Webhooks specification**
   (`webhook-id`, `webhook-timestamp`, `webhook-signature`, HMAC-SHA256
   with a `whsec_` secret), so receivers can use an existing library. The
   secret is shown once and can be replaced; the old one stops at once.
6. **The URL and the secret are sealed with the master key.** Many
   receivers' URLs are credentials. Only the host is shown, logged and
   audited. `migrate rotate-keys` re-encrypts them.
7. **Requests reach only the public internet, over https**, unless the
   operator lists networks in `WEBHOOK_ALLOWED_NETWORKS`.
   - The address is checked as the connection is made, on the IP the name
     resolved to. Checking earlier would leave time for the name to change
     (DNS rebinding).
   - Refused: loopback, private, link-local (cloud metadata), carrier-grade
     NAT, multicast, reserved and documentation ranges, and all IPv6 outside
     `2000::/3`, which holds the forms that embed an IPv4 address.
   - A refused address and a name that doesn't exist get the same answer, so
     it can't be used to list the names inside the network.
   - Redirects aren't followed and `HTTP_PROXY` is ignored: both would
     connect somewhere that wasn't checked.
   - `http://` works only to the listed networks.
8. **Owners and admins manage them**, never a service token. Creating,
   changing and replacing the secret need recent re-verification: a webhook
   is a standing export of the audit log. At most 20 per workspace.
9. **The last 50 deliveries are shown** with the status and the first
   1,024 bytes of the response, and can be sent again. The worker deletes
   them after 30 days.

10. **A webhook belongs to the workspace**, not to who made it, as service
    accounts do: it stays when they leave, or an integration would stop with
    a person. Every admin sees it and who made it, and should look at them
    when an admin leaves. A deleted workspace's last event is its deletion;
    its webhooks go 30 days later.

## Consequences

- Each audit entry costs one more indexed query. With no webhooks it finds
  nothing and stops.
- A response's first kilobyte is shown to the workspace's admins. With
  `WEBHOOK_ALLOWED_NETWORKS` set, that includes responses from inside those
  networks: list only what every workspace's admins may reach.
- An operator who must send through a proxy can't yet.
- Chat formats (Slice 10.3) are another way to write the body of the same
  deliveries.
