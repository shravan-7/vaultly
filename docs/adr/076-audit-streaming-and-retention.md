# ADR 076 — Audit streaming and retention: one queue, one door

**Status:** Accepted
**Date:** 2026-12-22
**Context:** Worker, database (Slice 10.4)
**Amends:** ADR-035 ("audit rows are never physically deleted")
**Builds on:** ADR-039 (the owner/app role split), ADR-059 (the trash purge), ADR-064 (instance audit log), ADR-074 (webhooks)

## Context

Operators with a SIEM want the audit log in it, complete, and out of reach
of whoever breaks into Vaultly. And some must not keep personal data, which
the log holds (addresses, IP addresses), longer than a set time. ADR-035
kept every entry forever, and its guard refuses every delete the app's role
makes, however it's made.

## Decision

1. **The database queues entries for the stream**, as it does webhook
   deliveries: a trigger on `audit_logs` and `instance_audit_logs`, in the
   entry's own transaction. No entry can be written and not queued.
2. **The worker sends them in order, at least once.** One worker at a time
   holds an advisory lock, sends up to 200 of the oldest, and removes them
   from the queue only when the collector has them. On a failure it waits,
   up to a minute, and sends the same ones again. A collector tells
   duplicates by the entry's `id`.
   - An entry the collector never accepts holds up the rest. That is meant:
     a gap nobody notices is worse than a queue that grows and an error in
     the log every minute.
3. **Two transports**, chosen by `AUDIT_STREAM_URL`'s scheme:
   - `http(s)://`: a `POST` of JSON lines, with one optional header for a
     token; a 2xx means it has them. Redirects are refused, as they would
     take the token elsewhere.
   - `syslog+tls://`: RFC 5424 messages, framed as in RFC 5425, with the
     same JSON as the message. Syslog has no acknowledgement, so the worker
     ends its side of the connection after each batch and waits for the
     server to end its own, as rsyslog and syslog-ng do at once. A
     connection that is reset or stays open counts as a failure: what was
     sent may sit unread in a buffer. Unencrypted syslog isn't offered.
4. **The operator chooses the address, so it isn't checked** as a webhook's
   is: a collector is usually on the private network.
5. **Turning the stream on or off is recorded** in the instance audit log.
   The app's role does it through an owner-defined function and can't write
   the switch or the queue itself, except to remove what was sent.
   - A streaming worker sets the switch again every minute, and logs an
     error if something else had turned it off. The record of that stays
     queued, so the collector learns of the gap too. A worker without
     streaming does the reverse every hour: two workers configured
     differently show up in the instance log without filling it.
6. **Retention is opt-in**: `AUDIT_RETENTION_DAYS`, 0 (forever) by default,
   at least 30, checked when the API and worker start. The nightly purge
   deletes older entries of every workspace.
7. **Exactly one new door.** `purge_audit_logs(older_than, batch_size)` is
   owner-defined, `SECURITY DEFINER`, and executable only by the app's role.
   - It refuses under 30 days, checked on the resulting time, as intervals
     with mixed units compare as longer than they are. It counts them as 720
     hours: days follow the session's time zone, which any role may set to
     one where 30 of them are 16. The trash purge (ADR-059) had the same
     flaw with its one day; migration 000049 fixes that.
   - It leaves entries still queued for the stream.
   - It records how many it deleted, and from before when, in the instance
     audit log, which has no retention. Batches are large, 100,000, so a
     first purge leaves few records there.
   - The guard on `audit_logs` lets a login role that isn't the owner
     delete only when the statement runs as the owner, isn't nested in
     another trigger, and the row is over 30 days old. A foreign key's
     cascade runs as the owner too, but is always nested, so deleting a
     workspace still can't take its history along.

## Consequences

- Whoever has the app's database credentials can delete entries over 30 days
  old even if the operator set no retention: the function can't know the
  setting. It leaves a record. An operator who needs more should stream.
- They could also empty the stream's queue. The entries stay in the audit
  log for at least 30 days, and the collector's copy has a gap to find.
- Entries from before the stream was turned on, or while something had
  switched it off, aren't sent; the CSV export has them.
- The worker's lock is a transaction held open while it sends, 45 seconds at
  most.

## References

- MILESTONES.md Slice 10.4; SECURITY.md §9; SELF_HOSTING.md §14
- Code: `migrations/000047_audit_stream_retention.*`,
  `000048_audit_logs_created_at_index.*`, `000049_trash_purge_hours.*`,
  `internal/service/audit_stream.go`, `internal/auditstream/`,
  `internal/repository/postgres/audit_stream_store.go`
