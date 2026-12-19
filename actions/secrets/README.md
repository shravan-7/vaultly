# Vaultly secrets action

Loads secrets from a Vaultly server into a GitHub Actions job. Each value
is masked in the job's logs and then set as an environment variable for
later steps, and as a step output.

```yaml
jobs:
  deploy:
    runs-on: ubuntu-latest
    environment: production          # keeps the token to protected branches
    steps:
      - uses: actions/checkout@v5
      - id: vaultly
        uses: shravan-7/vaultly/actions/secrets@v0.3.0
        with:
          server: https://vault.example.com
          token: ${{ secrets.VAULTLY_TOKEN }}
          secrets: |
            DATABASE_URL=Production/App database/url
            STRIPE_KEY=Production/Stripe/key
          vaults: |
            Deploy settings
      - run: ./deploy.sh             # sees DATABASE_URL, STRIPE_KEY and the vault's variables
```

## Setting it up

1. In Vaultly, a workspace owner or admin creates a service account under
   **Settings → Service accounts**. Make it a `reader` unless the job
   writes secrets. Grant it only the vaults the job needs, and create a
   token for it.
2. In GitHub, save the token as a secret, `VAULTLY_TOKEN`. An
   [environment](https://docs.github.com/actions/deployment/targeting-different-environments)
   secret is better than a repository one: environments can require a
   protected branch or a reviewer before a job gets the token.
3. Add the step above.

## Inputs

| Input              | Required | Meaning |
| ------------------ | -------- | ------- |
| `server`           | yes      | The Vaultly server, e.g. `https://vault.example.com`. |
| `token`            | yes      | A service account token (`vlt_…`). |
| `secrets`          | no       | One per line, `NAME=VAULT/SECRET/FIELD`: that field as `NAME`. The vault is up to the first `/`, the field after the last, and the secret's label is everything between, so a label may contain slashes. |
| `vaults`           | no       | One vault per line: every active secret in it, named as [`vaultly env`](../../apps/cli/README.md#environment-variables-from-secrets) names them. An env-file secret contributes its own variables; a secure note none; any other secret gives `LABEL_FIELD`, custom fields included. |
| `export-env`       | no       | `true` (default) also sets each value as an environment variable for later steps; `false` sets only outputs. |
| `allow-unsafe-env` | no       | `true` lets a vault set variables that make programs run other code (`PATH`, `LD_PRELOAD`, `NODE_OPTIONS`, …), which the CLI otherwise refuses. |
| `cli-version`      | no       | The vaultly CLI release to use, e.g. `0.3.0`. Defaults to the action's own tag when it's an exact release (`@v0.3.0` uses CLI 0.3.0); a branch, a SHA or a major tag like `@v1` gets the latest release. |
| `cli-path`         | no       | A vaultly binary already on the runner, used instead of downloading one. |

At least one of `secrets` and `vaults` must be given. If two of them give
the same name, the step fails rather than picking one.

## Outputs

Each value is an output of its own name, for example
`steps.vaultly.outputs.DATABASE_URL`. `names` lists the loaded names,
comma-separated.

## What it does

The action is plain Node, with no dependencies. It works on Linux, macOS
and Windows runners, on x64 and arm64.

1. Masks the token.
2. Downloads the vaultly CLI from this repository's release, unless you
   pass `cli-path`. It checks the archive against the release's
   `checksums.txt` and fails on any mismatch. To also check the cosign
   signature, install the CLI yourself (see the [CLI
   README](../../apps/cli/README.md#install)) and pass `cli-path`.
3. Runs `vaultly get … --json` and `vaultly env … --json`. The token
   reaches the CLI in its environment, never its command line.
4. Masks every value, and each line of a multi-line value, before
   printing anything else. Then it writes the values to `GITHUB_ENV` and
   `GITHUB_OUTPUT`, using random delimiters a value can't break out of.

Every read is in Vaultly's audit log under the service account's name, with
the token's id.

## Keep in mind

- **Masking hides exact matches.** A value that is transformed before
  it's printed (base64-encoded, split, or with one character changed)
  isn't hidden. Don't print secrets.
- **Pull requests from forks don't get your secrets.** GitHub doesn't
  pass secrets to workflows triggered by forks. Don't work around that
  with `pull_request_target` and a checkout of the fork's code: that hands
  your token to whoever opened the pull request.
- **Exported variables reach every later step,** including third-party
  actions. Set `export-env: false` and pass outputs only to the steps that
  need them.
- **Pin the action** to a release tag or a commit SHA. An exact tag
  (`@v0.3.0`) pins the CLI version too. With a SHA, also set
  `cli-version`, or each run gets the latest CLI.

For other CI systems, Docker Compose and systemd, see
[docs/CI_RECIPES.md](../../docs/CI_RECIPES.md).
