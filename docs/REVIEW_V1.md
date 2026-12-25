# Review before 1.0

25 December 2026, on `main` after #291. The [first review](REVIEW_1_0.md) covered the code, the tools and the
docs, the [second](REVIEW_WEB.md) the web app and the [third](REVIEW_PAGES.md) every page. This one looks for
what they left out: the newer services line by line, other browsers, large data, and what an operator needs
when something goes wrong.

It isn't a third-party audit. Issue #207 stays open for that.

## In short

Vaultly does what it should for 1.0. The review found one gap in security, one slow spot, one dead end for
operators and one part of the product that only goes one way. The rest is upkeep. Nothing needs a new design.

| | What | Why it matters | Priority | Status |
| --- | --- | --- | --- | --- |
| S1 | A disabled account's links and invites went on working | "Disable" has to mean disabled | High | Fixed |
| O1 | Nobody can take over a workspace whose owner is gone | Its settings, admins and deletion are stuck for good | High | Fixed |
| P1 | Postgres spent up to a second compiling some queries | The dashboard could take seconds in a large workspace | Medium | Fixed |
| T1 | Browser tests ran on Chromium only | A fault in Firefox or Safari would reach people first | Medium | Fixed |
| F1 | The CLI can only read | Rotating a key from a script means calling the API by hand | Medium | Fixed |
| D1 | `SECURITY.md` calls two finished protections "not built yet" | It's the page a security team reads | Medium | Fixed |
| D2 | The README shows no picture of the product | It's what people decide on | Low | Fixed |
| D3 | 99 decision records have no index | They can't be found | Low | Fixed |
| D4 | The unreleased changelog's upgrade notes are out of order, and miss migrations | Operators read them before upgrading | Medium | Fixed |
| M1 | Ten Go and four npm packages have a small update | Fewer at once later | Low | Dependabot's, on Mondays |

## What was checked

| What | How | Result |
| --- | --- | --- |
| Services: permissions, secrets, bulk changes, health, trash, sharing, requests, groups, access, members, exports, service accounts, single sign-on, two-factor, passkeys, webhooks, dashboard | Read | S1. The rest holds: every method checks the permission first, locks are taken in one order, and each change is recorded in its own transaction |
| Routes and who may call them | Read | Consistent. Changes to two-factor ask for the password or a code in the service instead of the middleware |
| Vulnerable packages | `govulncheck`, `npm audit` | None |
| Security linter | `gosec`, medium and up | Nothing real: labels that look like passwords, page sizes that are limited already |
| Dead code | `deadcode`, with the integration tests | None |
| Firefox 162 | All 101 browser tests | 94 passed. The other 7 use something only Chromium's test driver has, or its wording, but they led to a fault in the app: T1 |
| Safari's engine (WebKit 27.2) | All 101 browser tests | 96 passed. The other 5 are among the same 7 |
| Large data | 50,000 secrets, 20,000 share links and a million audit entries in one workspace | P1. Everything else answers in under a quarter of a second ([PERFORMANCE](PERFORMANCE.md)) |
| Settings | Compared the code with `ENV_VARS.md` and the Compose file | All there, but for five that are only for development |
| API docs | Compared the routes with `openapi.yaml` | All described; a test holds that |

Not checked: a real screen reader, Safari on a real iPhone, and the services on more than one server under load.

## Findings

### S1. What a disabled account left behind (fixed)

Disabling an account ended its sessions and tokens at once, but left its memberships. Share links it had made
went on opening secrets, its links to send a secret went on taking them, and its invites could be accepted.
Someone who had used the account could have made all three first. Emails naming vaults and secrets went on too.

They now stop with the account, and come back if it's enabled ([ADR-099](adr/099-what-a-disabled-account-left.md)).

### O1. A workspace whose owner is gone (fixed)

Only the owner can hand over a workspace. When they've left, lost their account or been disabled, nobody can
change its admins, set its IP allowlist or delete it. The only way out is by hand in the database.

**Fix:** `migrate transfer-workspace -workspace acme -to person@example.com`, for whoever runs the server, like
the ones that reset two-factor and clear an allowlist. The new owner must be one of the workspace's
members: there may be no admin left. It's recorded in the workspace's audit log. The page that disables an account names the
workspaces they own, so it's dealt with first.

### P1. Compiling queries (fixed)

Postgres compiles a query it expects to be costly. For the longer ones its guess is far too high. Listing what
someone who left still knows took 1.3 s, most of it compiling, and the dashboard asks that for up to ten people.
The API and worker turn it off for their connections. The query now takes about 0.2 s.

### T1. Other browsers (fixed)

The product works in all three engines, but nothing kept it so. Making the tests run on each also showed that
Firefox and Safari don't let a page empty the clipboard by itself: a minute after copying a secret, there was only
an error. They now offer a button.

The one test that needs Chromium says so, the others run on any, and CI runs them on Firefox and WebKit too.

### F1. Writing from the CLI (fixed)

The API lets a service account with the member role write secrets, but `vaultly` only reads. So a job that
rotates a key has to call the API itself, and put the new value together with the fields it doesn't change.

`vaultly set VAULT/SECRET FIELD` now changes one, and makes the secret when told to with `--create TYPE`. It reads
the value from standard input, so it isn't in the shell's history. The API got a way to change one field without
reading the others (`setFields`), so two changes at once can't undo each other.

### D1–D4, M1. Upkeep

- **D1:** `docs/SECURITY.md` §3.5 says that ending sessions when a member is removed and when two-factor is turned
  off isn't built. Turning two-factor off does end them. Removing a member doesn't, and needn't: every request
  checks the membership, and the account isn't the workspace's to sign out.
- **D2:** pictures of the dashboard, a vault and a share link, from the demo data.
- **D3:** `docs/adr/README.md`, with what later records changed.
- **D4:** one list of what to do before upgrading, and every migration that needs a word.
- **M1:** nothing to do by hand: Dependabot opens one pull request for them every Monday. TypeScript 7, Vite's
  React plugin 6 and knip 6 are major versions and can wait until after 1.0.

## Left for a decision

- **Release what's there first.** 0.6.1 is the latest release and 37 pull requests have been merged
  since. A 0.7.0, used for a week or two, would show problems before 1.0 promises stability.
- **1.0 without an outside security review** (#207). If so, the README and the release notes should say it.
- **The agent skills** are kept in both `.agents/skills` and `.claude/skills`. Most of the second are links to the
  first, but `impeccable` is there twice and differs.
- **After 1.0, if people ask:** file attachments, a browser extension, SAML and SCIM, translations.

## Order

S1, P1, O1, T1, F1, then D1–D4 together, a pull request each.
