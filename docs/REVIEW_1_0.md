# Review before 1.0

**Date:** 2026-12-23, on Slice 12.4 (`bd7df6d`)
**Covers:** the API, worker, CLI, web app, database schema, Docker images, Compose stack, Helm
chart, Makefiles, CI, local development and docs.

How it was done: reading the code that everything else goes through (startup, routing, middleware,
settings, logging, the API client, the deploy files), and tools over the rest: deadcode, knip,
actionlint, shellcheck, a comparison of every setting with the places that should pass it on, and
a query for foreign keys without an index. Not every handler, service and component was read line
by line, so this isn't a security audit; that review is a separate item of Slice 12.4.

**Priority:** 1 = wrong or lost behavior someone will run into; 2 = a standard practice missing;
3 = tidying. A ✓ marks what's fixed on `main`.

## Operating an instance

| # | P | Finding | Fix |
| --- | --- | --- | --- |
| O1 ✓ | 1 | The Compose stack passes on only some settings. 27 the API reads aren't among them. Five are for development or fixed by the stack, but the rest are ones an operator may set, such as `LOGIN_MAX_FAILED_ATTEMPTS`, `JWT_REFRESH_TOKEN_TTL_DAYS`, `WORKER_CONCURRENCY` and the `CRON_*` schedules. Set in `deploy/.env`, they silently do nothing. | Pass them on, and test that every setting is passed on or listed as development only. |
| O2 ✓ | 1 | In production the request log is sampled by level and every request is "info", so under load most 500s are dropped with the rest. | Log 5xx as errors, outside the sampling. |
| O3 ✓ | 1 | A panic in a request is printed to stderr as colored text, not in the structured log, and the client gets a 500 with an empty body. | Our own recoverer: one structured record, and the usual error body. |
| O4 ✓ | 2 | The request id is only in the request log. Error records don't carry it and the client never sees it, so an error can't be matched to its request. | Return `X-Request-Id`, and put the id on the errors logged for a request. |
| O10 ✓ | 1 | About 100 places answer a 500 without logging why: an operator sees that a request failed and nothing else. | The cause goes on the request's log line. |
| O5 ✓ | 2 | The log level is fixed at "info"; the worker can't be switched to debug as the API can. | `LOG_LEVEL`, and the same SIGHUP switch in the worker. |
| O6 ✓ | 2 | Health checks fill the request log, one every few seconds. | Log them at debug unless they fail. |
| O7 ✓ | 2 | Compose containers run with Docker's default privileges and unlimited log files, unlike the Helm chart's. | `no-new-privileges`, dropped capabilities and a read-only root where the image allows it; log rotation. |
| O8 ✓ | 2 | `DATABASE_MAX_IDLE_CONNS` is documented and read, and does nothing. | Remove it, and say so in the changelog. |
| O9 ✓ | 3 | Some foreign keys that deletes and purges follow have no index, such as `share_links.secret_version_id`. | Measured: two of them made the nightly trash purge scan whole tables. With an index each, purging 50 of 100,000 secrets takes 14 ms instead of 1.9 s. The other tables are small or never deleted from. |

## API

| # | P | Finding | Fix |
| --- | --- | --- | --- |
| A1 ✓ | 2 | A body over the limit answers 400 "validation failed". | 413, with its own error code. |
| A2 ✓ | 2 | An unknown path or method answers plain text, not the API's error format. | JSON 404 and 405. |
| A3 ✓ | 2 | `openapi.yaml` lacks 28 routes the API serves (#215), so the stability promise doesn't cover them. | Add them, and a test that walks the router. |
| A4 ✓ | 3 | Text after the JSON body is ignored. | Refuse it. |
| A5 ✓ | 3 | The server doesn't set how long an idle connection or slow headers may take; it inherits other limits. | Set them. |
| A6 ✓ | 3 | `NewCipherFromHex` is used only by a test. | Remove it. |

## Web app

| # | P | Finding | Fix |
| --- | --- | --- | --- |
| W1 ✓ | 2 | Requests to the API have no timeout: if it stops answering, a page loads for ever. | A default, longer for imports. |
| W2 ✓ | 3 | About 40 exports nothing imports, an unused component (#217) and four unneeded packages, one of them a whole command-line tool. | Remove them, and check in CI. |

## Local development

| # | P | Finding | Fix |
| --- | --- | --- | --- |
| D1 ✓ | 1 | Postgres, Redis and Mailpit listen on every network interface, with passwords that are in the repository. | Listen on 127.0.0.1. |
| D2 ✓ | 1 | Without a root `.env`, Postgres's health check has no user or database name. | Use the same defaults as the service. |
| D3 ✓ | 1 | The Compose file's default database user isn't the one in `apps/api/.env.example`. | One user in both. |
| D4 ✓ | 2 | First setup is by hand: copy two files, generate a key pair and a master key, install `migrate`. | `make setup`, which never overwrites a file. |
| D5 ✓ | 2 | `make dev` starts the databases and asks for three more terminals. | Run everything in one, each line marked with its service; Ctrl-C stops all. |
| D6 ✓ | 2 | The Makefiles have no CLI targets, `make test` skips the web app and the CLI, and tools are suggested at `@latest` though CI pins them. `make lint` fails on a Go newer than the linter. | Add the targets; pin the versions, and the linter's Go, in one place. |
| D7 ✓ | 2 | Local log lines carry a full timestamp with zone and raw durations (`1.234567ms`), and nothing lines up. | Clock time, rounded durations, aligned levels, status first. |
| D8 ✓ | 2 | Editing `ci-local.sh` while it runs breaks that run. | Have bash read it whole first. |
| D9 ✓ | 3 | No `.editorconfig` or `.gitattributes`. | Add them. |

## Tests and docs

| # | P | Finding | Fix |
| --- | --- | --- | --- |
| T1 ✓ | 2 | `TestSecretSearch_IndexesAreUsed` fails now and then (#218). | Make it deterministic. |
| T2 ✓ | 3 | Some docs describe directories and versions that are gone (#216). | Correct them; `PRD.md` is history and stays. |

## Left for a decision

- The agent skills are tracked twice, in `.claude/skills` and `.agents/skills`: about 250 files,
  some over 1 MB. Keeping one copy, or none, would make clones smaller.
- Pinning the Compose stack's own images (Postgres, Redis, Caddy) by digest is safer against a
  changed image, but operators would then get their security fixes only with a Vaultly release.

## Checked, and fine

HTTP clients all have timeouts, `math/rand` is banned, every migration has a way down, workflows
pin actions by commit, secrets stay out of request logs, logged values can't forge lines or send
terminal codes, no relative link in the docs is broken, and there are no leftover TODOs.
