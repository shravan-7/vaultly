# Changelog

All notable changes to Vaultly are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Each release starts with its **breaking configuration changes**: anything an
operator must change in `.env` (or do) before upgrading. Read them before
pulling new images (docs/SELF_HOSTING.md, "Upgrades").

A release's notes on GitHub are its section below; the release workflow
refuses a tag without one.

## [Unreleased]

### Before you upgrade

**There are four migrations.** Two add an index to the audit log without
locking it. With a million entries they took a few seconds and about 100 MB of
disk.

### Breaking API changes

These were deprecated, and go before 1.0 promises to keep the API whole
(ADR-106). No release of the CLI or the GitHub Action used them.

- **Security:** `GET /share/{token}` and `POST /share/{token}/unlock` are gone.
  A proxy's log could keep the token. Send it in the header `X-Share-Token` to
  `GET /share` and `POST /share/unlock`. Links already sent still open.
- `GET /vaults/{id}/secrets` and `GET /secrets/search` no longer know the
  filters `environmentTag`, `environment_tag` and `search`. Use `environment`
  and `q`.

### Added

- A list of the keyboard's shortcuts. Press `?`, or open it from your menu or the
  command palette.

### Changed

- The audit log answers at once for one vault or one person, and so does its
  list of people. With a million entries each took over a second.
- The secret health check is about ten times as fast, and share links and the
  dashboard load two to four times as fast in a workspace with thousands of
  links.
- Checking whether someone may open a vault, which most requests do, takes a
  tenth of the database time it did.
- A request in a workspace asks the database two questions before its own, not
  four or five, which shows most when the database is on another machine.
  Importing 1,000 secrets takes under half the time.
- The API works on a request for at most 25 seconds, and then stops its queries
  too. It hashes at most eight passwords at once, so its memory stays bounded
  (ADR-105).
- The daily job expires due secrets in batches.
- On a secret's page the panel of values is called "Values": since 0.8.0 it shows
  the ones that aren't secret.
- Home and a secret's recent activity show something done several times in a row
  as one line with a count. The audit log still lists each.
- Home in a workspace without secrets shows what to do first, not a page of zeros.
- On a phone, a list of secrets gives its room to their names, and the audit log
  starts with its entries: the filters are behind a button.
- The count beside "Access requests" is for those who decide them. Your own
  requests no longer count.
- Security in Settings lists five sessions, and the rest when asked, and says
  what to do when you have no backup codes left.

### Fixed

- A page no longer loads its data twice as it opens.
- Pages hold still while they load: Home, a secret, sign-in, and the pages a link
  opens.
- No page scrolls sideways on a phone, or with text at twice its size.
- A field with the keyboard's focus has a clear outline, and the bar with "Save"
  no longer covers it.
- Buttons and tabs are big enough for a finger on a phone, and voice control finds
  every link by the words on it.
- On Access, a filter no longer changes "By vault" back to "By person".
- A long secret's name no longer hides the way back to its vault, and long names
  can be read in full in most lists.
- The tab names the group, service account or webhook that's open.

## [0.9.0] - 2026-12-26

In short: a much smaller web image, pages that load sooner, and a fix everyone should have for sign-outs nobody asked
for.

### Before you upgrade

Back up first (docs/SELF_HOSTING.md, "Backups"). You can come from any earlier release.

**Breaking configuration changes:** none if you use the published images. If you build your own web image for an API on
another origin, `NEXT_PUBLIC_API_URL` is now `VITE_API_URL`, and the container needs `CONNECT_SRC` set to that origin.

**There is no migration.**

### Changed

- The web app is static files now, served by a small Caddy instead of a
  Node.js server: the image is under a third of the size and idles on a quarter
  of the memory. Its name, port, health check and `SOURCE_URL` are the same, and
  an older `docker-compose.yml` still works with it (ADR-104).
- The Content-Security-Policy no longer allows inline styles, and refuses every
  inline script.

### Fixed

- Reloading or leaving pages in quick succession could sign you out on every
  device, mostly in Firefox: the browser dropped the renewed session on its way.
- The dashboard no longer scrolls on into empty space below the page and the
  sidebar.

## [0.8.0] - 2026-12-25

In short: a new look and layout, much more to do from search, from lists and on a secret's page, and two fixes
everyone should have: messages nobody could see, and sign-outs nobody asked for.

### Before you upgrade

Back up first (docs/SELF_HOSTING.md, "Backups"). You can come from any earlier release.

**Breaking configuration changes:** none.

**The migration** is 000072. It adds a column to the share links and is instant.

**Usernames, hosts, ports and websites show without a reveal** to whoever may open the secret, and
without an audit log entry. If someone put a secret in one of those fields, move it to one that hides its value.

### Added

- A secret's page shows what isn't secret before you open it: the username, the
  host, the website. Only fields that hold something are listed. Whoever may
  open the secret sees this without an audit log entry, so keep secrets out of
  those fields (ADR-103).
- Copy a database credential as a connection string and an SSH key's `ssh`
  command, download an environment file or a private key, and open a login's
  website, from the secret's page or from any list.
- The copy button on a secret in a list has a menu with its other values: the
  username, the one-time code, custom fields.
- Search opens on your favorites and the secrets you opened last, and copies the
  highlighted one's value with Ctrl C (⌘C on a Mac). From it you can also add a
  secret, ask someone for one and invite people, on any page.
- **Ask for a secret** on the Share links page.
- API: `GET /vaults/:vault_id/secrets/:id/outline`, and `recipient` on a share
  link.

