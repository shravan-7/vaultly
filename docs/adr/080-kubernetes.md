# ADR 080 — Kubernetes

**Status:** Accepted
**Date:** 2026-12-22
**Context:** Operations (Slice 11.3)
**Builds on:** ADR-039 (the owner role), ADR-057 (images and the `migrate` command), ADR-060 (export files), ADR-077 (live updates), ADR-079 (backups)

## Context

The Compose stack runs on one machine. Teams on Kubernetes had to write their
own manifests, and find out by themselves what may run more than once.

## Decision

1. **A Helm chart**, `deploy/helm/vaultly`, published with each release to
   `ghcr.io/shravan-7/charts`, signed like the images. Its version is the
   release's.
2. **No Postgres or Redis inside.** They hold the data, and a chart that starts
   a database is a poor way to run one.
3. **No secret in the values.** Helm keeps every release's values in the
   cluster. The chart names two Secrets that must exist: the app's, and the
   owner's, which only the migration and backup jobs get. The API and worker
   never see the owner's credentials (ADR-039). A secret put in `config` by
   mistake stops the install.
4. **Migrations are a `pre-install` and `pre-upgrade` hook.** If they fail, the
   upgrade stops and the old version goes on. During an upgrade the old version
   runs on the new schema for a moment, so a migration must leave what the
   release before it uses.
5. **API and web: two replicas by default, any number.** Neither keeps anything
   of its own: sessions and rate limits are in Redis and Postgres, live updates
   go through Redis. No sticky sessions.
6. **One worker, always.** It holds the scheduler, and two would run every
   periodic job twice. It isn't a setting, and it's replaced with `Recreate`, so
   there aren't two during an upgrade. Jobs wait in Redis meanwhile.
7. **Exports are shared**: a `ReadWriteMany` volume or a bucket. The worker
   writes them and any API replica serves them.
8. **Locked down:** no root, no writable root filesystem, no capabilities, no
   Kubernetes credentials.
9. **The database's owner needn't be a superuser**, which no managed Postgres
   gives. Migration 000047 needed one, for a `SET` clause on a function. It was
   changed in place, since it couldn't run there at all, and 000050 brings
   existing databases to the same function.

## Consequences

- An operator brings an ingress controller, a certificate and shared storage.
- The worker is a single point of failure for jobs, not for the site.
  Kubernetes restarts it, and what was queued runs then. Leader election for
  the scheduler would allow more; nothing needs it yet.
- `deploy/helm/kind-test.sh` installs the chart in kind and uses it, in CI, when
  the API, web app or deploy files change.
