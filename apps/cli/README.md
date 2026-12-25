# vaultly

The Vaultly command line: read and change secrets from a terminal or a script,
and pass them to a program without writing them to disk.

```sh
vaultly login --server https://vault.example.com   # sign in through the browser
vaultly list                                       # the vaults you can see
vaultly list Production                            # a vault's secrets (no values)
vaultly get Production/"Prod DB" password          # one value, bare, for pipes
vaultly set Production/"Prod DB" password          # change one value
vaultly env Production > .env                      # a vault as a .env file
vaultly run --vault Production -- ./server         # a program with the vault in its environment
```

## Install

Each [release](https://github.com/shravan-7/vaultly/releases) has an archive
for Linux, macOS and Windows on amd64 and arm64. Each archive holds one
static binary; put it on your `PATH`.

Before you run it, check the download. `checksums.txt` lists every
archive's SHA-256, and `checksums.txt.sigstore.json` is a keyless
[cosign](https://docs.sigstore.dev/) signature of that list, made by the
release workflow:

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/shravan-7/vaultly/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing checksums.txt
```

From source (Go, the version in `go.mod`):

```sh
go install github.com/shravan-7/vaultly/apps/cli/cmd/vaultly@latest
```

## Signing in

`vaultly login` shows a short code and opens your server's `/device` page.
Sign in there if you aren't already, type the code, and approve. Check that
the code on the page matches the one in your terminal. Only approve a code
you started yourself. Anyone who has you approve their code gets your
access.

The CLI then holds a session like a browser's, with your permissions. It
shows in **Settings → Active sessions** as "Vaultly CLI", and you can sign
it out there. `vaultly logout` ends it too. The session goes in the system
keychain (macOS Keychain, Windows Credential Manager, or the Secret Service
on Linux). On a machine without one, it goes in a file that only you can
read: `~/.config/vaultly/session.json`, mode 0600. Set `VAULTLY_NO_KEYRING=1`
to always use the file.

If you belong to more than one workspace, pick one with
`vaultly workspaces use NAME` or `--workspace NAME`.

## In CI and scripts

Use a service account token instead of signing in. A workspace admin
creates one under **Settings → Service accounts** and grants it the vaults
it needs.

```sh
export VAULTLY_SERVER=https://vault.example.com
export VAULTLY_TOKEN=vlt_…        # from your CI's secret store
vaultly run --vault Production -- ./deploy.sh
```

A token belongs to one workspace, so it needs no `--workspace`.
`vaultly run` doesn't pass `VAULTLY_TOKEN` to the command it runs.

For GitHub Actions there's [an action](../../actions/secrets/README.md);
for GitLab CI, Docker Compose and systemd, see
[CI_RECIPES](../../docs/CI_RECIPES.md).

## Changing a secret

`vaultly set VAULT/SECRET FIELD` gives one field a new value and leaves the
others alone. At a terminal it asks for the value without showing it.
Otherwise it reads standard input:

```sh
openssl rand -base64 32 | vaultly set Production/"Prod DB" password
vaultly set Production/"Deploy key" privateKey < id_ed25519
vaultly set Production/Mailer key --create api_key < key.txt   # makes it if it isn't there
```

The value can't be an argument: other programs and your shell's history see
those. The last line break is dropped, and `vaultly get` prints one. An empty
value is refused, so a failed command before the pipe doesn't wipe a secret.
A changed value is a new version, which the web app can compare and restore.

You need to be allowed to edit the vault's secrets. For a service account that
means the member role; one that only reads can't.

## Environment variables from secrets

`vaultly env` and `vaultly run` turn a vault's active secrets into
variables:

| Secret                          | Variables                                         |
| ------------------------------- | ------------------------------------------------- |
| An env file                     | the variables in it, as written                   |
| Any other type, e.g. "Prod DB"  | one per field: `PROD_DB_HOST`, `PROD_DB_PASSWORD` |
| A secure note                   | none                                              |

Names are the label and the field in upper snake case. Custom fields count
as fields ("Region" on "Prod DB" gives `PROD_DB_REGION`). The notes and
environment fields describe the secret, so they are left out, and so is a
secure note. If two
secrets give the same name, the command fails instead of picking one;
rename one of them. `vaultly run --vault A --vault B` combines vaults on the
same terms. A vault's variables replace any of the same name already in
your environment.

`vaultly env` quotes values so the file reads back exactly, newlines
included (a PEM key spans lines in single quotes), and so a shell's
`source` expands nothing. The one exception: a carriage return is written
`\r`, which a shell reads literally.

Some variables make a program load or run other code, or send its traffic
elsewhere: `PATH`, `LD_*`, `DYLD_*`, `NODE_OPTIONS`, `BASH_ENV`,
`PYTHONPATH`, `HOME`, `XDG_*`, `KUBECONFIG`, `GIT_*`, `NPM_CONFIG_*`,
`HTTPS_PROXY` and the like (the full list is `unsafeNames` in
`internal/dotenv`).
Whoever can edit a vault could use them to run code on the machine of
whoever runs `vaultly run`. So `env` and `run` refuse them, naming the
variables, unless you pass `--allow-unsafe-env`. Pass it only if you trust
everyone who can edit those vaults.

Text from the server, such as labels, names and error messages, is printed
with control, bidi and zero-width characters replaced, so it can't send
escape sequences to your terminal or disguise itself. `vaultly get VAULT/SECRET FIELD` prints the value exactly as
stored, and `--json` escapes everything.

## Output and exit codes

Add `--json` to any command for machine-readable output. Errors go to
stderr in the server's words. The exit code is 0 for success, 1 for an
error, 2 for a misused command, and 130 when interrupted. `vaultly run`
exits with its command's code (128 plus the signal's number if a signal
killed it). An interrupt from the terminal goes straight to the command;
a TERM or HUP sent to `vaultly` is passed on to it.

`vaultly login` warns before signing in over plain `http://` to a server
that isn't on your machine.

## Settings

| Variable / flag                     | Meaning                                                      |
| ----------------------------------- | ------------------------------------------------------------ |
| `--server`, `VAULTLY_SERVER`        | the server; remembered from `vaultly login`                  |
| `--workspace`, `VAULTLY_WORKSPACE`  | a workspace by name or id; else the default, else your only one |
| `VAULTLY_TOKEN`                     | a service account token, used instead of a sign-in           |
| `VAULTLY_NO_KEYRING`                | keep the session in the file, not the system keychain        |

Settings live in `config.json` beside the session file (`os.UserConfigDir()`
/vaultly).

## Development

```sh
go test -race ./...
golangci-lint run ./...
```

The API's integration suite (`apps/api/tests/integration/cli_test.go`)
builds this CLI and runs it against a real server. The design is in
[ADR-066](../../docs/adr/066-cli-and-device-login.md).
