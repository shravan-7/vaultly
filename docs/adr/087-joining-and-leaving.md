# ADR 087 — Joining and leaving

**Status:** Accepted
**Date:** 2026-12-24
**Context:** API Service / Web
**Builds on:** ADR-035 (the audit log), ADR-043 (invites), ADR-044 (vault access)

## Context

Removing someone ended their access, but not what they knew. The values they had opened still
worked, and finding them meant reading the audit log by hand. On the way in, an invited person
joined to an empty list and waited for someone to give them vaults on another page.

## Decision

1. **What someone knows is worked out from what's recorded.** A secret is on a person's list if they
   opened it or an old version, compared versions with the values shown, wrote one, or made a
   share link to it, or exported its vault while it was there. Seeing a secret's name isn't knowing
   it. An export counts from when its file was built (`vault.export_built`), which holds what the
   secrets were by then, not when it was asked for.
2. **It's changed once every secret value in it is new.** That's the password, key or content of its
   type, and its hidden custom fields. A new username or label isn't enough, nor is a new password
   beside an old PIN. A value used anywhere in the secret's history isn't new, so bringing back or
   retyping an old one doesn't count. An env file and a note hold many values in one field, so each
   variable and each line has to be new. Where a line can be read two ways (is that `#` a comment?)
   both count, so the mistake is always to keep a secret on the list. Each version keeps when the oldest of its secret values was
   first used (`secret_versions.values_since`), worked out as it's saved: a time, and nothing about
   which value.
3. **Someone can mark a secret done** when what's left isn't secret (`PORT=3000`) or it's no longer
   used. That's an audit event too (`secret.marked_changed`), and having the value again undoes it.
   Nobody can do it for their own list.
4. **The list outlives the membership.** It's kept under the person's id, for those who may read
   the audit log. A secret in the trash, or in a trashed vault, stays on it: its value may still
   work. It's offered when removing someone, and any time from the audit log.
5. **An invite can name vaults,** and how long they stay open. The access starts as the person joins,
   in the same transaction, given by whoever sent the invite. A sender who loses the right to give
   access loses their open invites with it (ADR-043), so nothing more is checked. A vault deleted
   meanwhile is left out. An admin's invite names none.

## Consequences

- The list goes back as far as the audit log. With `AUDIT_RETENTION_DAYS` set, an older opening is
  forgotten.
- A secret deleted for good leaves the list, though its value may still work somewhere. The audit log
  still names it.
- It can't know what someone saw over a shoulder, or in a copy that left Vaultly.
- A share link's recipient has no account, so they are on nobody's list. The link's own page shows
  when it was opened.
