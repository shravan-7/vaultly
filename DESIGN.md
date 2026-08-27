---
name: Vaultly
description: The Security Envelope — a secrets platform whose every surface is sealed mailing stock, and whose opened secrets read as evidence.
colors:
  ink:
    value: "oklch(0.2091 0.0104 268.24)"
  ink-2:
    value: "oklch(0.2435 0.0141 267.03)"
  cream:
    value: "oklch(0.9685 0.0041 120.89)"
  cream-2:
    value: "oklch(0.9346 0.0081 113.9)"
  seal-indigo:
    value: "oklch(0.4328 0.1356 265.57)"
  seal-indigo-bright:
    value: "oklch(0.5495 0.1409 265.89)"
  stamp-red:
    value: "oklch(0.5397 0.1829 31.22)"
  stamp-red-ink:
    value: "oklch(0.6861 0.1666 31.77)"
  stamp-red-print:
    value: "oklch(0.45 0.17 31.22)"
typography:
  scale:
    micro: "9px"
    stamp: "10px"
    caption: "11px"
    caption-2: "11.5px"
    data-sm: "12px"
    data: "12.5px"
    data-lg: "13px"
    body: "15px"
    body-lg: "17px"
  display:
    fontFamily: "Geist Sans, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "clamp(2.25rem, 3.4vw, 3.6rem)"
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Geist Sans, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "clamp(1.875rem, 3.2vw, 2.25rem)"
  body:
    fontFamily: "Geist Sans, system-ui, sans-serif"
    fontWeight: 400
    fontSize: "15px"
    lineHeight: 1.625
  label:
    fontFamily: "Geist Mono, ui-monospace, monospace"
    fontWeight: 400
    fontSize: "11px"
    letterSpacing: "0.22em"
  data:
    fontFamily: "Geist Mono, ui-monospace, monospace"
    fontWeight: 400
    fontSize: "12.5px"
    fontVariantNumeric: tabular-nums
rounded:
  sm: "2px"
  seal-full: "9999px"
spacing:
  xs: "6px"
  sm: "12px"
  md: "20px"
  lg: "40px"
  xl: "96px"
components:
  button-seal:
    backgroundColor: "{colors.seal-indigo}"
    textColor: "{colors.cream}"
    rounded: "{rounded.sm}"
    height: "56px"
    padding: "0 36px"
  button-seal-hover:
    backgroundColor: "{colors.seal-indigo-bright}"
  button-outline-ink:
    backgroundColor: "transparent"
    textColor: "{colors.cream}"
    rounded: "{rounded.sm}"
    height: "48px"
    border: "1px solid rgba(244,245,242,0.4)"
  card-certificate:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.cream}"
    rounded: "{rounded.sm}"
    padding: "32px"
  field-cream:
    backgroundColor: "{colors.cream}"
    textColor: "{colors.ink}"
    rounded: "{rounded.sm}"
    padding: "20px"
---

# Design System: Vaultly

## Overview

**Creative North Star: "The Security Envelope"**

Vaultly's interface is tamper-evident mailing stock. The page ground is ink navy printed with a fine diagonal crosshatch — the security tint inside a courier envelope — and every region is either sealed (hatch over ink) or opened (a flat cream sheet). There is no third, neutral surface: a visitor can classify any region at a glance as sealed or opened, which is the product's entire thesis made visible. Opened content is the product's proof, sealed content is its promise, and the red stamp ink marks only what is irreversible.

Density is documentation-grade: mono for everything measured (fields, values, timestamps, ledger rows, prices), one grotesk for prose. The system refuses the SaaS defaults — no badge-plus-gradient hero, no icon-in-tinted-square bento, no full-accent CTA band — in favor of postal artifacts: evidence seals, VOID stamps, perforations, registry postmarks.

**Key Characteristics:**
- Two-state surfaces only: sealed hatch (ink ground) or opened cream — never a neutral in between
- Ink navy field carries the page; cream appears only where a secret has been opened
- Red is reserved for irreversible facts (revocations, openings logged, VOID); it never decorates
- Mono carries all data; the grotesk carries only prose
- Sharp 2px corners throughout — envelopes are cut, not molded

## Colors

