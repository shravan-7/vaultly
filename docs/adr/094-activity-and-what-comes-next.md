# ADR 094 — Activity, and what comes next

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web / Database
**Builds on:** ADR-035 (audit log), ADR-044 (vault access), ADR-093 (dashboard)

## Context

ADR 093 left out what the audit log could show over time, and what is about to happen. Both were in the
data already. Counting them must stay fast on a large log.

## Decision

1. **`GET /dashboard/activity` counts days in the reader's time zone.** The API works out the midnights
   and the database only sorts entries between them, so days of 23 and 25 hours are right and the
   database's own list of zones doesn't matter.
2. **It is for whoever can read the audit log,** as it counts everyone's entries.
3. **Three counts: opened, added or changed, and shared by link.** Putting an expiry off, moving a
   secret and exporting a vault are in none of them. Opened is every way a value is shown (ADR 095).
4. **An index holds the counted entries** (`audit_logs_use_idx`, migration 000065). With two million
   entries, 90 days took about 390 ms and read the whole table; with the index it takes about 115 ms and
   doesn't read the table at all. The index is about a fifth of the table's size.
5. **`GET /dashboard/upcoming` is for everyone,** about the vaults they can open. Owners and admins see
   whose access ends. Others see when theirs does.
6. **What is late already isn't on the timeline.** "Needs you" has it, with a button.
7. **The chart shows one count at a time.** Opening happens far more often than sharing, so on one axis
   the small one would be flat.

## Consequences

- Each counted entry costs one more index write.
- Entries older than the audit log's retention are gone, so a comparison with the days before can come
  out too high on an instance that keeps less than 180 days.
