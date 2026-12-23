# ADR 084 — Fuzzing, tested upgrades and the promise of 1.0

**Status:** Accepted
**Date:** 2026-12-23
**Context:** API Service / CLI / CI / Releases (Slice 12.4)
**Builds on:** ADR-038 (the secret blob), ADR-060 (export), ADR-061 (releases), ADR-068 (API stability), ADR-070 (import), ADR-079 (backups)

## Context

1.0 tells people they can rely on Vaultly. The parts where a mistake costs the most are the ones
that encrypt and the ones that read files from outside, and tests with examples only cover what
someone thought of. Upgrades were tested from the previous release, by hand, before a release. The
API policy said what changes after 1.0, and nothing held a release to it.

## Decision

1. **Go's own fuzzing, no service.** Each test is a `func Fuzz…` beside the code, in the package's
   tests. They state a property rather than a result:
   - what's sealed opens to the same bytes, and to nothing with a bit changed, under other
     associated data, or as another version's value; text that wasn't sealed never opens;
   - the settings for master keys give a ring or an error that repeats no key;
   - any import file is read or refused with a reason, and its rows keep to what the importer promises;
   - API keys exported as `.env` import as the same values, each under a name of its own; an encrypted ZIP
     opens with its password to what was put in it, and with no other;
   - a backup with any contents, encrypted for the right key, is read or refused;
   - what the CLI reads from a `.env` file, it writes so that it reads back the same.

2. **They run in CI**, in the job `Go · fuzz tests`: 30 seconds each on a change to the API or the
   CLI, 5 minutes each every week. `go test` runs their seeds as ordinary tests. An input that
   failed is committed to `testdata/fuzz` with the fix, so it's tried ever after. CI keeps no
   made-up inputs between runs: each starts from the seeds.

3. **Every earlier release is upgraded to each change of the API, the web app or the deploy files.** `deploy/upgrade-test.sh` takes the list
   from the repository's tags, runs the images that were published, writes data, replaces them
   with this checkout's, reads the data back and changes it. So a release can be skipped. It's
   the job `Self-hosting · upgrade from every release`, three stacks at once.

4. **From 1.0, only a new major version breaks the API**, as ADR-068 said. The release workflow
   refuses a tag whose changelog section has a breaking API change when it isn't `X.0.0`, unless
   every one is a security fix. CI makes the same check on the changelog's newest version, so a
   release's pull request fails before there's a tag.

## Consequences

- Fuzzing found, before this was merged, that a `.env` export could give two API keys one name.
- 30 seconds finds shallow mistakes. The weekly run goes deeper, but a clean run proves nothing.
- The upgrade test covers an account, two-factor, a workspace, a vault and a secret with history:
  not every table. It grows by one run with each release.
- A tag can't be deleted, so one whose release failed stays. The upgrade test skips a version with
  an image missing from the registry, and says so; any other trouble pulling one fails it.
- Pre-releases aren't upgraded from.
- The OpenSSF Best Practices badge and an independent security review are the rest of Slice 12.4.
  `docs/OPENSSF_BADGE.md` holds the answers for the first.
