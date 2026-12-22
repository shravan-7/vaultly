# Roadmap

Where Vaultly is going after its first release. Each milestone ships as a
minor release; the full slices and their acceptance criteria are in
[docs/MILESTONES.md](docs/MILESTONES.md), and progress is tracked in the
[GitHub milestones](https://github.com/shravan-7/vaultly/milestones).

| Milestone | Release | What it brings |
|-----------|---------|----------------|
| M1–M6 | v0.1.0 (done) | Encrypted vaults, versions, sharing, teams and access control, two-factor, audit log, export, key rotation, self-hosting |
| **M7: Hardening & Self-Service** | v0.2.0 (done) | Strict security headers (CSP, no framing); change password, name and email, delete account; active sessions; two-factor recovery; a real dashboard |
| **M8: Programmatic Access** | v0.3.0 (done) | Service accounts and tokens; the `vaultly` CLI (`get`, `env`, `run -- cmd`); a GitHub Action; an API stability policy |
| **M9: Onboarding & Administration** | v0.4.0 (done) | Import from `.env`, Bitwarden, 1Password and CSV; secure notes, custom fields and a generator; an instance admin area; any OIDC provider for sign-in |
| **M10: Notifications & Integrations** | v0.5.0 (done) | A notification center; signed webhooks; Slack, Discord and Teams; audit streaming and retention; live updates |
| **M11: Operations & Scale** | v0.6.0 (done) | Prometheus metrics and tracing; backup and restore commands; a Helm chart; a performance baseline |
| **M12: Road to 1.0** | v1.0.0 | KMS and Vault Transit keys; passkeys; IP allowlists; fuzzing, a third-party security review and a stable API |

## Not planned

Client-side (zero-knowledge) encryption, field-level encryption, a hosted
service, a mobile app and translations are out of scope for now; the reasons
are in [docs/MILESTONES.md](docs/MILESTONES.md#out-of-scope).

## Have a say

Ideas and use cases are welcome in
[Discussions](https://github.com/shravan-7/vaultly/discussions/categories/ideas).
Issues labelled `good first issue` are a good place to start contributing.