### Changed

- Search lists secrets before vaults, actions and pages.
- **All secrets** can be ticked like a vault's: move, copy, tag, extend or
  delete them together, whichever vaults they're in.
- **Share vault** and **Grant access** offer groups beside people.
- Say who a share link is for when you make it. The list, its search, the
  link's details and the audit log show it; whoever opens the link doesn't see
  it.
- Times read as "5 min ago" or "yesterday", with the exact time when you point
  at them. The audit log keeps exact times.
- Recent activity names people without their email address, unless the name
  could be taken for another's. The audit log always shows the address.
- Coming back to **Health** within ten minutes shows the last check, instead of
  running and logging another. **Check again** runs one.
- A secrets table sorts by the heading you press.
- A vault you can't open has a **Request access** button in the list.
- A new secret starts with its name and values; its description, tags, expiry
  and reminder come after. Outside a vault the form asks which one, instead of a
  question before it.
- The app has a new layout. The sidebar names your vaults, pinned ones first;
  share links, access and access requests are together under **Sharing**, and
  expiring secrets, health, the audit log and the trash under **Review**. A bar
  over each page says where you are and holds its buttons. Addresses are the
  same, and search still opens every page (ADR-101).
- The dashboard is called **Home**, and Secrets **All secrets**.
- Every page has a new look, in light and dark: one blue on white, larger type
  and controls, and fewer boxes. Emails match it (ADR-102).
- Home starts with a search field.
- Secrets and vaults are tables on a wide screen, with tags, expiry and the
  last change in columns.
- An opened secret says so at the top of its values, and counts down to when
  they hide again.
- A vault's page shows who can open it, with a **Share vault** button.

### Removed

- The app no longer shows or asks for a vault's color. The API still keeps it.

### Fixed

- Messages such as "Couldn't reveal the secret" can be read again. They were invisible, and for five seconds
  they covered the page, so clicks did nothing.
- **New secret** in a vault keeps that vault when it's clicked before the page has finished loading. With one
  vault to choose from, it's chosen already.
- A session refresh that got no answer signed people out: the API restarting
  during an upgrade, a dropped connection, or in Firefox a click at the wrong
  moment. Only the API refusing it does now.
- A page opened while the API is away loads once it's back.
- Opening a page after your session ran out, and signing in, takes you to that page. The sign-in page loaded
  twice: it forgot the page, and what you had typed.

## [0.7.0] - 2026-12-25

In short: a new dashboard, passkeys, IP allowlists, master keys kept in a KMS, groups, asking someone outside for
a secret, reminders to change secrets, a trash, and every page redone.

### Before you upgrade

Back up first (docs/SELF_HOSTING.md, "Backups"). You can come from any earlier release.

**Breaking configuration changes:**

- `RATE_LIMIT_FREE_RPM` is no longer read. It has been deprecated since 0.1.0;
  if you still set it, rename it to `RATE_LIMIT_USER_RPM`, or the limit becomes
  the default (300). The Compose stack never passed it on.
- `DATABASE_MAX_IDLE_CONNS` is gone. It never did anything.
- The Compose stack now passes on every setting in docs/ENV_VARS.md. Before, 21
  of them did nothing in `deploy/.env`, such as `LOGIN_MAX_FAILED_ATTEMPTS`,
  `JWT_REFRESH_TOKEN_TTL_DAYS`, `WORKER_CONCURRENCY` and the `CRON_*`
  schedules. If yours has one, it takes effect with this version.
- The Compose stack's containers run without privileges they don't need, and
  keep at most 50 MB of logs each. If a `docker-compose.override.yml` has a
  service write outside its volumes and `/tmp`, set `read_only: false` there.

**The first nightly purge** after the upgrade deletes, for good, every vault, and
every workspace's vaults, deleted more than `TRASH_RETENTION_DAYS` ago. They were
supposed to be gone already. To see them first:
`SELECT id, name, deleted_at FROM vaults WHERE deleted_at IS NOT NULL;`

**The migrations** are 000051 to 000071. Those that build an index on a large table
(000054, 000055, 000062, 000064, 000065 and 000069) don't block writes, but take
time and disk space with a long audit log. 000059 writes every secret once, and nobody can open one
until it has: a few seconds with 100,000 secrets. The rest are instant. `migrate`, which the Compose
stack and the chart run for you, also gives the app's database user its rights on the
new tables and functions. If you run the migrations another way, run
`scripts/db/app-role.sql` after them.

### Added

- **`vaultly set VAULT/SECRET FIELD`** changes one value from a terminal or a script, for jobs that rotate a key.
  It reads the value from standard input, or asks for it, and `--create TYPE` makes the secret. In the API,
  `setFields` on `PATCH /vaults/{id}/secrets/{id}` changes only the fields it names.
- **A workspace whose owner is gone can be handed over**: `migrate transfer-workspace` makes one of its members the
  owner, for whoever runs the server. The admin area shows which workspaces someone owns, and says so before you
  disable them.
- Members shows when each person was last active and their groups (to owners and admins), and finds those
  without two-factor. "Invite" takes several addresses at once. Workspaces are cards with your role and how
  many people each has. The admin's list of accounts is a row each. Migrations 000069 and 000070 replace an
  index of the audit log, without blocking writes.
- Share links has "New link", a search, and who made each. Health counts each kind of problem and narrows to a
  vault. Expiring looks 7, 30 or 90 days ahead, and extends one secret or several. Trash has a search,
  restores several at once, and lets owners and admins delete something for good once it has been there for a
  day (`POST /trash/delete`, ADR 098, migration 000068). Run `scripts/db/app-role.sql` again after migrating,
  if you run it yourself.
