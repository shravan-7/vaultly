---
name: Vaultly
description: Kept Quietly — a secrets platform whose every surface is a calm registry on charcoal (or quiet paper), led by a pastel sage accent, and whose one motion moment is the reveal.
colors:
  # Dark theme (primary) — charcoal ground, pastel accents
  background: "#101318"
  panel: "#14171C"
  card: "#181C22"
  foreground: "#E9EBEE"
  muted-foreground: "#A0A8AE"
  faint: "#8B939C"
  sage: "#A8C5AB"
  sage-fill: "#A8C5AB"
  sage-fill-hover: "#B7D1BA"
  sage-ink: "#131A14"
  sage-wash: "rgba(168,197,171,0.12)"
  sage-line: "rgba(168,197,171,0.38)"
  lavender: "#B6AEDE"
  lavender-wash: "rgba(182,174,222,0.11)"
  warning: "#D9AC62"
  error: "#D98A90"
  # Light theme — quiet warm paper, chroma-carrying accents, ink pill
  light-background: "#F6F6F2"
  light-panel: "#EAEAE4"
  light-card: "#FFFFFF"
  light-foreground: "#23282E"
  light-muted-foreground: "#4D555E"
  light-faint: "#606A73"
  light-sage: "#2F6A3E"
  light-sage-fill-hover: "#9BBFA0"
  light-sage-wash: "rgba(47,106,62,0.12)"
  light-sage-line: "rgba(47,106,62,0.30)"
  light-sage-pill: "#1F3324"
  light-sage-pill-foreground: "#CFE6D1"
  light-sage-pill-hover: "#2A4231"
  light-lavender: "#675F9F"
  light-warning: "#8A5A0C"
  light-error: "#B0464E"
typography:
  scale:
    microcap: "13px"
    data-sm: "12px"
    data: "12.5px"
    data-lg: "13px"
    body: "15px"
    body-lg: "17px"
  display:
    fontFamily: "Inter, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "clamp(2.25rem, 3.4vw, 3.6rem)"
    letterSpacing: "-0.03em"
  headline:
    fontFamily: "Inter, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "clamp(1.875rem, 3.2vw, 2.25rem)"
    letterSpacing: "-0.02em"
  body:
    fontFamily: "Inter, system-ui, sans-serif"
    fontWeight: 400
    fontSize: "15px"
    lineHeight: 1.625
  microcap:
    fontFamily: "Inter, system-ui, sans-serif"
    fontWeight: 500
    fontSize: "13px"
  data:
    fontFamily: "Geist Mono, ui-monospace, monospace"
    fontWeight: 400
    fontSize: "12.5px"
    fontVariantNumeric: tabular-nums
rounded:
  control: "8px"
  card: "12px"
  overlay: "12px"
  avatar-full: "9999px"
spacing:
  xs: "6px"
  sm: "12px"
  md: "20px"
  lg: "40px"
  xl: "96px"
components:
  button-primary:
    backgroundColor: "{colors.sage-fill}"
    textColor: "{colors.sage-ink}"
    rounded: "{rounded.control}"
    height: "40px"
    padding: "0 16px"
  button-primary-hover:
    backgroundColor: "{colors.sage-fill-hover}"
  button-outline:
    backgroundColor: "transparent"
    textColor: "{colors.foreground}"
    rounded: "{rounded.control}"
    height: "40px"
    border: "1px solid border token"
  card:
    backgroundColor: "{colors.card}"
    rounded: "{rounded.card}"
    border: "1px solid border token"
  opened-value:
    backgroundColor: "{colors.panel}"
    borderColor: "{colors.sage-line}"
    rounded: "{rounded.control}"
---

# Design System: Vaultly

## Overview

**Creative North Star: "Kept Quietly"**

Vaultly's interface is a calm registry. The ground is charcoal (or quiet paper in the light variant); surfaces are flat hairline cards; and exactly one accent family — sage — carries interaction (the primary pill, selection, focus). A second pastel, lavender, whispers where information needs a mark ("open recorded", the production environment). State is **quiet text labels in the state's color** — never dots, never stamps. The whole page is still unless something genuinely happens, and when it does — a secret revealed — the product shows its thesis in one authored motion: values fade in behind a soft sage dawn, a thin line counts down to the re-seal, and the open is already recorded in the ledger.

