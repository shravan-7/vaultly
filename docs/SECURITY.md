# Vaultly — Security Design

**Version:** 1.0
**Last Updated:** 2026-05-16
**Classification:** Internal Engineering

---

## Table of Contents

1. [Threat Model](#1-threat-model)
2. [Encryption Design](#2-encryption-design)
3. [Token Lifecycle](#3-token-lifecycle)
4. [Two-Factor Authentication Flows](#4-two-factor-authentication-flows)
5. [Share Link Security](#5-share-link-security)
6. [Password & Credential Hashing](#6-password--credential-hashing)
7. [Transport Security](#7-transport-security)
8. [Tenant Isolation](#8-tenant-isolation)
9. [Audit & Observability](#9-audit--observability)
10. [Known Limitations](#10-known-limitations)
11. [Security Roadmap](#11-security-roadmap)

---

## 1. Threat Model

### Assets to Protect

| Asset                                               | Sensitivity | Where Stored                                         |
| --------------------------------------------------- | ----------- | ---------------------------------------------------- |
| Secret values (passwords, API keys, SSH keys, notes, custom fields) | Critical    | `secret_versions.fields_enc` — AES-256-GCM encrypted; custom field names too (ADR-069) |
| TOTP secrets                                        | Critical    | `users.totp_secret_enc` — AES-256-GCM encrypted      |
| OAuth tokens                                        | High        | `oauth_accounts.*_token_enc` — AES-256-GCM encrypted |
| Master encryption key                               | Critical    | Environment variable only — never in DB              |
| JWT signing private key                             | Critical    | Environment variable only — never in DB              |
| User passwords                                      | High        | Argon2id hash (OWASP params) — never plaintext       |
| Refresh tokens                                      | High        | bcrypt hash in DB — opaque token in HttpOnly cookie  |
| Share link passwords                                | Medium      | bcrypt hash in DB — plaintext never stored           |

### Threat Actors

| Actor                                 | Description                                                          | Primary Mitigations                                               |
| ------------------------------------- | -------------------------------------------------------------------- | ----------------------------------------------------------------- |
| **Unauthenticated attacker**          | No account; attacks public endpoints                                 | Rate limiting, brute-force lockouts, HTTPS                        |
| **Authenticated non-member**          | Valid account but no access to target vault                          | Tenant isolation, RBAC, workspace scoping on all queries          |
| **Compromised member account**        | Valid credentials; attempts privilege escalation                     | RBAC enforcement in service layer, audit log, 2FA                 |
| **Database read access**              | Attacker reads DB directly (SQL injection, backup leak)              | All sensitive values AES-encrypted; no plaintext secrets in DB    |
| **Environment variable exfiltration** | Attacker reads process env (container escape, misconfigured secrets) | Master key rotation (§2.2a); secrets manager in prod              |
| **Insider threat**                    | Malicious admin with legitimate access                               | Immutable audit log, per-action logging, CSV export trail         |
| **Share link interception**           | Attacker obtains a cross-org share link URL                          | Optional password protection, short TTLs, view limits, revocation |

### Out of Scope

- Physical access attacks
- Supply chain attacks on Go modules or npm packages
- Side-channel attacks on the AES implementation
- Denial of service at network layer (handled by infrastructure, not application)

---

## 2. Encryption Design

### 2.1 Algorithm

**AES-256-GCM** (Advanced Encryption Standard, 256-bit key, Galois/Counter Mode).

GCM is an authenticated encryption mode — it provides both:

- **Confidentiality:** The plaintext cannot be recovered without the key.
- **Integrity:** Any tampering with the ciphertext is detected on decryption (authentication tag verification fails).

This is implemented using Go's standard library (`crypto/aes` + `crypto/cipher`) — no third-party crypto dependency.

### 2.2 Master Key

- 256-bit (32-byte) keys, hex-encoded (64 characters). `VAULT_MASTER_KEY` is key 1; `VAULT_MASTER_KEYS` (`id:hex,...`) holds more, and `VAULT_MASTER_KEY_ID` names the one that seals new values (ADR-058). Every key in the ring opens what it sealed.
- Every sealed value records the key that sealed it: it starts with `k<id>:` (inside the `v2:` blob format for secrets). A value from before key ids has none and is key 1's. Base64 has no `:`, so the two can't be confused.
- Decryption fails closed: a value whose key isn't configured is an error (`ErrUnknownKey`, logged with the key id), never an attempt with another key.
- The application calls `os.Exit(1)` on startup if the settings are absent, malformed, inconsistent (an id twice, one key under two ids, key 1 contradicting `VAULT_MASTER_KEY`) or if `VAULT_MASTER_KEYS` is set without `VAULT_MASTER_KEY_ID` (config validation; the errors never echo a key).
- The master key is **never logged and never stored in the database**. It crosses the network only if a key provider keeps it (§2.2e), when a process starts, over TLS unless `VAULT_ALLOW_INSECURE` says otherwise.
- In local development, generate with: `openssl rand -hex 32`
- In production, load from AWS Secrets Manager or HashiCorp Vault via the container entrypoint — never in a flat `.env` file on a server.

### 2.2a Rotating the Master Key (Slice 6.4, ADR-058)

To replace a key (routinely, or because it may have leaked):

1. Generate a key (`openssl rand -hex 32`), add it to `VAULT_MASTER_KEYS` under a new id, set `VAULT_MASTER_KEY_ID` to that id, and restart the API and worker. New values are sealed with the new key; old ones still open with theirs.
2. Run `migrate rotate-keys` as the database **owner** (`docker compose run --rm migrate rotate-keys`). It re-encrypts every secret version and TOTP secret sealed with another key, in batches of 500, each its own transaction, printing progress. It can be stopped at any time and run again to carry on; it stops at the first value it can't open (a missing key) rather than skip it. A version's plaintext bytes are re-sealed unchanged, bound to the same secret and version (ADR-038).
3. It reports emails still queued in Redis under an old key. Those aren't re-encrypted: keep the old key until the count is zero (they're sent within minutes; retries can take hours).
4. When `migrate rotate-keys -check` reports nothing left on the old key, remove it from the settings and restart.

If the old key leaked, the data it sealed must be treated as exposed up to the rotation: rotating protects what's stored from then on, not copies taken before (database backups made earlier still open with the old key, so destroy them or keep them as secret as the key).

Versions stay immutable for the app (ADR-039): the `secret_versions` trigger lets `fields_enc` alone change only inside a transaction that sets `vaultly.reencrypt = 'on'` **and** whose login role and current role both have the table owner's privileges (migration 000033). `vaultly_app` can't open that door, so it can't re-encrypt or swap a blob; every other column stays frozen even for the owner.

### 2.2b Vault Exports (Slice 6.6, ADR-060)

- Asking for an export needs the reveal permission, access to the vault and recent re-verification; it's audited (`vault.exported`). The worker builds it from a task that holds only the export's id.
- The default format is a WinZip AES (AE-2) ZIP, AES-256 with a random ~170-bit password per export. The "ready" email links to the app (sign-in required, and the requester must still be able to reveal the vault); the password arrives in a separate email. Neither contains the file's URL.
- Download links last an hour: presigned URLs for S3-compatible storage, or for local storage an HMAC-SHA256 signature under a key derived (HKDF) from the active master key. Files and their rows are deleted after 7 days.
- Known limits: the `.env` format is plain text, at rest in the volume or bucket until it's deleted and wherever it's downloaded; an unzipped archive is plain text too. A link works for whoever holds it during its hour.

### 2.2c Vault Imports (Slice 9.1, ADR-070)

- An import needs `edit_secrets` and access to the vault, like creating one secret, and is audited once (`vault.imported`, with the format and counts). Each row is checked by the same code as a secret created by hand and encrypted the same way.
- The file is read in the browser and sent as the request body. The API parses it in memory and never writes it anywhere: not to disk, the database, a queue or the logs (errors carry reasons and row numbers, never values). Confirming sends it again.
- The preview returns labels, types and field names, never values. Labels and custom field names are the file's own, so they're as sensitive as the export they came from.
- Bodies are capped (8 MiB; the file 4 MiB and 1000 secrets), and an encrypted Bitwarden export is refused rather than guessed at.
- Known limit: the export file a person imports from is plain text on their machine; Vaultly can't delete it.

### 2.2d Backups (Slice 11.2, ADR-079)

- `migrate backup` encrypts the whole backup with age (scrypt and ChaCha20-Poly1305, or post-quantum hybrid public keys), as it's written. Email addresses, names and the audit log, which the database holds in the clear, are never on disk unencrypted. Secrets in it are sealed twice, export files included: reading one takes the backup's key and a master key.
- The master keys and the JWT key are never in it, only the ids of the master keys it needs. The passphrase can't be one of them.
- `migrate restore` fills only an empty database, and commits only if the file is whole and the configured master keys open every sealed value.
- With `BACKUP_RECIPIENT`, a compromised host can't open the backups it made. It can still make a false one: anyone with the public key can.

### 2.2e Key Providers (Slice 12.1, ADR-081)

- A master key can be a random data key that AWS KMS, Google Cloud KMS or HashiCorp Vault's Transit engine seals. The settings then hold only the sealed form; the API, the worker and `migrate` have the provider open it when they start, and hold it in memory.
- It protects against a copy of the settings, alone or with the database: neither opens anything without the right to use the provider's key, which its owner can log and take away. A credential stored in the settings is that right: stolen with them, it opens the key until it's revoked. A machine or pod identity isn't in the settings, so prefer it.
- It doesn't protect against someone who controls the running server: the key is in its memory, as with a key from the environment. Taking the right away stops the next start, not a running process: to act on a leak, stop it, and rotate (§2.2a).
- The key's id is authenticated with the data key, and each request names the provider's key, so an entry can't be swapped for another. If the provider refuses or doesn't answer, the process exits.
- Requests follow no redirects, and errors carry the provider's reason, never its answer. Vault without TLS is refused unless `VAULT_ALLOW_INSECURE=true`.

### 2.3 Encryption Operation (per secret version save)

```
plaintext  = JSON-serialise(secret_fields)     // e.g. {"password":"s3cr3t","url":"..."}
nonce      = crypto/rand.Read(12 bytes)        // unique per encryption call
key        = the ring's key named by the "k<id>:" prefix (none: key 1); not configured → error, never another key      // 32 bytes
block, _   = aes.NewCipher(key)
gcm, _     = cipher.NewGCM(block)
aad        = "vaultly/secret/v2:" + secret_id + ":" + version_id   // binds the blob to its version
ciphertext = gcm.Seal(nil, nonce, plaintext, aad)
stored     = "v2:" + base64.StdEncoding(nonce + ciphertext)
```

The 12-byte nonce is prepended to the ciphertext before base64 encoding so both are stored together in a single `TEXT` column (`fields_enc`). GCM appends a 16-byte authentication tag to the ciphertext automatically.

The associated data (`aad`) is the secret's id and the version's id. It is not stored in the blob, but GCM authenticates it: a ciphertext copied into another secret's row, or into another version of the same secret, fails to open there rather than revealing the wrong values (ADR-032, ADR-038). A blob without the `v2:` prefix is refused. The database also keeps history honest (ADR-039): versions are immutable apart from their label, and a secret's current version must be its newest, so a rollback by repointing or renumbering fails instead of serving old values. Implementation: `internal/crypto.Cipher` and `internal/crypto.KeyRing` (the key id prefix), `internal/service/secret.go`.

### 2.4 Decryption Operation

```
body       = strip "v2:" from fields_enc                          // no "v2:" prefix → refused
id, body   = split "k<id>:" off body                              // no prefix → key 1 (ADR-058)
key        = the ring's key for id                                // not configured → ErrUnknownKey, never another key
raw        = base64.Decode(body)
nonce      = raw[0:12]
ciphertext = raw[12:]
block, _   = aes.NewCipher(key)
gcm, _     = cipher.NewGCM(block)
aad        = "vaultly/secret/v2:" + secret_id + ":" + version_id   // no "v2:" prefix → refused
plaintext, err = gcm.Open(nil, nonce, ciphertext, aad)
// if err != nil → tampered ciphertext, wrong key, or a blob from another secret or version → return error, do not proceed
fields     = JSON-deserialise(plaintext)
```

If the key isn't configured or `gcm.Open` returns an error, the service layer returns a `500 Internal Server Error` and logs the failure with the `secret_id`, and the missing key's id when that's the cause (never the plaintext or a key). This should never occur in normal operation: it indicates data corruption, a key mismatch, or a key retired before `migrate rotate-keys` finished.

Decryption happens only for an explicit reveal (`GET …/secrets/:id?reveal=true`). Like every API response, it carries `Cache-Control: no-store` (§7); every other secret response has `"fields": null`. The web app keeps revealed values in component state only (never the query cache) and re-seals them after a minute.

One route decrypts without a reveal: `GET …/secrets/:id/outline` (ADR-103). It says which fields are filled in, and gives the values of those that open nothing by themselves: usernames, services, hosts, ports, database names, public keys and web addresses. A value that doesn't look like what its field is for stays hidden: a connection address in the host field, or a web address with a user, a query, or any path but a sign-in page's. It needs the same permission as a reveal, refuses tokens, and isn't audited, because nothing in it has to change when someone leaves. Passwords, keys, notes and custom fields come without their value. A username, a service or an environment can be any line of text, so **don't keep a secret in those fields**: people who may open the secret see it there without a record.

### 2.5 What Is and Is Not Encrypted

| Field                                              | Encrypted | Reason                                                          |
| -------------------------------------------------- | --------- | --------------------------------------------------------------- |
| Secret value fields (password, key, content, etc.) | ✅ Yes    | Sensitive by definition                                         |
| TOTP secret                                        | ✅ Yes    | Would allow account takeover if exposed                         |
| OAuth access/refresh tokens                        | ✅ Yes    | Grant access to third-party services                            |
| Secret label                                       | ❌ No     | Used in UI display and audit log; not sensitive                 |
| Secret tags, description                           | ❌ No     | Used for search and display                                     |
| Secret environment_tag, expires_at                 | ❌ No     | Used for filtering and cron jobs                                |
| User email, full name                              | ❌ No     | Not sensitive in the same category; protected by access control |

### 2.6 Nonce Uniqueness

A unique nonce per encryption call is critical for GCM security. Nonce reuse with the same key completely breaks GCM confidentiality. Vaultly generates nonces via `crypto/rand` (a CSPRNG) — the probability of a collision for 12-byte nonces is negligible across the expected lifetime of the system (birthday bound: ~2^48 operations before collision risk reaches 50%).

### 2.7 Encrypted Fields in `users` and `oauth_accounts`

The same key ring is reused:

- `users.totp_secret_enc` and `users.totp_pending_secret_enc` — the TOTP secret, bound to the user's id. Rotated by `migrate rotate-keys`.
- Queued emails: each envelope in Redis is sealed (ADR-040). Not rotated; they're short-lived, and the worker opens them while their key is configured.

OAuth sign-in stores no provider tokens (ADR-053, ADR-054, ADR-072).

---

## 3. Token Lifecycle

### 3.1 Access Token (JWT)

| Property  | Value                                                                                        |
| --------- | -------------------------------------------------------------------------------------------- |
| Algorithm | RS256 (RSA + SHA-256) — asymmetric                                                           |
| Key size  | 2048-bit minimum, **enforced at startup** — `jwt.NewManager` rejects weaker keys (`ErrWeakRSAKey`) per NIST SP 800-57 |
| TTL       | 15 minutes (configurable via `JWT_ACCESS_TOKEN_TTL_MINUTES`)                                 |
| Claims    | `sub` (user_id), `iss`, `iat`, `exp`, `jti` (UUID, unique per token), `rti` (refresh-token id), `workspace_id` (optional, set on workspace-scoped ops) |
| Revocation | Checked on every authenticated request: `jti` denylist (logout) + per-user `iat` cutoff (password change). Tokens without `jti`/`iat` are refused. See §3.5 and ADR-024 |
| Storage   | In memory only (Zustand store in browser) — never in localStorage or sessionStorage          |
| Signing   | API server holds private key; worker and future services verify with public key only         |

**Why RS256 over HS256:** RS256 allows the public key to be distributed to any service that needs to verify tokens without sharing the secret used to sign them. More importantly, the worker service only needs to verify tokens — it never issues them — so it only needs the public key.

### 3.2 Refresh Token

| Property         | Value                                                                            |
| ---------------- | -------------------------------------------------------------------------------- |
| Format           | Cryptographically random opaque token (32 bytes from `crypto/rand`, hex-encoded) |
| TTL              | 7 days (configurable via `JWT_REFRESH_TOKEN_TTL_DAYS`)                           |
| Storage (server) | bcrypt hash stored in `refresh_tokens` table                                     |
| Storage (client) | `HttpOnly; Secure; SameSite=Strict` cookie, set and cleared by the API           |
| Rotation         | Rotated on every use — old token immediately revoked on redemption               |
| Client IP        | Requesting IP recorded on the row for audit (`ip_address`); malformed/empty values stored as NULL, never failing the request |

**Rotation flow:**

1. Client submits refresh token via `POST /api/v1/auth/refresh` (cookie attached automatically).
2. API looks up `token_hash` in `refresh_tokens`. Validates: not revoked, not expired.
3. API sets `revoked_at = now()` on the old row **within the same transaction** as issuing the new token.
4. New access token + new refresh token returned. New refresh token cookie set.
5. If the same (already-revoked) refresh token is submitted again → immediate session termination (all refresh tokens for that user revoked) — indicates potential token theft.

**Client IP & trusted proxies:** the recorded IP comes from the `realip` middleware (`internal/api/middleware/realip.go`), which honors `X-Forwarded-For` **only** from the addresses in `TRUSTED_PROXIES` (loopback-only by default). A request that is not from a trusted proxy has its `X-Forwarded-For` ignored, so a client cannot spoof its address to populate the audit field. Set `TRUSTED_PROXIES` to your reverse proxy's address when deployed behind one (see ADR-020).

### 3.4 Invite Token

| Property   | Value                                                                                   |
| ---------- | --------------------------------------------------------------------------------------- |
| Format     | `crypto/rand` 32 bytes, hex-encoded                                                     |
| TTL        | 48 hours (`EMAIL_INVITE_TTL_HOURS`)                                                     |
| Single-use | Yes: a conditional UPDATE sets `accepted_at`, so of two racing accepts one wins; resending replaces the token, cancelling revokes it |
| Tied to    | Specific email address: it must equal the signed-in user's (case-insensitive), and that address must be verified |
| Storage    | SHA-256 hash in `workspace_invites.token_hash` (a high-entropy token gains nothing from bcrypt; ADR-043) |
| Transport  | In the email link's URL fragment (`/invite#token=…`), then only in request bodies (`POST /invites/inspect`, `/invites/accept`) |
| By id      | A notification names the invite by its id instead (ADR-073). The id isn't a secret: it works only for an account whose verified address is the invited one, and is a 404 for anyone else |
| Disclosure | Inspect (signed in, with the token) shows the invited address masked (`n***@example.com`) and whether it's the caller's; a dead or unknown link is one 404 |
| Pacing     | 20 invite emails per workspace and 30 per inviter per hour; refused invites don't count |

### 3.5 Token Revocation

| Scenario                      | Action                                                                      |
| ----------------------------- | --------------------------------------------------------------------------- |
| User logs out                 | Current refresh token revoked (`revoked_at = now()`); presented access token denylisted by `jti` |
| User signs out everywhere     | `POST /auth/logout-all`: all sessions ended (refresh tokens + access-token cutoff) |
| User signs one session out    | `DELETE /users/me/sessions/{id}` (Slice 7.3, ADR-063): that family's refresh tokens revoked and marked `signed_out_at`; its access tokens stop at once (below). "Sign out everywhere else" does the same for every family but the caller's. The signed-out browser's next refresh is refused as invalid, not treated as a replay, so it ends nothing else |
| User changes password         | All sessions ended (refresh tokens + access-token cutoff), inside the reset transaction. Their tokens are marked `signed_out_at` too, so a browser that still has one is refused without ending the sessions made since |
| Admin removes member          | Nothing of the account's: the workspace doesn't own it. Every request checks the membership, so the next one is refused, their share links and vault access end in the same transaction, and their live stream ends (Slice 10.5, ADR-077) |
| Refresh token replay detected | All sessions ended, including issued access tokens (suspicious — may indicate theft). Exception: reuse within 10 s of the token's *rotation* is a concurrent refresh (another tab, or a response the browser never got). It gets the same successor back (kept in Redis, sealed under a key derived from the old token), or `409 refresh_superseded` if that's gone, without ending anything (ADR-037) |
| 2FA disabled                  | All sessions ended, as when any second factor is added or removed. The browser that did it gets a new one |

**"All sessions ended"** always means `SessionRevoker.RevokeAllForUser`
(ADR-025): every refresh token revoked **and** the access-token cutoff set, in
one transaction. Every flow goes through it, so none can revoke refresh tokens
while leaving issued access tokens live for up to their TTL.

**Atomicity:** the password-reset cascade — updating the password, invalidating
the consumed reset token and its siblings, and revoking all refresh tokens — runs
inside one database transaction. A crash or write failure anywhere in the cascade
rolls back the whole change, so a changed password is never left with a
still-valid reset token or lingering sessions (see ADR-019). The access-token
cutoff is part of that same transaction.

**Access tokens (ADR-024).** Access tokens are JWTs, so revocation needs
server-side state. The auth middleware runs one indexed Postgres query per
authenticated request:

- **Denylist:** `revoked_access_tokens` holds the `jti` of each individually
  revoked token until its `exp`. Logout revokes only its own token, so other
  devices stay signed in. Expired rows are removed by the worker's scheduled
  token purge (ADR-029).
- **Signed-out session (Slice 7.3):** a token whose `rti` (the refresh
  token it was minted with) belongs to a session its owner signed out is
  rejected: signing out marks every row of the family `signed_out_at`.
- **Per-user cutoff:** `users.access_tokens_revoked_at` rejects every token with
  `iat <=` the cutoff. JWT `iat` is whole seconds, so a token issued in the same
  second as the cutoff is treated as revoked (fail closed). The cutoff only ever
  moves forward.
- **Fail closed:** if the revocation lookup errors, the request gets `500`, not
  `401`. The token is never accepted unchecked, and the client is not pushed
  into a logout by a transient outage.
- **Ending all sessions:** replay detection, password change, and
  `POST /auth/logout-all`, and a change of second factor set the cutoff through
  `SessionRevoker` (ADR-025).

### 3.5a Active Sessions and New Browsers (Slice 7.3, ADR-063)

Settings → Security lists the account's live sessions (refresh-token
families): browser and OS from the user agent, the IP address, when the
session began (`session_started_at`, carried through rotation) and when it
was last used (its latest refresh). Any other session can be signed out.

A sign-in marks the browser with `vaultly_device`, a random 256-bit cookie
(HttpOnly, SameSite=Strict, Secure outside development, 400 days) stored
only as its SHA-256 in `user_devices`. The first sign-in from a browser
the account hasn't used emails the owner (browser, IP, time), except for
the account's very first browser, and unless they turned it off. The
cookie proves nothing and unlocks nothing: deleting it only means the next
sign-in from that browser is reported as new.

### 3.5a.1 Idle Sessions and Copied Values (ADR-086)

- `IDLE_SIGN_OUT_MINUTES` ends a web session nobody is using: the app signs out, on the server too. It's off by default. Any tab counts, and time passes while the computer sleeps. This is the web app's own limit: it protects a browser left open, not a stolen cookie.
- On a secret's page a field can be copied without being shown, or shown alone. Only that field leaves the server, and the audit log names it.
- A copied value is cleared from the clipboard after a minute, if the page still has the focus or can see that the value is still there. Otherwise, and in Firefox and Safari, which want a click for it, it offers to. A clipboard manager may have kept its own copy.

### 3.5b Service Account Tokens (Slice 8.1, ADR-065)

Scripts and CI use a service account's token, never a person's session.

- **Format and storage.** `vlt_` and 32 random bytes (base64url). Shown once when created; only its SHA-256 is stored, with its first 12 characters to tell tokens apart. Minting one needs recent re-verification (§3.5, ADR-051).
- **Lifetime.** Optional expiry, at most a year. Revoked one at a time, or all with the account. Every request looks the token up and checks the account's membership, so revocation, expiry and deletion take effect on the next request: nothing is cached.
- **Scope.** A token belongs to one workspace and acts as its service account: `member` (reveal and write) or `reader` (reveal only), in the vaults it is granted (ADR-044). It is accepted only on the routes that list, read and write secrets; the account, session, member, grant, share, export, trash, audit and service-account routes refuse it, and the services allow a token only `view`, `reveal_secrets` and `edit_secrets` whatever its role. It can never sign in to the web app.
- **Accountability.** Every entry a token causes names the service account and carries the token's id. Tokens have their own rate limit (`RATE_LIMIT_TOKEN_RPM`, per token). Refused tokens (bad, revoked or expired) spend the client IP's `RATE_LIMIT_TOKEN_FAIL_RPM` budget, and an IP over it is refused for every token before any lookup until the minute ends; a malformed bearer is refused without one.
- **No mail.** A service account's address is under `.invalid`; the outbox drops anything addressed there.

### 3.5b.1 Webhooks (Slice 10.2, ADR-074)

A webhook makes the worker send requests to a URL a workspace's owner or
admin chose, so it's treated as both an export and a way into the network.

- **What's sent.** What the audit log says: names, email and IP addresses, secrets' labels. Never a secret's value.
- **Signature.** `webhook-signature` is an HMAC-SHA256 over the id, the timestamp and the body, with a 256-bit secret per webhook, as in the Standard Webhooks specification. Receivers should refuse an old timestamp.
- **Chat formats** (Slice 10.3, ADR-075). Not signed: the service's URL is the credential. What people typed is escaped for each service, so a label or a message can't add a link or a mention to a channel.
- **Storage.** The URL and the secret are sealed with the master key. The API returns the secret once and the URL never, only its host; neither is in the audit log, the worker's log or an email.
- **SSRF.** The worker checks the IP it's connecting to, after the name resolved, and refuses everything but public addresses over https: loopback, private, link-local (cloud metadata), carrier-grade NAT, reserved ranges, and IPv6 outside `2000::/3` (with the forms that embed an IPv4 address). It gives a refused address and an unknown name the same answer. It follows no redirects and uses no proxy. `WEBHOOK_ALLOWED_NETWORKS` is the operator's exception, for every workspace.
- **Who.** Owners and admins, signed in as people. Creating or changing one, or replacing its secret, needs recent re-verification. It stays when the person who made it leaves the workspace: check Settings → Webhooks when an admin does.

### 3.5c The CLI's Browser Sign-in (Slice 8.2, ADR-066)

`vaultly login` signs a terminal in through the browser, as in RFC 8628.
The terminal never sees a password or a second factor.

- **Codes.** The CLI gets a device code (32 random bytes, its secret, kept in Redis only as a SHA-256) and a user code (`XXXX-XXXX`, 20 consonants: about 2.6 × 10¹⁰ codes). Both expire in 10 minutes. Looking a code up needs a signed-in person, under the per-user rate limit; polling faster than every 5 seconds is refused with `slow_down`.
- **Approval.** Only a signed-in person approves, on the web app's `/device` page, and approving needs recent re-verification (ADR-051). An approved request yields at most one session: it is leased to the poll that collects it, ended once the session is issued, and handed back only if issuing failed.
- **Phishing.** An attacker could start a sign-in and talk someone into approving it. So the code is always typed, never carried in a link (the page ignores `?code=`, and there is no `verification_uri_complete`). The page labels the client name as what the terminal claims, and warns when the request came from another IP address than the approving browser. The sign-in also raises the new-sign-in email (§3.5a).
- **The session.** An ordinary refresh-token session for the approver (§3.5a), listed as "Vaultly CLI on <OS>" and revocable there, ended by a password change or "sign out everywhere". The CLI refreshes by sending the token in the request body (`POST /auth/refresh`), which works exactly as the cookie does, rotation and reuse detection included.
- **Keeping the rotated token.** Losing a rotated refresh token would, on the next run, replay its revoked predecessor and end every session the person has (ADR-037). The CLI retries a refresh whose answer was lost (inside the server's grace), fsyncs the session file, keeps the newer of the keychain's and the file's copies, and deletes a copy it couldn't update rather than leave it stale.
- **At rest.** The CLI stores the session in the OS keychain. Without one, it uses a 0600 file in a 0700 directory under the user's config directory. `vaultly run` passes secrets to the child's environment, never to disk, and keeps `VAULTLY_TOKEN` out of it.
- **Vault editors vs. the people who run.** `vaultly env` and `run` refuse variables that make programs load or run other code (`PATH`, `LD_*`, `DYLD_*`, `NODE_OPTIONS`, `BASH_ENV`, `GIT_*`, …) unless given `--allow-unsafe-env`, so editing a vault isn't a way to run code on its readers' machines. Text from the server is printed with control characters replaced, so it can't send terminal escape sequences.
- **Releases.** The binaries are built in CI from the tag. A `checksums.txt` lists them, signed with cosign, keyless, under the release workflow's identity.

### 3.6 Account Enumeration

Unauthenticated endpoints that take an email address must not reveal whether an
account exists for it.

| Endpoint                                   | Unknown email                                              |
| ------------------------------------------ | ---------------------------------------------------------- |
| `POST /api/v1/auth/login`                  | `401 invalid_auth`, same response as a wrong password       |
| `POST /api/v1/auth/password-reset/request` | `200`, same body as a known email; no email sent           |
| `POST /api/v1/auth/email-verification/request` | `200`, same body as a known email; no email sent       |

The service methods behind the two request endpoints return `nil` for an
unknown email rather than `ErrUserNotFound`, so the handler has no branch that
could diverge. The same holds for everything after the account lookup: an
already-verified account, the per-account email cooldown, and a failure to
queue the email all return `nil` (ADR-040). Only a failed lookup, which fails
for every address alike, is an error. Email verification used to answer an unknown email with
`404 "No account found with this email."`. That leak was closed in #44, trading
the "no account" hint for consistency with password reset. Both behaviors are
pinned by handler tests and by end-to-end integration tests
(`tests/integration/security_test.go`) that assert byte-identical bodies.

Registration (`POST /api/v1/auth/register`) still returns `409 conflict` for an
existing email. That is inherent to self-service signup, so it is mitigated by
rate limiting rather than masking (§3.7).

**Signup control (ADR-056).** The operator decides who may create an account
(`SIGNUP_MODE`: open, invite or closed; `SIGNUP_ALLOWED_DOMAINS`), and password
registration and Google/GitHub sign-up go through the same check. The first
account on an empty instance is always admitted so a closed instance can be
set up; the check runs under a Postgres advisory lock in the account's own
transaction, so concurrent "first" registrations admit exactly one. Until that
account exists, anyone who can reach the instance could claim it: create it
before exposing the instance. In invite mode, a refusal tells the caller that
the address has no pending invitation, so registration can probe which
addresses are invited (bounded by the per-IP limit), and someone who does could
register an invited address first. They can't accept the invitation without
verifying that mailbox, and the real invitee recovers the account by password
reset. Anyone who can invite to a workspace effectively admits new accounts in
invite mode. `GET /instance` (per-IP limited) says whether domains are
restricted but never which.

**Known residual:** response *timing* still differs slightly. A known email
inserts a token row and queues an email; an unknown email does neither. Both
are fast local writes (the email itself is sent by the worker, ADR-040), so
the gap is small, but it isn't zero.

### 3.6.1 Email Delivery

Account emails (verification, password reset; invites from Slice 2.5) are
queued by the API and sent by the worker (ADR-040).

- **Sealed in the queue.** The task payload (template, recipient, link) is
  AES-256-GCM sealed with the master key (AAD `vaultly/email/v1`), so Redis
  never holds a token or an address in plaintext, including in archived
  tasks.
- **Token in the fragment.** Links are `APP_WEB_URL/<page>#token=…`; the
  fragment never reaches a server, so tokens stay out of access logs. The page
  drops it from the address bar and history before spending it.
- **Never logged.** No log line carries a token, in any environment; the
  worker logs a masked recipient (`a***@example.com`).
- **No user-written text.** Account emails go to addresses not yet proven
  to belong to whoever registered, so they never include the display name or
  any other text a user typed. Otherwise anyone could put their words in a
  genuine Vaultly email to someone else.
- **The owner hears about password changes.** A successful reset emails a
  "your password was changed" notice to the account's address. It carries no
  token and links only to the forgot-password page, so if the change wasn't
  theirs the owner learns about it and has a way back.
- **One live link per kind.** A new verification or reset link revokes the
  account's earlier unused ones. Trade-off: anyone who knows an address can
  ask for a new link once a minute and so retire the link the owner is about
  to click. The owner then uses the newer email. The cooldown bounds this,
  and it gives no access, only a nuisance; fewer live links in an inbox is
  worth more.
- **Paced.** At most one email of each kind per account per minute, so our
  sender can't be used to flood an inbox. The cooldown key holds the user ID,
  not the address.
- **Encrypted in transit.** The worker sends through Resend over HTTPS, or
  through any SMTP server (ADR-056) with STARTTLS or implicit TLS and a
  verified certificate. With STARTTLS required, a server that doesn't offer it
  is an error, never a plaintext fallback, and SMTP credentials are only sent
  over TLS. Plaintext SMTP (`SMTP_TLS=none`) is for local Mailpit; outside
  development it needs an explicit `SMTP_ALLOW_INSECURE=true`.

### 3.7 Rate Limiting (auth endpoints)

The unauthenticated auth endpoints share one budget per client IP:
`RATE_LIMIT_AUTH_RPM` requests per minute (default 10, PRD §17). They are
register, login, password-reset request and confirm, email-verification
request, and verify-email. A shared budget means an attacker can't spread
guesses across endpoints. Counters live in Redis, so every API instance
enforces the same limit (ADR-026).

- **Over budget:** `429 rate_limit_exceeded` with `Retry-After`; the handler
  never runs. Every response carries `X-RateLimit-Limit`, `-Remaining`, and
  `-Reset`.
- **Client IP:** resolved by the RealIP middleware, so `X-Forwarded-For` counts
  only from `TRUSTED_PROXIES` (ADR-020). A client can't reset its budget by
  forging the header. IPv4 is keyed per address; **IPv6 is keyed by /64**,
  because one client typically controls a whole /64 and could otherwise rotate
  through its addresses.
- **Not limited:** `/auth/refresh` and `/auth/logout`. They need a 256-bit
  refresh token or a valid access token, so there is nothing to guess, and the
  web client refreshes on every page load.
- **Redis outage:** each instance falls back to an in-process counter, so the
  limit becomes per instance instead of disappearing, and sign-in keeps
  working. Every fallback request logs a warning, and `/readyz` reports Redis,
  so the outage is visible. Only if the fallback also fails is a request
  allowed unchecked.
- **Per-account lockout (ADR-027):** after `LOGIN_MAX_FAILED_ATTEMPTS`
  (default 5) failed sign-ins for one email, that email is locked for
  `LOGIN_LOCKOUT_MINUTES` (default 15) from the last failure, with
  `401 account_locked`. This stops distributed guessing against one account
  from many IPs, which the per-IP limit can't.
  - Each attempt **reserves its slot atomically** (a Redis Lua script) before
    the password is checked. Parallel guesses can't race past the limit, and
    attempts while locked reveal nothing and don't extend the lock.
  - Unknown emails are counted and locked identically, so it isn't an
    enumeration oracle.
  - The counter key is a SHA-256 of the normalized email, so case or
    whitespace can't reset it and no email is stored in Redis.
  - A successful sign-in clears it. If Redis is down the check fails open; the
    per-IP limit, with its in-process fallback, still applies.
  - **Accepted tradeoff:** anyone can lock a victim out for 15 minutes by
    failing on purpose. Password reset still works during a lock, and the
    lock always expires on its own.
- **Authenticated endpoints (ADR-028):** a per-user budget (PRD §17), keyed
  by user ID so it follows the user across IPs. It runs after
  authentication, so unauthenticated requests never spend anyone's budget.
  The limit is the same for everyone (`RATE_LIMIT_USER_RPM`, 300/min by
  default); there are no plans (ADR-056).

---

## 4. Two-Factor Authentication Flows

### 4.1 TOTP Setup Flow

```
1. User requests TOTP setup → POST /api/v1/auth/2fa/totp/setup
2. Server generates a random 20-byte TOTP secret via crypto/rand
3. Server encrypts it with AES-256-GCM and stores in users.totp_secret_enc
   (NOT yet enabled — stored pending verification)
4. Server returns:
   - otpauth:// URI (for QR code rendering in the frontend)
   - 8 backup codes (random, single-use, bcrypt-hashed and stored)
5. User scans QR code in authenticator app
6. User submits a TOTP code → POST /api/v1/auth/2fa/totp/verify
7. Server decrypts totp_secret_enc, validates the submitted code with pquerna/otp
8. If valid: sets users.totp_enabled = TRUE
9. If invalid: returns 400; totp_secret_enc and backup codes are cleared
```

### 4.2 TOTP Login Verification

```
1. User submits email + password → POST /api/v1/auth/login
2. If password valid AND users.totp_enabled = TRUE:
   - Return HTTP 200 with { "requires_2fa": true, "method": "totp", "session_token": "<short-lived token>" }
   - session_token is a short-lived (5 min) Redis key linking to user_id — not a full JWT
3. User submits TOTP code + session_token → POST /api/v1/auth/2fa/totp/verify
4. Server validates: session_token valid, TOTP code correct (and not in replay cache)
5. If valid: issue full JWT access + refresh tokens; delete session_token from Redis
6. TOTP replay prevention: each valid code stored in Redis for 30 seconds (one TOTP period)
```

### 4.3 Email OTP Flow

```
1. User requests Email OTP → POST /api/v1/auth/2fa/email/send
   (used as TOTP fallback, or as primary 2FA if totp_enabled = FALSE, email_otp_enabled = TRUE)
2. Server generates 6-digit code via crypto/rand (not math/rand)
3. Code stored as bcrypt hash in Redis with TTL = EMAIL_OTP_TTL_MINUTES
4. Code dispatched as an asynq email job (critical queue)
5. User submits code → POST /api/v1/auth/2fa/email/verify
6. Server checks: attempt count < EMAIL_OTP_MAX_ATTEMPTS, hash matches, not expired
7. If valid: issue full JWT tokens; clear Redis key
8. If invalid: increment attempt counter; if max reached, set users.email_otp_locked_until = now() + 15 min
```

### 4.4 Backup Codes

- 8 codes generated on TOTP setup, shown to the user **once only** — never shown again.
- Each code is a random 10-character alphanumeric string.
- Stored as individual bcrypt hashes in a `totp_backup_codes` table (not in `users`).
- On use: the matching row is deleted (single-use enforced at DB level).
- Someone who has lost their authenticator and every backup code can't get back in on their own. The operator resets their two-factor with `migrate reset-2fa -email ...` (Slice 7.4, ADR-064): the authenticator, email codes, passkeys and backup codes are turned off, every session ends, the reset is recorded in the instance audit log and as a system event in each of the person's workspaces, and they're emailed. Owners and admins are sent straight to set two-factor up again (ADR-052). Nobody in a workspace can do this: two-factor belongs to the account. **Confirm the request comes from the account's owner out of band first** (a call, a known chat, in person): whoever has the password and talks the operator into a reset gets in. The procedure is in docs/SELF_HOSTING.md §11.

### 4.4a Passkeys (Slice 12.2, ADR-082)

- A passkey signs only for `APP_WEB_URL`'s origin, so it can't be phished. Alone, it's a whole sign-in and must pass the device's PIN or biometric; after a password it's the second step. It counts for the owner and admin rule (ADR-052).
- Each challenge is random, lives in Redis for 5 minutes, is bound to its purpose and account, and is gone after one answer. A use counter that goes back is refused.
- Adding or removing one needs a recent re-verification, ends every session and emails the owner. A password change or reset stops every passkey from signing in alone, or confirming it's you, until it's used once as the second step after the new password. A sign-in still waiting for its second step ends. So one that an intruder added with the old password doesn't let them back in. It stays on the list and still counts as a second factor: after a break-in, remove any you don't know in Settings → Security. A two-factor reset removes them all.
- Only public keys are stored.
- The password lockout doesn't stop a passkey sign-in, which can't be guessed. The exception is a passkey waiting for a new password: until then, someone who keeps locking the account can keep its owner out. Required single sign-on does.

---


### 4.5 Instance Admins (Slice 9.3, ADR-071)

- An instance admin manages accounts: lists them, disables and enables them, resets two-factor, resends verification, and promotes or demotes admins. The first account is one; `migrate make-admin` makes another as the owner.
- **Being one grants nothing in a workspace.** The flag isn't read by any workspace or vault permission check; an admin sees accounts and workspace names, never a vault or a secret, unless they're a member like anyone else (integration-tested).
- The admin area is people-only and needs two-factor on the admin's account; changing an account needs a recent re-verification, and a two-factor reset asks for the address typed back. An admin can't act on their own account there, nor disable or reset another admin without demoting them first.
- **Disabling is immediate:** every session ends in the same transaction, the per-request revocation check refuses the account's access tokens whatever their age, and no session can be created for it (the refresh-token insert checks `disabled_at`), by any sign-in route. Share links and links to send a secret that it made stop, its invites can't be accepted, and it gets no more emails about its workspaces, until it's enabled again (ADR-099). Service accounts and webhooks belong to the workspace and keep working.
- Every act is in the instance audit log. The app writes it only through `record_instance_admin_action`, an owner-defined `SECURITY DEFINER` function that refuses an actor who isn't a live, enabled admin and fills in the actor's and target's addresses itself; `vaultly_app` still can't `INSERT`, update or delete it.
- The settings view is an allowlist of fields with nothing secret in them (unit-tested with every secret set); job health reads queue counts and schedules, never task payloads.

### 4.6 Single Sign-On (Slice 9.4, ADR-072)

- Any OpenID Connect provider can sign people in, with the same checks as Google (ADR-053): PKCE, a server-side state and nonce bound to the browser, the ID token's signature, issuer, audience, expiry and nonce, and no linking by email alone. The issuer must be https; its client secret is never shown, logged or sent to the web app.
- **`email_verified`:** a `false` claim is refused from every provider. A missing claim is refused unless the operator sets `OIDC_TRUST_EMAIL=true` for a provider that issues every address itself (Entra ID). Trusting one that lets people type an address would let them take an invitation meant for that address.
- **`SSO_REQUIRED=true`:** new accounts only through the provider (the first excepted); an account linked to it can't use its password or another provider to sign in, nor unlink it. Refusals are said only after the password or provider checked out, so they reveal nothing to someone without them. Instance admins are exempt, so a broken provider can't lock the instance out; that makes an admin's password the way around the provider, which is one more reason admins need two-factor (§4.5).
- Accounts not linked yet keep signing in with their password until they link; the web app shows them nothing else meanwhile, and the admin area lists them. The API doesn't gate them, so their CLI and tokens keep working.
- Turning someone off at the provider stops new sign-ins but not sessions already open; an admin disables the account for that (§4.5).

## 5. Share Link Security

### 5.1 Token Generation

```
token      = hex(crypto/rand.Read(32 bytes))   // 64-char hex string
token_hash = sha256(token)                      // stored in DB — SHA-256, not bcrypt
                                                // (tokens are long random strings, not passwords)
share_url  = <web origin> + "/share#" + token   // token returned once, at creation
```

SHA-256 is used (rather than bcrypt) for share link tokens because:

- The token is 32 random bytes — a brute-force attack is computationally infeasible regardless of hash speed.
- bcrypt's slowness is only needed to protect short, human-memorable secrets like passwords.
- Fast lookup is desirable here since every page load hits this lookup.

The token follows `#` in the URL. A browser keeps that part to itself, so the token reaches no
proxy's log; the page sends it to the API in a header, `X-Share-Token` (ADR-086). Links made
before this open a page with the token in its path, which sends it the same way. The API
itself takes a token in the path no more (ADR-106).

### 5.2 Access Control Layers

A link that asks for a secret (ADR-092) uses the same tokens in the other direction: whoever has it can put one secret in one vault, once, and can read nothing.

The operator can turn share links off for the whole instance with `SHARE_LINKS_ENABLED=false`: none can be created, and every existing link answers as expired. With them on, an access attempt must pass **all** of the following checks before the decrypted secret is returned:

1. **Token exists:** `token_hash` found in `share_links`.
2. **Not revoked:** `revoked_at IS NULL`.
3. **Not expired:** `expires_at > now()`.
4. **View limit not exceeded:** `max_views IS NULL OR view_count < max_views`.
5. **Password check (if set):** if `password_hash IS NOT NULL`, the caller must present the unlock token that `/unlock` returned to *them*. The Redis grant is keyed by the link *and* the unlock token's hash (`share_unlock:{link_hash}:{unlock_hash}`, 5 min TTL), so one recipient's unlock never opens the link for anyone else holding the URL (ADR-036).

Checks 2–4 and the view itself happen in one atomic `UPDATE … RETURNING`, so concurrent recipients can never exceed `max_views`. Spending the view, decrypting and writing the audit record share one transaction. Reading the link's metadata (`GET /share` without `reveal`) never spends a view, and the web page only reveals on an explicit click, so link previews can't burn single-use links. Public responses are `no-store` and `no-referrer`; the page is `noindex`.

All checks happen in the service layer before any decryption is attempted.

### 5.3 Password Protection

- The link creator optionally sets a password when generating the share link.
- The password is **never stored plaintext** — bcrypt hash (cost 12) stored in `share_links.password_hash`.
- The unlock endpoint (`POST /api/v1/share/unlock`) accepts the password, compares with bcrypt, and if correct returns a random unlock token and stores `share_unlock:{token_hash}:{unlock_token_hash}` with a 5-minute TTL.
- The view endpoint requires that unlock token (`X-Share-Unlock`) before decrypting.
- Ten wrong passwords lock out the visitor making them for 15 minutes, so someone holding the URL can't lock out the real recipient. Visitors are counted per link and client address, with IPv6 grouped by /64. Per-link caps of 30 per 15 minutes and 100 per day bound a guess spread across many addresses (at most ~700 over a 7-day link). Both use Redis counters, as for account lockout. Each failure is audited as `share_link.unlock_failed`, each success as `share_link.unlocked`.
- A link also takes at most 700 wrong passwords in its whole life (`share_links.failed_unlocks`, counted atomically, ADR-055), however many addresses they come from; after that it refuses every unlock, even with the right password, and shows as `locked` to its creator. This is what bounds a 30-day link.
- Until a protected link is unlocked, its public metadata omits the secret's label and type, and the sharer's name and the workspace's name.
- The plaintext password is never logged, and neither is the share token: it travels in a header, and if an old client puts it in the path, the API access log redacts it.

### 5.4 Audit Trail

Every access to a share link is recorded in `audit_logs` with:

- `action = "share_link.viewed"`, `actor_email = "share link recipient"` (no account)
- `ip_address` and `user_agent` of the recipient (not authenticated — captured from the HTTP request)
- `resource_id = share_link.id`
- `metadata = { "viewCount": N, "maxViews": M, "passwordProtected": true/false, "version": V, "secretId": …, "vaultId": … }`

The link's creator also sees each view's time, address and browser in the link's
history (Slice 5.1, `share_link_views`, newest 1,000 per link). These are shown
to the creator only (and to admins, who see every link); the public page shows
nothing about viewers. A creator can opt in to an email when the link is
opened, at most one per link every 5 minutes. The email names the secret's
label and the viewer's browser; it never contains the secret, the link's URL or
its token.

---

## 6. Password & Credential Hashing

| Use case             | Algorithm | Parameters | Notes                                                         |
| -------------------- | --------- | ---------- | ------------------------------------------------------------- |
| User passwords       | Argon2id  | m=19456 KiB, t=2, p=1 | OWASP defaults; see ADR-018                                  |
| Refresh tokens       | bcrypt    | cost = 12  | Token is opaque random bytes — bcrypt used for storage safety |
| Invite tokens        | SHA-256   | —          | 32-byte random token, single-use, 48h (ADR-043)               |
| Share link passwords | bcrypt    | cost = 12  | Optional; set by link creator                                 |
| TOTP backup codes    | bcrypt    | cost = 10  | Slightly lower cost; codes are already high-entropy           |
| Email OTP codes      | bcrypt    | cost = 10  | Short-lived in Redis; lower cost for lookup speed             |
| Share link tokens    | SHA-256   | —          | 32-byte random token; SHA-256 sufficient (not a password)     |

User passwords are hashed with **Argon2id** (OWASP Password Storage Cheat Sheet defaults: 19 MiB memory, 2 iterations, parallelism 1) via `golang.org/x/crypto/argon2`. Argon2id is memory-hard and, unlike bcrypt, does not truncate input at 72 bytes. The cost is config-driven (`ARGON2_MEMORY_KIB` / `ARGON2_ITERATIONS` / `ARGON2_PARALLELISM`). At most eight are made at once (ADR-105). See ADR-018.

---

## 7. Transport Security

- All communication between the browser and the API must use **HTTPS** in staging and production. HTTP is only permitted in local development.
- Live updates (`GET /events`, Slice 10.5, ADR-077) are server-sent events over the same HTTPS origin, authenticated by the same `Authorization` header as any request, never by a token in the URL. They name kinds of things that changed, not what: no label, id or person. Signing out, being removed or changing role ends the stream through Redis at once; each stream also checks its token, membership and role every 25 seconds, and ends after about five minutes. There is no WebSocket endpoint.
- The Go API server itself does not terminate TLS — TLS termination is handled by the reverse proxy in front of it: Caddy in the self-hosted Compose stack (`deploy/`, automatic HTTPS), or any other (an AWS ALB, Cloudflare, etc.).
- The `Secure` flag on the refresh token cookie ensures it is only sent over HTTPS.
- The `SameSite=Strict` flag on the refresh token cookie prevents it from being sent in cross-site requests, mitigating CSRF attacks on the refresh endpoint.
- CORS is restricted to the origins listed in `APP_CORS_ORIGINS` — no wildcard origins in production.
- Every API response carries `Cache-Control: no-store`, set once for all of `/api/v1`, so no browser or shared proxy keeps a secret value, a token or a code (Slice 7.1).

### 7.1 Browser Headers

The web server sets these on every page itself (`apps/web/Caddyfile`), so they hold behind any reverse proxy. Caddy adds HSTS; on Kubernetes the ingress controller does.

| Header | Value | Why |
| ------ | ----- | --- |
| `Content-Security-Policy` | `script-src 'self'`, `style-src 'self'`, `object-src 'none'`, `base-uri 'none'`, `form-action 'self'`, `frame-ancestors 'none'`, `connect-src 'self'` (plus `CONNECT_SRC`, the API's origin when it's elsewhere) | Every script and style is a file of the app, so nothing inline runs, whoever wrote it (ADR-104). React sets `style` from script, which the policy allows |
| `X-Frame-Options` | `DENY` | No framing (clickjacking), for browsers without `frame-ancestors`; the share page included |
| `Permissions-Policy` | camera, microphone, geolocation, payment, USB and the rest off | The app uses none of them |
| `Referrer-Policy` | `strict-origin-when-cross-origin` | Paths, which can hold a share token, never leave the site. The pages a link with a token leads to (share, send, invite, email and password links) send none at all |
| `X-Content-Type-Options` | `nosniff` | No MIME sniffing |

The development server (`npm run dev`) sends none of these; the browser tests run against the real ones.

---

## 8. Tenant Isolation

Tenant isolation is enforced at **three independent layers**:

### Layer 1 — Repository Queries

Every `sqlc` query against a tenant-scoped table includes `WHERE workspace_id = $1` as a required parameter. The Go compiler enforces that this parameter is always provided — there is no way to call a tenant-scoped query without it.

Example:

```sql
-- name: GetVaultByID :one
SELECT * FROM vaults
WHERE id = $1
  AND workspace_id = $2   -- required; cannot be omitted
  AND deleted_at IS NULL;
```

### Layer 2 — Workspace Middleware

The `WorkspaceMiddleware` runs on all authenticated, workspace-scoped routes:

1. Reads `workspace_id` from the `X-Workspace-ID` header.
2. Verifies the calling user has an active `workspace_memberships` row for that workspace.
3. Loads the user's `role` and injects both `workspace_id` and `role` into `context.Context`.
4. If the user is not a member → `HTTP 403 Forbidden` before the handler is reached.

### Layer 3 — Service Layer Validation

Service methods receive the `workspace_id` from context and pass it to every repository call. No repository call accepts a `workspace_id` from user-supplied request body — it always comes from the verified context.

Service methods also check the caller's role (ADR-042):

- The workspace middleware puts the verified `Actor` (user, workspace, role
  from the membership) on the context.
- Every workspace-scoped method starts with `requirePermission`, against one
  permission matrix (`service.rolePermissions`).
- A context without an actor is refused, so a route that forgets the
  middleware fails closed.
- A refused action reads no values, writes nothing and records nothing. A
  viewer's refused reveal leaves no `secret.viewed` row.
- The web app hides what a role can't do, but the API is the authority.

### 8.1 IP allowlists (Slice 12.3, ADR-083)

- A workspace's owner can limit it to IP ranges, with a list for people and one for service accounts. The membership check applies them, so they cover every route, live updates and service tokens; signed links to exports stored on the server check too. A refusal is 403 `ip_not_allowed`.
- The address is the one `TRUSTED_PROXIES` decides (§3.3). An unknown address is refused.
- Changing the lists needs a recent re-verification, is audited, and can't leave out the owner's own address. The operator's way back is `migrate clear-ip-allowlist`.
- Not limited: share links, leaving a workspace, the account itself (sign-in, notifications, emails; but an account can't be deleted from an address that a workspace deleted with it doesn't allow), and an export in S3 once its link is made.

---

## 9. Audit & Observability

### Audit Log Integrity

- The `audit_logs` table refuses `UPDATE`, `DELETE` and `TRUNCATE` through triggers, whatever privileges a role holds (ADR-035). The only exceptions are the users FK's own `actor_id → NULL` when a user is deleted (allowed only as that referential action), and a deliberate `SET LOCAL vaultly.audit_purge = 'on'` door for retention jobs that opens only when the login role itself has the table owner's privileges (so not through a FK cascade the app triggers). The owner and superusers can disable triggers, so **in production the API and worker must connect as a separate non-superuser role that does not own the tables**, with only `INSERT, SELECT` on `audit_logs`, and `DELETE` on nothing but the tables the worker purges (expired tokens, share links that ended over 30 days ago, vault exports) and a few that aren't history (saved filters, two-factor backup codes, linked sign-in accounts), so it can't hard-delete or rebuild what it keeps a record of (ADR-039). An integration test checks that every table the app's queries delete from is granted. Secrets in the trash longer than `TRASH_RETENTION_DAYS` are deleted through one owner-defined `SECURITY DEFINER` function with a fixed `search_path`, executable only by `vaultly_app`, which deletes only secrets trashed over a day ago (whatever it's asked) and records each purge in the audit log. Audit entries older than `AUDIT_RETENTION_DAYS`, if the operator sets it, go through another such function, which refuses under 30 days and records each purge in the instance audit log (ADR-076): so whoever has the app's credentials can delete entries over 30 days old, and leaves a record; stream the log if that matters. The trash time it relies on is set by a trigger for every role but the owner, so the app can't backdate a secret into the purge (ADR-059). Migrations run as the owner. `apps/api/scripts/db/app-role.sql` creates that role (`vaultly_app`) on any Postgres host. The self-hosted stack does this on every start: its one-shot `migrate` command, run as the owner, applies the migrations and that script and sets `vaultly_app`'s password (sent as a SCRAM verifier), and the API and worker get only `vaultly_app`'s credentials (ADR-057); an integration test runs it and checks that, as `vaultly_app`, the audit log can't be updated, deleted, truncated or have its triggers disabled, and the purge flag opens nothing.
- **Streaming** (Slice 10.4, ADR-076). The operator can send every entry to a log collector outside Vaultly's reach, over HTTPS or syslog over TLS, as it happens. An entry is queued in its own transaction and sent at least once, in order. The app role can't turn this off without a record in the instance audit log; it could empty the queue, which hides an entry from the collector but not from the audit log. The collector's token (`AUDIT_STREAM_HEADER`) goes only to the worker, and neither it nor the URL is logged.
- **Deleted means deleted** (ADR-059, ADR-085): a deleted secret, vault or workspace can be restored for `TRASH_RETENTION_DAYS`; then the nightly purge deletes its secrets for good. The app role can't delete them itself or backdate a deletion. Backups hold them until they expire.
- Every change is recorded in the same transaction as the change, and every reveal records `secret.viewed` before any value is returned: if recording fails, so does the operation.
- The Go repository layer only exposes an `Insert` method for audit logs — no update or delete methods exist.
- System-generated events set `actor_id = NULL` and `actor_email = "system"` so they are distinguishable from user actions. Today that is `secret.expired`, recorded by the daily expiry job in the same transaction as the status change.

### Sensitive Data in Logs

- The Zap logger is configured to never log: `password`, `password_hash`, `token`, `token_hash`, `fields_enc`, `totp_secret_enc`, `access_token_enc`, `refresh_token_enc`, `VAULT_MASTER_KEY`, `JWT_PRIVATE_KEY`, `RESEND_API_KEY`, `AWS_SECRET_ACCESS_KEY`.
- Structured log fields use explicit key names — no `fmt.Sprintf` with sensitive values.
- Request bodies are never logged wholesale — only specific extracted fields (and only non-sensitive ones).

---

## 10. Known Limitations

These are accepted limitations today, documented for awareness:

| Limitation                        | Risk                                                           | Mitigation today                                               | Plan                                                                               |
| --------------------------------- | -------------------------------------------------------------- | -------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| Single master encryption key      | If the active master key is compromised, all secrets are at risk until rotated | Never in the DB; online rotation (§2.2a, ADR-058); a KMS or Vault can keep it (§2.2e, ADR-081) | —                                          |
| Rotation doesn't reach backups    | Backups taken before a rotation still open with the old key    | Documented: destroy or protect older backups after a leak      | —                                                                                  |
| The master key is in memory       | Whoever controls the running API or worker can read secrets, with a KMS too | Locked-down containers; the app role can't change history (ADR-039) | —                                      |
| bcrypt for refresh tokens         | Slightly slower than HMAC for token lookup                     | Acceptable at current scale (~250ms)                           | Switch to HMAC-SHA256 for refresh token hashing if lookup becomes a bottleneck     |
| Backup code recovery              | Someone who lost every second factor needs the operator or an admin | `migrate reset-2fa` (§4.4, ADR-064) or the admin area (§4.5, ADR-071), audited in the instance log | Confirm the request out of band first                                 |

---

## 11. Security Roadmap

In priority order:

1. ~~**Encryption key rotation**~~ — shipped in Slice 6.4 (§2.2a, ADR-058).
2. ~~**KMS integration**~~ — shipped in Slice 12.1 (§2.2e, ADR-081).
3. ~~**Content-Security-Policy**~~ — shipped in Slice 7.1 (§7).
4. ~~**Per-workspace IP allowlist**~~ — shipped in Slice 12.3 (§8.1).
5. **SAML / SSO** — enterprise identity provider integration.
6. ~~**Automated TOTP recovery flow**~~ — the operator's reset shipped in Slice 7.4 (§4.4); instance admins reset it in the app (Slice 9.3, §4.5).
7. **Penetration test** — a third-party security audit of the code and the self-hosted stack (ADR-056). Not arranged yet; nobody outside the project has audited Vaultly.

Vulnerability reports: see the root [SECURITY.md](../SECURITY.md) policy.

---

_End of Document — Vaultly SECURITY.md_