- Access shows who can open what by person and by vault, each opening to its grants. "Grant access" gives
  several people several vaults at once (`POST /vault-access`, ADR 097). A service account's page lists its
  vaults, and grants and takes them back. Owners and admins see past decisions on access requests.
- The audit log reads as sentences under each day ("Jonas opened Postgres"). Choosing one shows all that was
  recorded, and from there everything by that person or about that thing. It can be narrowed to a vault, and
  to today, 7 or 30 days.
- A secret's page shows its values on the left, and on the right its details, who can open it (to owners
  and admins) and what was last done with it. Import takes a file dropped on the page.
- A vault's page has tabs: its secrets, who can open it, and what happened in it (for those who read the
  audit log). A secret's main value can be copied, and the secret shared, from its row in any list.
- The vault list shows how many people can open each vault (to owners and admins), how many of its
  secrets are expiring, and when it last changed, and sorts by them. Pin the vaults you use to keep them
  first. Migration 000067.
- A Secrets page lists what you can open in every vault, with the filters and sorting of a vault's own
  list, one vault or your favorites. Secrets can be starred from any list. `GET /secrets/search` takes
  `vaultId` and `favorites`.
- A new dashboard. "Needs you" lists access requests, secrets that expire or
  are overdue to change, people who left knowing values still in use, and share
  links about to end, each with a button to deal with it there. Owners and
  admins also see how secrets and accounts are kept. Everyone else gets search,
  their favorites and recent secrets with a copy button, their access and their
  account. New: `GET /dashboard/attention` (ADR 093).
- The dashboard charts how often secrets were opened, changed and shared over
  7, 30 or 90 days, for owners and admins, and shows everyone what the next 30
  days bring: expiries, reminders and access that ends. New:
  `GET /dashboard/activity` and `GET /dashboard/upcoming` (ADR 094).
- "Worth a look" on the dashboard tells owners and admins when someone opened
  far more secrets than usual, a vault was exported, a service account opened
  something new, or secrets went unused for 90 days. Beside it: the secrets
  opened most, and how many can open each vault. New:
  `GET /dashboard/insights` (ADR 095).
- **First steps:** the dashboard of a new workspace says what's left to set up: a vault, a secret, someone
  to share it with. Hide it if you don't need it.
- **Asking for a secret:** make a link that lets someone without an account put a secret in a vault, once.
  You're told when it comes. `SHARE_LINKS_ENABLED=false` turns this off too (ADR-092).
- **One-time codes:** a password secret can hold the key an authenticator app would, and its page shows
  the current code. Bitwarden and 1Password imports bring these keys along (ADR-091).
- **Favorites and recently opened:** mark a secret as a favorite, and find it on your dashboard next to
  the ones you opened last. Only you see them (ADR-091).
- **What someone knows:** every secret a person or service account has opened, written or exported,
  as a list to change when they leave. A secret is ticked off once every secret value in it is
  new. One with nothing left to change can be marked done. It's offered when you remove someone, and from the audit log
  (`GET /audit-logs/actors/{id}/secrets`).
- Say how often a secret should change. When it's due, whoever is warned of an expiry is reminded,
  in the app and by email. Only a value it never had counts as a change (ADR-089).
- **Groups:** give vaults to a team instead of one person at a time. Everyone in a group can open every
  vault in it (Settings > Groups, `/groups`, ADR-090).
- **Health:** a page of the secrets whose values are overdue to change, over a year old, weak or used
  twice, in the vaults you can open.
- Move a secret to another vault, history and all, or copy it. An old link still finds a moved one.
  In a vault's list, tick several to move, copy, tag, extend, delete or restore them together
  (ADR-088).
- An invite can name vaults, and how long they stay open. The person has them as soon as they join.
- On a secret's page, copy a field without showing it, or show one field alone. The audit log says
  which.
- A copied value leaves the clipboard after a minute. If you were somewhere else by then, Vaultly
  offers to clear it when you come back.
- `IDLE_SIGN_OUT_MINUTES` signs people out of the web app when nobody is using it, with a minute's
  warning. Off by default.
- Lists can be sorted: a vault's secrets by last updated, name or expiry, and the
  vaults by name or age. `GET /vaults`, `GET /vaults/{id}/secrets` and
  `GET /secrets/search` take `sort`. A `nextCursor` from before the upgrade is a
  `400`: start that listing again.
- A page of the secrets that expire within 7 days, or have. The dashboard's count
  opens it.
- Search (Ctrl+K) finds the settings pages.
- The filters of the audit log and of Access are in the address, so a view can be
  linked and survives a reload.
- A Trash page: deleted vaults and secrets, when each is gone for good, and a
  button to restore it. Deleted workspaces are on the Workspaces page, for their
  owner (ADR-085). Share links stay revoked: deleting a vault or a workspace now
  revokes them.
- `LOG_LEVEL`: `debug`, `info`, `warn` or `error`, for the API and the worker.
  The worker also switches to debug and back on SIGHUP, as the API did.
- Every API response has an `X-Request-Id`, which the request log and the errors
  logged for that request have too.
- Key providers (Slice 12.1, ADR-081): AWS KMS, Google Cloud KMS or HashiCorp
  Vault's Transit engine can keep the master key. With a machine or pod identity,
  a copy of the settings and the database then opens nothing. `migrate seal-key`
  makes such a key, and `migrate rotate-keys` moves an instance to it and back.
  The key in the environment stays the default. The chart has a new value,
  `serviceAccountName`, for pods that sign in as themselves
  (docs/SELF_HOSTING.md, "Keeping the master key in a KMS").