The system refuses both the SaaS-default look (gradient heroes, icon-in-tinted-square bento grids, full-accent bands) and the previous "Security Envelope" vocabulary (hatches, stamps, perforations, torn edges, evidence seals). Pastels are quiet by volume: they appear as fills on the one primary control, as 10–12% washes, and as 38–45% lines — never as floods.

**Key Characteristics:**

- Two themes, one shape: dark pastel (charcoal ground) is primary; quiet paper (light) is its structural twin — the same _relationships_ (lead color leads, two-step grays, lit edges), with tokens translated for paper: warm ground, stronger-chroma accents, an ink pill, borders that bridge card→page instead of outlining
- One lead pastel (sage) for interaction, one support pastel (lavender) for informational marks; semantics (warning amber, error red) ride on quiet text
- Status is words in color — "expires in 3 days", "revoked", "open recorded" — no indicator dots anywhere
- Flat surfaces: hairline borders, near-zero shadows; depth only on floating chrome (menus, modals, toasts)
- Airy, calm density: roomy rows, mono only for data, Inter everywhere else
- One motion moment in the whole product: the reveal

## Theming

Dark is the default ground, but the app follows the OS preference: an inline script in the root layout resolves `localStorage["vaultly.theme"]` (falling back to `prefers-color-scheme`) and sets the `dark` class on `<html>` before first paint — no flash. The choice control — one pill showing System / Light / Dark simultaneously, the worn segment reading in the sage wash — sits in the console's user menu; the command palette keeps a quick light/dark flip. "System" is stored as the key's absence, so the OS preference keeps deciding live. All colors are CSS variables that flip with the class; components consume semantic utilities (`bg-card`, `text-muted-foreground`, `border-border`) and never branch on theme.

## Colors

Tokens live in `apps/web/app/globals.css` (`:root` light, `.dark` dark). Contrast is checked per theme: every text token passes AA (4.5:1) on its ground — including `faint`, which carries captions, times, and counters — and on the washes they sit over. `color-scheme` rides both classes, so native widgets (form controls, date pickers, scrollbars) follow the world. Focus outlines, text selection, and dialog scrims are tokens too: solid sage and a paper-wash selection on light, the pastel line and pastel fill on dark; scrims are a soft 35% ink on paper and 60% black on charcoal. Chrome's autofill yellow is overridden with the input token on both.

### The lead pastel — sage

