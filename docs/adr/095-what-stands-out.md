# ADR 095 — What stands out

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-035 (audit log), ADR-093 (dashboard), ADR-094 (activity)

## Context

The audit log has what an owner would want to know about, among thousands of entries nobody reads.

## Decision

1. **Fixed rules, each of which says why it fired.** No score and no model: someone has to judge whether
   it matters, and can only do that from the reason.

   | Shown | When |
   | --- | --- |
   | Someone opened far more than usual | In the last week, at least 10 different secrets in a day and 4 times their average on other days in 90. With fewer than 3 other days there is no usual, and it takes 25. |
   | A vault was exported | In the last 30 days. It says so when it's the first in 90. |
   | A service account opened something new | In the last week, for an account and a secret both older than that. |
   | Secrets nobody opened | Not opened or changed in 90 days, and at least that old. |

2. **When the log can't tell, it says nothing.** "Not opened in 90 days" and "the first in 90 days" need a
   log that goes back that far. An instance that keeps less never shows them.
3. **Opened means shown a value, by any way there is:** opening a secret or one of its versions, copying it
   to another vault, or comparing versions with their values. ADR 087 counts the same. Counting only the
   first would leave a way around the rules.
4. **The words don't accuse.** Opening 41 secrets may be a move to a new server.
5. **"Who can open what" counts people and service accounts apart.** Groups aren't counted: they're one of
   the ways a person gets in, and those people are in the count.
6. **`GET /dashboard/insights` is for whoever can read the audit log.** It keeps nothing: each call reads
   the log, and the web app keeps the answer for five minutes.

## Consequences

- The limits are guesses. They are constants in one query each, easy to change once there is experience.
- An application with its own copy of a secret doesn't open it here, so "not opened" isn't "not needed".
  The list says so.
- With two million entries the slowest query takes about 115 ms, from the index of ADR-094.