- Passkeys (Slice 12.2, ADR-082): sign in with a fingerprint, face or device
  PIN and nothing to type, or use a passkey as the second step after a
  password. They count as two-factor authentication, for owners and admins too.
  Add them in Settings → Security. They're tied to the host in `APP_WEB_URL`:
  if it changes, they stop working. Migration 000052 adds a table and a column
  and is instant.
- IP allowlists (Slice 12.3, ADR-083): a workspace's owner can limit where it's
  used from, for people and for service accounts, in Settings → Workspace. If
  the owner's own address changes, `migrate clear-ip-allowlist` opens it again
  (docs/SELF_HOSTING.md, "IP allowlists"). Migration 000053 adds two columns and
  is instant.
- `SHARE_LINKS_ENABLED=false` turns share links off for the whole instance: no
  new ones, and links already sent stop opening. They can still be listed and
  revoked. On by default. `ENV_VARS.md` used to describe a
  `FEATURE_CROSS_ORG_SHARE` that did this; nothing ever read it, so if you set
  it, set this instead.
- Upgrades are tested from every earlier release, not only the previous one, in
  CI (Slice 12.4, ADR-084). You can skip releases: read the breaking
  configuration changes of each one in between.
- Fuzz tests for the encryption, the stored form of secrets, the import and
  export files and backups, in CI (Slice 12.4, ADR-084).

### Fixed

- **Security:** an account an instance admin disabled can no longer be used through what it left behind. Share
  links and links to send a secret that it made stop at once, its invites can't be accepted, and it gets no
  more emails about its workspaces. Before, they went on until they expired. Enabling the account brings back
  what hasn't ended (ADR 099, migration 000071). Sending an invite again now makes you its sender.
- The dashboard and the list of what someone who left knows could take seconds in a large workspace: Postgres
  spent the time compiling queries that run in milliseconds. The API and worker turn that off for their
  connections.
- Someone removed from a workspace is always told so. If the list of workspaces happened to load again first, it
  just disappeared.
- Pages with a form no longer cause a harmless report of a Content-Security-Policy violation in the browser.
- Firefox and Safari don't let a page empty the clipboard by itself, so a minute after copying a secret they
  showed an error. They now offer a button that does it. The browser tests run on both, besides Chrome.
- A vault's page left open when your access to it ended could ask the server for the same things again and
  again until it was rate limited, and keep showing the vault. It asks once, and says that access ended.
- Removing someone at the moment a group of theirs got a vault could fail with a server error, and leave
  them in the workspace.
- Pressing Enter on the sign-in, sign-up or password reset page before its scripts had loaded sent
  the form in the page's address, with the password in it, where a proxy's log could keep it.
- What's typed or filled in on those pages before they're ready is no longer wiped.
- For keyboards and screen readers: the choices in the share, import, export and
  vault dialogs answer to the arrow keys, errors in the secret form belong to
  their fields, copying and loading are announced, wide tables can be scrolled,
  and every page has a main heading.
- Dates are written the way your browser writes them, everywhere.
- Small menus, such as the sort order, are as wide as what they hold, not the whole page.
- Members, share links and access requests past the first 100 can be reached, and a
  vault can be granted to any member. A long list of members can be searched.
- Members and Workspaces fit a phone's screen, and names in a vault's access list
  aren't cut there.
- Deleting a vault or a workspace now really deletes its secrets, after
  `TRASH_RETENTION_DAYS` in which it can be restored. They used to stay in the
  database, encrypted, for good, with no way to bring them back.
- Leaving a half-filled secret form asks first, whichever way you leave: a link,
  search, the browser's Back or "Change type". Before, only Cancel asked.
- A new share link, service account token or webhook secret stays on screen until
  you press Done or X. A click outside no longer loses it.
- Search (Ctrl+K) and the Access page's filter know every vault. Past 100, the
  rest were missing.
- Editing a secret keeps its long values covered until you ask, and covers them
  again after a minute without a key or a click.
- "Grant access" starts with nobody chosen and 7 days, not the first person and
  permanent.
- Browsers and password managers are told not to keep the secrets you store.
- Without a connection, the app says so instead of waiting.
- Sign-up no longer says the password is encrypted in the browser. It's sent over
  HTTPS and stored only as a hash.
- The vault's "Export CSV" button is called "Export": it makes a ZIP or a `.env`
  file. Date fields show their calendar icon in the light theme, arrow keys keep
  search's selection in view, and settings tabs have "Vaultly" in the title.
- In production, the request log left out most server errors (5xx) under load,
  along with other requests, and mostly didn't say what went wrong. They're now
  always logged, as errors and with the cause. Health
  checks are only logged at `debug`, unless they fail.
- A crash while answering a request is logged like any other error and answered
  in the API's error format; it was printed as plain text, with an empty answer.
- The API answers a request that's too large with 413 `request_too_large`
  instead of 400, and an unknown path or method in its error format instead of
  plain text. A body with anything after its JSON is refused.
- A `.env` export could give two API keys the same variable name, so a program
  reading it saw only one of them. It took labels like "Token", "Token 2" and
  "Token" again; the third is now `TOKEN_3`.
- Anything that ends every session (a new password, turning two-factor on or off,
  signing out everywhere) also ends sign-ins that were waiting for their second
  step, CLI sign-ins approved but not collected yet, and a sign-in or refresh
  under way at the same moment.
