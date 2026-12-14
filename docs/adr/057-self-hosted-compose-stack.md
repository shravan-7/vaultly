# ADR 057 — The self-hosted Compose stack

**Status:** Accepted
**Date:** 2026-12-14
**Context:** Deployment (Slice 6.3)
**Builds on:** ADR-039 (the app role), ADR-056 (self-hosted first)

## Context

ADR-056 makes self-hosting the primary deployment. A self-hoster needs images
and a stack they can start on one machine, and the stack must keep the
guarantees the code relies on: the API and worker connect as `vaultly_app`,
which can't change the schema or rewrite history (ADR-039), and migrations
run as the owner. Before this slice the only way to get there was by hand
(`scripts/db/app-role.sql`, then `\password`).

The web app also baked the API's URL into its JavaScript at build time
(`NEXT_PUBLIC_API_URL`), so an image served one domain.

## Decision

1. **One stack in `deploy/`, configured by one `.env`.** Postgres, Redis, the
   API, the worker and the web app behind Caddy, which obtains and renews the
   HTTPS certificate itself. `deploy/init-env.sh DOMAIN` writes the `.env`
   with new secrets. Only Caddy publishes ports.
2. **The API is on the web app's origin.** Caddy routes `/api/*` and `/ws/*`
   to the API and everything else to the web app. The web image builds with
   `NEXT_PUBLIC_API_URL=/api/v1`, and reads what differs per instance
   (`APP_WEB_URL`, `SOURCE_URL`) when the server runs. One image serves any
   domain, and the browser makes no cross-origin calls.
3. **A one-shot `migrate` command does the owner's work on every start.** As
   the owner, it applies pending migrations (golang-migrate, sharing
   `schema_migrations` with the CLI), creates `vaultly_app` if it's missing,
   applies its grants (`app-role.sql`, embedded) and sets its password. The
   API and worker start only after it succeeds. It refuses to run as
   `vaultly_app`, and refuses an app password equal to the owner's.
4. **The app role's password is sent as a SCRAM-SHA-256 verifier**, computed
   by `migrate`, so the plain text never reaches Postgres or its statement
   log. Passwords are URL-safe ASCII (they go into `DATABASE_URL`), where
   SASLprep changes nothing.
5. **The owner's password reaches only Postgres and `migrate`.** The compose
   file lists each service's variables rather than passing the whole `.env`,
   so a compromised API or worker can't read the owner's credentials from its
   environment.
6. **Images:** the API and worker are static Go binaries on distroless
   (`nonroot`); the `migrate` binary ships in the API image. The web app is
   Next.js standalone on `node:24-alpine` as `node`. Images have no shell, so
   each binary answers its own health check (`api healthcheck` probes
   `/readyz`; `worker healthcheck` probes the worker's `/healthz`, which pings
   Postgres and Redis).

## Consequences

- The deployment is tested end to end by `deploy/smoke-test.sh`: from an
  empty `.env` to a signed-in first account, checking the connected roles.
- Running the API on a different origin from the web app needs a web image
  built with that origin; the published image assumes the same origin.
- `TRUSTED_PROXIES` defaults to the private ranges in the stack: the API's
  port isn't published, so only containers on the stack's network reach it.
  Behind another proxy, the operator sets it.
- The worker's health check (planned for 6.5) shipped here.
