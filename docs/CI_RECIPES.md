# Vaultly in CI, containers and services

Recipes for getting secrets to the places that run your code. Every recipe
uses a **service account token** (Slice 8.1), not a person's sign-in:

1. In Vaultly, a workspace owner or admin creates a service account under
   **Settings → Service accounts**. Make it a `reader` unless it writes
   secrets. Grant it only the vaults it needs, and create a token for it.
2. Keep the token in the platform's own secret store, as described in each
   recipe below.
3. Run your program with `vaultly run`. It reads the vault's secrets and
   starts your program with them in its environment, without writing them
   to disk. It also keeps the token itself out of your program's
   environment.

The [CLI README](../apps/cli/README.md) has the details: how secrets are
named as variables, which variables a vault may not set, and the exit
codes.

- [GitHub Actions](#github-actions)
- [Installing the CLI](#installing-the-cli)
- [GitLab CI](#gitlab-ci)
- [Docker Compose](#docker-compose)
- [systemd](#systemd)

## GitHub Actions

Use the [Vaultly secrets action](../actions/secrets/README.md):

```yaml
- uses: shravan-7/vaultly/actions/secrets@v0.3.0
  with:
    server: https://vault.example.com
    token: ${{ secrets.VAULTLY_TOKEN }}
    vaults: Production
```

## Installing the CLI

Each release has a static binary per platform and a `checksums.txt`. This
installs the Linux build after checking it, in any image with `curl`,
`tar` and `sha256sum`:

```sh
set -eu   # stop at the first failure, above all a checksum that doesn't match
VAULTLY_VERSION=0.3.0
arch="$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"
file="vaultly_${VAULTLY_VERSION}_linux_${arch}.tar.gz"
base="https://github.com/shravan-7/vaultly/releases/download/v${VAULTLY_VERSION}"
curl -fsSL -O "$base/$file" -O "$base/checksums.txt"
grep " $file\$" checksums.txt > vaultly.sha256   # fails if the release doesn't list it
sha256sum -c vaultly.sha256
tar -xzf "$file"
install -m 0755 "${file%.tar.gz}/vaultly" /usr/local/bin/vaultly
rm -rf "$file" "${file%.tar.gz}" checksums.txt vaultly.sha256
```

To check the checksums file's cosign signature as well, see the [CLI
README](../apps/cli/README.md#install).

## GitLab CI

Save the token as a CI/CD variable named `VAULTLY_TOKEN` (**Settings → CI/CD
→ Variables**). Mark it **Masked**, and **Protected** so only protected
branches and tags get it. Then:

```yaml
deploy:
  image: alpine:3.21
  variables:
    VAULTLY_SERVER: https://vault.example.com
    VAULTLY_VERSION: "0.3.0"
  before_script:
    - apk add --no-cache curl
    - |
      set -eu
      arch="$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"
      file="vaultly_${VAULTLY_VERSION}_linux_${arch}.tar.gz"
      base="https://github.com/shravan-7/vaultly/releases/download/v${VAULTLY_VERSION}"
      curl -fsSL -O "$base/$file" -O "$base/checksums.txt"
      grep " $file\$" checksums.txt > vaultly.sha256
      sha256sum -c vaultly.sha256
      tar -xzf "$file"
      install -m 0755 "${file%.tar.gz}/vaultly" /usr/local/bin/vaultly
  script:
    - vaultly run --vault Production -- ./deploy.sh
```

GitLab masks the token in job logs, but not the secrets `vaultly` reads,
because it doesn't know about them. So keep them inside `vaultly run`.
Don't `echo` them, and don't write `vaultly env` to a file that becomes an
artifact.

## Docker Compose

### The secrets inside the container (recommended)

Install the CLI in the image (see [Installing the CLI](#installing-the-cli))
and make it the entrypoint. Compose passes the token as a secret file,
which never appears in the container's configuration:

```yaml
services:
  app:
    image: example/app:1.4
    entrypoint:
      - /bin/sh
      - -c
      - 'VAULTLY_TOKEN="$$(cat /run/secrets/vaultly_token)" && export VAULTLY_TOKEN && exec vaultly run --vault Production -- "$$@"'
      - vaultly
    command: ["./server"]
    environment:
      VAULTLY_SERVER: https://vault.example.com
    secrets: [vaultly_token]

secrets:
  vaultly_token:
    file: ./vaultly_token   # chmod 600, and out of version control
```

`$$` is Compose's escape for `$`. The shell reads the token from the secret
file (stopping if it can't), exports it and `exec`s `vaultly run`, which starts `./server` (Compose's
`command`) with the vault's variables. A container restart reads fresh
values. `docker stop` reaches the server, because `vaultly run` passes TERM
on.

### The secrets from the host

For a quick setup, run Compose itself under `vaultly run` and pass the
variables through by name:

```yaml
services:
  app:
    image: example/app:1.4
    environment:
      - DATABASE_URL       # no value: taken from Compose's own environment
      - STRIPE_KEY
```

```sh
VAULTLY_SERVER=https://vault.example.com VAULTLY_TOKEN=… \
  vaultly run --vault Production -- docker compose up -d
```

The values then sit in the container's configuration, where anyone who can
run `docker inspect` can read them. Prefer the first recipe for anything
shared.

## systemd

Keep the token in a root-only file, `/etc/vaultly/token` (mode 0600), and
give it to the service as a [credential](https://systemd.io/CREDENTIALS/).
Then neither the unit file nor the service's own environment holds it:

```ini
# /etc/systemd/system/app.service
[Unit]
Description=Example app
After=network-online.target
Wants=network-online.target

[Service]
User=app
Environment=VAULTLY_SERVER=https://vault.example.com
LoadCredential=vaultly-token:/etc/vaultly/token
ExecStart=/bin/sh -c 'VAULTLY_TOKEN="$$(cat "$${CREDENTIALS_DIRECTORY}/vaultly-token")" && export VAULTLY_TOKEN && exec /usr/local/bin/vaultly run --vault Production -- /usr/local/bin/app'
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

`$$` is systemd's escape for `$`. `systemctl stop` sends TERM, which
`vaultly run` passes on to the app, and its exit code is the app's, so
`Restart=on-failure` sees real failures. Each start, including restarts,
reads fresh values. The service doesn't need a home directory: with a token,
the CLI keeps no files.

On a systemd too old for `LoadCredential=` (before 247), use
`EnvironmentFile=/etc/vaultly/env` (mode 0600, containing
`VAULTLY_TOKEN=vlt_…`) instead, and drop the `sh -c` wrapper:

```ini
EnvironmentFile=/etc/vaultly/env
ExecStart=/usr/local/bin/vaultly run --vault Production -- /usr/local/bin/app
```

## Rotating the token

Create a new token for the service account, update it in the platform's
secret store, then revoke the old one in Vaultly. Revocation takes effect on
the next request. A running `vaultly run` keeps the values it already read
until its program restarts.