- A browser that still had an ended session's cookie could end the sessions made
  since: after a password change or reset, or two-factor turned on or off, it
  signed you out again. It's now only refused.
- The web app gives up on a request after 35 seconds (5 minutes for files) and
  says so; if the API stopped answering, a page loaded for ever. It also says
  when it can't reach the server, instead of "An unexpected error occurred".
- The OpenAPI file has every endpoint. 28 were missing, such as the admin area,
  saved filters, workspace search and your own sessions.
- A client could choose the address Vaultly recorded for it, and the one rate
  limits count, behind a proxy that adds its own `X-Forwarded-For` line or
  writes `address:port`. Caddy, in the Compose stack, does neither.

### Changed

- New share links are `/share#<token>`: a browser never sends that part, so no proxy's log can hold
  it. Links already sent keep working. API clients can send the token in `X-Share-Token` to
  `GET /share` and `POST /share/unlock`; the routes with the token in the path are deprecated.
- Plainer words in the web app, and no small print under 12 px: "Recent
  activity", "hidden", and in the audit log "Vault access granted" (the code is in
  the tooltip).
- Every page has the dashboard's look: white cards, plain labels, one kind of tab, menu and checkbox,
  and people shown by name. The sidebar is in groups and has Expiring. Each settings page has its own
  title, and Profile has the theme.
- When email is your only second step, the code is sent as soon as you sign in.
- A crashed page gives a reference to pass on to whoever runs the instance.
- Development: `make setup` prepares a new checkout and `make dev` runs the
  API, the worker and the web app together. `migrate`, `sqlc` and
  `golangci-lint` no longer need installing. The databases of
  `docker-compose.yml` accept connections from your computer only.
- With `APP_ENV=staging`, logs are JSON, as in production.
- From 1.0 on, the API, the CLI and the GitHub Action break only in a new major
  version, security fixes aside (docs/API_STABILITY.md). The release workflow
  now refuses any other release that lists a breaking API change.
- An instance no longer serves Vaultly's marketing pages. `/` goes to the
  dashboard or sign-in, `/features` and `/security` are gone, and `robots.txt`
  keeps crawlers out of the whole site. The links to the instance's source code
  (`SOURCE_URL`) moved to the user menu and the foot of the pages that open
  without signing in. The web container no longer reads `APP_WEB_URL`.

### Removed

- Documentation of settings and features that never existed: 19 environment
  variables nothing read (`FEATURE_*`, `TOTP_*`, `APP_BASE_URL`,
  `APP_LOG_LEVEL`, the `APP_*_TIMEOUT_SECONDS` and others), magic link sign-in
  and the weekly digest. Removing them from your `.env` changes nothing.

## [0.6.1] - 2026-12-22

**Breaking configuration changes:** none. The application is the same as
v0.6.0's, whose release stopped half way: its images were published, but not
its Helm chart, CLI downloads or release notes. Use this one instead. What's
new since v0.5.0 is under 0.6.0, below.

### Fixed

- The release workflow publishes the Helm chart: a push that GHCR answers with
  "not found" is tried again (Slice 11.3).

## [0.6.0] - 2026-12-22

**Breaking configuration changes:** none. Migration 000050 replaces one
function and is instant. New installs get a `BACKUP_PASSPHRASE`; to use the
backup command on an existing one, add it to `.env`
(docs/SELF_HOSTING.md, "Backups").

### Added

- Metrics (Slice 11.1, ADR-078): the API and the worker answer Prometheus with
  requests by route and status, latency, rate-limit refusals, job runs and
  failures, queue depth and database pool use. The Compose stack serves them on
  port 9464 of its own network. New, optional: `API_METRICS_ADDR`,
  `WORKER_METRICS_ADDR`. A Grafana dashboard is in `deploy/grafana/`.
- Tracing (Slice 11.1, ADR-078): set the standard
  `OTEL_EXPORTER_OTLP_ENDPOINT` to send traces of requests, jobs and queries to
  an OpenTelemetry collector over HTTP. Off by default.
- Backup and restore (Slice 11.2, ADR-079): `migrate backup` writes the
  database and the export files to one encrypted file while the instance runs,
  and `migrate restore` brings it back on an empty database, once it has checked
  that the file is whole and the master keys open everything in it. Set
  `BACKUP_PASSPHRASE` (new installs get one), or `BACKUP_RECIPIENT` with a
  public key from `migrate backup-key`. The guide has a nightly script. Plain
  `pg_dump` backups keep working.
- Kubernetes (Slice 11.3, ADR-080): a Helm chart runs the API, the worker and
  the web app against your own Postgres and Redis, with migrations before each
  upgrade, several API and web replicas, and optional nightly backups. It's
  published to `ghcr.io/shravan-7/charts/vaultly`.

### Changed

- Search is about ten times faster in a workspace with many secrets, and every
  request in it a little (Slice 11.4). [PERFORMANCE.md](docs/PERFORMANCE.md)
  has the numbers, and `make load-test` measures them.

### Fixed

- Migrations need no superuser. 000047 (0.5.0) did, so it failed on a managed
  Postgres such as RDS or Cloud SQL. If an upgrade to 0.5.0 failed there, the
  database is marked dirty at 47: run `migrate force 46` with the golang-migrate
  CLI, then upgrade to this release.

## [0.5.0] - 2026-12-22