A restrained postal palette: one ground, one opened field, one seal blue, one stamp red. Authored in OKLCH (ink/indigo hue ≈ 268, cream ≈ 120, red ≈ 31); values are browser-exact.

### Primary
- **Seal Indigo** (oklch(0.4328 0.1356 265.57)): the federal-seal blue of certified mail. Primary actions (evidence-seal buttons), the Pro certificate's frame and fill, positive ledger states. Hover brightens to oklch(0.5495 0.1409 265.89); it darkens, never glows.
- **Stamp Red** (oklch(0.5397 0.1829 31.22)): irreversible ink. VOID stamps, revoked rows, "opening logged" marks, correction-red leak labels. Text-bearing red lightens to oklch(0.6861 0.1666 31.77) for contrast at small sizes; the border stays oklch(0.5397 0.1829 31.22). On cream sheets the same ink darkens to Red Print (oklch(0.45 0.17 31.22), `--env-red-print`) so small correction text holds 4.5:1 on the opened field.

### Neutral
- **Ink** (oklch(0.2091 0.0104 268.24)): the envelope stock and page ground. Slightly blue, never pure black.
- **Ink Deep** (oklch(0.2435 0.0141 267.03)): one step up for alternate sections and panels sitting on the ground.
- **Opened Cream** (oklch(0.9685 0.0041 120.89)): the unsealed sheet. Appears only where content has been deliberately opened — decrypted values, the leak demo, the encryption pipeline.
- **Cream Deep** (oklch(0.9346 0.0081 113.9)): inset fields inside opened sheets.

### Alpha Ladder
Opacity is drawn from a fixed ladder per stock — no ad-hoc alpha steps. On ink: cream at 8% (faint), 45% (dim), 70% (mid), 85% (strong). On cream: ink at 15% (faint), 40% (dim), 60% (mid), 85% (strong). Indigo contributes two: wash (14% on seal indigo, for certificate fills and quiet borders) and line (50% on bright, for underlines and rules). Exposed as Tailwind utilities (`text-env-cream-mid`, `border-env-ink-dim`, …) backed by `--env-*` tokens in globals.css.

### Named Rules
**The Two-Envelope Rule.** Every surface is sealed (hatch over ink) or opened (cream). A neutral panel on the navy ground, or a hatched panel on cream, is a system violation — the two-state logic is the design.
**The Irreversible Red Rule.** Red marks only what cannot be undone: revocations, VOID, logged openings. Red as decoration, emphasis, or a generic error accent empties the stamp of meaning.

## Typography

**Display Font:** Geist Sans (system-ui, sans-serif fallback)
**Body Font:** Geist Sans (system-ui, sans-serif fallback)
**Data/Label Font:** Geist Mono (ui-monospace, monospace fallback)

**Character:** A plain-spoken grotesk for prose and a workhorse mono for every measured fact — the pairing of a spec sheet, not a marketing site. The mono's uppercase microcaps with 0.22em tracking do most of the identity work.

### Hierarchy
- **Display** (600, ~3.6rem at desktop, tracking −0.03em, line-height 1.05): one per page; the offer, ≤13ch, balanced.
- **Headline** (600, clamp to 2.25rem, tracking −0.02em): section headings, ≤20ch, balanced.
- **Body** (400, 15–18px, line-height 1.625, rgba cream at 0.7–0.8): prose blocks, ≤52ch measure.
- **Label** (mono 400, 11px, 0.22em tracking, UPPERCASE): routing strips, evidence strips, fine print.
- **Data** (mono 400, 11–13px, tabular-nums): ledger rows, spec values, timestamps, plan figures.

### Named Rules
**The Measured Mono Rule.** If a value can be measured, counted, timestamped, or versioned, it is mono with tabular numerals. Prose in mono, or data in the grotesk, are both violations.

## Layout

A 1440-max documentation container (`max-w-7xl`, 16–24px gutts, 96px section rhythm). Sections alternate ink ground and ink-deep panels, each separated by a 1px cream-alpha rule (0.16) — never drop shadows between sections. Two-column splits favor 5/7 or 6/6 with 40–64px gaps. Mobile collapses to single column; the ledger grid drops its 9ch actor column below `sm` but keeps time, action, and state.

