# ADR 070 — Importing secrets

**Status:** Accepted
**Date:** 2026-12-19
**Context:** API, web (Slice 9.1)
**Builds on:** ADR-032 (secret types), ADR-042 (permissions), ADR-060 (exports), ADR-069 (secure notes and custom fields)

## Context

Teams arrive with secrets somewhere else: `.env` files, a password
manager's export, a spreadsheet. Typing them in one by one is where
adoption stops. Importing touches the most sensitive data a team has, in
bulk, in a plain-text file.

## Decision

1. **Parse on the server, statelessly.** The browser reads the file and
   sends its text. `internal/importer` parses it in memory into rows; the
   secret service checks each row with the code `Create` uses (now
   `prepare`) and seals it the same way. Nothing about the file is kept:
   there's no upload, no draft and no job. The preview and the import are
   two calls with the same body, so confirming sends the file again. One
   parser in Go serves the web app now and a CLI later, and is tested
   against sample files.

2. **Preview first, names only.** `POST /vaults/{id}/imports/preview`
   returns what would be created (row, label, type, the names of the
   fields that have values and of the custom fields, tags) and what can't
   be, with the reason. It never returns a value.

3. **Import the good rows, together.** `POST /vaults/{id}/imports` creates
   every row that passes in one transaction and skips the rest, as the
   preview said. It's one audit event, `vault.imported`, with the format
   and the counts, not one `secret.created` per row: a thousand entries
   would bury the log, and the import is one act. Each secret still starts
   at version 1 with its creator recorded.

4. **Formats and their mapping.**
   - `.env`: one environment-file secret by default, refused whole if a
     line can't be read (it would break `vaultly env`), or one API key per
     variable. The parser follows the CLI's.
   - Bitwarden JSON, unencrypted: logins, secure notes and SSH keys map to
     their types, item fields to custom fields (hidden stays hidden), the
     folder to a tag. Encrypted exports are refused with how to make an
     unencrypted one. Cards and identities are listed as problems: there's
     no type for them, and a secure note would hide their structure.
   - 1Password CSV: by header name; a row with only notes is a secure
     note; extra columns become custom fields.
   - Any CSV with a mapping: a type, the label column, a column per field,
     tags, and optionally every other column as custom fields. Without a
     mapping the preview returns the headers.
   - Custom field names that clash with the type's or each other are
     renamed (`URL 2`), not refused.

5. **Limits.** `edit_secrets` and access to the vault, as for one secret;
   people only, not tokens, checked before the body is read. UTF-8, 4 MiB,
   1000 secrets, 200 CSV columns; an 8 MiB body for these two routes only.
   The parsers stop as soon as a limit is passed and do linear work per
   byte, so a hostile file costs no more than a large honest one.

## Consequences

- A large file is sent twice. At these limits that's cheaper than
  storing a plaintext file, even briefly.
- Between preview and import the vault can change (a grant revoked, the
  vault deleted); the import checks again, so the preview is advice, not a
  reservation.
- Re-importing the same file creates duplicates: labels aren't unique in
  a vault, and guessing which existing secret a row means would be worse.
- The export a person imports from stays plain text on their machine;
  the page says the file is never stored, not that it's safe to keep.
