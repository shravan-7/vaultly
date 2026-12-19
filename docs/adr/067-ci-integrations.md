# ADR 067 — CI integrations: a GitHub Action over the CLI, and recipes

**Status:** Accepted
**Date:** 2026-12-19
**Context:** CLI, CI (Slice 8.3)
**Builds on:** ADR-065 (service accounts), ADR-066 (the CLI)

## Context

Service accounts (ADR-065) and the CLI (ADR-066) already let any CI job read
secrets: set `VAULTLY_TOKEN` and run `vaultly run`. GitHub Actions users
expect one step that loads secrets into the job. The values must be masked
in the logs, available to later steps, and loaded without installing
anything by hand. Other platforms (GitLab CI, Docker Compose, systemd) need
working, safe examples more than new code.

## Decision

1. **The action is a JavaScript action in this repository,
   `actions/secrets`, used as `shravan-7/vaultly/actions/secrets@<tag>`.**
   It has to be JavaScript: its outputs are named by the workflow
   (`DB_PASSWORD=…`), and a composite action can only declare fixed
   outputs. It runs on the runner's own Node (`node24`), with no
   dependencies and no build step, so the code people review is the code
   that runs.

2. **It uses the CLI and doesn't speak the API itself.** The action
   downloads the release's CLI and runs `vaultly get … --json` and
   `vaultly env … --json`. This keeps one client of the API: the action
   gets the CLI's naming of variables, its refusal of variables that run
   code (`PATH`, `LD_PRELOAD`, …), its error messages and its retries. It
   also adds nothing new to the routes that Slice 8.4 must keep stable.
   - The CLI version follows the action's tag when it's an exact release
     (`@v0.3.0` uses CLI 0.3.0), so pinning one pins both. A branch, a SHA
     or a major tag gets the latest release; `cli-version` and `cli-path`
     override this. `cli-version` must look like a version, since it
     becomes part of a URL and a path.
   - The archive is checked against the release's `checksums.txt`, served
     from the same release, before it's unpacked. That catches corruption
     and a swapped asset, but not a compromised release, since the
     checksums would be swapped with it. Checking the cosign signature
     would need cosign on the runner, so people who want it install the
     CLI themselves and pass `cli-path`.
   - The token reaches the CLI through its environment, never its
     arguments, and the keychain is off (`VAULTLY_NO_KEYRING`). The
     action's own `INPUT_*` variables aren't passed on. A vault name
     starting with `-` is refused, since the CLI would read it as a flag.

3. **Masked before anything else is printed.** The action masks the token
   first. It masks each value, and each line of a multi-line value (the
   runner masks line by line), as soon as the CLI returns it. No error
   quotes the CLI's output. Values
   are written to `GITHUB_ENV` and `GITHUB_OUTPUT` with a random
   `ghadelimiter_<uuid>` delimiter, so a value can't end its entry early
   and set other variables; names are checked against
   `[A-Za-z_][A-Za-z0-9_]*` for the same reason. Two sources giving the same name fail the step
   rather than letting one win silently. `export-env: false` keeps the
   values out of the job's environment for workflows that pass them only
   to the steps that need them.

4. **Tested twice.** The API's integration suite runs the action against a
   live API, the way the runner does: inputs as `INPUT_*` with
   `action.yml`'s defaults, and files for `GITHUB_ENV` and `GITHUB_OUTPUT`.
   It uses the CLI built from the same commit and a real service account
   token, and asserts the values, the masks and their order, and the
   errors. CI also runs the action through a real runner with a stand-in
   CLI, which checks what only the runner does: reading `action.yml` and
   passing environment variables and outputs to later steps. Whether the
   runner then hides a masked value is GitHub's part. That job doesn't
   check it; the integration suite checks that every mask is sent, in time.

5. **Other platforms get recipes, not plugins** (`docs/CI_RECIPES.md`).
   Each recipe uses `vaultly run` with the token taken from the platform's
   own secret store: a masked, protected GitLab variable, a Compose secret
   file, or a systemd credential (`LoadCredential=`). Each keeps the token
   out of the unit and container configuration. The CLI no longer needs a
   home directory when it has a token, since a systemd service often has
   none.

## Consequences

- A release must publish the CLI archives and `checksums.txt` before its
  tag is used by the action; the release workflow already does both in one
  run.
- The action's inputs and outputs are a public interface, versioned with
  the repository's tags. Slice 8.4's stability policy covers them.
- Masking hides only exact matches. A value printed after transformation
  (base64, split) is not hidden. The action's README says so, and warns
  against `pull_request_target` with untrusted code.
