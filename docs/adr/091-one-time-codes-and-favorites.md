# ADR 091 — One-time codes, favorites and recently opened

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-032 (encrypted values), ADR-044 (vault access), ADR-070 (importing)

## Context

A login a team shares often needs a code from an authenticator app, which was on one person's phone. And
someone who uses the same few secrets every day had to look for them each time.

## Decision

1. **A password secret has a `oneTimeKey` field,** encrypted and versioned like the others. It takes a
   base32 key or an `otpauth://totp/` address. Codes from a counter (`hotp`) aren't supported: two people
   using one would put each other out of step.
2. **The browser makes the code, not the API.** Whoever may reveal the secret can have its key anyway, so
   an endpoint for codes would protect nothing, and would need its own audit rule. Seeing a code is
   revealing a value, and is audited as that.
3. **The page shows the code and keeps the key covered,** since the code is what people need and the key
   works for good. A custom field holding an `otpauth://totp/` address gets a code too.
4. **Favorites are private,** at most 50 per workspace. Losing a vault hides its secrets from them; leaving
   the workspace deletes them.
5. **Recently opened is read from the person's own audit entries.** Nothing new is stored about what
   people look at. A retention period shorter than their last visit empties the list.

## Consequences

- A password and its one-time key in one place is one factor for whoever can open the secret. It is
  still better than a key in a chat, and Vaultly's own sign-in should have a second factor.
- Codes need `crypto.subtle`, which browsers offer only over https:// or on localhost. Elsewhere the page
  says so.
- Older clients ignore the new field; saving a password from one that sends every field without it
  empties the key.
- Migration 000062 adds an index to `audit_logs` without blocking writes.
