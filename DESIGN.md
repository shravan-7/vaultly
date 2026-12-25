---
name: Vaultly
description: Daylight — a bright, plain secrets app with one strong blue, large type and open sections, where finding a secret comes first.
colors:
  background: "#FFFFFF"
  side: "#FAFBFC"
  panel: "#FFFFFF"
  card: "#FFFFFF"
  foreground: "#14161B"
  muted-foreground: "#555B67"
  faint: "#636A77"
  border: "#E3E5EA"
  field: "#C9CDD6"
  brand: "#1D4ED8"
  brand-wash: "#EAF0FF"
  brand-line: "#B9CBFA"
  primary: "#1D4ED8"
  primary-hover: "#1A44BD"
  primary-foreground: "#FFFFFF"
  warning: "#8F5200"
  warning-wash: "#FDF1DC"
  error: "#B3261E"
  error-wash: "#FDECEA"
  dark-background: "#0F1115"
  dark-side: "#13161A"
  dark-panel: "#191C22"
  dark-card: "#14171C"
  dark-foreground: "#EFF1F5"
  dark-muted-foreground: "#A3A9B6"
  dark-faint: "#8E95A3"
  dark-border: "#272B33"
  dark-field: "#434956"
  dark-brand: "#8FB0FF"
  dark-brand-wash: "#1A2542"
  dark-brand-line: "#38508C"
  dark-primary: "#8FB0FF"
  dark-primary-hover: "#A6C0FF"
  dark-primary-foreground: "#0C1530"
  dark-warning: "#F0BE72"
  dark-warning-wash: "#33270F"
  dark-error: "#FF9D94"
  dark-error-wash: "#3A1A18"
typography:
  scale:
    xs: "13px"
    sm: "14px"
    base: "15px"
    lg: "17px"
    xl: "20px"
    2xl: "24px"
    3xl: "30px"
    4xl: "40px"
  display:
    fontFamily: "Instrument Sans, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "40px (30px on a phone)"
    letterSpacing: "-0.03em"
  headline:
    fontFamily: "Instrument Sans, system-ui, sans-serif"
    fontWeight: 600
    fontSize: "20px"
    letterSpacing: "-0.01em"
  body:
    fontFamily: "Instrument Sans, system-ui, sans-serif"
    fontWeight: 400
    fontSize: "15px"
  data:
    fontFamily: "JetBrains Mono, ui-monospace, monospace"
    fontWeight: 400
    fontSize: "15px"
rounded:
  mark: "6px"
  small: "8px"
  control: "10px"
  box: "14px"
  panel: "16px"
  avatar: "9999px"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primary-foreground}"
    rounded: "{rounded.control}"
    height: "44px"
    padding: "0 16px"
  button-primary-hover:
    backgroundColor: "{colors.primary-hover}"
  button-outline:
    backgroundColor: "{colors.card}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.control}"
    height: "44px"
    border: "1px solid field token"
  table:
    backgroundColor: "{colors.card}"
    rounded: "{rounded.box}"
    border: "1px solid border token"
  opened-value:
    backgroundColor: "{colors.card}"
    borderColor: "{colors.brand}"
    rounded: "{rounded.panel}"
---

# Design System: Vaultly

## Overview

**Name: "Daylight"** (ADR-102)

Vaultly is an app people open for a minute, to find one secret and go. So the
page is bright and plain, the type is large, and there is one color that
means "you can press this": blue. The first thing on Home is a search field.

What it looks like:

- White pages and near-white sidebar. The dark theme has the same shapes.
- One blue, for what can be pressed and what is chosen. Nothing else is blue.
- Large titles, 15px text, 44px controls.
- Sections lie open on the page. Only a table has a box around it.
- One thing moves: values, when they're opened.

## Theming

The theme follows the device until someone chooses. A script in the root
layout reads `localStorage["vaultly.theme"]` and sets the `dark` class on
`<html>` before the first paint. "System" is stored as no key at all. Every
color is a CSS variable that changes with the class. Components use the names
(`bg-card`, `text-muted-foreground`, `border-border`) and never ask which theme
it is.

## Colors

The variables are in `apps/web/app/globals.css`: `:root` is light, `.dark` is
dark. Every text color reaches 4.5:1 on each ground it's used on.

- **Blue** (`brand`, `primary`): the main button, links, the chosen row, the
  line under the chosen tab, focus, and the border of an opened secret.
- **Blue wash** (`brand-wash`): behind the chosen row or choice, initials, and
  the first line of an opened secret.
- **Text:** `foreground` for what matters, `muted-foreground` for what helps,
  `faint` for placeholders and marks that can be missed.
- **Lines:** `border` between things, `field` around what can be typed in or
  pressed.
