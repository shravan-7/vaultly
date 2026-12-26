# ADR 106 — What goes before 1.0 promises to keep it

**Status:** Accepted
**Date:** 2026-12-26
**Context:** API Service
**Builds on:** ADR-068 (the API stability policy), ADR-084 (the promise of 1.0), ADR-086 (share links)

## Context

From 1.0 on, only 2.0 can remove anything from the API. Three things were marked deprecated: opening a
share link with its token in the path, and two older names of filters on a vault's secrets. The policy
keeps what's deprecated for two minor releases and six months. Waiting that long would either delay 1.0 or
carry all three until 2.0.

## Decision

1. **They go now, once, without the six months.** We know of nobody who uses them: no release of the
   `vaultly` CLI, the GitHub Action or the web app since 0.1 has used the filters' names, and since 0.7 none
   has sent the API a token in the path. The project is weeks old.
2. **The API opens a share link only by the header `X-Share-Token`.** A token in the path can stay in a
   proxy's log, so this one would have gone for security in any case.
3. **Links already sent still open.** The page at `/share/<token>` stays, and sends the token in the header.
4. **The policy itself doesn't change.** This is an exception to it, not a new rule. After 1.0 there's no
   other.

## Consequences

- A script that uses an old name gets every secret, not an error, as with any parameter the API doesn't
  know.
- The access log still hides what follows `/share/`, because an old script may go on sending a token there.