**Breaking configuration changes:** none. Migration 000044 adds the
notification tables, 000045 the webhook tables, 000046 their format and
000047 the audit stream and its retention. 000048 indexes the audit log, which
takes a while on a large one but holds nothing up, and 000049 closes a gap in
the trash purge (Security, below). If you run
`app-role.sql` yourself rather than through the Compose stack's `migrate`,
run it again.

### Added

- Notification center (Slice 10.1, ADR-073): a bell in the app shows access
  requests to review, decisions on your own, access and secrets about to
  expire, invitations, role changes and two-factor resets, from every
  workspace. Mark them read one by one or all at once; the worker deletes
  them after 90 days.
- Settings → Notifications: choose per kind whether it also comes by email.
  All are on to start with; the two-factor reset email can't be turned off.
- An email when your role in a workspace changes.
- An invitation to an address that already has an account can be accepted
  from the bell, without the emailed link.
- Webhooks (Slice 10.2, ADR-074): owners and admins send a workspace's audit
  events to their own URLs from Settings → Webhooks. Requests are signed as
  in Standard Webhooks and never hold a secret's value; failed ones are
  retried for about 11 hours, the latest are shown with the receiver's
  answer, and a webhook failing for three days is turned off. They reach
  only the public internet, over https, unless `WEBHOOK_ALLOWED_NETWORKS`
  (new, optional) lists a private network. API: `/webhooks`; the
  notification kind `webhook_disabled`.
- Slack, Discord and Microsoft Teams (Slice 10.3, ADR-075): a webhook can
  post events to a channel as messages. An access request links straight to
  its review, in the right workspace. The Slack format suits Mattermost and
  Rocket.Chat too. API: `format` on `/webhooks`.
- Audit streaming (Slice 10.4, ADR-076): send every audit entry to a log
  collector as JSON lines over HTTP or as syslog (RFC 5424) over TLS. New,
  optional: `AUDIT_STREAM_URL`, `AUDIT_STREAM_HEADER`,
  `AUDIT_STREAM_CA_FILE`.
- Audit retention: `AUDIT_RETENTION_DAYS` (new, optional, at least 30) has
  the worker delete older audit entries. By default they are kept forever,
  as before.
- Live updates (Slice 10.5, ADR-077): notifications and others' changes appear
  in open pages by themselves, over server-sent events (`GET /events`).
  `RATE_LIMIT_WS_CONNECTIONS` (default 10), unused until now, limits each
  user's streams. Behind a proxy of your own, see SELF_HOSTING.md: one that
  holds responses back leaves the app polling, as before.

### Security

- The app's database role could purge secrets from the trash sooner than a
  day after they were trashed, by setting its session's time zone. It needed
  the app's database credentials. Migration 000049 counts hours.

### Fixed

- Requests that hit an expired session at the same moment no longer refresh
  it twice.

## [0.4.0] - 2026-12-22

**Breaking configuration changes:** none. Migration 000041 adds the
`secure_note` secret type; migration 000042 makes the instance's oldest
account its admin (see below); migration 000043 adds the `oidc` sign-in
provider. If you run `app-role.sql` yourself rather
than through the Compose stack's `migrate`, run it again: it grants the
app the instance log's new function.

### Added

- Single sign-on with any OpenID Connect provider (Slice 9.4, ADR-072):
  Keycloak, Authentik, Okta, Entra ID and others, set with
  `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` and
  `OIDC_DISPLAY_NAME` ("Continue with Acme SSO"), under the same rules as
  Google. `OIDC_TRUST_EMAIL=true` accepts a provider that sends no
  `email_verified` claim (Entra ID). `SSO_REQUIRED=true` makes new accounts
  come through it and linked accounts sign in only through it; accounts not
  linked yet are asked to link first, and the admin area lists them.
  Instance admins keep their password. API: `oidc` as a provider;
  `GET /auth/oauth/providers` gains `oidcName` and `ssoRequired`,
  `GET /auth/oauth/accounts` gains `ssoLinkRequired`, and sign-in and
  registration can answer `403 sso_required`.
- Instance administration (Slice 9.3, ADR-071): the instance's first
  account is its admin, and admins make others (or the operator, with
  `migrate make-admin -email ...`). **Instance admin** in the sidebar lists
  every account (how it signs in, two-factor, last seen, workspaces) and
  can disable and enable one (signed out at once; no way back in until
  enabled), reset two-factor, resend verification and make or unmake
  admins; it shows the settings in effect (nothing secret) and the
  worker's job health, and the instance audit log. Admins need two-factor,
  and changes need re-verification. Being an admin opens no workspace.
  API: `/admin/*`; `GET /users/me` gains `isInstanceAdmin`; sign-in can
  answer `403 account_disabled`. The server images report their version.

- Import (Slice 9.1, ADR-070): bring secrets into a vault from a `.env`
  file (whole, or a secret per variable), a Bitwarden JSON export
  (unencrypted), a 1Password CSV, or any CSV with a column mapping. A
  preview lists what will be created and the rows that can't be, with
  why; confirming creates the rest in one transaction, audited once
  (`vault.imported`). The file is read in memory and never stored. API:
  `POST /vaults/{id}/imports/preview` and `POST /vaults/{id}/imports`.

- Secure notes and custom fields (Slice 9.2, ADR-069): a `secure_note`
  type for text to keep safe, and up to 20 custom fields (name, value,
  hidden or not) on a secret of any type. They're encrypted in the same
  blob as the type's own values, so they version, compare, share and
  export with them. Versions from before have none and compare as before.
  API: `customFields` on secrets, versions and share links, on create and
  update; comparisons mark custom fields. The CLI's `get` prints them and
  `env` and `run` make them variables; secure notes give no variables.
