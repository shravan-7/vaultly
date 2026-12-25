# ADR-102: One blue on white, open sections, and no vault colors

## Status

Accepted (December 2026)

## Context

The app looked older than it is. Its text was 12 to 14px, its controls were
small, and pale green on charcoal made buttons, states and decoration look
alike. Nearly every list and form was in a card, so nothing on a page stood out.
Home showed many numbers, but most visits are to find one secret.

Three designs were drawn for the same four pages, and this one was chosen.

## Decision

- **One color to press:** blue. The green is gone. Amber and red are for what
  runs out and what failed.
- **Larger type and controls:** 15px text, 40px titles, 44px buttons and
  fields, in Instrument Sans. Mono is only for values, codes and addresses.
- **Sections lie open.** A box is for a table, a secret's values, or something
  pressed as a whole.
- **Home starts with a search field,** then the secrets at hand.
- **An opened secret says so:** its box turns blue and counts down.
- **Vaults have no colors.** They were tried on this design and taken off: they
  competed with the blue and said nothing a name doesn't. The API still
  accepts and keeps `color`, so its clients keep working and nobody's data is
  dropped.
- **Light and dark** are the same shapes, and the theme still follows the
  device.

DESIGN.md has the details, and replaces the earlier one.

## Consequences

- Pages are longer. Less fits on a screen than before.
- The color someone chose for a vault is no longer shown.
- Emails have the same colors written into their template, and change by hand.
