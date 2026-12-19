# ADR 066 — The CLI and its browser sign-in

**Status:** Accepted
**Date:** 2026-12-18
**Context:** API, Web, CLI (Slice 8.2)
**Builds on:** ADR-037 (refresh rotation and its grace), ADR-051 (re-verification), ADR-063 (active sessions), ADR-065 (service accounts)

## Context

People want their secrets in a terminal: to read one value, to write a
`.env` file, or to start a program with a vault's secrets in its
environment. Scripts and CI want the same without a person present. Service
accounts (ADR-065) cover the scripts. A person still needs a way to sign a
terminal in.

A terminal can't do what the web app's sign-in does. It can't run Google or
GitHub sign-in, WebAuthn, or the web app's two-factor and re-verification
screens. Typing a password into a terminal would also teach people to type
it into anything that asks.

## Decision

1. **The terminal signs in through the browser, as in RFC 8628 (the device
   authorization grant).**
   - `POST /auth/device` gives the CLI a pair of codes:
     - a device code: 32 random bytes, the CLI's secret, stored only as a
       SHA-256 hash;
     - a user code like `BCDF-GHJK`: eight characters from 20 consonants,
       so it has no vowels (and spells no words) and no look-alike
       characters.

     The pair lasts 10 minutes and sits in Redis under both keys. Nothing is
     written to Postgres until the person approves.
   - The person opens `/device` in the web app, already signed in by
     whatever method their account uses, and types the code.
     `GET /auth/device/{code}` shows what is asking: the client and the
     platform its User-Agent names, and the IP address.
     `POST /auth/device/{code}/approve` needs a recent re-verification
     (ADR-051), as other sign-ins of a new device do;
     `POST /auth/device/{code}/deny` needs only the session, no
     re-verification.
   - The CLI polls `POST /auth/device/token` with the device code, no faster
     than every 5 seconds. A faster poll gets `slow_down`, and the CLI then
     waits 5 seconds longer. The other answers are `authorization_pending`,
     `access_denied` and `expired_token`, all 400, as RFC 8628 names them.
   - An approved request is leased to the poll that collects it; other
     polls see it pending meanwhile. Issuing the session ends it. If
     issuing fails (a database blip), it goes back to approved for the
     next poll, so the person needn't start over. Either way it yields at
     most one session.

