# ADR 092 — Asking for a secret

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-036 (share links), ADR-044 (vault access), ADR-086 (tokens in the fragment)

## Context

Share links send a secret out. Nothing brought one in: a client or a supplier with a key to hand over
put it in an email or a chat.

## Decision

1. **A request is a link that takes one secret into one vault.** Whoever asks picks the type, the label
   and how long it works (an hour, a day or a week). The page shows who asks, the label and a message.
   It says nothing about the vault.
2. **It works once.** Marking it answered and storing the secret are one transaction, so two answers at
   once make one secret.
3. **The secret belongs to whoever asked.** The link can do only what they can: if they lose the vault,
   become a viewer or leave, it stops working. The audit log says "someone with the link" sent it.
4. **The sender can't read or change it afterwards.**
5. **Tokens are handled as share links' are:** 256 random bits, stored hashed, after the `#` in the
   address and in a header to the API. Turning share links off turns these off.
6. **Whoever asked is told** in the app and by email, which names the vault and not the secret.

## Consequences

- Anyone with the link can answer, so a leaked one lets a stranger put a wrong value in. They learn the
  label and the message. The short life and single use limit it.
- Someone could ask for a secret under a false pretext. They need an account here, and the page names
  them and their workspace and tells people to send only to someone they know.
- Ended requests are deleted after 30 days with ended share links. The audit log keeps their history.
