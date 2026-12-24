# ADR 096 — Every secret in one list, and vaults that say what they hold

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access), ADR-091 (favorites)

## Context

A secret could be found only by opening its vault or searching for it. The vault list showed a name, a count
and a creation date, which doesn't say which vault needs a look.

## Decision

1. **The Secrets page uses `GET /secrets/search`,** which already had a vault's filters, sorts and paging.
   It gained `vaultId` and `favorites`. The page and a vault's own list are one component.
2. **Changing several secrets at once stays in a vault.** That request is all or nothing within one vault,
   and who may do what is decided per vault.
3. **`GET /vaults` says what each vault holds:** secrets expiring or expired, when one last changed, and how
   many people can open it. Only owners and admins get the last, as only they see who those people are.
4. **A vault someone can't open gives nothing away,** by its fields or by its place in the list. Its
   contents aren't read for them, so it sorts as an empty one.
5. **"Changed" is when a secret was last edited, not when one was opened.** Who opened what is in the audit
   log, which most people can't read.
6. **Pins are private,** at most 50 per workspace, and work like favorites. They come first only when the
   request names a sort, so scripts and pickers that list vaults by name see no change.

## Consequences

- The page of vaults is chosen first and described after. In a workspace with 500 vaults and 50,000 secrets
  that takes about 45 ms, against 25 ms before; counting for every vault took 250 to 550 ms. Sorting by
  what they hold reads every secret's dates, and takes 65 to 105 ms.
- Migration 000067 adds `vault_pins`.
