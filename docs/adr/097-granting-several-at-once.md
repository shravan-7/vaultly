# ADR 097 — Giving several people several vaults at once

**Status:** Accepted
**Date:** 2026-12-25
**Context:** API Service / Web
**Builds on:** ADR-044 (vault access), ADR-047 (access review)

## Context

A grant was one person and one vault. Giving a new team of five its three vaults took 15 dialogs, or a group
made for the purpose.

## Decision

1. **`POST /vault-access` takes people and vaults,** and gives every person every vault, with one end for all.
2. **It's all or nothing.** One transaction; a person or vault that isn't in the workspace fails it whole, so
   nobody has to work out how far it got.
3. **An existing grant is left as it is,** even one that ends sooner. Changing it silently could shorten or
   lengthen access nobody was thinking of. The answer counts such pairs, and the page says so.
4. **Owners and admins aren't an error.** They open every vault already, and count as such.
5. **At most 50 people and 20 vaults,** which bounds how long the transaction holds people's memberships. They
   are locked in the order of their ids, so two of these can't block each other for good.
6. **Each grant has its own audit entry,** the same as one made alone, so a person's or vault's history stays
   complete.

## Consequences

- The page asks with this for one person and one vault too. `POST /vaults/{id}/access` stays, and still says
  409 for someone who has access.
- `GET /vault-access` can order by person, so a person's grants arrive together.
