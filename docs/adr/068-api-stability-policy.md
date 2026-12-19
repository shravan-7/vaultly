# ADR 068 — The API stability policy

**Status:** Accepted
**Date:** 2026-12-19
**Context:** API, CLI, CI (Slice 8.4)
**Builds on:** ADR-061 (releases), ADR-065 (service accounts), ADR-066 (the CLI), ADR-067 (the GitHub Action)

## Context

With service accounts, the CLI and the GitHub Action (Slices 8.1–8.3),
`/api/v1` has clients outside this repository: scripts and CI jobs people
write, and CLI binaries and Action versions they pin. Those clients don't
upgrade in lockstep with a server. Until now nothing said what an upgrade
may break, and nothing checked it. Vaultly is pre-1.0, where Semantic
Versioning allows anything, but people already depend on it.

## Decision

1. **A written policy, [docs/API_STABILITY.md](../API_STABILITY.md).** It
   covers what `openapi.yaml` describes, the CLI's commands, flags, exit
   codes and JSON, and the Action's inputs and outputs. Message wording,
   field order and undocumented routes are excluded.

2. **Compatible changes in any release; clients must tolerate them.**
   Added endpoints, optional fields, response fields, error codes and
   listed values are all compatible. Clients ignore what they don't know.

3. **Breaking changes go through deprecation.** Deprecation means
   `deprecated: true` and `x-sunset` in `openapi.yaml`, plus a
   **Deprecated** changelog entry. The thing stays for two minor releases
   and six months, whichever is later. It is then removed under
   **Breaking API changes**: in a minor release before 1.0, and only in a
   major release after. The same rules apply before 1.0: being pre-1.0 is
   not a licence to break clients. Security fixes are the one exception.

4. **CI enforces the spec side.**
   - The `API · compatibility` job runs oasdiff (pinned, v1.46.0) against
     the base as it is when the job runs (the merge commit's first parent).
   - oasdiff's error level alone is too narrow. It reports a removed
     optional response field or status code as `info`, and a deleted path
     whose `x-sunset` has passed not at all. So the script also counts
     every warning, every `*-removed` change at any level, and the paths
     and operations `oasdiff diff` reports deleted.
   - A breaking change passes only if the pull request adds a new item to
     the `### Breaking API changes` subsection of `[Unreleased]`. Items
     are compared as a set, so an item left by an earlier pull request, a
     reordering, or a placeholder such as `- None.` doesn't count.
   - Removing something undeprecated, or before its `x-sunset`, fails even
     with an item, unless the item is marked `- **Security:**`. The
     changelog can't waive the deprecation period.
   - If the base's spec doesn't load, the job warns and passes. That
     happens with this pull request, which fixes the spec: it referred to a
     `Message` response that didn't exist, so no tool could load it.

5. **The spec must cover the CLI.** Rather than keep a list, the
   integration suite's server records the route each request from the CLI
   matched, identified by the built CLI's User-Agent. Every test that runs
   the CLI or the Action then checks those routes against `openapi.yaml`
   when it ends. A test asserts all nine of the CLI's routes are seen,
   refresh included, so the recorder can't silently record nothing.

## Consequences

- A pull request that removes or renames anything in the spec needs a
  changelog entry, or a deprecation first.
- oasdiff checks the spec, not the code. A handler that changes behaviour
  without changing `openapi.yaml` is caught only by review and by tests.
  It checks the `x-sunset` date but can't count releases, so the "two
  minor releases" half of the period is a reviewer's check.
- The CLI and the Action are covered by the policy, but no tool checks
  them. Their own tests are the guard.
- Deprecation shows only in the spec and the changelog. Responses carry no
  `Deprecation` or `Sunset` header. If clients need a runtime signal, that
  can be added later without breaking anything.
