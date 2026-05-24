# ADR 006 — Share Link Access: No Account Required + Optional Password

**Status:** Accepted
**Date:** 2026-05-16
**Context:** API Service

## Context

Cross-org share links need to be accessible by external recipients. The question is whether recipients must have a Vaultly account, and whether password protection should be available.

## Decision

- Recipients **do not need a Vaultly account** to view a share link.
- Share links support **optional password protection** — the link creator can set a password that the recipient must enter before the decrypted secret is shown.

## Alternatives Considered

### Require a Vaultly account

- **Pros:** Strong access control; recipient is authenticated and auditable by name.
- **Cons:** Defeats the purpose of cross-org sharing — external collaborators, clients, or contractors should not need to create an account just to receive one credential.

### No account required, no password option

- **Pros:** Simplest implementation.
- **Cons:** Anyone who intercepts or receives the URL can view the secret — no second factor.

## Rationale

The "no account + optional password" model is the right balance:

- Anyone can receive a link — maximises usability for external recipients.
- The optional password adds a meaningful second factor for sensitive secrets — the link URL and the password are two independent channels.
- The password is never stored plaintext — only a bcrypt hash.
- Short TTLs (1h / 24h / 7d) and view count limits provide additional defence-in-depth.
- Every view is recorded in the audit log with the recipient's IP and user agent — even unauthenticated access is observable.

## Consequences

- The share link view endpoint (`GET /share/:token`) is public — no `Authorization` header required.
- Rate limiting on share link endpoints must be IP-based (no user_id available).
- Too many failed password attempts on a share link lock out that IP for 15 minutes (same lockout as OTP).

## References

- Share links schema: `apps/api/migrations/000014_share_links.up.sql`
- Share link handler: `apps/api/internal/api/handler/share_link.go`
