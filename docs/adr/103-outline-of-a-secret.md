# ADR 103 — What isn't secret shows before the secret is opened

**Status:** Accepted
**Date:** 2026-12-25
**Context:** API Service / Web
**Builds on:** ADR-065 (one field), ADR-086 (values in use), ADR-087 (secrets someone knows)

## Context

Every field of a secret was hidden until it was opened, the username and the host as much as the password. So
people opened whole secrets to see which account a login was for, and the audit log and the list of secrets
someone knows filled up with openings nobody needed. The page also couldn't say which fields were empty: it
offered to copy a value that wasn't there.

## Decision

1. **`GET /vaults/:id/secrets/:sid/outline`** lists the current version's filled-in fields. Those that open
   nothing by themselves come with their value: username, website, service, environment, host, port, database,
   SSL mode, public key. Each type's schema in `internal/service/secret.go` names them (`plain`).
2. **Everything else has a name and no value**: passwords, keys, passphrases, notes, one-time code keys, and
   every custom field, hidden or not. Nobody said a custom field is harmless.
3. **A value is shown only when it looks like what its field is for.** People paste a whole connection address
   where the host goes, so a host has to be a host, a port a number, a public key a public key. A web address
   may have no user, query or fragment, and its path must be one of a sign-in page: a webhook's address opens
   something by itself. Anything else stays hidden, as before.
4. **It needs `reveal_secrets`.** Viewers still see metadata only. Service account tokens can't use it; they read
   fields by name.
5. **It isn't audited.** It doesn't add to the secrets someone knows either: nothing in it has to change when
   they leave.
6. **The web app builds on it**: a connection string, an `ssh` command and a website link are made in the browser.
   The password in a connection string is fetched as it's copied, and the log names that field.

## Consequences

- A person who may open a secret can read its username and host without a record. The changelog and SECURITY.md
  say so, for anyone who keeps something secret in those fields.
- The server decrypts a version to answer, as for a one-field reveal. The hidden values never leave it.
- A new field is hidden until its schema says otherwise, and a test spells out what each type shows.

## Why not store these fields in the clear

They would be searchable, and listed without decrypting. But a stolen database would then name every account and
host, which encryption at rest is there to prevent.
