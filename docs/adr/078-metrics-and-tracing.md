# ADR 078 — Metrics on an address of their own, traces when asked for

**Status:** Accepted
**Date:** 2026-12-22
**Context:** API, worker, self-hosted stack (Slice 11.1)
**Builds on:** ADR-026 and ADR-028 (rate limits), ADR-029 (the worker), ADR-036 (share tokens)

## Context

An operator could see logs, two health checks and, in the admin area, the
queues as they are now. Nothing said how many requests fail, how slow they are,
or whether the database pool is nearly used up. Self-hosters run Prometheus and
Grafana, and some an OpenTelemetry collector.

## Decision

1. **Prometheus metrics, on a listener of their own.** `API_METRICS_ADDR` and
   `WORKER_METRICS_ADDR` answer `GET /metrics` and nothing else, with no
   sign-in. It isn't a route on the API's port, which a proxy may publish. They
   are off unless set. The Compose stack sets both to `:9464`, which it doesn't
   publish and Caddy doesn't route to.
2. **Labels name kinds of things.** A route is its pattern
   (`/api/v1/share/{token}`), and a path no route matches is `unmatched`: paths
   hold ids and share links' tokens, and anyone can make up new ones, each a new
   series. A request refused on the way to its route has the pattern it got to,
   such as `/api/v1/workspaces/*`. No label holds a person, a workspace, an address or an error's text.
3. **Every 429 is counted by the limit it was over.** Whatever refuses a request
   notes its name (`auth`, `user`, `token`, `token-fail`, `streams`). A limit of
   one action, such as wrong passwords, counts as `action`.
4. **Live-update streams are left out of latency.** They last minutes by design,
   and would hide everything else. They count as requests, and as in flight.
   What can be listed ahead (limits, task types) is reported at 0 from the
   start, or Prometheus would miss each one's first time.
5. **The worker reads the queues when scraped.** It gives up on Redis within
   seconds and then reports `vaultly_queue_up 0`, with the rest of its metrics.
6. **Traces use the standard `OTEL_*` variables**, over OTLP/HTTP, and are off
   unless an endpoint is set. An exporter or protocol Vaultly doesn't have stops
   the start, rather than sending nothing in silence. Requests, jobs and the
   queries they make have spans; loops that poll and health checks don't.
7. **Spans hold names only**: the route, the job, sqlc's name for the query,
   Postgres's error code. The usual instrumentation libraries record the path, the
   query string, the statement and error messages, which here include share
   tokens, sign-in codes and people's addresses. So the spans are Vaultly's own.
8. **A caller's trace is linked, not continued.** Anyone on the internet can send
   `traceparent`, and continuing it would let them choose what is sampled.

## Consequences

- Metric names and labels are something operators build on. A test keeps the
  sample dashboard to metrics that exist.
- An API trace and the job it queued are two traces.
- Calls to Redis have no spans; they show as time between others.
- Tracing adds the OTLP exporter to the binaries, and with it gRPC's types,
  though gRPC itself isn't supported.

## References

- MILESTONES.md Slice 11.1; SELF_HOSTING.md §15; ENV_VARS.md §3.10a
- Code: `internal/metrics/`, `internal/tracing/`,
  `internal/api/middleware/observe.go`, `deploy/grafana/`
