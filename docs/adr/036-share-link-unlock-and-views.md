# ADR 036 — Share links: bound unlocks, atomic views, snapshot versions

**Status:** Accepted (§2, §4 and §9 amended by ADR-055)
**Date:** 2026-12-05
**Context:** API Service / Web

## Context

ADR-006 settled that share links need no account and may carry a password.
SECURITY.md §5 and API_SPEC §12 sketched the rest: a 32-byte token stored as
SHA-256, a bcrypt password, and an unlock session in Redis
(`share_unlock:{token_hash}`, 5 minutes). Building it surfaced gaps in that
sketch.

## Decision

1. **Unlocks are bound to the unlocker, not just the link.** Keying the
   grant by the link alone would let *anyone* holding the URL reveal for five
   minutes after *someone else* typed the password, which defeats the second
   factor. Instead, `POST /share/{token}/unlock` returns a random unlock
   token (shown once). The grant is stored as
   `share_unlock:{link_hash}:{unlock_token_hash}` (5-minute TTL), and a
   reveal must send it as `X-Share-Unlock`.

2. **Wrong passwords are throttled per visitor, with a per-link cap, and
   logged.** *Revised:* at first, ten wrong passwords locked the link for
   everyone, so anyone holding the URL could lock the real recipient out.
   - Ten wrong passwords now lock out only the visitor making them, for 15
     minutes, even against the right password. A visitor is the link plus
     the client address (the trusted RealIP). An IPv6 address counts by its
     /64, the block one subscriber typically controls, so rotating through
     it resets nothing.
   - Per-link caps still bound a guess spread across many addresses: 30
     wrong passwords in 15 minutes, and 100 in a day. That is at most ~700
     guesses over a 7-day link. Past a cap, the link is locked for everyone,
     as a last resort.
   - A locked-out visitor's attempts don't count toward the link's caps.
   - A correct password resets that visitor's count only.
   - Both use the same atomic Redis counter as the account lockout
     (ADR-027).
   - Each failure records `share_link.unlock_failed`, and each success
     `share_link.unlocked`.
   - The public endpoints also sit under the per-IP auth budget (ADR-026).

3. **A view is spent atomically.** One conditional `UPDATE … SET
   view_count = view_count + 1 WHERE <usable> RETURNING` both checks and
   spends. Concurrent recipients can't exceed `max_views`: of 12 parallel
   reveals against a 3-view link, exactly 3 succeed. Spending the view,
   decrypting and recording `share_link.viewed` happen in one transaction, so
   no view is lost without values, and no values leave without the record.
   The same `UPDATE` re-checks that the secret can still be served (see 5),
   so a link can't spend a view on a secret that went away after the lookup.

4. **Looking is free; opening is explicit.** `GET /share/{token}` (expiry,
   views left, password needed, and the secret's label and type) never
   spends a view or decrypts. *Revised:* a password-protected link returns
   `null` for the label and type until it's unlocked and revealed. A label
   like "Prod root DB password" says too much to someone who only has the
   URL. The public page reveals only when the recipient clicks "Open
   the secret", so chat-app link previews and crawlers can't burn a
   single-use link.

5. **Links are snapshots, and die with their secret.** A link pins the
   version that was current when it was made; later edits don't change what
   it shows. A link stops working (410 `share_link_expired`) if it is
   revoked, expires, or its secret is trashed or expired or its vault or
   workspace deleted. Expired secrets can't be shared (422 `secret_expired`),
   and for the same reason an existing link stops serving once its secret
   expires; it works again if the owner extends the expiry.
   Trashing a secret **revokes** its links in the same statement, rather than
   pausing them: restoring the secret doesn't bring back a link its owner
   may have trashed it to kill. The trash's audit entry counts them
   (`revokedShareLinks`).

6. **The URL is shown once.** Only the token's hash is stored, so the API
   returns the token (and the web path; `/share#<token>` since ADR-086) at creation only.
   Listings can't reproduce it. The web app builds the full URL from its own
   origin, so the API needs no web-URL setting.

7. **The token is a bearer credential everywhere.** Only its hash is in
   the database, and the API's access log redacts the path segment after
   `/share/`, so neither a database dump nor a log bundle can redeem a link.
   The public lookups (`GetShareLinkByTokenHash`, `ConsumeShareLinkView`)
   are the one exception to "every query filters by `workspace_id`"
   (CONTEXT.md): the recipient has no workspace, and the token hash is the
   tenant key. Everything they return is the link's own workspace's data.

8. **No leaks through the browser.** Public responses are
   `Cache-Control: no-store` and `Referrer-Policy: no-referrer`. The page is
   `noindex` with `referrer: no-referrer`. Recipient requests use plain
   `fetch` without credentials, never the app's auth client.

9. **Policy values.** TTL is `1h`, `24h` or `7d`. Max views is 1–1000 or
   unlimited. Link passwords are 8–72 bytes (bcrypt's limit), hashed at cost
   12 (SECURITY.md §6). Recipients are logged as `share link recipient`, with
   their IP and user agent.

## Consequences

- A recipient who loses the unlock token just unlocks again (within the
  throttle).
- Links that ended (expired or revoked) more than 30 days ago are deleted
  by the nightly purge (`maintenance:purge_ended_share_links`, on
  `CRON_PURGE_SCHEDULE`). Their tokens can't be redeemed anyway. The
  owner's "all links" list keeps recently ended ones, and the audit log
  keeps every link's history. `vaultly_app` holds `DELETE` on `share_links`
  for this job only.

## References

- ADR-006, ADR-026, ADR-027, ADR-032, ADR-035; SECURITY.md §5;
  API_SPEC.md §9, §12; DATABASE_SCHEMA §4.12
- Code: `internal/service/share.go`, `internal/shareunlock/`,
  `internal/repository/postgres/share_store.go`, `sqlc/queries/share_links.sql`,
  `internal/api/handler/share.go`, `migrations/000013_share_links.*`
- Web: `components/shares/`, `app/share/[token]/page.tsx`,
  `app/(app)/share-links/page.tsx`
