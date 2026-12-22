# ADR 075 — Chat notifications are a webhook format

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API, worker, web (Slice 10.3)
**Builds on:** ADR-074 (webhooks)

## Context

Teams want a workspace's events in Slack, Discord or Microsoft Teams, above
all access requests, which wait on a person. Each service has incoming
webhooks: a secret URL that takes a message as JSON.

## Decision

1. **A webhook has a format**: `json` (the signed payload of ADR-074),
   `slack`, `discord` or `teams`. Queueing, retries, turning off, the
   address checks and the page are the same. It's chosen when the webhook is
   made and can't be changed: the receiver would have to change with it.
2. **An event becomes one sentence**: who, what, to what, with the names in
   bold; the message of an access request, or the reason it was rejected;
   the workspace and the time. Every audit action has words of its own
   (a test checks), and one added later falls back to its name.
3. **What people typed stays text.** Labels, names and messages can't add a
   link or a mention to a message in a channel others trust: Slack's control
   characters are escaped, Discord's Markdown is escaped and mentions are
   off, Teams gets text runs, which don't read Markdown. In the Slack
   format, bare addresses, `@names` and Markdown links are broken by
   invisible characters too: Slack links the first by itself, and
   Mattermost and Rocket.Chat read the others. The characters go on both
   sides of a dot or a colon: Mattermost matches a link up to one, then
   drops it from the address it opens. Characters that turn the text's
   direction are dropped.
4. **Links name the workspace** (`?workspace=<id>`), and the web app
   switches to it once if the reader belongs to it, says it did, and takes
   it out of the address. An access request links to the review page.
   - Nothing can be approved from the chat: that would need an app with its
     own credentials in each service, and deciding needs a signed-in person.
5. **Slack messages use only `text`**, not blocks, so Mattermost and
   Rocket.Chat can use the format as well. Teams gets an Adaptive Card, what
   its workflow webhooks take; the older Office connectors are retired.
6. **Chat webhooks aren't signed** and have no signing secret: the service
   checks nothing, and its URL is the credential (sealed, as ADR-074 has it).

## Consequences

- A chat service keeps what's posted: names, labels and messages leave the
  instance for a third party. That's the choice of whoever adds the webhook,
  and it's audited.
- A busy event such as `secret.viewed` can reach a channel's rate limit
  (Slack takes about one message a second). Refused messages are retried
  like any other failure.
