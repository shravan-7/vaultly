# Security policy

Vaultly stores other people's credentials, so security reports get priority
over everything else in this project.

## Reporting a vulnerability

**Please don't open a public issue, discussion or pull request for a security
problem.**

Report it privately through GitHub:
[**Report a vulnerability**](https://github.com/shravan-7/vaultly/security/advisories/new)
(the repository's *Security* tab → *Report a vulnerability*).

Please include:

- what an attacker can do, and what they need first (an account, a role, a
  share link URL, network position);
- steps to reproduce, or a proof of concept;
- the version or commit you tested, and how it was deployed;
- any suggested fix.

## What to expect

| Step | Target |
| --- | --- |
| Acknowledgement | within 3 working days |
| First assessment (accepted or not, and severity) | within 10 working days |
| Fix released, for confirmed high or critical issues | within 30 days of the assessment |

You'll be kept up to date in the private advisory. Once a fix is released, the
advisory is published with credit to you, unless you'd rather stay anonymous.
Please give us the chance to release a fix before disclosing anything
publicly; if a deadline matters to you, say so in the report and we'll agree
on a date.

Vaultly is maintained by volunteers and has no bug bounty.

## Supported versions

Security fixes go into the latest release only. Self-hosted instances should
upgrade to it; release notes say when an upgrade fixes a security problem.
Until the first release, fixes land on `main`.

## Scope

In scope: this repository's code — the API, the worker, the web app, the
migrations and the container images and Compose files it ships.

Out of scope:

- deployments that ignore the documented requirements (for example, no TLS, or
  a master key committed to a public place);
- denial of service by sheer request volume;
- reports from automated scanners with no demonstrated impact;
- missing security headers or best-practice suggestions with no exploit;
- vulnerabilities in dependencies with no path to exploit them through
  Vaultly (report those upstream).

## Safe harbour

Research done in good faith, within this policy, against an instance you run
yourself, is welcome: the maintainers won't take legal action against you
for it. This can't bind anyone else, such as the operator of an instance you
don't run, or GitHub. Don't test against instances you don't run, don't
access data that isn't yours, and stop and report as soon as you find a
problem.

## Security design

How Vaultly encrypts secrets, handles sessions and protects share links, and
its known limitations, are documented in [docs/SECURITY.md](docs/SECURITY.md).
