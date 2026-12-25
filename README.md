# Vaultly

Open-source, self-hosted secret sharing for teams.

[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat&logo=go)](https://go.dev/)
[![React](https://img.shields.io/badge/React-19-149ECA?style=flat&logo=react&logoColor=white)](https://react.dev/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-336791?style=flat&logo=postgresql)](https://www.postgresql.org/)
[![CI](https://github.com/shravan-7/vaultly/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/shravan-7/vaultly/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/shravan-7/vaultly/badge)](https://scorecard.dev/viewer/?uri=github.com/shravan-7/vaultly)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/18664/badge)](https://www.bestpractices.dev/projects/18664)

Vaultly is a credential store you run yourself. Your team keeps API keys,
passwords, SSH keys, `.env` files and database credentials in shared vaults,
grants access through requests and approvals, and shares a single secret with
someone outside through a link that expires. Every access is in an audit log
that can't be edited.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-dark.png">
  <img alt="Home: a search field, the secrets at hand, what needs you, and how secure the workspace is" src="docs/images/dashboard.png">
</picture>

Secrets are encrypted with AES-256-GCM using a master key that only your
instance holds.

> **Status:** before 1.0. The API is already kept [compatible](docs/API_STABILITY.md)
> between releases. No third party has reviewed the security yet; how it works
> is in [SECURITY.md](docs/SECURITY.md). Releases are in
> [CHANGELOG.md](CHANGELOG.md), each with signed images for amd64 and arm64.

## Features

**Secrets**

- Six types: password, API key, environment file, SSH key, database credential, secure note
- Custom fields on any secret, hidden or not, encrypted with its values
- A password and passphrase generator in the form
- Import from `.env` files, Bitwarden, 1Password or any CSV, with a preview first
- Full version history, comparing any two versions, and restoring an old one
- Copied the way they're used: a database credential as a connection string, an
  SSH key as its command, a file as a download
- Expiry dates and reminders to change a secret, with an email before it's due
- One-time codes next to the password they belong to
- A page of what's weak, old, overdue or used twice
- A list of every secret someone who leaves has seen, to change
- Search from any page with Ctrl K, and copy a value without opening its page
- Filters, favorites and changes to several secrets at once, across every vault you can open
- A trash that restores what was deleted

![A vault's secrets, with their tags, expiry and last change](docs/images/vault.png)

![A database credential: its host, port, database and username show, its password is hidden](docs/images/secret.png)

![Search, with the secrets that match and the keys that open one or copy its value](docs/images/search.png)

**Access control**

- Workspaces with owner, admin, member and viewer roles
- Per-vault access grants, optionally time-limited, to one person or to a group
- Access requests that an admin approves or denies, and an access overview to revoke or extend grants
- IP allowlists, for people and for service accounts

**Sharing outside the team**

- Share links that expire, with a view limit and an optional password
- No account needed to open one; the recipient sees who shared it
- The sharer can see each view and get an email when a link is opened
- A link that lets someone put a secret *into* a vault, once

**Accounts and audit**

- Email and password (Argon2id), Google and GitHub sign-in, and single sign-on with any OpenID Connect provider (optionally required)
- Passkeys, alone or as the second step
- Two-factor authentication by passkey, authenticator app or email code,
  mandatory for owners and admins
- Rotating refresh tokens and session management
- An append-only audit log, enforced by the database, that can be streamed to
  a SIEM (JSON lines or syslog) and given a retention
- The events you choose in Slack, Discord or Microsoft Teams, or sent to
  your own systems as signed webhooks

**Running it**

- Docker Compose or a Helm chart, with encrypted backups and a tested restore
- The master key in the environment, or in AWS KMS, Google Cloud KMS or HashiCorp Vault
- An admin area: accounts, settings and job health

**Scripts, CI and the terminal**

- Service accounts with their own revocable tokens, limited to the vaults
  they're granted
- The `vaultly` CLI: sign in through the browser, then `get` or `set` a value, write
  a `.env` file, or `run` a program with a vault's secrets in its
  environment ([apps/cli](apps/cli/README.md))
- A GitHub Action that loads secrets into a job, masked
  ([actions/secrets](actions/secrets/README.md)), and recipes for GitLab CI,
  Docker Compose and systemd ([CI_RECIPES](docs/CI_RECIPES.md))

## Architecture

```mermaid
graph LR
    B["Browser"]
    N["Web app — React, static files"]
    A["Go API — chi"]
    P["PostgreSQL"]
    R["Redis"]
    WK["Go worker"]
    M["SMTP or Resend"]

    B -->|HTTPS| N
    B -->|HTTPS| A
    A --> P
    A --> R
    WK --> P
    WK --> R
    WK --> M
```

The browser loads the web app, which is static files, and calls the API; the
worker sends email and runs scheduled jobs
(expiry warnings, grant expiry, clean-up). Details:
[ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Self-hosting

On a machine with Docker and a domain pointing at it:

```bash
git clone --branch v0.8.0 https://github.com/shravan-7/vaultly.git
cd vaultly/deploy
./init-env.sh vault.example.com   # writes .env with new keys
# in .env: set VAULTLY_VERSION=0.8.0, and your email settings
docker compose pull && docker compose up -d
```

Caddy serves it over HTTPS with a certificate it obtains itself. The
[self-hosting guide](docs/SELF_HOSTING.md) covers email, the first account,
social sign-in, backups, upgrades and rollbacks, and key rotation.

## Running it for development

You need Docker, Go 1.26 and Node.js 24.

```bash
make setup   # settings with new keys, packages, database; safe to run again
make dev     # API on :8080, worker, web app on :3000; Ctrl-C stops them
```

Emails land in Mailpit at http://localhost:8025. Every setting is described in
[ENV_VARS.md](docs/ENV_VARS.md).

## Documentation

| Document | What's in it |
| --- | --- |
| [PRD](docs/PRD.md) | Historical: the original requirements |
| [ARCHITECTURE](docs/ARCHITECTURE.md) | System design and data flows |
| [API_SPEC](docs/API_SPEC.md) | Every API endpoint |
| [API_STABILITY](docs/API_STABILITY.md) | What may change in a release, and how things are deprecated |
| [SECURITY](docs/SECURITY.md) | Threat model, encryption design, known limitations |
| [DATABASE_SCHEMA](docs/DATABASE_SCHEMA.md) | Tables, indexes and constraints |
| [SELF_HOSTING](docs/SELF_HOSTING.md) | Running your own instance |
| [ENV_VARS](docs/ENV_VARS.md) | Configuration |
| [PERFORMANCE](docs/PERFORMANCE.md) | What one instance can do, measured |
| [CLI](apps/cli/README.md) | Installing and using `vaultly` |
| [CI_RECIPES](docs/CI_RECIPES.md) | The GitHub Action, GitLab CI, Docker Compose, systemd |
| [OPENSSF_BADGE](docs/OPENSSF_BADGE.md) | Answers for the OpenSSF Best Practices badge |
| [ADRs](docs/adr/) | Why things are the way they are |
| [ROADMAP](ROADMAP.md) | Where Vaultly is going |
| [MILESTONES](docs/MILESTONES.md) | Every milestone, slice by slice |

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) first; every
new commit needs a `Signed-off-by:` line (`git commit -s`). Questions and
ideas are welcome in [Discussions](https://github.com/shravan-7/vaultly/discussions).
Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).

## Security

Please report vulnerabilities privately, as described in
[SECURITY.md](SECURITY.md). Don't open a public issue.

## License

Vaultly is free software under the
[GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0-only). If you run a
modified version for other people over a network, you must offer them its
source code.
