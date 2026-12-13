# ADR 055 — Share links: custom expiry, a lifetime unlock cap, and who shared it

**Status:** Accepted
**Date:** 2026-12-13
**Context:** API Service / Web
**Amends:** ADR-036 §2 (unlock caps), §4 (public metadata) and §9 (policy values)

## Context

Slice 5.2 lets a link last longer than the three presets, share an older version,
and tell the recipient who sent it. ADR-036 bounded password guessing by the
link's lifetime: 30 wrong passwords per 15 minutes and 100 per day, "at most ~700
over a 7-day link". A link that can live 30 days would allow about 3,000.

## Decision

1. **Expiry is a preset or a custom time.** Create takes `ttl` (`1h`, `24h`, `7d`)
   or `expiresAt`, never both. A custom time must be 5 minutes to 30 days ahead.
   Both bounds are server constants (`ShareMinExpiry`, `ShareMaxExpiry`), and the
   link expires at exactly the time asked for. The audit event names the lifetime
   `custom` when it was.
2. **A link takes at most 700 wrong passwords in its life.** The count is
   `share_links.failed_unlocks`, incremented by one conditional
   `UPDATE … WHERE failed_unlocks < 700 RETURNING`, so concurrent guesses can't
   push it past the cap. At the cap, every unlock is refused, even with the right
   password, with `410 share_link_locked`. The Redis windows of ADR-036 §2 stay as
   they are; this is the last resort across a whole life, whatever the number of
   addresses. A locked link can't be reopened: the creator revokes it and shares
   again. `locked` is a link state, shown in the share link list and its status
   filter. It ranks after `exhausted`: revoked, expired, exhausted, locked, active.
3. **A link can share an older version.** `versionId` must be a version of the
   same secret (the lookup is scoped by secret), else `404`. Without it, the
   current version is shared, as before. Links stay snapshots (ADR-036 §5) and stay
   immutable: to change one, revoke it and make another.
4. **The public page says who sent it.** `GET /share/{token}` adds `sharedBy` (the
   sharer's display name) and `workspaceName`. Nothing else about either is
   returned: never an email, a logo or an id. On a password-protected link both are
   `null` until it's unlocked and revealed, like the label and type (ADR-036 §4):
   a workspace name tells someone holding only the URL who to target. Responses stay
   `no-store`.

## Consequences

- A creator who wants a long-lived link with a password accepts that 700 wrong
  guesses over its life lock it for good, and that anyone holding the URL can burn
  them. The Redis windows make that slow (at most 100 a day), and the creator sees
  `locked` and can reissue.
- The display name is chosen by the sharer's account. A recipient sees it, so a
  sharer could pick a misleading one; it is a label, not an identity proof.

## References

- ADR-036, ADR-042, ADR-055 (this); SECURITY.md §5; API_SPEC.md §9, §12
- Code: `internal/service/share.go`, `sqlc/queries/share_links.sql`,
  `migrations/000027_share_link_options.*`