## Elevation & Depth

One shadow role only: raised paper. The three lifted artifacts (hero envelope, leak channel, pipeline sheet) share a single value — `0 24px 60px -24px rgba(0,0,0,0.7–0.8)` — a soft ambient occlusion as if the sheet lifts off the stock. Nothing else on the page casts: sections are separated by rules and hatch density, not depth.

### Shadow Vocabulary
- **raised paper** (`box-shadow: 0 24px 60px -24px rgba(0,0,0,0.8)`): only on artifacts presented as physical sheets opened off the page ground.

### Named Rules
**The Flat Stock Rule.** The page itself is flat printed stock. Depth exists only where a sheet is deliberately lifted for inspection; a card floating for emphasis alone is a violation.

## Shapes

Corners are cut, not molded: 2px radius everywhere (`rounded-sm`), including buttons, fields, certificates, and stamps. Seals are the one exception — the evidence seal is a fully round pill (9999px), referencing certified-mail seals. Perforations are 14px-period punched scallops. Stamps rotate −4°; postmarks −1.2° — hand-placed, never axis-aligned.

### Named Rules
**The Cut Corner Rule.** If it isn't round like a seal, it's 2px. Intermediate radii (8–16px "friendly" corners) belong to another product.

## Components

### Buttons
- **Shape:** primary CTAs are the round evidence seal (9999px pill — the system's one round object); all other buttons are 2px-cut rectangles, 48px height.
- **Primary (seal):** indigo fill (oklch(0.4328 0.1356 265.57)), cream text, 56px height, hover scale 1.02 — the certified-mail seal.
- **Secondary (outline):** 1px cream-alpha border (0.4), transparent ground, hover washes 8% cream. Never a filled neutral button. Standalone outlines run 48px; an outline seated beside a seal in a CTA pair runs 56px at 15px type, so the pair reads as one size.
- **Tertiary:** quiet underlined links, indigo decoration, 6px offset.

### Cards / Containers
- **Certificates** (plan cards): hatch-strong ground, 1px line border, 32px padding; the premium tier takes a 2px indigo border plus an inset 5px inner rule — a double-rule certificate frame. Ruled term/value stat-grids inside (mono, 2.5px row rhythm), never icon grids.
- **Opened sheets** (cream fields): cream ground, ink text, 20px padding, 1.5px ink-alpha inner border, raised-paper shadow.

### Signature Components
- **Evidence seal (`.env-seal`):** round pill, indigo radial sheen, cream text — the only round object in the system.
- **VOID stamp (`.env-stamp`):** 2px red border, red ink (oklch(0.6861 0.1666 31.77) text on oklch(0.5397 0.1829 31.22) border), −4° rotation, mono uppercase 0.18em tracking. Immutable semantics: once stamped, part of the record.
- **Tamper hatch (`.env-hatch` / `.env-hatch-strong`):** 1px cream-alpha diagonal crosshatch at 8–9px pitch over ink. The sealed-state material.
- **Postmark (`.env-postmark`):** rotated registry line with block rules above and below.
- **Ledger row:** mono grid (time / actor / action / state), sealed● / unsealed◉ states, VOID stamps for revoked rows.

## Do's and Don'ts

### Do:
- **Do** classify every new surface as sealed or opened before styling it — the two-state logic decides the materials.
- **Do** keep data in mono with tabular numerals, and prose in the grotesk, ≤52ch.
- **Do** use red only for irreversible facts, and stamp it rotated.
- **Do** label all demonstration data as synthetic, in a visible microcap line.

### Don't:
- **Don't** add a third surface state (neutral panel, blurred glass, or gradient wash) — sealed or opened, nothing between.
- **Don't** use the incumbent SaaS vocabulary this world replaced: gradient text, icon-in-tinted-square bento grids, badge-plus-hero templates, full-accent CTA bands.
- **Don't** invent customers, metrics, or compliance claims (no SOC 2 — none exists); evidence only.
- **Don't** round corners beyond 2px except the round evidence seal.
- **Don't** animate more than the single unseal moment (`.env-reveal`, 0.7s, reduced-motion-safe); nothing else on the page moves for decoration.
