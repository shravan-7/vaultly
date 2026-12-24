# ADR 093 — A dashboard to act from

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access), ADR-089 (rotation and health), ADR-091 (favorites)

## Context

The dashboard was five counts and two short lists. It said that something was waiting, and to do
anything about it you went to another page. Everyone saw the same page, though someone who runs a
workspace and someone who needs a password come for different things.

## Decision

1. **Two pages, by role.** Owners and admins get what waits on them, how the workspace is kept and what
   happened. Members and viewers get search, their own secrets, their access and their account.
2. **"Needs you" is one list with the actions in it.** Approving, rejecting and extending open the same
   dialogs as elsewhere. A button shows only to a role that may use it.
3. **Counts, not a score.** "7 of 9 people" says what to do next. A grade out of 100 doesn't, and
   people work on the grade.
4. **Weak and reused values are looked for only when asked.** The check opens every value the person can
   read and is recorded in the audit log. A page that ran it on each visit would fill the log and open
   values nobody asked for.
5. **`GET /dashboard/attention` is separate from `GET /dashboard`.** It costs more, and the counts can
   show without it. It keeps to the vaults the caller can open, as the counts do.
6. **Someone who left is listed for 90 days,** and only while a value they opened is unchanged.

## Consequences

- Each card loads and fails on its own, so one slow or broken query leaves the rest usable.
- The page asks for more at once than before. The lists are short, and only the counts and this
  endpoint refresh on a timer.
- Charts over the audit log are left for a later change, which needs its own queries.
