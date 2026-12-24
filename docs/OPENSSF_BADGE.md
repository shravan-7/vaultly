# OpenSSF Best Practices badge

The answers for the *passing* badge, for whoever fills in the form at
[bestpractices.dev](https://www.bestpractices.dev/) and keeps it current. A
maintainer has to do it: it asks what the maintainers know and do, and signs in
with their GitHub account.

Vaultly has the passing badge since December 2026:
[project 18664](https://www.bestpractices.dev/projects/18664). How it was
applied for, and what to go through again when an answer changes:

1. Sign in with GitHub, choose **Get Your Badge Now**, and enter
   `https://github.com/shravan-7/vaultly` for both the project and the repository.
2. Answer each criterion as below. Leave the ones marked **You decide** until
   you've checked them yourself.
3. Add the badge it gives you to `README.md`, next to the Scorecard one, and tick
   Slice 12.4's line in `docs/MILESTONES.md`.

Paths are in the repository; the form wants them as
`https://github.com/shravan-7/vaultly/blob/main/<path>`.

## You decide

| Criterion | What to check |
| --- | --- |
| `know_secure_design`, `know_common_errors` | That a main developer knows the principles the form lists, and the common mistakes in this kind of software. `docs/SECURITY.md` shows the project's. |
| `report_responses`, `enhancement_responses` | That most reports of the last 2–12 months got an answer. When this was written, every issue was a maintainer's own. |
| `vulnerability_report_response` | That each private report of the last six months was answered within 14 days; "N/A" if there were none. |
| `no_leaked_credentials` | GitHub's secret scanning. It flags one value in `webhook_test.go`: the Standard Webhooks specification's public example, not a credential. Close that alert as "used in tests". |
| `vulnerabilities_fixed_60_days`, `vulnerabilities_critical_fixed`, `static_analysis_fixed`, `dynamic_analysis_fixed` | The repository's Security tab: no open Dependabot or CodeQL alert of medium severity or higher. |

## Basics

| Criterion | Answer | Where |
| --- | --- | --- |
| `description_good`, `interact`, `documentation_basics` | Met | `README.md` |
| `contribution`, `contribution_requirements` | Met | `CONTRIBUTING.md` |
| `floss_license`, `floss_license_osi`, `license_location` | Met: AGPL-3.0-only | `LICENSE` |
| `documentation_interface` | Met | `docs/API_SPEC.md`, `apps/api/internal/api/swagger/openapi.yaml`, `apps/cli/README.md` |
| `sites_https` | Met: GitHub and GHCR | |
| `discussion` | Met: GitHub issues, pull requests and discussions | |
| `english`, `maintained` | Met | `CHANGELOG.md` |

## Change control

| Criterion | Answer | Where |
| --- | --- | --- |
| `repo_public`, `repo_track`, `repo_interim`, `repo_distributed` | Met: git, every change through a pull request | `CONTRIBUTING.md`, "Branches and releases" |
| `version_unique`, `version_semver`, `version_tags` | Met: `vX.Y.Z` tags that can't be moved | `docs/adr/061-releases.md` |
| `release_notes` | Met | `CHANGELOG.md` |
| `release_notes_vulns` | "N/A" while no release has fixed a published vulnerability of Vaultly's own | `SECURITY.md` |

## Reporting

| Criterion | Answer | Where |
| --- | --- | --- |
| `report_process`, `report_tracker`, `report_archive` | Met | the repository's issues |
| `vulnerability_report_process`, `vulnerability_report_private` | Met: GitHub's private reporting | `SECURITY.md` |

## Quality

| Criterion | Answer | Where |
| --- | --- | --- |
| `build`, `build_common_tools`, `build_floss_tools` | Met: Go, npm, Docker, make | `CONTRIBUTING.md`, `Makefile` |
| `test`, `test_invocation`, `test_continuous_integration` | Met: `make test`, `npm test`, `make ci` | `.github/workflows/ci.yml` |
| `test_most` | Coverage isn't measured in CI; answer from what you know | `CONTRIBUTING.md`, "Testing" |
| `test_policy`, `tests_are_added`, `tests_documented_added` | Met | `CONTRIBUTING.md`, "Testing"; `.github/pull_request_template.md` |
| `warnings`, `warnings_fixed`, `warnings_strict` | Met: golangci-lint, ESLint and TypeScript, and any finding fails CI | `apps/api/.golangci.yml` |

## Security

| Criterion | Answer | Where |
| --- | --- | --- |
| `crypto_published`, `crypto_floss`, `crypto_working` | Met: AES-256-GCM, HKDF-SHA256, Argon2id, bcrypt, TLS | `docs/SECURITY.md` |
| `crypto_call` | Met: Go's standard library, `golang.org/x/crypto`, age, and libraries for JWT, one-time codes, passkeys and OpenID Connect (`apps/api/go.mod`). The encrypted ZIP puts the library's AES and HMAC together as the WinZip format says, since the library has no such format | `docs/adr/060-vault-export.md` |
| `crypto_keylength` | Met: AES-256 only, and RSA keys for session tokens of at least 2048 bits, checked at startup | `docs/SECURITY.md` |
| `crypto_weaknesses` | SHA-1 is used only as HMAC-SHA1 and in PBKDF2, where two standards need it: authenticator codes (RFC 6238) and the encrypted ZIP's format. Say so | `docs/adr/060-vault-export.md` |
| `crypto_pfs` | Met: TLS as Caddy and Go negotiate it | `docs/SELF_HOSTING.md` |
| `crypto_password_storage` | Met: Argon2id for accounts and bcrypt for share links, with a salt each | `docs/adr/018-argon2id-password-hashing.md` |
| `crypto_random` | Met: `crypto/rand`; CI refuses `math/rand` | `apps/api/.golangci.yml` |
| `delivery_mitm`, `delivery_unsigned` | Met: HTTPS, with images and CLI checksums signed by cosign | `.github/workflows/release.yml` |

## Analysis

| Criterion | Answer | Where |
| --- | --- | --- |
| `static_analysis`, `static_analysis_common_vulnerabilities`, `static_analysis_often` | Met: CodeQL, gosec and govulncheck, on every pull request | `.github/workflows/codeql.yml`, `.github/workflows/ci.yml` |
| `dynamic_analysis` | Met: Go fuzz tests and the race detector | `docs/adr/084-assurance.md` |
| `dynamic_analysis_unsafe` | "N/A": Go and TypeScript are memory-safe | |
| `dynamic_analysis_enable_assertions` | Met: the fuzz tests check properties | `docs/adr/084-assurance.md` |
