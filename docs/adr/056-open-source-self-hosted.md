# ADR 056 — Open source under AGPL-3.0, self-hosted first

**Status:** Accepted
**Date:** 2026-12-14
**Context:** Project-wide
**Supersedes:** ADR-005 (free plan, no credit card) and ADR-007 (plan limits in a materialized view)
**Amends:** ADR-028 (per-user rate limit: no plan seam), ADR-040 (email delivery: SMTP allowed in production); ADR-039 through the Slice 6.4 and 6.5 ADRs (decisions 8 and 9)

## Context

Vaultly was planned as a hosted SaaS with Free and Pro plans (PRD §16). Three
facts argue against that:

1. **The encryption model fits self-hosting.** Secrets are encrypted on the
   server with one master key (ADR-010, ADR-038). On a hosted service the
   operator can decrypt every customer's secrets; when a team runs Vaultly
   itself, the operator is the customer and holds its own key.
2. **A hosted secrets store is a heavy commitment.** Customers would expect an
   audit, a pentest, SOC 2 and on-call, before the product has any users.
3. **Secrets tools are trusted when they can be read.** Most of the field is
   open source or source-available.

## Decision

1. **Vaultly is open source under AGPL-3.0-only.** Anyone may run, change and
   share it. Someone who offers a changed Vaultly to users over a network must
   offer those users its source (AGPL §13), so a closed hosted fork isn't
   allowed. `-only`, not `-or-later`: a later license version is adopted
   deliberately, not automatically.
2. **Self-hosting is the primary deployment.** Every feature must work on a
   single machine with Docker Compose, Postgres, Redis and an email server.
   Email is required (registration, invitations and email codes send mail),
   but any SMTP server will do, or Resend. Everything else is optional:
   Google and GitHub sign-in, and S3-compatible storage for exports, with
   local disk as the default.
3. **No plans.** There is no Free or Pro tier, no pricing page and no billing
   page. Every limit a self-hoster might want is an instance setting
   (environment variable), not a plan. The `workspaces.plan` column, the plan
   seam of ADR-028 and the planned plan-limit view (ADR-007) are removed.
   The per-user request limit is one setting for everyone,
   `RATE_LIMIT_USER_RPM`, defaulting to 300 a minute (the old Pro budget: a
   self-hosted team shouldn't hit the old free 60). An instance that set
   the old `RATE_LIMIT_FREE_RPM` keeps its value for one release.
   Mandatory 2FA for owners and admins stays as it is (ADR-052): it was never
   tied to a plan in code.
4. **The operator controls who can sign up.** An instance runs with open,
   invite-only or closed signup. The first account on an empty instance can
   always register, so a closed instance can still be set up.
5. **The web app links to its source.** A footer link points to the source of
   the running version (default: this repository; an operator running a fork
   sets their own, at run time), which is how a hosted deployment meets AGPL
   §13.
6. **Contributions are accepted under the DCO.** Each commit from now on
   carries `Signed-off-by:`; the history before this decision doesn't. There
   is no CLA: contributions are licensed inbound under AGPL-3.0-only like the
   rest, so relicensing would need every contributor's permission.
7. **Vulnerabilities are reported privately**, through GitHub private
   vulnerability reporting, under the policy in the root `SECURITY.md`.
8. **The master key can be rotated.** A self-hoster must be able to replace a
   suspected-leaked key without losing data, so key rotation moves from
   "post-v1" (docs/SECURITY.md §11) into Milestone 6. Re-encrypting a
   version changes `secret_versions`, which ADR-039 makes immutable, so Slice
   6.4 amends ADR-039 in its own ADR: only the owner role may re-encrypt.
9. **The database roles stay as they are.** Migrations, key rotation and
   anything else that needs the owner run as the owner, in a separate step;
   the API and the worker keep connecting as the restricted `vaultly_app`
   (ADR-039). The trash purge, which the app role can't do, goes through one
   narrow owner-defined function (Slice 6.5).
10. **The git history is published as is, without rewriting.** A pattern
    scan of the full history (private keys, cloud and API tokens, database
    URLs, and every local `.env` value) found only test fixtures and
    placeholders. A gitleaks scan repeats the check before the repository is
    made public (Slice 6.7).

## Consequences

- Milestone 6 is re-planned around self-hosting: plan removal, instance
  settings, container images, key rotation, worker jobs, exports with local or
  S3 storage, and releases (docs/MILESTONES.md). The repository is made
  public after Slice 6.7.
- A hosted Vaultly remains possible later, run by the project under the same
  license. It would need the audit, pentest and key-management work listed in
  docs/SECURITY.md §11 first.
- Releases become a contract: migrations must upgrade cleanly from any earlier
  release, and breaking configuration changes need release notes.
- Anyone can read the code, including attackers. The response to that is the
  disclosure policy and keeping the security design documented (docs/SECURITY.md).

## References

- PRD §2, §16; docs/MILESTONES.md Milestone 6
- ADR-005, ADR-007, ADR-028, ADR-038, ADR-039, ADR-040, ADR-052
- GNU AGPL-3.0, §13 (remote network interaction)
- Developer Certificate of Origin 1.1, https://developercertificate.org
