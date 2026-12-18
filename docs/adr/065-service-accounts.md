# ADR 065 — Service accounts and tokens

**Status:** Accepted
**Date:** 2026-12-18
**Context:** API, Web (Slice 8.1)
**Builds on:** ADR-002 (one encrypted blob per version), ADR-024 (access-token revocation), ADR-035 (append-only audit log), ADR-041 (memberships), ADR-051 (re-verification)
**Amends:** ADR-042 (role permissions), ADR-044 (vault access grants)

## Context

Scripts, CI jobs and servers need secrets without a person signing in.
Handing them a person's password or session gives them everything that
person can do, for as long as the session lasts, under that person's name.
They need their own identity in the workspace, limited to the vaults they
are granted, with credentials that can be revoked one at a time and whose
use the audit log can tell apart.

## Decision

1. **A service account is a user of a new kind.** `users.kind` is `person`
   or `service`. A service account's row has no password (a check
   constraint), no sign-in method, and an address under
   `service-accounts.vaultly.invalid` (`.invalid` never resolves, RFC 6761).
   A `service_accounts` row ties it to exactly one workspace. Because it is
   a user, memberships, vault grants and the audit log's actor work
   unchanged: it is granted vaults with the same endpoint as a person, and
   appears in the audit log by name.
   - People-facing lookups leave it out. Sign-in, password reset, OAuth
     linking and invitations look people up by email, and that query only
     finds people. The members list and its count only show people. The
     member routes (role change, removal, transfer) answer 404 for a service
     account, which has its own routes. Deleting your account doesn't count
     a workspace's service accounts as "others": they go with the workspace.
   - The outbox never queues mail to the reserved domain, so a grant's
     expiry notices and the like go nowhere instead of failing in the worker.

2. **Grants stay binary; one new role.** ADR-044's grants still only say
   "may open this vault", and ADR-042's role still says what an open vault
   allows. A service account holds `member` (reveal and write) or the new
   `reader` (reveal only):

   | Permission | Owner | Admin | Member | Viewer | Reader |
   |---|:-:|:-:|:-:|:-:|:-:|
   | `view` | ✓ | ✓ | ✓ | ✓ | ✓ |
   | `reveal_secrets` | ✓ | ✓ | ✓ | | ✓ |
   | everything else | as ADR-042 | | | | |

   Only service accounts hold `reader`: nobody is invited as one (the
   service and a check constraint on invites) and nobody's role is changed
   to it. A viewer's role can't reveal, and a member's can share, so neither
   fits a read-only job.

3. **Tokens: shown once, stored hashed, revoked one by one.** A token is
   `vlt_` and 32 random bytes in base64url. Only its SHA-256 is stored (a
   slow hash adds nothing to 256 random bits) with its first 12 characters
   to tell tokens apart. It has a name, an optional expiry of at most a
   year, a last-used time (written at most once a minute) and a revoked
   time. An account has at most 25 live tokens. Minting one needs recent
   re-verification (ADR-051), like other actions that hand out access.

4. **Where a token works.** `Authorization: Bearer vlt_…` is accepted only
   on the workspace routes, and there only on the routes mounted outside
   `middleware.PeopleOnly`: listing vaults and secrets, reading and writing
   secrets (`?reveal=true`, or `?field=` for one field), their version list
   and versions, tags and search. Every other route refuses it: the
   account, session, two-factor and workspace routes take JWTs only, so a
   token there is an invalid JWT (401); the people-only workspace routes
   answer 403. On top of that, the actor carries the token, and
   `requirePermission` lets a token do only `view`, `reveal_secrets` and
   `edit_secrets` whatever its role. A new route is closed to tokens unless
   it is mounted for them on purpose, and even then the service decides.
   So a token can never sign in to the web app, manage members, grants or
   service accounts, create share links, export, trash, or read the audit
   log.

5. **A token belongs to one workspace.** `X-Workspace-ID` is optional with
   a token; naming another workspace is refused (403) before any lookup.
   The membership is still checked on every request, so a deleted account,
   a deleted workspace, a revoked or expired token all stop at once: there
   is no token cache.

6. **Audited as itself.** Everything a token causes is recorded with the
   service account as the actor, its name snapshotted as "Name (service
   account)", and the token's id as `tokenId` in the metadata: the audit
   store adds it whenever the actor is acting with a token. What is audited
   is what is audited for people: reading a value (`secret.viewed`, with
   `field` when one field was read) and every change. Listing metadata
   isn't audited for anyone. Creating, renaming, changing the role of and
   deleting accounts, and creating and revoking tokens, are audited too.

7. **Its own rate limit.** Token requests count per token against
   `RATE_LIMIT_TOKEN_RPM` (default 600 a minute), apart from people's
   per-user budget, so a busy job neither spends nor is limited by anyone
   else's, including another token's from the same IP. Refused tokens
   (bad, revoked or expired) are counted apart, per client IP, against
   `RATE_LIMIT_TOKEN_FAIL_RPM` (default 120 a minute). Over it, every
   token from the IP, working ones included, gets 429 before any lookup
   until the minute ends, so guessing costs the guesser, not a query each.
   A bearer that isn't exactly `vlt_` and 43 base64url characters is
   refused without hashing.

8. **One field without the rest.** `GET …/secrets/{sid}?field=password`
   opens the version's single blob on the server (ADR-002 stays) and
   returns only that field; a missing field is 404. It is a reveal: same
   permission, same audit entry.

9. **Deleting an account** revokes its tokens and grants, ends its
   membership and soft-deletes it. The users row stays, with its name, so
   the audit log still says who acted.

## Consequences

- CI and servers get least-privilege, revocable credentials under their own
  name; a leaked token exposes only the vaults its account was granted and
  can be revoked alone.
- The role matrix has five roles; the web app's mirror and the parity test
  carry the new row.
- Every token request costs a lookup by hash and the membership check.
  Unlike a forged JWT, a guessed token reaches the database, so refusals
  spend a per-IP budget, and an IP over it is refused before the lookup
  (7). Jobs sharing an IP with a guesser, or with a job retrying a revoked
  or expired token, are refused too until the minute ends. The budget is
  far above sign-in's so that a stale token in one job rarely reaches it.
- A token never expires unless given an expiry. The page shows when each
  was last used, so unused ones can be found and revoked.
- The CLI (8.2) signs people in with their own session; service tokens are
  for unattended use (`VAULTLY_TOKEN`).
