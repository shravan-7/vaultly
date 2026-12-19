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
     the pull request's base branch.
   - A breaking change passes only if the pull request adds to the
     `### Breaking API changes` subsection of `[Unreleased]`. An entry left
     by an earlier pull request doesn't count.
   - oasdiff also knows `x-sunset`, so removing something early is
     breaking too.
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
- The CLI and the Action are covered by the policy, but no tool checks
  them. Their own tests are the guard.
- Deprecation shows only in the spec and the changelog. Responses carry no
  `Deprecation` or `Sunset` header. If clients need a runtime signal, that
  can be added later without breaking anything.