- **Amber** (`warning`): something runs out or waits. **Red** (`error`):
  something failed, or can't be undone. Each has a wash.

There is no green. Something that's fine needs no color.

Vaults have no colors. The API still keeps one for each vault, and the app
doesn't show or change it.

A state is always said in words. Color only makes the words easier to find.

## Typography

**Instrument Sans** for everything that's read. **JetBrains Mono** for what's
compared character by character: secret values, codes, keys, addresses. Names,
counts and dates are not mono.

- **Page title** (`h1`): 40px, 30px on a phone, weight 600. Under it, one line
  at 17px, muted.
- **Section** (`h2`): 20px, weight 600. **Part of a section** (`h3`): 17px.
- **Text:** 15px. **Details and column names:** 14px (`.microcap` for the name
  of a small group). **Marks:** 13px, and nothing is smaller.
- Weights are 400, 500 and 600.
- Nothing small stands above a title. A label goes under it, or beside it.

`globals.css` styles `h1` to `h4`, so a heading needs no classes.

## Layout

- **Sidebar:** 272px, folds to a 73px rail. The workspace, search and
  notifications, "New secret", the four places to go, the vaults, then
  settings and you (ADR-101). Below 1024px it's a menu.
- **Page:** up to 1256px wide. At the top a trail, or the tabs of the area;
  then the title with the page's buttons beside it.
- **Between sections:** 48 to 56px. **Between a title and its list:** 12px.
- **A page with a side column** (a secret): 320px beside it, 56px apart. Below
  1280px it goes underneath.

## Boxes

A box needs a reason. These have one:

- **A table:** 14px corners, and a header row on a soft ground.
- **A secret's values:** 16px corners, blue when open.
- **Something to choose or press as a whole:** a secret on Home, a kind of
  secret, a workspace.
- **An empty page,** and what floats: menus, dialogs, messages.

Everything else is an open section: a heading, a line, its rows with a line
between them. A box never goes inside a box.

Only what floats has a shadow (`shadow-card`), and the bar over ticked rows.

## Motion

Only the reveal: the values fade in (`.reveal`) while a blue light crosses them
once (`.reveal-sweep`). Colors change on hover without moving anything. People
who ask for less motion see none.

## Components

### Controls (`components/app/styles.ts`)

- **Primary:** blue, 44px, 10px corners. One on a page.
- **Outline:** a `field` border. **Ghost:** no border, for rows. **Danger:** a
  red border and red text, for what can't be undone.
- **Fields** are 44px with a `field` border, blue in focus. Use `fieldStyles`,
  or `codeFieldStyles` for a value or a code.
- **Menus, checkboxes and radios** are the browser's own, styled in
  `globals.css`. Don't build one from divs.

### Shared pieces

- **`Section`, `ListRow`, `rowList`, `Note`, `MoreLink`** (`section.tsx`): an
  open section and its list.
- **`tabBar`, `tabStyle`:** tabs. **`chipStyle`:** a choice among a few, below
  a page's tabs. Two rows of tabs never follow each other.
- **`selectionBar`:** what can be done with the ticked rows.
- **`Person`:** initials, a name, and the rest under it.
- **`Mark`:** a small word beside a name ("You", "Owner", "Current").
- **`EmptyState`, `LoadError`, `Loading`:** nothing there, it failed, it's
  coming.

### Tables

The secrets and the vaults are lists that take the shape of a table where
there's room, with a grid whose columns line up from row to row. On a small
screen each row folds and the rest goes under the name. The whole row opens
the secret; the buttons in it lie above that link. The secrets load more as
the end comes into view, and other lists have "Show more".

### A secret's values (`values-panel.tsx`, `opened-sheet.tsx`)

The first line says "Secret values are hidden" with a Reveal button, or "Open. Hides
in 60 seconds." with a Hide button. Open, the border and that line are blue, so
that anyone at the desk can tell a secret is on the screen. Each value has its
own copy button.

### The chart on Home

One measure at a time, thin blue bars, and the busiest day or the one under the
pointer in full color. The numbers are in a table for screen readers.

## Emails

`apps/api/internal/mail/templates/layout.html.tmpl` has the light theme's
colors written out, since a mail program knows no variables.

## Assets

The mark is `apps/web/public/logo.svg`. The icons are made from it with
`rsvg-convert` and ImageMagick. There are no pictures from anyone else.

## Don't

- Don't use blue for something that can't be pressed or isn't chosen.
- Don't put a colored line along one side of a box.
- Don't use gradients, glows, or shadows on what doesn't float.
- Don't say a state with a color or an icon alone.
- Don't write numbers, customers or claims that aren't true.