- A password generator in the secret form: length and character sets
  (with at least one of each chosen set), or a passphrase from the EFF
  long wordlist, generated in the browser. The wand still fills a strong
  value at once; the panel under the field changes how it's made.

### Changed

- The API compatibility check treats a new value in a response's list of
  values (here, `secure_note` in `SecretType`) as compatible, as
  docs/API_STABILITY.md always said; oasdiff alone calls it breaking.

## [0.3.0] - 2026-12-19

**Breaking configuration changes:** none. New, optional:
`RATE_LIMIT_TOKEN_RPM` (default 600), the per-token limit below, and
`RATE_LIMIT_TOKEN_FAIL_RPM` (default 120), refused tokens per client IP.

### Added

- Service accounts (Slice 8.1, ADR-065): owners and admins create them in
  Settings → Service accounts for scripts, CI jobs and servers. Each is a
  `member` or a new `reader` role (reveals, never writes), opens only the
  vaults it's granted, and has its own tokens: shown once, stored hashed,
  with an optional expiry, a last-used time, and revoked one by one. A
  token calls the vault and secret API with `Authorization: Bearer`, is
  refused everywhere else (signing in, members, grants, share links,
  exports), is limited per token (`RATE_LIMIT_TOKEN_RPM`), and everything
  it does is audited under the account's name with the token's id.
- `GET /vaults/{id}/secrets/{secretId}?field=password` reveals one field
  of a secret without the rest.
- The `vaultly` CLI (Slice 8.2, ADR-066, `apps/cli`):
  - `vaultly login` signs a terminal in through the browser. The terminal
    shows a code; you type it at `/device` in the web app and approve.
  - The terminal gets an ordinary session: listed in Active sessions as
    "Vaultly CLI", ended there or by `vaultly logout`, and kept in the
    system keychain, or a file only you can read.
  - `VAULTLY_TOKEN` takes a service account token instead, for CI.
  - `vaultly list`, `get VAULT/SECRET [FIELD]`, `env VAULT` (a .env file)
    and `run --vault VAULT -- COMMAND`, which passes the vault's secrets
    as environment variables without writing them to disk. Every command
    takes `--json`.
  - Each release attaches binaries for Linux, macOS and Windows (amd64,
    arm64), with a SHA-256 checksums file signed with cosign.
- A GitHub Action, `shravan-7/vaultly/actions/secrets` (Slice 8.3,
  ADR-067): loads chosen secrets or whole vaults into a job with a service
  account token, masked in the logs, as environment variables and step
  outputs. It runs the release's CLI, checked against its checksums.
- Recipes for GitLab CI, Docker Compose and systemd (`docs/CI_RECIPES.md`).
- The CLI runs without a home directory when it has a token, as a systemd
  service often does.
- An API stability policy (Slice 8.4, ADR-068, `docs/API_STABILITY.md`):
  what `/api/v1`, the CLI and the GitHub Action may change in a release,
  and how things are deprecated (`deprecated: true` and `x-sunset` in the
  spec, kept two minor releases and six months). CI compares each pull
  request's `openapi.yaml` with its base and fails on a breaking change
  without an entry under `### Breaking API changes`; the integration
  suite checks the spec describes every route the CLI calls.
- Device sign-in endpoints (`POST /auth/device`, `POST /auth/device/token`,
  `GET /auth/device/{code}` and its approve and deny). `POST /auth/refresh`
  also takes the refresh token in the body, for clients without cookies.

### Fixed

- `openapi.yaml` loads in OpenAPI tools again: removing a member and
  leaving a workspace referred to a `Message` response that wasn't defined.

## [0.2.0] - 2026-12-18

**Breaking configuration changes:** none.

### Added

- The secret editor can generate values for sensitive single-line fields
  (24 characters from WebCrypto, rejection-sampled, without the glyphs
  people mistype — 0/O, 1/l/I) and warns before unsaved values are lost:
  a discard dialog on back and Cancel, the browser's prompt on refresh
  or close.
- The command palette finds vaults by name, not just secrets.
- Account self-service (Slice 7.2, ADR-062): change your name, your password
  (other devices are signed out) and your email (once a link to the new
  address is opened; the old address is told), or delete your account.
  Deleting keeps what you made, shown as "Deleted user", deletes the
  workspaces you own alone, and is refused while you own one others belong
  to. Each change is recorded in your workspaces' audit logs.
- Active sessions (Slice 7.3, ADR-063): Settings → Security lists where
  your account is signed in (browser, IP, when it began and was last used).
  Sign any one out, and its access ends at once, or sign out everywhere
  else. A sign-in from a browser your account hasn't used before is
  emailed to you; you can turn that off.
- Two-factor recovery (Slice 7.4, ADR-064): `migrate reset-2fa -email ...`
  lets the operator turn off the two-factor of someone who lost every
  factor. It signs them out everywhere, emails them, and is recorded in a
  new append-only instance audit log and in their workspaces' logs; owners
  and admins set two-factor up again at their next sign-in. See
  docs/SELF_HOSTING.md §11.
- The dashboard's counts come from one call, `GET /dashboard` (Slice 7.5).
  Each number is what the page it links to shows you: secrets and expiring
  secrets in the vaults you can open, the request queue for owners and
  admins or your own pending requests otherwise, and your active share
  links. Viewers, who can't share, no longer see a share-link count. The
  expiring count is exact past 100.
