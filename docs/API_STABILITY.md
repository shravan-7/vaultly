# API stability

What Vaultly promises people who build on its API: scripts, CI jobs, the
`vaultly` CLI, the GitHub Action, and anything else that calls `/api/v1`.
It has applied since v0.3.0. From 1.0 on, `/api/v1` also stays whole for as
long as the major version does: nothing covered here breaks between 1.0 and
2.0, security fixes aside. The reasoning is in
[ADR-068](adr/068-api-stability-policy.md) and
[ADR-084](adr/084-assurance.md).

## What's covered

- **The HTTP API under `/api/v1`, as described in
  [`openapi.yaml`](../apps/api/internal/api/swagger/openapi.yaml)**: its
  paths and methods, parameters, request bodies, response bodies, status
  codes and error codes (`error.code`), and how a request authenticates
  (session tokens, service account tokens).
- **The `vaultly` CLI**: its commands, flags, environment variables, exit
  codes and `--json` output.
- **The GitHub Action** (`actions/secrets`): its inputs and outputs.

Not covered, and free to change in any release:

- Anything `openapi.yaml` doesn't describe. If you need an undocumented
  route, open an issue so it can be documented, and covered.
- The wording of messages: `error.message`, the CLI's output for people,
  log lines. Match on `error.code` and exit codes instead.
- The order of fields in JSON, and of items in a list unless the spec
  states an order.
- Rate limits, timeouts and other limits an operator configures.
- The web app's pages and URLs, other than the ones the CLI opens.

## What a release may change

Every release may make **compatible changes**:

- add an endpoint, a method, or an optional query parameter or request field;
- add a field to a response, or a header;
- add an error code, or a value to a response field that lists values
  (a status, a type);
- accept input it used to refuse;
- deprecate something (see below).

So a client must **ignore response fields it doesn't know, and cope with
error codes and listed values it doesn't know**: go by the HTTP status,
or fail safely. The CLI ignores unknown fields, and stops with the
server's message on an error code it doesn't know. The Action reports the
CLI's error.

**Breaking changes** need everything in the next section first:

- removing or renaming an endpoint, a field, a parameter or an error code;
- making an optional request field required, or adding a required one;
- narrowing what a request may send (a shorter limit, fewer allowed values);
- changing a field's type or meaning, or the status code of a response;
- removing a CLI command, flag or exit code, or an Action input or output.

## Deprecation, and how long things stay

1. **Deprecated first.** The thing is marked `deprecated: true` in
   `openapi.yaml`, with `x-sunset` set to the earliest date it may go and a
   description that says what to use instead. The release's
   `CHANGELOG.md` lists it under **Deprecated**. For the CLI and the
   Action, the deprecated command, flag or input also prints a warning when
   used.
2. **It stays for at least two minor releases and six months**, whichever
   is later, and keeps working unchanged until then.
3. **Then it may go,** in a minor release before 1.0 and only in a major
   release from 1.0 on. That release's `CHANGELOG.md` lists it under
   **Breaking API changes**.

**Exception: security.** If keeping something would leave users exposed,
it changes in the release that fixes the problem, without the wait. That
release lists it under **Breaking API changes** and **Security**.

A new major version of the API (`/api/v2`) would run beside `/api/v1` for
at least six months.

## How it's enforced

- **CI compares every pull request's `openapi.yaml` with its base
  branch** ([oasdiff](https://github.com/oasdiff/oasdiff), the
  `API · compatibility` job, `.github/scripts/api-compat.sh`). It fails:
  - when the change is breaking and the pull request doesn't add a new
    item under `### Breaking API changes` in `CHANGELOG.md`'s
    `[Unreleased]` section, saying what broke and what clients should do
    instead. Breaking means anything oasdiff warns about or flags as an
    error, anything removed (a path, an operation, a field, a status code),
    and a deleted path whose `x-sunset` has passed. A value added to a
    response's list of values is compatible here, though oasdiff calls it
    an error. An item that was
    already there doesn't count;
  - when something is removed that wasn't deprecated, or before its
    `x-sunset` date, even with a changelog item. A security fix
    (above) marks its item `- **Security:**`; the reviewer confirms it is
    one.
- **From 1.0, a release with an item under `### Breaking API changes` must be
  a new major version**, unless every item is a security fix. The release
  workflow refuses the tag otherwise (`.github/scripts/release-notes.sh`).
- **What the check can't see** is left to review: behaviour that changes
  without changing `openapi.yaml`, error codes named only in descriptions,
  and the "two minor releases" half of the deprecation period. oasdiff
  checks only the `x-sunset` date.
- **The spec covers everything the CLI calls**, and so everything the
  Action calls. The integration suite records each route the CLI uses while
  it runs and fails if `openapi.yaml` doesn't describe it
  (`apps/api/tests/integration/openapi_test.go`).
- Reviewers hold changes the spec can't express to this policy: changes to
  behaviour, to the CLI and to the Action.

## For contributors

- Change the API and `openapi.yaml` in the same pull request.
- Prefer adding to changing. A new optional field or a new endpoint
  doesn't need any of the above.
- If you must break something, deprecate it first (`deprecated: true`,
  `x-sunset`, a **Deprecated** changelog entry), and remove it in a later
  release under **Breaking API changes**.
