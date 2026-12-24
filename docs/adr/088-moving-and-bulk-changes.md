# ADR 088 — Moving, copying and changing many secrets

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-035 (the audit log), ADR-036 (share links), ADR-044 (vault access), ADR-087 (what someone knows)

## Context

A secret stayed in the vault it was made in. Putting it somewhere else meant opening it, typing it
in again, and losing its history. Tidying a vault meant opening every secret in it.

## Decision

1. **One route changes several secrets,** `POST /vaults/{id}/secrets/bulk`, up to 100 of one vault.
   It's also how one secret is moved or copied. All of them change or none do, so a failure never
   leaves half a move. Each is audited as if changed by itself.
2. **Moving takes two permissions:** the one to trash a secret where it is, as it's gone from there,
   and the one to edit secrets where it goes. A member, who can't trash, can copy.
3. **Moving ends its share links.** They were made for people who could open the first vault. Making
   a link locks the secret's row, so none is made while it's moving.
4. **The history moves with a secret and isn't copied.** A copy is a new secret with version 1.
5. **A copy remembers where it came from** (`secrets.origin_id`), for what someone knows (ADR-087):
   whoever knew the first one knows the copy until its values are new. Moving a secret doesn't hide
   that it was in a vault when someone exported it.
6. **An old address still works.** The web app asks where a secret is now (`GET /secrets/{id}`) and
   goes there.
7. **Only within a workspace.** Workspaces keep their secrets apart (ADR-085); between them there's
   export and import.

## Consequences

- Moving can take access away from whoever could open only the first vault, and give it to whoever
  can open the second. The dialog says so.
- A copy counts as known by anyone who has opened the original since, even once the two differ. It
  can be marked done.
