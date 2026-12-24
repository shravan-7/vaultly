# ADR 098 — Deleting from the trash for good

**Status:** Accepted
**Date:** 2026-12-25
**Context:** API Service / Database / Web
**Builds on:** ADR-039 (append-only secrets), ADR-059 (trash purge), ADR-085 (vault trash)

## Context

What's deleted waits in the trash for `TRASH_RETENTION_DAYS`. Someone who has to get rid of a secret, because
a contract or a law says so, couldn't do it sooner without the database's owner.

## Decision

1. **Owners and admins can delete for good, after a day in the trash.** The database already refused to purge
   anything younger, so that a hacked server or a mistake leaves a day to notice (ADR-059). That stays true.
2. **One owner-defined function does it,** `delete_from_trash` (migration 000068). The app role still can't
   delete a secret. The time in the trash is one the database set itself.
3. **The function writes the audit entries,** one per secret and vault, with who, from where and when. So the
   app can't delete without a trace.
4. **It's all or nothing.** If one of those named was restored meanwhile or is too recent, none goes.
5. **It takes re-verification,** and the page has the name typed back.

## Consequences

- Backups keep what they hold until they expire. Deleting for good doesn't reach them.
- A vault with an export waits until the export has ended, as with the nightly purge.
- Audit entries for `secret.purged` and `vault.purged` can now have a person as their actor.