- **Sage pill** (the primary action's fill): each theme's extreme object — the pastel `#A8C5AB` on charcoal (the lightest large thing on screen) and the deep `#1F3324` ink pill on paper (the darkest). Always paired with its foreground (`#131A14` ink / `#CFE6D1` mint). Buttons and only buttons take the pill; badges and meters stay pastel.
- **Sage fill** (`#A8C5AB` in both themes): selection chips, avatars, the countdown line, strength meters, the pending count. Always paired with **sage ink** (`#131A14`) text — the pastel never carries light text.
- **Sage** (the text/icon tone): `#A8C5AB` on dark, `#2F6A3E` on paper — same hue as the fill, twice the chroma, so the lead still reads green (not olive) at AA (≥4.5 on white, on the wash, on the pill). Links, active nav, "recorded" marks, focus borders.
- **Sage wash** (12% both themes, the light tint built from the stronger sage): selection backgrounds, the active nav row, quiet badges.
- **Sage line** (38% / 45%): focus rings, the opened-value's border, underlines.

### The support pastel — lavender

`#B6AEDE` dark / `#6F66AD` light. Informational only: the "open recorded" mark, the production environment badge, informational audit tones. Never interactive, never a fill.

### Neutrals

Dark: ground `#101318`, panel `#14171C` (chrome: sidebar, popovers, inputs), card `#181C22`, text `#E9EBEE` / `#A0A8AE` / `#6B7379`, hairlines `rgba(233,235,240,.075)` and `.045`.
Light: ground `#F3F4F6`, panel `#EAECF0`, card `#FFFFFF`, text `#23282E` / `#5A626A` / `#8F979F`, hairlines `rgba(35,40,46,.11)` and `.065`.

### States

One color per meaning, both themes: **success = sage** (the record color), **warning = amber** (`#D9AC62` / `#9A6F1F`), **error = soft red** (`#D98A90` / `#B0464E`), **info = lavender**. Washes exist for warning and error at 8–12%.

### Named Rules

**The One Green Rule.** Sage is both the brand pastel and the positive semantic. There is no second green — if it's calm and good, it's sage.
**The Quiet State Rule.** State is expressed as quiet text in the state's color — lowercase, often mono. Dots, lamps, stamps, and icon badges are violations; the words carry the meaning, the color carries the state.
**The Pastel Volume Rule.** Pastels appear as: one fill (primary buttons, avatars), washes at ≤12%, lines at ≤45%. A pastel panel background or gradient is a violation.

## Typography

**Display/Body Font:** Inter (`--font-inter`, via next/font)
**Data Font:** Geist Mono (`--font-geist-mono`, via next/font)

**Character:** a modern grotesk at calm weights (500/600 — never 700+) beside a workhorse mono for measured facts and secret values. No small spaced capitals: labels are plain words in plain case. 12px is the floor, for marks beside a name; anything to be read is 13px or more.

### Hierarchy

- **Display** (600, clamp to 3.6rem, −0.03em, balanced, ≤14ch): one per page.
- **Headline** (600, clamp to 2.25rem, −0.02em, balanced, ≤20ch).
- **Body** (400, 14–18px, line-height 1.6, muted-foreground): prose, ≤52ch.
- **Label** (500, 13px, foreground): above a field, in sentence case. **Caption** (`.microcap`, 500, 13px, faint): column heads and small group names. No kicker directly above an h1/h2; body copy wraps with `text-wrap: pretty`.
- **Data** (mono 400, 11–13px, tabular-nums): values, serials, times, counts, code.

### Named Rules

**The Measured Mono Rule.** Counts, times, versions, secret values, codes and keys are Geist Mono with tabular numerals. Names, choices, searches and messages are Inter, in fields and menus too (`fieldStyles`; `codeFieldStyles` for values, codes and addresses). Prose in mono is a violation.
**The Calm Weight Rule.** Headings stop at 600; UI text at 500. Heavy weights shout, and this world whispers.

## Layout

Console: a 264px (collapsible to 64px) sidebar on the panel, with no line beside it: workspace switcher, notifications and rail control in one row, search, destinations, the vaults by name, settings and the session at the foot. The page is a raised sheet on the same panel (8px gutter, 14px corners, a hairline), and its sticky 56px bar says where you are (a trail, or the tabs of an area) and holds the page's buttons. Below 1024px the page fills the screen and the sidebar is a drawer (ADR-101). Content columns cap at 6xl for working pages, and a page for one thing may be narrower; page rhythm 20–32px padding. Rows are roomy (36px nav, 44–56px list rows) — the density is deliberately airy.

## Elevation & Depth

One shadow role: the soft lift (`--elev`: `0 14px 44px -18px` black at 55% dark / `0 12px 36px -20px` at 25% light), on floating chrome only — menus, modals, toasts, command palette. Everything else is flat and separated by hairlines. A card casting a shadow to "pop" is a violation; cards are flat by definition.

## Shapes

Crisp minimal radii, near-flat surfaces: **8px** controls (buttons, fields, chips, rows), **12px** cards and list containers, **12px** overlays, **14px** the page's sheet. Avatars and the mark are fully round (9999px) — the only round objects. No cut corners, no stamped rotations, no perforations.

## Motion

**One authored moment: the reveal.** Values fade in and rise (`reveal-dawn`, 0.45s) while a translucent sage wash sweeps across them once (`dawn-sweep`, 0.8s); while open, a thin sage line drains toward the re-seal and the "open recorded" mark sits in lavender. Nothing else in the product moves for decoration — hovers are color-only transitions; the rail's width change (200ms) is its own functional exception. `prefers-reduced-motion` flattens everything, including the reveal.

## Components

### Buttons (`components/app/styles.ts`)

- **Primary:** sage fill, sage ink text, 8px radius, 40px height. Hover brightens the fill — never scales, never glows.
- **Outline:** hairline border, transparent ground, hover washes `muted`. Never a filled neutral button.
- **Ghost:** muted text, hover wash. Row and menu actions.
- **Danger:** 40% error border, error text, hover error wash. Reserved for irreversible confirmations.

### Surfaces

- **Cards** (`bg-card`): 12px radius, hairline border, flat, on every page. A list or a table is a card whose rows are split by `border-subtle`; its column heads have no fill of their own.
- **Panels** (`bg-panel`): the sidebar and the ground under the page's sheet, popovers, inputs — one step off the ground.
- **Inputs:** `--input` ground with a `--field` border, which shows on a white card, and a sage border in focus.
- **Menus, checkboxes and radios** are the browser's own elements, styled in `globals.css`: they keep the keyboard, phones' own pickers and forced colors. Don't build one from divs.

### Long registries

Two pagination dialects, chosen by volume, and no third: the **secrets** list (the high-volume registry) loads pages as the end scrolls into view; the **vaults** and other low-volume lists page behind a quiet **Show more** row. Both count honestly ("N of M") and both end with a word, not a spinner.

### Shared pieces

- **Tabs** (`tabBar`, `tabStyle`): a line under the chosen one. Which one is chosen lives in the address.
- **Person:** initials and a name, with the address and what else matters under it. Never a bare email address when there's a name.
- **Mark:** one small word beside a name ("You", "Production", "current"), on a wash of its tone.

### Signature components

- **The opened value** (`OpenedSheet` / `.dawn-sweep`): panel ground, sage-line border, mono values, countdown line, "open recorded" mark. The product's thesis in one component.
- **The dashboard card** (ADR-093): 12px radius, a 15px title, rows split by hairlines. Each row is a title with a detail under it, a mono status (amber soon, red late) and its buttons. The dashboard is 1360px wide at most, wider than other pages.
- **The meter** (dashboard, Security): "7 of 9" in mono with a 6px sage bar under it and the gap in words. Never a score, and never color alone.
- **The chart** (dashboard, Activity): one measure at a time, thin bars in `--bar` (3:1 on the card), hairlines at the top and half, mono labels. The line above reads out the day under the pointer. The numbers are in a table for screen readers.
- **Status labels**: quiet mono words in the state's color (`expires in 3 days`, `revoked`, `waiting`).
- **Vault badges** are identity, never state: six muted tones (indigo, lavender, rose, steel, umber, slate) — no green (sage owns it), no amber (warning owns it), no red (error owns it).
- **Sage mark** (`public/logo.svg`, `.sage-avatar`): round pastel chip with the ink V; avatars reuse it for initials.

## Assets

All rasters are self-authored: the mark is a hand-written SVG (`public/logo.svg`), and `app/icon.png`, `app/apple-icon.png`, `app/favicon.ico` are rendered from it with `rsvg-convert`/ImageMagick. No third-party imagery exists in the product.

## Do's and Don'ts

### Do:

- **Do** express state as quiet text labels in the state's color — the words carry meaning, the color carries state.
- **Do** keep data in Geist Mono with tabular numerals, prose in Inter, ≤52ch.
- **Do** support both themes via semantic tokens only; never branch on `dark` in component code.
- **Do** label all demonstration data as synthetic, in a visible caption.
- **Do** let the reveal be the only motion, and keep it honest: countdown, self-seal, recorded.

### Don't:

- **Don't** add indicator dots, lamps, stamps, or icon-state badges — that vocabulary is retired.
- **Don't** flood with pastel: no pastel panels, no gradient _fills_, no full-accent bands; washes ≤12%, lines ≤45%. One exception is sanctioned: a single ambient radial wash per page may sit behind the hero or the close (sage or lavender, ≤12% alpha, fading to transparent within ~700px) — the calm equivalent of a spotlight, never a band.
- **Don't** exceed 600 heading weight, or put shadows on non-floating cards.
- **Don't** invent customers, metrics, or compliance claims; no pricing — the product is open source with no live billing.
- **Don't** animate anything beyond the reveal (and the rail's functional width change); reduced-motion users must see nothing move.
