# ADR 069 — Secure notes and custom fields

**Status:** Accepted
**Date:** 2026-12-19
**Context:** API, web, CLI (Slice 9.2)
**Builds on:** ADR-002 (one encrypted blob per version), ADR-032 (secret types), ADR-038 (blobs bound to their version), ADR-068 (API stability)

## Context

The five secret types each have a fixed set of fields. Two needs don't fit:
text that isn't a credential at all (a recovery procedure, a safe's
combination), and the extra values every real credential collects (a PIN,
a recovery code, an account number). Importers (Slice 9.1) need somewhere
to put the fields other tools have and Vaultly doesn't.

## Decision

1. **A `secure_note` type** with one required field, `content`. It needs an
   enum value (migration 000041, alone in its file because PostgreSQL
   can't use a new enum value in the transaction that adds it) and nothing
   else. Its down migration leaves the value: PostgreSQL can't drop one,
   and the notes are people's data.

2. **Custom fields on every type, inside the version's blob.** A version's
   blob stays a JSON object of strings (ADR-002). The custom fields are an
   ordered list of `{name, value, hidden}`, stored as a JSON string under
   the key `$custom`, and left out when there are none. Because of that:
   - names are encrypted like values, and the list is bound to its version
     like everything else in the blob (ADR-038);
   - versioning, compare, restore, share links and exports carry them with
     no schema change;
   - a version written before this slice has no `$custom` and opens with
     no custom fields, so it compares field by field with newer ones;
   - an older build reading a newer blob still decodes it, as a map that
     happens to contain one extra string.

   `$` can't start a type's field name, so the key can't collide. The
   service splits the key out on every read; clients never see it as a
   field, and asking to reveal a field named `$custom` is `404`. A list
   that doesn't parse or breaks the rules fails closed, like a tampered
   blob.

3. **Rules**, mirrored in the web form: at most 20; a name is trimmed, 1–64
   characters on one line, unique ignoring case, and not one of the type's
   own field names (ignoring case); a value is ≤ 64 KiB of UTF-8. `hidden`
   is advice to clients to mask the value until asked; the API returns it
   either way, because whoever may reveal the secret may read all of it.

4. **The API's shape.** `customFields` beside `fields` on secrets,
   versions and share links (`null` unless revealed, `[]` when there are
   none); on create, and on update where absent keeps them and `[]` removes
   them. Comparisons list the type's fields, then custom fields by name,
   marked `custom`, with `hidden`; a change of `hidden` alone is
   `changed`. `field=<name>` reveals a type's field by that name, else a
   custom field of exactly that name.

5. **The generator runs in the browser** (WebCrypto, uniform by rejection
   sampling): characters from chosen sets with at least one from each, or
   a passphrase from the EFF long wordlist (7,776 words, ≈12.9 bits a
   word, CC BY 3.0, credited in the panel). The list is a separate chunk,
   loaded only in passphrase mode. Strength is shown from the recipe, not
   estimated from the value.

6. **The CLI.** `vaultly get` prints custom fields after the type's own
   and includes them in `--json`. `vaultly env` and `run` give them
   variables like any field (`LABEL_NAME`). Secure notes give none: a note
   is a description, like the `notes` field already left out.

## Consequences

- A new value in `SecretType` is the first new value in a response's list
  of values since the compatibility check (ADR-068). oasdiff calls that an
  error; the policy calls it compatible, so the check now treats
  `response-property-enum-value-added` as compatible, and
  docs/API_STABILITY.md says so. Clients must show a type they don't know.
- A CLI or Action from before 0.4.0 works against 0.4.0 but doesn't see
  custom fields; an older web app ignores them. Editing a secret with an
  old client keeps them, because an update without `customFields` keeps
  them.
- Custom field names are encrypted at rest with the values, and search
  doesn't look inside them. The one place a name leaves the blob is the
  audit entry of a one-field reveal (`field=`), which records the name
  asked for, as it does for a type's own field: knowing which value a
  token read is that entry's point.
