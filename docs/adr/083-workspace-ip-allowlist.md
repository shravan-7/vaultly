# ADR 083 — Workspace IP allowlists

**Status:** Accepted
**Date:** 2026-12-23
**Context:** API Service / Web
**Builds on:** ADR-020 (client IP), ADR-041 (one membership check), ADR-051 (re-verification), ADR-065 (service accounts)

## Context

A stolen session or service token works from anywhere. Many teams use their secrets only from an
office, a VPN and a few build machines, and want nothing else to work. Slice 12.3 lets a workspace
say so.

## Decision

1. **Two lists per workspace**, one for people and one for service accounts: CI runs elsewhere
   than people do. Each holds up to 100 IPv4 or IPv6 addresses and CIDR ranges. An empty list
   means anywhere. They're columns on `workspaces`, which every request in a workspace reads
   already, so the check costs no query.

2. **The membership check applies them.** `WorkspaceService.Authorize` is the one door to a
   workspace (ADR-041), so a route has to go out of its way to miss it, and a test
   walks them all: the `X-Workspace-ID` routes, the
   `/workspaces/{id}` routes, live updates (checked again while open, and closed when the lists
   change) and service tokens. A member at another address gets 403 `ip_not_allowed`. Someone who
   isn't a member gets the answer they always got. A download link for an export stored on the
   server needs no sign-in, so it checks the people's list itself.

3. **The client's address is ADR-020's**, and an unknown address is in no list. Now that access
   depends on it, two gaps in reading `X-Forwarded-For` are closed: only the first header line was
   read, and some proxies add a line of their own after the client's; and an entry that wasn't a
   plain address was skipped, so with a proxy that writes `address:port` the client chose what came
   next. All lines now count, a port is dropped, and an entry that isn't an address ends the walk.

4. **Only the owner changes them**, after a recent re-verification. An admin could otherwise lock
   the owner out, and a stolen session could open the workspace. Admins can see them. Each change is
   audited with the lists before and after.

5. **You can't lock yourself out by mistake.** A people's list that leaves out the address the
   request comes from is refused. If the owner's address changes later, the operator runs
   `migrate clear-ip-allowlist -workspace <address>`, recorded in the workspace's audit log.

6. **The list of workspaces still shows a closed one**, with `ipAllowed: false` and no counts, so
   the app can say why it's closed instead of making it disappear.

## What it doesn't cover

- **Share links** open from anywhere: they're for people outside the team.
- **The account**: signing in, notifications and emails work from anywhere. They can name a vault
  or a secret, never show a value.
- **Exports in S3**: getting a link needs an allowed address, but S3 serves the file to whoever has
  the link, for its hour. A bucket policy can limit that.
- **Ending your own access**: leaving a workspace, or deleting your account, works from anywhere.
  But deleting an account also deletes the workspaces its owner is alone in, so it's refused
  while one of those is closed to the address.
- **Accepting an invitation** works from anywhere; what's in the workspace then doesn't.

## Alternatives considered

- **One list for the instance.** That's the firewall's or proxy's job, which stops a request before
  it reaches Vaultly.
- **A list per service account or token.** More to keep right. It can be added without changing
  this.
- **Checking at sign-in only.** A stolen session or token would then work from anywhere.

## Consequences

- With the wrong `TRUSTED_PROXIES` everyone has the proxy's address, and a list can't tell people
  apart. If it covers addresses clients have too, a client there may be able to claim another
  address, when the proxy keeps what it was sent. The settings page shows the address the server
  sees, to check before relying on it.
- A person whose address changes often (mobile, home) needs a VPN with a fixed one.
