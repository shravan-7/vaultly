# ADR 040 — Email delivery: sealed outbox, worker dispatch, Resend and Mailpit

**Status:** Accepted
**Date:** 2026-12-06
**Context:** API Service / Worker / Web

## Context

Until Slice 2.1 nothing sent email. The API issued verification and
password-reset tokens, and the only way to see one was a development-only
debug log line (#23). Team features need real delivery: invites (Slice 2.5)
go by email, and joining a team requires a verified address. ADR-003 already
put background work in the worker, sharing `internal/` with the API.

## Decision

1. **The API queues; the worker sends.** `mail.Outbox` (API side) satisfies
   `service.AccountMailer`. It turns an `AccountEmail` into a template name,
   a recipient and a link, then enqueues an `email:send` task on the
   **critical** queue (15 retries with asynq's backoff, 30s timeout, deleted
   on completion). `mail.Dispatcher` (worker side) renders and sends. A
   request never waits on the email provider.

2. **The task payload is sealed.** The envelope (template, recipient, link)
   is encrypted with the master key (AES-256-GCM, AAD `vaultly/email/v1`)
   before it reaches Redis. Single-use tokens and recipients never sit in
   Redis in plaintext, including in tasks asynq archives after their last
   retry. The worker already holds `VAULT_MASTER_KEY`.

3. **Links carry the token in the fragment:**
   `APP_WEB_URL/verify-email#token=…` and `/reset-password#token=…`.
   Browsers never send the fragment to a server, so tokens stay out of web
   server, CDN and proxy logs. The page reads it, removes it from the
   address bar and history, and posts it to the API.

4. **Two senders, chosen by `MAIL_DRIVER`.**
   - `resend` (deployed environments) posts to Resend's API. Each task's ID
     is sent as the `Idempotency-Key`, so retries of one task send one email.
     A 429 or 5xx is retried. Any other 4xx (bad key, unverified sender,
     invalid address) is permanent: the task is archived at once
     (`asynq.SkipRetry`).
   - `smtp` (local development) sends plain SMTP to Mailpit (docker-compose
     `mailpit`, inbox at `:8025`). Config refuses `smtp` when
     `APP_ENV=production`, and `APP_WEB_URL` must be https outside
     development.

5. **Templates** are `html/template` and `text/template` pairs embedded in
   the binary, with golden tests. The HTML escapes everything a user
   controls (their name).

6. **Pacing.** At most one account email of each kind per account per
   minute (`AccountEmailCooldown`), held as a Redis `SET NX PX` marker keyed
   by kind and user ID; no address is stored. The public request endpoints
   are paced silently, so they stay enumeration-safe. The signed-in
   `POST /auth/email-verification/resend` answers 429 with `Retry-After`. If
   the cooldown store is down, emails go out anyway: the per-IP auth rate
   limit still bounds them, and a lost verification email is worse than an
   extra one.

7. **Failures after the account lookup are invisible to public callers.**
   `RequestPasswordReset` and `RequestEmailVerification` return nil for
   unknown accounts, verified accounts (verification only), running
   cooldowns and queue failures alike, and log the last. Registration
   succeeds even if its verification email can't be queued; the user can
   resend from the app.

8. **Logs.** The worker logs each job's template, task ID, attempt, outcome
   and a masked recipient (`a***@example.com`), never the link or the
   message. The dev-only token log line is gone; tests read tokens from a
   recording mailer instead.

## Consequences

- Local development and the web E2E suite need Mailpit
  (`docker compose up -d mailpit`). Playwright starts a worker beside the
  E2E API, and specs read links from Mailpit's API.
- Delivery depends on the worker running. If it's down, emails wait in
  Redis, sealed, and go out when it returns.
- Rotating `VAULT_MASTER_KEY` would strand queued emails. That's acceptable:
  their tokens expire within a day anyway.
- Response timing still differs slightly between known and unknown emails
  (a token insert and an enqueue). SECURITY.md lists this as a known
  residual.

## References

- MILESTONES.md Slice 2.1 (#87); SECURITY.md §3.6
- Code: `internal/mail/`, `internal/service/account_email.go`,
  `internal/ratelimit/cooldown.go`, `internal/jobs/jobs.go`,
  `cmd/worker/main.go`
- Web: `app/verify-email/`, `components/account/`, `lib/account/`
