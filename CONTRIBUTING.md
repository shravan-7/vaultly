# Contributing to Vaultly

Thank you for your interest in contributing to Vaultly. This document outlines the contribution process and guidelines.

---

## Project Overview

Vaultly is a monorepo containing:

- **apps/api** — Go backend service (REST API + background worker)
- **apps/web** — the web app (React, built by Vite)
- **docs/** — Project documentation (architecture, API spec, security design, decisions)

---

## Getting Started

1. **Clone the repository**

```bash
git clone https://github.com/shravan-7/vaultly.git
cd vaultly
```

2. **Set up the development environment**

You need Docker, Go, Node.js (the version in `.nvmrc`) and `openssl`.

```bash
make setup   # settings with new keys, packages, database; safe to run again
make dev     # the API, the worker and the web app; Ctrl-C stops them
make help    # everything else
```

The web app is at http://localhost:3000 and its emails at
http://localhost:8025. The databases accept connections from your computer
only. The other tools (`migrate`, `sqlc`, `golangci-lint`) need no installing:
`make` runs the versions the project uses.

More in [apps/api/README.md](apps/api/README.md) and
[apps/web/README.md](apps/web/README.md).

3. **Fill it with demo data** (optional)

```bash
make seed
```

This creates a demo workspace with members of every role, vaults, secrets of
each type, a share link and a pending access request, so you can click
through the app at once. It prints the accounts to sign in with.

4. **Find something to work on**

- [**Good first issues**](https://github.com/shravan-7/vaultly/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)
  are small and self-contained, with what "done" means and where to look.
- [**Help wanted**](https://github.com/shravan-7/vaultly/issues?q=is%3Aissue+is%3Aopen+label%3A%22help+wanted%22)
  issues are larger or need someone with a particular skill.
- The planned features are slices in [docs/MILESTONES.md](docs/MILESTONES.md),
  each an issue with acceptance criteria. Say on the issue that you'd like to
  take one before starting, so two people don't build the same thing.

5. **Create a branch**

```bash
git checkout -b feature/your-feature-name
# or
git checkout -b fix/your-bug-fix
```

---

## Development Workflow

> **CI enforces all of these checks.** Every pull request — and every push to
> `main` — runs linting, formatting, type-checking, tests, and a build for both
> the API and the web app via the `CI` workflow (`.github/workflows/ci.yml`).
> A PR cannot merge until the full gate passes, so run it here first:
>
> ```bash
> make ci                    # the CI jobs your changes call for, E2E included
> make ci JOBS=all           # every CI job
> make ci JOBS="web e2e"     # some of them, by their names in ci.yml
> ```
>
> Like CI, it skips the jobs whose part of the repo your branch and your
> uncommitted files don't change, and says which. The rules are `ci.yml`'s own.
>
> It works on a clean copy of your files, uncommitted ones too, with CI's
> tool versions and its own database, so it doesn't touch your dev stack. It
> needs Docker, Go, Node, `curl`, `jq` and `openssl`. CodeQL runs on GitHub only.
> How much runs at once depends on your CPUs and free memory. Starting or
> stopping other containers meanwhile can fail a browser test with
> `ERR_NETWORK_CHANGED`; run it again with `make ci JOBS=e2e`.
> The commands below are quicker while you work.

### Backend (Go)

1. **Make your changes** in `apps/api/`
2. **Generate sqlc code** if you modified `.sql` files:

```bash
make sqlc
```

3. **Run tests**

```bash
make test-api          # All the API's tests
make test-unit         # Its unit tests only
make test-integration  # Its integration tests (requires Docker)
make test-e2e          # Web E2E against a live API (requires `make dev-infra`)
make test              # The API's, the CLI's and the web app's tests
```

4. **Run linter**

```bash
make lint-api   # or make lint, for the CLI and the web app too
```

5. **Build locally**

```bash
make build-api
make build-worker
```

### Frontend (React)

1. **Make your changes** in `apps/web/`
2. **Run type checking**

```bash
npm run type-check
```

3. **Run linter**

```bash
npm run lint
```

4. **Test the build**

```bash
npm run build
```

---

## Commit Guidelines

### Commit Message Format

Use clear, descriptive commit messages:

```
feat: add TOTP setup endpoint
fix: resolve race condition in vault membership check
docs: update architecture diagram
refactor: extract encryption logic to dedicated package
test: add integration tests for access request flow
```

### What to Include

- **Scope**: What area does this change affect? (auth, vaults, secrets, etc.)
- **Why**: Why is this change necessary?
- **Breaking changes**: Does this change existing behavior? If so, document how to migrate. For the API, the CLI and the GitHub Action, follow [docs/API_STABILITY.md](docs/API_STABILITY.md): deprecate first, and list removals under `### Breaking API changes` in `CHANGELOG.md` (CI checks `openapi.yaml`).

---

## Pull Request Process

1. **Ensure your branch is up to date**

```bash
git fetch origin main
git rebase origin/main
```

2. **Push your changes**

```bash
git push origin feature/your-feature-name
```

3. **Create a pull request**

- Provide a clear title describing the change
- Reference any related issues (e.g., "Fixes #123")
- Describe the changes and their rationale
- Include screenshots for UI changes

4. **Address review feedback**

- Respond to all review comments
- Make requested changes or explain why not
- Keep the conversation focused and constructive

---

## Code Style

### Go (Backend)

- Follow standard Go conventions (use `gofmt`)
- Run `make lint` before committing
- Write unit tests for all service layer methods
- Use descriptive variable names; avoid abbreviations

### TypeScript (Frontend)

- Use TypeScript strictly (no `any` types without justification)
- Follow React best practices (hooks, component composition)
- Use shadcn/ui components where applicable
- Keep components small and focused

### Documentation

- Update relevant documentation when making changes
- Add comments for non-obvious logic
- Keep API spec in sync with implementation changes

---

## Testing

A change that adds or alters behavior comes with automated tests of it, and a
bug fix with a test that fails without it.

### Backend Tests

- **Unit tests**: Mock repositories; test service layer logic
- **Integration tests**: Use testcontainers; test real database interactions
- **Minimum coverage**: Aim for 80% coverage on new code
- **Fuzz tests** (`func Fuzz…`): for code that reads input from outside, such
  as a file to import, or that encrypts. `go test` runs their seeds and
  `make fuzz` makes up more, as CI does. If one fails, commit the input it
  wrote to `testdata/fuzz` with the fix.

### Frontend Tests

- Unit tests for utilities and hooks
- Component tests for interactive elements
- E2E specs (`apps/web/e2e/`, Playwright) for flows that need the real API,
  such as session recovery. `make test-e2e` boots its own API (:18080) on a
  throwaway `<db>_e2e` database and a production web build (:13000), so your
  dev servers on :8080/:3000 keep running. First run: `npx playwright install chromium`. `E2E_BROWSER=firefox` (or `webkit`) runs them in another; CI runs all three.
  One pass misses a spec that fails now and then: after a change to sign-in,
  live updates or navigation, repeat the specs it touches, with
  `npx playwright test <spec> --repeat-each=20` in `apps/web`.
- Manual testing for UI flows

---

## Developer Certificate of Origin

Vaultly accepts contributions under the
[Developer Certificate of Origin 1.1](https://developercertificate.org) (DCO).
By adding a `Signed-off-by:` line to a commit, you certify that you wrote the
change, or otherwise have the right to submit it under the project's license.

Sign off every commit you make with `-s`. This applies to commits made after
the move to open source (ADR-056); the earlier history isn't signed off and
doesn't need to be:

```bash
git commit -s -m "fix(shares): keep the view count when a link is revoked"
```

The name and email in the sign-off must match the commit's author. To sign
off commits you've already made on your branch:

```bash
git rebase --signoff origin/main
```

A check on every pull request (the DCO workflow) verifies this; run it
yourself with `.github/scripts/check-dco.sh origin/main`. Dependabot's pull
requests are the one exception.

There is no contributor license agreement: your contribution is licensed under
AGPL-3.0-only, like the rest of Vaultly (ADR-056).

---

## Branches and releases

Vaultly uses trunk-based development:

- **`main` is always releasable.** Nobody pushes to it directly: every change
  arrives through a pull request that passes `CI result` and `DCO sign-off`,
  is up to date with `main`, and has no unresolved review threads. Force
  pushes and deleting `main` are blocked (repository ruleset).
- **Work on a short-lived branch** named for the change, `feat/…`, `fix/…`,
  `docs/…` or `chore/…`, and keep it small: one pull request per change.
- **Pull requests are merged with a merge commit** (squash and rebase merging
  are off), so every signed-off commit stays in the history as written. The
  branch is deleted on merge.
- **Releases are tags** on `main`, `vX.Y.Z`, and are permanent: release tags
  can't be moved or deleted, and published releases can't be changed.
- **Release branches only when needed.** Fixes go into the latest release
  only (SECURITY.md). If `main` already holds changes that aren't ready to
  ship, fix `main` first, then branch `release/X.Y.x` from the latest
  release's tag, cherry-pick the fix, and tag `vX.Y.(Z+1)` from that branch.
  Never patch an older release line this way: the release workflow moves
  `latest` to every non-pre-release tag. There is no long-lived `develop`
  branch.

## Releases (maintainers)

Versions follow Semantic Versioning (ADR-061). To release:

1. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD`,
   start a new empty `## [Unreleased]` above it, and make sure the section
   opens with its **breaking configuration changes** (or says there are none).
   Breaking API changes, if any, have their own `### Breaking API changes`
   subsection; from 1.0 on, those need a new major version, and the release
   workflow refuses them in any other. Update the version in
   `docs/SELF_HOSTING.md`'s examples.
2. Check that `main`'s last CI run passed. It includes the upgrade from every
   earlier release (`make upgrade-test` here).
3. Merge, then tag the merge commit and push the tag:
   `git tag -s vX.Y.Z -m "Vaultly vX.Y.Z" && git push origin vX.Y.Z`.

The release workflow (`.github/workflows/release.yml`) builds and signs the
images, pushes them to GHCR, and creates the GitHub release from the
changelog section. A tag like `vX.Y.Z-rc.1` makes a pre-release, without
moving `latest`.

Release tags are permanent (they can't be moved or deleted), so check step 1
before tagging. If a release run fails, fix the cause on `main` and release
the next patch version; the failed version number is skipped.

---

## Questions or Issues?

- **Bug reports and feature requests**: open an issue on GitHub. For a feature,
  describe the problem first; larger changes are easier to land when they're
  discussed before the code is written.
- **Security problems**: never in a public issue. Follow [SECURITY.md](SECURITY.md).
- **Questions and ideas**: start a
  [discussion](https://github.com/shravan-7/vaultly/discussions).
- **Conduct**: everyone taking part follows the
  [code of conduct](CODE_OF_CONDUCT.md).

---

## License

Vaultly is licensed under the [GNU Affero General Public License v3.0](LICENSE)
(AGPL-3.0-only). By contributing, you agree that your contributions are
licensed under the same terms.
