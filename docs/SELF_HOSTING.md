# Self-hosting Vaultly

Vaultly runs on one machine with Docker Compose: Postgres, Redis, the API, the background worker and the web app, behind [Caddy](https://caddyserver.com), which gets and renews an HTTPS certificate for you. Everything lives in [`deploy/`](../deploy) and is configured by one file, `deploy/.env`.

`deploy/smoke-test.sh` (`make smoke-test`) checks this guide: it follows these steps on a fresh stack, from an empty `.env` to a signed-in first account.

## Requirements

- A Linux machine with 2 GB of memory and 10 GB of disk (it runs on less for a small team).
- Docker Engine with the Compose plugin (`docker compose version` shows v2.20 or later).
- `git` and `openssl`.
- A domain name (`vault.example.com`) whose DNS A/AAAA records point at the machine, and ports 80 and 443 open to the internet. Caddy needs both to obtain the certificate.
- An SMTP server Vaultly can send through (your provider's, or a service like Postmark, SES or Mailgun), or a Resend API key. Sign-up sends a verification email, so email is required.

## 1. Get Vaultly

Check out the release you'll run, and pin its images:

```sh
git clone --branch v0.6.1 https://github.com/shravan-7/vaultly.git
cd vaultly/deploy
```

Releases are listed on the [releases page](https://github.com/shravan-7/vaultly/releases), with their notes from [CHANGELOG.md](../CHANGELOG.md). Each publishes signed images for amd64 and arm64:

```
ghcr.io/shravan-7/vaultly-api:0.6.1
ghcr.io/shravan-7/vaultly-worker:0.6.1
ghcr.io/shravan-7/vaultly-web:0.6.1
```

In step 2 you'll set `VAULTLY_VERSION=0.6.1` in `.env`, so the stack runs exactly that release; never `latest`. (The images are public once the repository is.) Without it (`local`), Compose builds the images from the checkout instead, which takes a few minutes.

To check an image's signature (with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)):

```sh
cosign verify ghcr.io/shravan-7/vaultly-api:0.6.1 \
  --certificate-identity-regexp '^https://github.com/shravan-7/vaultly/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## 2. Generate the configuration and keys

```sh
./init-env.sh vault.example.com
```

This writes `deploy/.env` (readable only by you) with new random values for the settings below. Then pin the release in it:

```sh
VAULTLY_VERSION=0.6.1
```

The secrets it generates:

| Setting | What it is |
| --- | --- |
| `POSTGRES_PASSWORD` | The database owner. Only Postgres and the one-shot `migrate` service see it. |
| `APP_DB_PASSWORD` | `vaultly_app`, the restricted role the API and worker connect as. It can't change the schema, rewrite the audit log or delete history (ADR-039). |
| `REDIS_PASSWORD` | Redis, which holds the job queue and rate-limit counters. |
| `VAULT_MASTER_KEY` | Encrypts every secret (AES-256-GCM). |
| `BACKUP_PASSPHRASE` | Encrypts [backups](#7-backups). |
| `JWT_PRIVATE_KEY`, `JWT_PUBLIC_KEY` | Sign sessions (RS256). |

It won't overwrite an existing `.env`: new keys can't read data the old ones encrypted.

> **Copy `VAULT_MASTER_KEY` and `BACKUP_PASSPHRASE` off this machine now**, somewhere apart from the backups (a password manager, a printed copy in a safe). Without them, a backup is unreadable; with them and a backup, someone has your secrets.

To write the file by hand instead, copy `.env.example` and fill in the same values: passwords of letters and digits (at least 16 characters, the two database passwords different), `openssl rand -hex 32` for the master key, and for the JWT keys:

```sh
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out jwt.pem
openssl pkey -in jwt.pem -pubout -out jwt.pub
openssl base64 -A -in jwt.pem   # JWT_PRIVATE_KEY
openssl base64 -A -in jwt.pub   # JWT_PUBLIC_KEY
rm jwt.pem jwt.pub
```

## 3. Email

Edit `deploy/.env`:

```sh
EMAIL_FROM_ADDRESS=vaultly@example.com   # a sender your mail server accepts
SMTP_ADDR=smtp.example.com:587
SMTP_TLS=starttls                        # or tls for port 465
SMTP_USERNAME=...
SMTP_PASSWORD=...
```

Vaultly verifies the server's certificate and never falls back to plaintext. `SMTP_TLS=none` is refused unless you also set `SMTP_ALLOW_INSECURE=true`, for a relay on a private network. To use Resend instead, set `MAIL_DRIVER=resend` and `RESEND_API_KEY`.

## 4. First start

```sh
docker compose pull
docker compose up -d
docker compose ps
```

On every start:

1. Postgres and Redis start.
2. `migrate` runs once as the database owner: it applies any pending migrations, creates `vaultly_app` if it's missing, applies its grants and sets its password, then exits.
3. The API and worker start as `vaultly_app`, once `migrate` has succeeded.
4. The web app and Caddy start. Caddy obtains the certificate on the first request; that can take a minute.

Every service has a health check; `docker compose ps` shows them `healthy` when the stack is up. If one isn't, `docker compose logs <service>` says why. The usual causes are a DNS record that doesn't point here yet (Caddy can't get a certificate) and a missing or invalid setting (the API and worker refuse to start and name it).

## 5. The first account

Open `https://vault.example.com/signup` and create your account. **Do this before telling anyone the address**: on an empty instance the first account can always register, whatever the sign-up mode, and anyone who reaches the page first gets it.

Who can sign up after that is set in `deploy/.env` (apply a change with `docker compose up -d`):

| `SIGNUP_MODE` | Who can create an account |
| --- | --- |
| `invite` (the generated default) | Only someone with a pending workspace invitation, for the invited address. |
| `closed` | Nobody new. |
| `open` | Anyone who can reach the site. |

`SIGNUP_ALLOWED_DOMAINS=example.com,example.org` additionally limits sign-up to those email domains, in every mode, the first account included. People who already have an account can always sign in.

`SHARE_LINKS_ENABLED=false` keeps secrets inside: nobody can make a link that opens one without an account, and links already sent stop opening.

## 6. Sign in with Google, GitHub or single sign-on (optional)

Each provider is on when both its client id and secret are set.

- **Google:** in the Google Cloud console, create an OAuth client of type "Web application" with the redirect URI `https://vault.example.com/api/v1/auth/oauth/google/callback`. Set `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.
- **GitHub:** in GitHub's developer settings, create an OAuth app with the callback URL `https://vault.example.com/api/v1/auth/oauth/github/callback`. Set `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`.

Then `docker compose up -d`. Sign-up rules apply to social sign-in too.

### Single sign-on

Any OpenID Connect provider works: Keycloak, Authentik, Okta, Entra ID and others (ADR-072).

1. At the provider, register a confidential client (an "app" or "application") using the authorization code flow, with the redirect URI `https://vault.example.com/api/v1/auth/oauth/oidc/callback` and the scopes `openid email profile`.
2. In `deploy/.env`, set `OIDC_ISSUER_URL` to the provider's issuer (the `issuer` in its `/.well-known/openid-configuration`, e.g. `https://sso.example.com/realms/acme` for Keycloak), plus `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`. `OIDC_DISPLAY_NAME` names the button: "Continue with Acme SSO".
3. `docker compose up -d`.

Vaultly refuses an email the provider doesn't mark verified. **Entra ID** sends no `email_verified` claim at all, so with it set `OIDC_TRUST_EMAIL=true`, which accepts the address when the claim is missing. Do that only for a provider that hands out addresses itself; one that lets people type any address, trusted, would let them claim someone else's invitation.

People with an account already link it from **Settings → Security**; an account is never linked by its email alone.

**Requiring it.** With `SSO_REQUIRED=true`:

- New accounts come through the provider (the instance's first excepted, so it can be set up).
- An account linked to it signs in only through it, and can't unlink it.
- An account not linked yet still signs in with its password, and is asked to link before anything else. The admin area's user list has a "Not linked yet" filter, so you can follow up.
- Instance admins keep their password and are never asked, so a broken provider can't lock you out: sign in as an admin, or set `SSO_REQUIRED=false` and restart. If no admin is left, see §12.

Turning someone off at the provider stops them signing in, but doesn't end a session they already have; disable them in the admin area too for that.

## 7. Backups

`migrate backup` writes the database and the export files, as they are at one moment, to one encrypted file. The instance stays up. Run it from `deploy/`:

```sh
docker compose run --rm -T migrate backup > "vaultly-$(date +%F).backup"
```

The file is encrypted with `BACKUP_PASSPHRASE` from `.env`. `init-env.sh` generates it; for an `.env` made before 0.6.0, add one: `BACKUP_PASSPHRASE=<output of: openssl rand -hex 24>`.

| What | In the backup? |
| --- | --- |
| The database: users, encrypted secrets, the audit log | Yes |
| Vault exports | Yes, from the `exports` volume. No, if they're in your bucket. |
| **The keys and settings in `deploy/.env`** | **No. Keep a copy yourself.** |
| Redis (queued jobs) | No: losing it loses at most a few unsent emails. |

### Keep the keys

A restore needs both of these, and neither is in the backup:

- **The master keys** (`VAULT_MASTER_KEY`, `VAULT_MASTER_KEYS`). Without them the secrets in it don't open.
- **`BACKUP_PASSPHRASE`.** Without it the file doesn't open.

Copy `.env` to a password manager or a safe now, and again after every change to it. Don't store it with the backups: together they are everything.

Each backup says which master keys it needs, by id. After a [rotation](#9-rotating-the-master-key), older backups still need the old key, so keep it for as long as you keep them. To see what a backup needs, and that it's whole:

```sh
docker compose run --rm -T migrate restore -check - < vaultly-2026-01-31.backup
```

### Every night

Save this as `/usr/local/bin/vaultly-backup`, make it executable, and set the two paths:

```sh
#!/bin/sh
# Backs Vaultly up and keeps 30 days.
set -eu
umask 077
cd /opt/vaultly/deploy
dir=/var/backups/vaultly
mkdir -p "$dir"
file="$dir/vaultly-$(date +%F).backup"
trap 'rm -f "$file.part"' EXIT
docker compose run --rm -T migrate backup > "$file.part"
docker compose run --rm -T migrate restore -check - < "$file.part"
mv "$file.part" "$file"
find "$dir" -name 'vaultly-*.backup' -mtime +30 -delete
```

And in root's crontab (`crontab -e`), at 02:30 every night:

```
30 2 * * * /usr/local/bin/vaultly-backup
```

If a step fails, the script stops before it deletes a backup. Cron mails you what it printed: look for "the backup is whole", and for warnings. Then copy the files off the machine, with whatever you use for that: a backup on the disk that failed is no backup.

### Restore

Into an empty database, with the release that made the backup or a newer one, and the same keys in `.env`. On a new machine, put your copy of `.env` in `deploy/` first.

```sh
docker compose up -d --wait postgres
docker compose run --rm -T migrate restore - < vaultly-2026-01-31.backup
docker compose up -d
```

It finishes only if the file is whole and the master keys in `.env` open every secret in it. If it fails, nothing was restored: fix what it names and run it again. (If it says that setting up the schema stopped half way, delete the database volume first.) It never overwrites data: if the stack has been used, it says the database isn't empty. To replace what's there, delete the volume first, as in [Rolling back](#8-upgrades-and-rollbacks).

If a few values don't open because they were damaged, `restore -allow-unreadable -` brings back everything else and names them. `backup` warns about such values every night, while there's still time to look.

A restore goes back in time in every way. Check who has access afterwards: someone removed since the backup is a member again, and a password or session is as it was that day.

Try a restore now and then on another machine.

### Backups this machine can't read (optional)

With a passphrase, whoever takes over the machine can also open its backups. A key pair avoids that:

```sh
docker compose run --rm migrate backup-key
```

Put the public key it prints in `.env` as `BACKUP_RECIPIENT`, and remove `BACKUP_PASSPHRASE`. Keep the private key (`AGE-SECRET-KEY-PQ-1...`) somewhere else. To restore, or to use `restore -check`, pass it in for that one command (the nightly script then can't use `-check`; leave that line out):

```sh
read -rs BACKUP_IDENTITY && export BACKUP_IDENTITY   # paste the private key
docker compose run --rm -T -e BACKUP_IDENTITY migrate restore - < vaultly-2026-01-31.backup
```

Anyone with the public key can make a file that `restore` accepts, so only restore backups from a place you trust.

The format is open: `age --decrypt vaultly.backup | tar -tz` lists what's in a backup, without Vaultly ([ADR-079](adr/079-backup-and-restore.md)).

## 8. Upgrades and rollbacks

You can skip releases; read the notes of each one you skip.

1. Read the release notes ([CHANGELOG.md](../CHANGELOG.md)): each starts with its **breaking configuration changes**. Make them in `.env`.
2. Take a backup (above; from 0.5.0 or older, a dump, below), and keep it until you're sure of the new version.
3. Check out the new release's deploy files, pin it, and restart:

   ```sh
   git fetch --tags && git checkout v0.6.1
   # set VAULTLY_VERSION=0.6.1 in .env (add the line if it isn't there)
   docker compose pull
   docker compose up -d
   ```

`migrate` applies the new migrations before the new API and worker start. If it fails, they don't start, and the database is untouched apart from the failed migration, which the error names: fix the cause, or roll back.

**Rolling back.** Migrations only go forward, and an older release may not run on a newer schema. To go back, return to the previous release and restore the backup from step 2:

```sh
docker compose run --rm -T migrate restore -check - < vaultly-YYYY-MM-DD.backup   # first: the next steps delete the database
git checkout vX.Y.Z                     # the release you came from
# set VAULTLY_VERSION=X.Y.Z in .env
docker compose down                     # keeps the volumes
docker volume rm vaultly_postgres_data vaultly_exports  # the upgraded database and its export files ("vaultly" is the project name, unless COMPOSE_PROJECT_NAME says otherwise)
# then restore the backup (section 7) and start the stack
```

Don't remove the volumes unless `-check` says the backup is whole: without it, the data is gone.

**From 0.5.0 or older**, step 2 is different: they have no `backup` or `restore` command (`migrate backup` there runs the migrations and writes no backup). Take a dump, which that release's own guide can restore:

```sh
docker compose exec -T postgres pg_dump -U vaultly -d vaultly --format=custom > vaultly-before-0.6.dump
```

Anything written since the upgrade is lost, so roll back soon or not at all. Changes to the API, the web app or the deploy files are checked with `deploy/upgrade-test.sh`, which starts each earlier release from 0.1.0 on, writes data, upgrades and reads it back, so you can skip releases; and with `deploy/backup-test.sh`, which restores the previous release's backup.

## 9. Rotating the master key

Replace `VAULT_MASTER_KEY` routinely, or at once if it may have leaked. There's no maintenance window: the API and worker restart once with the new key and keep serving while the data is re-encrypted. Run these from `deploy/`.

1. **Add a new key and seal with it.** In `.env`:

   ```sh
   VAULT_MASTER_KEYS=2:<output of: openssl rand -hex 32>
   VAULT_MASTER_KEY_ID=2
   ```

   Keep `VAULT_MASTER_KEY` (key 1) for now. Back up the new key the same way as the first. Then `docker compose up -d`: new secrets are sealed with key 2, and existing ones still open with key 1.

2. **Re-encrypt what key 1 sealed:**

   ```sh
   docker compose run --rm migrate rotate-keys
   ```

   It re-encrypts the secrets (every version) and two-factor secrets in batches, printing progress, as the database owner. It's safe to stop (Ctrl-C) and run again; it carries on where it stopped. If it stops on a value it can't open, that value's key is missing from `.env`: add it back and run it again.

3. **Wait for queued emails.** The command ends by reporting emails still waiting in the queue under key 1. They're sent within minutes (failed sends retry for longer). Check again with:

   ```sh
   docker compose run --rm migrate rotate-keys -check
   ```

   `-check` changes nothing, and exits non-zero while any secret is still on an old key.

4. **Retire key 1** once `-check` exits 0 **and** its output says no queued emails need an old key: remove `VAULT_MASTER_KEY` from `.env` and run `docker compose up -d`. Keep the old key's backup only as long as you keep database backups taken before the rotation; they still need it.

For a leaked key, also treat the backups made before the rotation as exposed, and follow the steps in `docs/SECURITY.md` §2.2a.

### Keeping the master key in a KMS

Instead of the key itself, `.env` can hold one that only AWS KMS, Google Cloud KMS or HashiCorp Vault can open. Then the right to use the provider's key is what opens the secrets, and you can log it and take it away.

- **Best, a machine or pod identity:** a stolen `.env`, even with a copy of the database, opens nothing.
- **With a credential stored in `.env`** (an AWS access key, a Vault token): whoever steals the file can use it, and opens the secrets if they have the database too, until you revoke it.

The API and worker ask the provider once, when they start, and keep the key in memory. So do `rotate-keys`, `restore` and **every backup**: while the provider is down, or its token has expired, the app runs on but the nightly backup fails. Watch that job.

[SECURITY.md](SECURITY.md) §2.2e says what this protects against and what it doesn't.

> **The provider's key becomes the one thing you can't lose.** If it is deleted, the secrets are gone, and so are the backups. Turn on deletion protection, and test a restore.

1. **Make a key and give Vaultly the use of it**, to encrypt and decrypt with and nothing else:

   | Provider | The key | Its name, for `-key` | What it needs | In `.env` |
   | --- | --- | --- | --- | --- |
   | `awskms` | A symmetric KMS key | Its ARN: `arn:aws:kms:eu-west-1:111122223333:key/...` | `kms:Encrypt`, `kms:Decrypt` | `AWS_KMS_ACCESS_KEY_ID` and `AWS_KMS_SECRET_ACCESS_KEY`; nothing on a machine with a role (on EC2, containers need a metadata hop limit of 2) |
   | `gcpkms` | A symmetric Cloud KMS key | `projects/P/locations/L/keyRings/R/cryptoKeys/K` | `roles/cloudkms.cryptoKeyEncrypterDecrypter` | `GOOGLE_APPLICATION_CREDENTIALS`; nothing on a machine with a service account, whose access scopes include `cloud-platform` or `cloudkms` (a Compute Engine VM's default ones don't) |
   | `vault` | `vault write -f transit/keys/vaultly` | `transit/vaultly` | `update` on `transit/encrypt/vaultly` and `transit/decrypt/vaultly` | `VAULT_ADDR`, and `VAULT_TOKEN` or `VAULT_TOKEN_FILE` |

   A setting that names a file needs that file in the containers. In `docker-compose.override.yml`, readable by user 65532:

   ```yaml
   services:
     api: &kms
       volumes: [./kms:/run/kms:ro]
     worker: *kms
     migrate: *kms
   ```

   Compose takes a variable from your shell before `.env`. If you use Vault's or AWS's own tools there, unset `VAULT_ADDR`, `VAULT_TOKEN` and the `AWS_` ones before `docker compose up`.

   A Vault token must still be valid at the next restart: use a periodic one that something renews, or a file Vault Agent keeps fresh.

2. **Seal a new master key**, under an id you haven't used:

   ```sh
   docker compose run --rm migrate seal-key -id 2 -provider awskms -key arn:aws:kms:...
   ```

   It prints an entry like `2:awskms:arn:aws:kms:...:AQICAH...` and changes nothing.

3. **Rotate to it**, as above: put the entry in `VAULT_MASTER_KEYS`, set `VAULT_MASTER_KEY_ID=2`, `docker compose up -d`, run `rotate-keys`, and retire key 1 when `-check` says so. Keep a copy of the entry with your backups. It is no secret by itself, but they can't be restored without it.

**To go back**, or to another provider, do the same with a new id: `VAULT_MASTER_KEYS=2:awskms:...,3:<openssl rand -hex 32>` and `VAULT_MASTER_KEY_ID=3`. Keep the old provider's key for as long as you keep backups made under it.

The provider can rotate its own key whenever it likes. Keep the old version enabled: it is the one that opens the entry. To stop depending on it, seal a new key and rotate to that.

If the API doesn't start, its log names the key's id and the provider's reason. On Kubernetes, see [Keys in a KMS](#keys-in-a-kms).

## 10. Vault exports

People who can reveal a vault's secrets can export it, as an encrypted ZIP or a `.env` file. The worker builds the file and emails a link; files are deleted after 7 days.

By default the files live in the `exports` volume, which the API and the worker share, and the API serves downloads. To keep them in an S3-compatible bucket (AWS S3, Cloudflare R2, Backblaze B2, MinIO, SeaweedFS…) instead, set in `.env`:

```sh
EXPORT_STORAGE=s3
AWS_S3_BUCKET=vaultly-exports
AWS_REGION=us-east-1
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
# Not AWS: the service's URL (reachable by your users' browsers, over https),
# and path-style addressing for most self-hosted servers.
AWS_S3_ENDPOINT=https://s3.example.com
AWS_S3_FORCE_PATH_STYLE=true
```

Keep the bucket private (downloads use presigned URLs) and give the keys only `s3:PutObject`, `s3:GetObject` and `s3:DeleteObject` on it.

## 11. Two-factor recovery

Someone who has lost their authenticator app or passkeys, and their backup codes, can't sign in. You, the operator, can turn their two-factor off:

1. **Check it's really them, out of band**: call them on a number you already have, ask in a chat you know is theirs, or see them. Anyone with their password who talks you into this gets into their account.
2. Run, from `deploy/`:

   ```sh
   docker compose run --rm migrate reset-2fa -email person@example.com
   ```

   It shows the account and what will be turned off, and asks you to type the address back. It then turns off their authenticator and email codes, deletes their passkeys and backup codes, signs them out everywhere, records the reset in the instance audit log (with the command as the actor) and in each of their workspaces' audit logs, and emails them.
3. They sign in with their password. If they own or administer a workspace, Vaultly sends them straight to set two-factor up again.

The email needs `APP_WEB_URL`, Redis and the master key, which the Compose stack gives the `migrate` service; without them the command still resets and tells you to let the person know yourself.

**Passkeys belong to your domain.** They're tied to the host in `APP_WEB_URL`. If you move Vaultly to another one, none of them work there: people sign in with their password and a backup code or another second factor, then add new passkeys. Tell them before you move. Passkeys need a domain name and HTTPS; on an IP address Vaultly doesn't offer them.

## 12. Instance admins

The first account on the instance is its admin (on an instance upgraded to 0.4.0, its oldest account). An admin opens **Instance admin** in the sidebar to see every account, disable and enable them, reset someone's two-factor, resend a verification email, and make or unmake other admins; the same page shows the settings in effect and whether the worker is running. Being an admin opens no workspace: it shows accounts, never secrets. Admins need two-factor on their own account to use it.

If no admin is left (the last one deleted their account), make one from `deploy/`:

```sh
docker compose run --rm migrate make-admin -email person@example.com
```

It asks you to type the address back, enables the account if it was disabled, and records it in the instance audit log.

### A workspace whose owner is gone

Only its owner can hand over a workspace. If they've left or their account is disabled, make one of its members the owner, from `deploy/`:

```sh
docker compose run --rm migrate transfer-workspace -workspace acme-corp -to person@example.com
```

The address is the one in the workspace's settings; the admin area also lists it under the owner's account. The command shows what will change and asks you to type the address back. The old owner becomes an admin, whom the new one can remove. It's recorded in the workspace's audit log.

### IP allowlists

A workspace's owner can limit where it's used from, in **Settings → Workspace**. Before anyone relies on it, check that the page shows your real address after "You're connecting from". If it shows your proxy's, set `TRUSTED_PROXIES` to the proxy.

The bundled Caddy needs nothing else: it drops the `X-Forwarded-For` a client sends. With any other proxy, set `TRUSTED_PROXIES` to its exact address. The stack's default trusts every private range, and many proxies pass on what the client sent, so someone on your office network or VPN could claim an allowed address. On Kubernetes, trusting the pod network lets any pod that can reach the API do the same: narrow it, or limit who reaches the API with a network policy.

To check, open the settings page's request from a computer on that network with a made-up address. `yourIp` must stay your real one:

```sh
curl -H "Authorization: Bearer $TOKEN" -H "X-Forwarded-For: 203.0.113.250" \
  https://vault.example.com/api/v1/workspaces/$WORKSPACE_ID/ip-allowlist
```

`$TOKEN` is an owner's or admin's access token: copy it from the `Authorization` header of any request in the browser's developer tools. `$WORKSPACE_ID` is in the same requests' `X-Workspace-ID`.

If the owner's own address changed and nobody can get in, remove the workspace's lists from `deploy/`:

```sh
docker compose run --rm migrate clear-ip-allowlist -workspace acme-corp
```

The address is the one in the workspace's settings and in the list of workspaces. The command asks you to type it back, and records the change in the workspace's audit log.

## 13. Webhooks

Owners and admins can send a workspace's events to their own URLs
(Settings → Webhooks). The worker makes the requests, so it needs outbound
https. It refuses private addresses. To allow receivers on your own network,
list the network or address and restart the API and the worker:

```bash
WEBHOOK_ALLOWED_NETWORKS=10.20.0.0/16,192.168.1.20
```

Every workspace's owner and admins can then send requests there and see the
start of the answers, so keep the list as small as you can. `http://` works
only to what's listed.

## 14. The audit log: streaming and retention

**Streaming.** The worker can send every audit entry, every workspace's and
the instance's, to your log collector as it happens. Set one of these in
`.env` and restart the API and the worker:

```bash
# JSON lines over HTTP: Splunk's raw endpoint, Vector, Fluent Bit, Logstash…
AUDIT_STREAM_URL=https://siem.example.com/services/collector/raw
AUDIT_STREAM_HEADER=Authorization: Splunk <token>

# or syslog (RFC 5424) over TLS: rsyslog, syslog-ng…
AUDIT_STREAM_URL=syslog+tls://logs.example.com:6514
```

Each line, or syslog message, is one JSON object:

```json
{"id":"…","timestamp":"2026-12-22T10:00:00.123456Z","action":"secret.viewed","source":"workspace","workspace":{"id":"…","name":"Acme"},"actor":{"id":"…","name":"ada@example.com"},"resource":{"type":"secret","id":"…","label":"Stripe"},"ipAddress":"203.0.113.7","userAgent":"…","metadata":{}}
```

It never holds a secret's value. `source` is `instance` for what admins and
the operator do to accounts; those have no workspace. Entries come in order,
starting with those made after you turn streaming on. If the collector is
down, or answers anything but a 2xx, they wait in the database and the worker
tries again, at least once a minute; look for `audit stream` in its logs. An
entry may arrive twice, with the same `id`. Turning streaming off forgets
what was waiting; the audit log itself keeps everything.

A syslog server must end the connection when the worker does, as rsyslog and
syslog-ng do; until it has, the worker counts the entries as not received.
rsyslog cuts messages longer than 8 KB unless you raise its `maxMessageSize`;
64 KB is ample.

For a collector whose certificate your own CA signed, mount the CA into the
worker in a `docker-compose.override.yml` and set
`AUDIT_STREAM_CA_FILE=/etc/vaultly/collector-ca.pem`:

```yaml
services:
  worker:
    volumes:
      - ./collector-ca.pem:/etc/vaultly/collector-ca.pem:ro
```

**Retention.** Entries are kept forever unless you set a limit:

```bash
AUDIT_RETENTION_DAYS=365
```

The nightly purge then deletes older entries for good, in every workspace.
30 days is the least it accepts. With streaming on, an entry the collector
doesn't have yet is kept until it does. Each purge is recorded in the
instance audit log, which has no retention.

## 15. Monitoring

**Metrics.** The API and the worker answer `GET /metrics` for Prometheus on
port 9464, on the stack's network only: Caddy doesn't route to it, and it isn't
published. Nobody signs in to read them, so keep it that way. They hold no
secret, name or address.

Run Prometheus on the stack's network (`vaultly_default`) and have it scrape
both:

```yaml
scrape_configs:
  - job_name: vaultly-api
    static_configs: [{ targets: ["api:9464"] }]
  - job_name: vaultly-worker
    static_configs: [{ targets: ["worker:9464"] }]
```

Then import `deploy/grafana/vaultly-dashboard.json` into Grafana (Dashboards →
New → Import) and choose that Prometheus. Keep the job names' `vaultly` prefix:
the memory and CPU panels look for it. Worth an alert:

| When | What it means |
| --- | --- |
| `up{job=~"vaultly.*"} == 0` | The API or the worker is down. |
| `vaultly_queue_up == 0` | The worker can't reach Redis. |
| `delta(vaultly_queue_tasks{state="archived"}[1h]) > 0` | A job, such as an email, failed every retry. |
| `max(vaultly_queue_latency_seconds) > 300` | Jobs wait: the worker is stuck or too small. |
| `sum(rate(vaultly_http_requests_total{status=~"5.."}[5m])) > 0.1` | Requests fail. |
| `vaultly_db_pool_connections{state="in_use"} / ignoring(state) vaultly_db_pool_max_connections > 0.9` | Nearly every database connection is in use; raise `DATABASE_MAX_OPEN_CONNS`. |

A request refused before it reached its route, by a rate limit or for want of a
session, is counted under the group it got to, such as `/api/v1/workspaces/*`.

To turn metrics off, set `API_METRICS_ADDR=` and `WORKER_METRICS_ADDR=` in
`.env`.

**Traces.** To send traces of requests, jobs and database queries to an
OpenTelemetry collector (or Tempo, Jaeger…), set its OTLP/HTTP address and
restart the API and the worker:

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318
# keep one trace in ten
OTEL_TRACES_SAMPLER=parentbased_traceidratio
OTEL_TRACES_SAMPLER_ARG=0.1
```

Spans name routes, jobs and queries, never paths or values. The API's log lines
then carry the `trace_id`. Use port 4318: OTLP over gRPC (4317) isn't supported.
Compose passes on the `OTEL_*` variables listed in [ENV_VARS.md](ENV_VARS.md)
§3.10a. For any other, such as `OTEL_EXPORTER_OTLP_CERTIFICATE` for a private CA
(mount the file too), use a `docker-compose.override.yml`.

## 16. Kubernetes

The Helm chart runs the API, the worker and the web app on your cluster, against a Postgres and a Redis you already have. It needs:

- Kubernetes 1.30 or newer, Helm 3.14 or newer, and an ingress controller with a certificate for your domain;
- **PostgreSQL 17**, with a database and a role that owns it. The role needn't be a superuser, but must be able to create roles (`CREATEROLE`): it makes `vaultly_app`, which the API and worker use;
- **Redis 7** with a password and persistence (append-only): it holds the job queue;
- **shared storage for vault exports**: a storage class that offers `ReadWriteMany`, or an S3-compatible bucket. The API and worker run as user and group 65532 and must be able to write to the volume. NFS, EFS and some others ignore the pods' `fsGroup`, so set that where the volume is made: the export's or access point's owner, or one `chown 65532:65532` of its directory. If it's wrong, those pods stop with `export dir: permission denied`.

### Install

1. **Make the keys.** From a checkout of the release:

   ```sh
   cd deploy/helm
   OWNER_DATABASE_URL='postgres://owner:password@db.example.com:5432/vaultly?sslmode=require' \
   REDIS_URL='rediss://:password@redis.example.com:6379/0' \
     ./init-secrets.sh
   ```

   It writes `secrets/app.env` and `secrets/owner.env`. Add your other secret settings to `app.env`, such as `SMTP_PASSWORD`. Then:

   ```sh
   kubectl create namespace vaultly
   kubectl -n vaultly create secret generic vaultly-app --from-env-file=secrets/app.env
   kubectl -n vaultly create secret generic vaultly-owner --from-env-file=secrets/owner.env
   ```

   Move both files to a password manager or a safe, and delete them here. Without the master key, the database can't be read.

2. **Write `values.yaml`:**

   ```yaml
   url: https://vault.example.com
   config:
     EMAIL_FROM_ADDRESS: vaultly@example.com
     SMTP_ADDR: smtp.example.com:587
     SMTP_USERNAME: vaultly
     # The network your ingress controller's pods are on, so that rate limits
     # see each person's own address. As narrow as you can: whoever else is in
     # it can make addresses up.
     TRUSTED_PROXIES: 10.42.0.0/16
   ingress:
     className: nginx
     tlsSecret: vault-example-com-tls
     annotations:
       # Imports can be 8 MiB; ingress-nginx allows 1 MiB.
       nginx.ingress.kubernetes.io/proxy-body-size: 8m
   exports:
     volume:
       storageClass: nfs     # one that offers ReadWriteMany
   ```

   Settings that aren't secret go in `config`, under their names in [ENV_VARS.md](ENV_VARS.md); put long numbers in quotes. The chart refuses a secret there, because Helm stores the values in the cluster.

3. **Install it:**

   ```sh
   helm install vaultly oci://ghcr.io/shravan-7/charts/vaultly --version 0.6.1 -n vaultly -f values.yaml
   ```

   With another ingress controller, allow request bodies of 8 MiB, and have it send `Strict-Transport-Security`, as Caddy does in the Compose stack and ingress-nginx does by itself.

   To check the chart's signature first, use the `cosign verify` command in [section 1](#1-get-vaultly) with `ghcr.io/shravan-7/charts/vaultly:0.6.1`.

   The migrations run first, as a job. Then sign up: the first account is the instance's admin.

### What is shared, and what isn't

| | |
| --- | --- |
| **API and web replicas** | As many as you like (`api.replicas`, `web.replicas`; 2 each by default). They keep nothing of their own, so any replica can answer anything, without sticky sessions. |
| **Postgres and Redis** | Shared by all of them. Rate limits, revoked sessions, the job queue and live updates between replicas go through Redis: every pod must use the same one. |
| **Vault exports** | Shared. The worker writes the file and any API replica serves it: a `ReadWriteMany` volume, or `exports.storage: s3` with `AWS_S3_BUCKET` and `AWS_REGION` in `config` and the credentials in `vaultly-app`. |
| **The worker** | **Exactly one.** It holds the scheduler: two would run every periodic job twice. The chart has no setting for it. Don't scale it by hand, and don't run the Compose stack's worker against the same Redis. To do more at once, raise `WORKER_CONCURRENCY` in `config`. |

Each API replica and the worker open up to 25 database connections each (`DATABASE_MAX_OPEN_CONNS` in `config`). Keep the total under what your Postgres allows.

### Upgrades

Read the release notes and take a backup, as in [Upgrades and rollbacks](#8-upgrades-and-rollbacks). Then:

```sh
helm upgrade vaultly oci://ghcr.io/shravan-7/charts/vaultly --version X.Y.Z -n vaultly -f values.yaml
```

The new version's migrations run first. If they fail, the upgrade stops and the old version keeps running. `helm rollback` goes back to the old images, **not** to the old schema: to undo a migration, restore the backup.

`helm uninstall` also deletes the exports volume the chart made. The database, Redis, both Secrets and your backups stay.

After changing a Secret, restart the pods: `kubectl -n vaultly rollout restart deployment`.

### Keys in a KMS

[Keeping the master key in a KMS](#keeping-the-master-key-in-a-kms) works the same here, and the pods can sign in as themselves, with no stored credentials. The entry goes in the Secret `vaultly-app`, as `VAULT_MASTER_KEYS`, with `VAULT_MASTER_KEY_ID`.

- **EKS and GKE:** give a service account the use of the key (IAM roles for service accounts, or Workload Identity Federation), and set `serviceAccountName` to it. The API, the worker and the backup job run as it.
- **Vault:** enable its Kubernetes auth method, with a role bound to the pods' service account and namespace, `audience=vault`, and a policy for the key. Then:

  ```yaml
  serviceAccountName: vaultly
  config:
    VAULT_ADDR: https://vault.vault.svc:8200
    VAULT_K8S_ROLE: vaultly
    # VAULT_CACERT_BYTES: |        # if a private authority signed its certificate
    #   -----BEGIN CERTIFICATE-----
  ```

- **Stored credentials** (`VAULT_TOKEN`, `AWS_KMS_ACCESS_KEY_ID` and `AWS_KMS_SECRET_ACCESS_KEY`) go in the Secret `vaultly-app`.

`seal-key` and `rotate-keys` run from any machine that reaches the provider, or the database, as for a restore below; there, sign in with credentials of your own (for Google, a service account's: a personal `gcloud` login hasn't been tested).

### Backups

With a volume for them, the chart runs `migrate backup` every night:

```yaml
backup:
  enabled: true
  schedule: "30 2 * * *"
  volume:
    existingClaim: vaultly-backups   # writable by user and group 65532
```

It adds a file each time and deletes none. Copy them elsewhere, and prune them, with whatever backs up that volume. [Section 7](#7-backups) says what a restore needs. To restore into an empty database, run the command from any machine that reaches it, with both Secrets' settings:

```sh
docker run --rm -i --entrypoint /usr/local/bin/migrate \
  --env-file secrets/app.env --env-file secrets/owner.env \
  ghcr.io/shravan-7/vaultly-api:0.6.1 restore - < vaultly-2026-01-31T023000Z.backup
```

In that order: the later file's `DATABASE_URL`, the owner's, is used. This leaves the vault export files out; people can make them again.

The other `migrate` commands in this guide (`rotate-keys`, `reset-2fa`, `make-admin`, `clear-ip-allowlist`, `transfer-workspace`) run the same way; `reset-2fa` also needs `-e APP_WEB_URL=https://vault.example.com`.

### Monitoring

The API and worker pods serve metrics on port 9464 (`metrics.enabled`). With the Prometheus Operator, set `metrics.podMonitor.enabled: true`. Any pod in the cluster can read them; add a NetworkPolicy if that matters to you.

## Operating notes

- **Logs:** `docker compose logs -f api worker`.
- **Health:** the API's `/readyz` and the worker's `/healthz` check Postgres and Redis. They're internal: Caddy routes only `/api/*` to the API, and the rest to the web app.
- **Only Caddy is published.** Postgres, Redis, the API and the web app are reachable only on the stack's network.
- **Another reverse proxy:** to put the stack behind a load balancer that terminates TLS itself, replace the `caddy` service. Route `/api/*` to `api:8080` and everything else to `web:3000` on the same origin, pass `X-Forwarded-For`, and set `TRUSTED_PROXIES` to the proxy's exact address. Live updates (`/api/v1/events`) need responses passed on as they come, over connections that may be quiet for 25 seconds: nginx does so by itself (the API asks it to), but use `proxy_http_version 1.1`, and HTTP/2 towards browsers, which allow only six HTTP/1.1 connections to a site. If the proxy can't, the app polls instead.
- **Your own changes:** Vaultly is AGPL-3.0-only. If you run a changed version, set `SOURCE_URL` to where its source is published; the app links to it.
- **Security reports** about Vaultly itself go to the project's [private advisories](https://github.com/shravan-7/vaultly/security/advisories/new) ([SECURITY.md](../SECURITY.md)).