2. **What the CLI receives is an ordinary session.** It gets the same
   refresh token and 15-minute access token a browser gets, for the person
   who approved, with their permissions and lifetimes.
   - The session is listed in **Active sessions** as "Vaultly CLI on
     Linux" (from the CLI's User-Agent, `vaultly-cli/<version> (<OS>;
     <arch>)`). It can be signed out there like any browser, and it raises
     the new-sign-in alert.
   - There are no cookies: `POST /auth/refresh` also takes
     `{ "refreshToken": … }` in its body when no cookie is sent, and then
     returns the rotated token in its body. Rotation, the reuse grace and
     `refresh_superseded` (ADR-037) work unchanged.
   - We considered a scoped, read-only or longer-lived token. A narrower
     token would be a second permission model to explain and audit. A
     longer-lived one would outlast the session rules people already know.
     The person chose "the same session as a browser".

3. **The code is always typed, never linked.** The web page ignores
   `?code=`, and the API offers no `verification_uri_complete`
   (RFC 8628 §5.4).
   - A link that carried the code would let an attacker start a sign-in
     and send someone a link that approves it in one click.
   - Typing the code from their own terminal makes the person the one who
     started it.
   - The page says the client name is only what the terminal claims.
   - When the request came from a different IP address than the browser
     approving it (`sameIp: false`), the page warns that the request may
     not be theirs.

4. **The CLI keeps the session where the system keeps secrets.** That is
   the macOS Keychain, the Windows Credential Manager, or the Secret
   Service on Linux. Where there is none (a headless box), the session goes
   in `session.json` under the user's config directory: mode 0600, in a
   0700 directory, written atomically. `VAULTLY_NO_KEYRING` forces the
   file.
   - The CLI reuses the access token until 30 seconds before the `exp` in
     its JWT. It reads that claim only to decide when to refresh; it
     doesn't verify the token, and doesn't need to.
   - When two `vaultly` processes refresh at once, the loser gets
     `refresh_superseded`. It reloads the session the winner stored.
   - A rotated refresh token must never be lost: the server revoked its
     predecessor, and sending that again looks like a stolen token
     replayed, which ends every session the person has (ADR-037). So:
     - a refresh whose answer is lost to the network is asked for again
       at once, inside the server's grace, which returns the same
       successor;
     - the session file is fsynced before it replaces the old one, and
       each saved copy carries its time, so if the keychain takes one
       save and refuses the next, the newer copy (in the file) wins;
     - if the rotated session can't be saved at all, the stored copy is
       deleted instead of being left stale, and the person is told to
       sign in again;
     - a session the server no longer accepts is forgotten.
   - `vaultly logout` calls `POST /auth/logout` with the stored session
     (never `VAULTLY_TOKEN`), which revokes it, then forgets it locally.
     If the server can't be reached it says so, and where to sign the
     session out instead. A keychain that keeps the session is reported,
     not ignored.
   - `vaultly login` warns before signing in over plain http to anything
     but this machine, and ends the session it replaces on its server.

5. **Scripts use a service account token instead.** With `VAULTLY_TOKEN`
   set, the CLI sends that token and never signs in. `vaultly login`
   refuses to run then, so a CI job can't be left waiting for a browser.
   `vaultly run` keeps `VAULTLY_TOKEN` out of the environment of the
   command it starts.

6. **Secrets become environment variables by one fixed rule.** This
   applies to `vaultly env` and `vaultly run`, which cover a vault's active
   secrets (not expired or trashed).
   - An env-file secret contributes the variables written in it.
   - Every other secret contributes `LABEL_FIELD` in upper snake case
     ("Prod DB" password → `PROD_DB_PASSWORD`). The notes and environment
     fields describe the secret rather than configure anything, so they are
     left out, as are empty fields.
   - A name two secrets would both give is an error that names both. The
     CLI never silently picks one. The vault's variables replace any of the
     same name already in the environment.
   - Variables that make a program load or run other code are refused,
     unless the person passes `--allow-unsafe-env`. These are the loaders'
     (`LD_*`, `DYLD_*`), shells' (`PATH`, `BASH_ENV`, `ENV`, `IFS`, `PS4`,
     exported functions), runtimes' (`NODE_OPTIONS`, `PYTHONPATH`,
     `PERL5OPT`, `RUBYOPT`, `JAVA_TOOL_OPTIONS`, …), the locations tools
     read config from (`HOME`, `ZDOTDIR`, `XDG_*`, `KUBECONFIG`, …), the
     package managers' and git's hooks (`NPM_CONFIG_*`, `PIP_*`, `GIT_*`,
     `GOFLAGS`, …), the proxies and added CAs (`HTTPS_PROXY`,
     `NODE_EXTRA_CA_CERTS`, `SSL_CERT_FILE`, …), and `VAULTLY_*`. The list
     is best effort: a variable a program reads can't all be known, which is
     why the flag names the trust it asks for. A vault's editors aren't necessarily the people who run
     it, and without the refusal an editor could run code on their
     machines. A plain value replacing an inherited one is not code, so it
     stays allowed.
   - Text from the server (labels, names, error messages) is printed for
     people with control, bidi and zero-width characters replaced, so a label can't send
     escape sequences to the terminal. A field asked for by name is
     printed exactly, for pipes; `--json` escapes everything.
   - `vaultly env` writes `NAME=value`. A plain value is written bare.
     Otherwise it goes in single quotes, which may span lines (a PEM key),
     unless it contains a single quote or a carriage return. Then it goes
     in double quotes, with `\`, `"`, `$` and a backtick escaped and
     newlines kept as newlines, and a carriage return written `\r`. So
     `source .env` in a shell expands nothing and gets every value back
     exactly, but for a carriage return; the CLI's own parser reads all of
     it back unchanged.
   - `vaultly run` waits for its command and exits with its code (128 plus
     the signal's number if a signal killed it, as a shell reports). An
     interrupt from the terminal reaches the command directly; a TERM or
     HUP sent to vaultly (a container stopping, `timeout`, systemd) is
     passed on, so the command is never left running without it.

7. **The CLI is its own Go module, `apps/cli`.** Its only dependency
   beyond the standard library is `github.com/zalando/go-keyring`. It
   talks to the public `/api/v1` like any client.
   - Its lint config is the API's, with two changes. `err113` is off,
     because a CLI's errors are messages for a person. Writes to
     stdout/stderr aren't errcheck'd.
   - Each release builds it for Linux, macOS and Windows on amd64 and
     arm64: static (`CGO_ENABLED=0`) and reproducible (`-trimpath`, no
     build id; archives with the tagged commit's time, fixed owners and a
     sorted order), so the same tag gives the same checksums.
   - The release publishes a `checksums.txt` of the archives and signs
     that file with cosign, keyless, under the release workflow's identity
     (as the images are).
   - The API's integration suite builds the binary and runs it against a
     real server, both as a person (device sign-in) and with a token.

## Consequences

- A person's terminal has exactly their access, no more, and shows up
  where they already look for sessions. Signing it out, changing the
  password or signing out everywhere ends it the same way as a browser.
- An attacker who gets someone to approve the attacker's code gets that
  person's session. The mitigations are in the design: the code must be
  typed, the client's claim is labelled as a claim, an IP mismatch draws a
  warning, the approval needs a recent re-verification, and the sign-in
  raises the new-sign-in alert. The README tells people to approve only a
  code they started.
- A refresh token in a file is as safe as the user's account on that
  machine. The keychain is used wherever it exists, and the file is the
  documented fallback.
- The variable naming is now a contract: renaming a secret renames its
  variables. A clash fails loudly. The fix is to rename one of the
  secrets.
- Refresh-by-body is open to any client, not only the CLI. It is exactly
  as strong as the cookie: the refresh token is the credential either way,
  and browsers keep using the cookie.
