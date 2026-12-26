# ADR 105 — What one request, or a crowd of them, may take

**Status:** Accepted
**Date:** 2026-12-26
**Context:** API Service / Worker
**Builds on:** ADR-018 (password hashing), ADR-029 (scheduled jobs)

## Context

The API had no bound on three things that grow with use. Each password hash takes 19 MiB, and as many were
made at once as people signed in. A slow query kept its connection until it was done, long after anyone
could get the answer. And the daily job expired all the secrets that were due in one transaction.

## Decision

1. **At most eight passwords are hashed at once,** and no more than the API has cores. The rest wait their
   turn. More at once isn't faster: on 16 threads, 4 made 153–155 a second, 8 made 156–168, and 16 made
   158–163.
2. **A request's work ends after 25 seconds.** Its queries are canceled in Postgres too. The server stops
   writing after 30, so a later answer would reach nobody. The live stream has no such limit.
3. **The limit is on the request, not a `statement_timeout` in Postgres.** With a pooler in between
   (PgBouncer), that setting could end up on a connection the worker uses, whose jobs may take longer.
4. **The daily job expires 500 secrets in a transaction,** until none are due.

## Consequences

- When many sign in at once, the last ones wait longer. The rate limits bound how many there are.
- Whoever raises `ARGON2_MEMORY_KIB` should give the API memory for sixteen hashes: eight being made, and
  as much again that Go hasn't cleaned up yet.
- Work that goes on after the answer has a context of its own, and isn't cut off.
