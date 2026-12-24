# ADR 089 — Rotation reminders and secret health

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Worker / Web
**Builds on:** ADR-034 (expiry), ADR-044 (vault access), ADR-087 (what someone knows)

## Context

An expiry date says when a secret stops working. Nothing said when one that keeps working should
change, or that a password was weak or in use in two places.

## Decision

1. **A secret can have an interval,** `rotate_every_days`. It's a reminder: nothing stops working when
   it's overdue, unlike an expiry. A secret can have both.
2. **Only a new value counts as a change.** `rotated_at` moves when a version has a value that no
   earlier one had. Editing a label or a comment, or restoring an old version, leaves it. In an env
   file one new value is enough: the ports and names in it never change.
3. **The daily expiry job reminds,** the people it warns of an expiry: owners, admins, and whoever made
   the secret. Once, until the values or the interval change.
4. **Health is worked out when asked and never stored.** The API decrypts the current values of the
   secrets the caller could reveal, up to 5,000, compares hashes of them in memory, and answers only
   with what's wrong. A stored strength or fingerprint would tell whoever copied the database where to
   start.
5. **You hear only about vaults you can open.** A password also used in another vault isn't
   mentioned, as that would say something about that vault.
6. **Weak is a rough check:** under 12 characters, few different ones, or a common word, the label or
   the username with digits around it. It isn't sent anywhere to compare with leaks.
7. **Env files and notes aren't checked for reuse.** Most of their lines aren't secret.

## Consequences

- Existing secrets count from their last version that wasn't a restored one.
- Each check is audited (`secret.health_checked`), but not as revealing: no value is shown. Someone
  who can add a secret could guess at another's value by looking for "reused", in vaults they may
  reveal anyway; the record and the limit of ten checks a minute keep that visible and slow.
- A copied secret shows as reused, which it is.
