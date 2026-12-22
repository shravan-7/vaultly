# ADR 077 — Live updates: say what kind of thing changed, over server-sent events

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API, worker, web app (Slice 10.5)
**Builds on:** ADR-024 and ADR-025 (revocation), ADR-035 (the audit log), ADR-073 (notifications)

## Context

The web app polled the bell, badges and counts once a minute, and loaded
everything else when a page opened. Two people working in a vault didn't see
each other's changes, and someone removed found out at their next click. The
WebSocket hub first planned lived in one process, so it tied the API to one
instance.

## Decision

1. **Server-sent events.** Everything flows one way, it's ordinary HTTP through
   any proxy, and it goes through the middleware every request does. The browser
   reads it with `fetch`: `EventSource` can't send the `Authorization` header,
   and a token in a URL ends up in logs.
2. **Events name topics, not things.** `vaults` changed, not which one, who did
   it, or how. The page asks the API again, which decides what it may see. So
   there is one place that decides, and an event sent to one person too many
   tells them nothing. Topics about what only owners and admins see go only to
   them.
3. **The audit log says what changed.** Every change to a workspace is recorded,
   so a decorator on the recorder publishes the action's topic. No service has
   to remember to, and a test fails for an action without a topic. Reads are
   recorded too, and change only the audit log.
4. **After the commit.** What a transaction publishes is held in its context and
   sent once it has committed, or a page could load the old state. A rollback
   publishes nothing. The same event twice in a transaction is sent once.
5. **Redis pub/sub, one channel.** Each API instance subscribes once and hands
   events to its own streams. Publishing never blocks or fails a request: it
   goes through a queue. When that is full changes are dropped, but never what
   ends a stream.
6. **Losing access closes the stream**, rather than changing what it carries:
   removal, leaving, a role change, a deleted workspace, signing out. The
   browser opens another and hears from the ordinary checks whether it may.
   - Access that changes while a stream is opening refuses it.
   - Without Redis an instance has no streams: they couldn't be told to end.
   - Each stream checks its token, membership and role again every 25 seconds,
     for changes that publish nothing (an operator's command) or whose event was
     lost, and ends after about five minutes.
7. **A limit per user**, `RATE_LIMIT_WS_CONNECTIONS`, counted in Redis across
   instances. An entry expires unless renewed, so an instance that dies doesn't
   use up anyone's.
8. **Polling stays.** Pages keep their intervals, so the stream may be missing
   without anything breaking. Whenever a stream opens the app loads everything
   on screen again, as events aren't kept.
   - A hidden tab lets go of its stream after 15 seconds: a browser allows six
     HTTP/1.1 connections to a site, all tabs together.
   - A burst is loaded once, and changes that keep coming less and less often:
     3 seconds apart, then up to 30. The audit log is loaded only where nobody has
     scrolled back in it.
   - Loading again happens under someone's hands, so it takes nothing away: a
     page shows an error only when it has nothing else to show, and a new version
     of a secret seals its values but leaves dialogs open.

## Consequences

- A change costs one small Redis message, and one round of requests from each
  open page it concerns. They count against each user's rate limit.
- Everyone in a workspace hears that, say, a vault changed, even one they can't
  open. That it happened is all they learn.
- A change made outside the services, with SQL, isn't heard; polling finds it.
- A proxy that holds responses back makes the stream useless. The app notices
  the silence, and polls.

## References

- MILESTONES.md Slice 10.5; API_SPEC.md §14; SECURITY.md §7; ARCHITECTURE.md §6
- Code: `internal/live/`, `internal/service/live.go`,
  `internal/api/handler/live.go`, `apps/web/lib/live/`
