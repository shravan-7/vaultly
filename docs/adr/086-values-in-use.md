# ADR 086 — Values in use: one field, the clipboard, idle sessions, share links

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Amends:** ADR-036 decision 7 (the share link's path)
**Builds on:** ADR-065 (`?field=` reveals one field)

## Context

A value was safest at rest and least safe when used. Copying one password drew every field on the
screen first. The copy stayed on the clipboard. A tab left open stayed signed in for as long as its
session lasted. And a share link carried its token in the path, where any reverse proxy's log could
keep it.

## Decision

1. **One field at a time.** On a secret's page each field can be copied without being drawn, or
   shown alone. The page asks for that field with `?field=`; the others never leave the server, and
   the audit log names the field.
2. **A copied value leaves the clipboard after a minute.** A page can write to the clipboard only
   while it has the focus. If the reader stayed, it's cleared. If they went elsewhere, it waits for
   them to come back; then it's cleared if the browser already lets the page read the clipboard and
   the value is still there. Otherwise the page asks, because they may have copied something else
   since. We don't ask for permission to read the clipboard just for this. Firefox and Safari let a page
   write to it only after a click, so there it's always offered.
3. **An idle session can be ended.** `IDLE_SIGN_OUT_MINUTES` is off by default. With it on, the web
   app signs out, on the server too, when nobody has used any of its tabs for that long. It warns a
   minute before. The time of the last use is kept in the browser, so it also runs while the
   computer sleeps or the browser is closed.
4. **A share link's token follows `#`.** `/share#<token>`: a browser never sends that part. The page
   sends the token to the API in the header `X-Share-Token`, on `GET /share` and
   `POST /share/unlock`. The routes with the token in the path stay, for links already sent and for
   other clients, and are marked deprecated.

## Consequences

- The idle limit is the web app's. It protects a browser left open, not a stolen refresh cookie: the
  API can't tell a person from a tab that polls. The CLI and service accounts have no idle limit.
- A chat app that drops what follows `#` would break a link. The ones we know of don't.
- A clipboard manager, or a phone that syncs its clipboard, may have kept its own copy of the value.