- `make seed` fills a local database with a demo workspace: an account
  for each role, three vaults with a secret of every type, grants, a
  share link and a pending access request (Slice 7.6). CONTRIBUTING.md
  explains it and how to find good first issues.

### Changed

- Caddy no longer routes `/ws/*` to the API: there never was a WebSocket
  endpoint. Live updates are planned over server-sent events under
  `/api` (Slice 10.5), and the docs now say so instead of describing a
  WebSocket hub, a hosted service or "v1" limits.
- The web app is re-authored end to end in the "Kept Quietly" world: a
  dark-pastel console and marketing surface (sage lead, lavender
  secondary, quiet state words instead of status dots, reveal as the one
  motion moment), with light mode authored as "quiet paper" rather than
  an inversion. Tabs name the vault or secret you're in; the header and
  calls to action are session-aware ("Open console" when signed in); the
  theme toggle becomes a three-way System/Light/Dark choice in the
  footer and the user menu.

### Security

- Every page carries a strict Content-Security-Policy with a fresh nonce
  per request (no inline or eval scripts, no framing, no `<base>`), plus
  `X-Frame-Options`, `Permissions-Policy`, `Referrer-Policy` and `nosniff`,
  set by the web app itself rather than only by Caddy. Pages now render
  per request (Slice 7.1).
- Every API response is marked `Cache-Control: no-store`.
- `/access` now sends a signed-out visitor to sign-in, and a test fails
  when a signed-in route is left unguarded.
- The images' base images are pinned by digest, so a release is rebuilt from
  exactly the base images that were tested.
- Development and staging logs (logfmt and the access line) escape every
  control character in a logged value, so a request's path or headers can't
  forge log lines or send escape sequences to a terminal reading the logs.
  Production logs (JSON) already did.
- `golang.org/x/crypto` 0.61.0, which drops the unmaintained `openpgp`
  package (GO-2026-5932). Vaultly never used it.

## [0.1.0] - 2026-12-15

The first release. Everything below is new.

**Breaking configuration changes** (for anyone running a build from `main`
before this release):

- The production Compose file moved to `deploy/docker-compose.yml`, with its
  own `deploy/.env` (`deploy/init-env.sh DOMAIN` writes one). The nginx setup
  and the root `docker-compose.prod.yml` are gone; Caddy serves HTTPS.
- The API and worker must connect as `vaultly_app`, not the database owner:
  the `migrate` service creates it and sets its password (`APP_DB_PASSWORD`).
- `RATE_LIMIT_FREE_RPM` is deprecated: set `RATE_LIMIT_USER_RPM`. The old
  name is still read for this release, with a warning.
- `AWS_S3_PRESIGN_TTL_HOURS` and `AWS_S3_EXPORT_RETENTION_DAYS` are no longer
  read: export links last an hour and files 7 days. Exports use
  `EXPORT_STORAGE` (`local` by default) and, for S3, `AWS_S3_ENDPOINT` and
  `AWS_S3_FORCE_PATH_STYLE`.
- With `VAULT_MASTER_KEYS` set, `VAULT_MASTER_KEY_ID` is required.

### Added

- **Secrets:** vaults of passwords, API keys, environment files, SSH keys and
  database credentials, encrypted with AES-256-GCM and bound to their
  version; full version history with restore, labels and comparison; expiry
  dates, warnings and tags; search and saved filters across vaults; a trash.
- **Sharing:** one-off share links with expiry, view limits and passwords,
  and their activity.
- **Teams:** workspaces with owner, admin, member and viewer roles;
  invitations; per-vault access grants with expiry; access requests; an
  access review; ownership transfer.
- **Audit:** an append-only audit log of every read and change, with
  filters and CSV export.
- **Accounts:** email verification, password reset, TOTP and email-code
  two-factor (mandatory for owners and admins), re-verification before
  sensitive actions, sign-in with Google and GitHub.
- **Self-hosting:** images for the API, worker and web app (non-root;
  amd64 and arm64), a Compose stack behind Caddy with automatic HTTPS, one
  `.env`, a one-shot `migrate` step, and the
  [self-hosting guide](docs/SELF_HOSTING.md).
- **Instance settings:** any SMTP server (STARTTLS or TLS), sign-up modes
  (`open`, `invite`, `closed`) and allowed email domains.
- **Master key rotation:** several keys by id, and `migrate rotate-keys` to
  re-encrypt everything online.
- **Vault export:** an AES-256 encrypted ZIP or a `.env` file, kept on the
  local volume or S3-compatible storage for 7 days.
- **Maintenance:** the nightly trash purge (`TRASH_RETENTION_DAYS`), and a
  log line with the duration of every scheduled job.
- **Releases:** signed images with SBOMs on GHCR, and this changelog.

### Security

- The API and worker run as a database role that can't change the schema,
  rewrite the audit log or hard-delete history; the trash purge and key
  rotation go through narrow, owner-defined doors (ADR-039, ADR-058,
  ADR-059).
- Report vulnerabilities privately: see [SECURITY.md](SECURITY.md).

[Unreleased]: https://github.com/shravan-7/vaultly/compare/v0.9.0...HEAD
[0.9.0]: https://github.com/shravan-7/vaultly/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/shravan-7/vaultly/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/shravan-7/vaultly/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/shravan-7/vaultly/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/shravan-7/vaultly/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/shravan-7/vaultly/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/shravan-7/vaultly/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/shravan-7/vaultly/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/shravan-7/vaultly/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/shravan-7/vaultly/releases/tag/v0.1.0
