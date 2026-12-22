# ADR 079 — Backup and restore

**Status:** Accepted
**Date:** 2026-12-22
**Context:** Operations (Slice 11.2)
**Builds on:** ADR-039 (the owner role), ADR-057 (the `migrate` command), ADR-058 (master keys by id), ADR-060 (export files)

## Context

The guide's backup was `pg_dump` in the Postgres container. It left out the
export files, wrote accounts, email addresses and the audit log to disk in the
clear, and nothing told an operator that a backup was cut short, or that its
master key was gone, until the day they needed it.

## Decision

1. **`migrate backup` and `migrate restore`**, beside the owner's other
   commands. Written in Go over `COPY`: the image has no shell and no
   `pg_dump`, whose version would have to match the server's.
2. **One moment.** Every table is copied in one repeatable-read transaction,
   with the instance running. Export files named by that snapshot follow; one
   that is gone is left out with a warning. Exports kept in a bucket aren't
   included. Each file is sealed with the active master key first: a `.env`
   export is plain text, and the backup's passphrase alone mustn't be enough to
   read a secret.
3. **Every table, by asking the database**, not from a list: a new table can't
   be forgotten. It also means a new release can back up an older one's
   database.
4. **Encrypted with age**, in a stream: nothing is written in the clear. With
   a passphrase, or with a public key, so that the host can't open its own
   backups. Public keys are age's post-quantum ones. The passphrase may not be
   a master key or a database password. Inside is a gzipped tar of `COPY`
   text, so `age` and `tar` can open a backup if Vaultly can't.
5. **No keys inside.** The backup records the *ids* of the master keys its
   values are sealed with. The master keys and the JWT key live only in the
   environment; neither command writes them.
6. **Restore only fills an empty database**, and never replaces anything. It
   migrates to the backup's schema, loads the rows, and then migrates to its
   own release's. A backup from a newer release is refused.
7. **All or nothing.** The rows load in one transaction. It commits only if
   the file was whole to its last byte, the row counts match, every foreign key
   holds, and the configured master keys open **every** sealed value: a wrong
   key under the right id is caught too. After a failure the
   database is still empty and the restore can be run again. Only the
   migrations before the load are outside the transaction: if one stops half
   way, the command says to start with a new database. A damaged value would
   block the restore of everything else, so `-allow-unreadable` lets it pass and
   names it, and `backup` warns of it beforehand.
8. **Triggers and foreign keys are taken off inside that transaction** and put
   back before it ends. The triggers guard history against people and queue
   webhooks for new entries; the foreign keys go in circles. Only ownership is
   needed for this, not a superuser, so it works on a managed Postgres.

## Consequences

- An operator must keep the backup passphrase (or private key) *and* the
  master keys off the machine. Losing either loses the backups.
- A restore goes back in time in every way: a session revoked, a password
  changed or a person removed since the backup is as it was. The guide says
  what to check.
- Anyone with the public key can write a file that `restore` accepts. Restore
  only backups from a place you trust.
- Backups are full, not incremental. An instance large enough for that to
  matter has point-in-time recovery from its Postgres provider.
- A restore runs in one transaction and rebuilds the foreign keys, so it takes
  longer than a plain load.
- CI restores a backup of the last release on every change to the API or the
  deploy files (`deploy/backup-test.sh`).
