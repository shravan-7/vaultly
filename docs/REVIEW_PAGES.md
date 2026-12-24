# Page-by-page review

**Date:** 2026-12-24, on `40d497c`
**Follows:** [REVIEW_WEB.md](REVIEW_WEB.md), whose faults and missing features are done. This one asks what
each page should show and do, and how it should look now that the dashboard has been redesigned (ADR 093).

How it was done: a workspace with six vaults, 12 secrets, five people, a group, a service account, share
links and requests. Every page opened as the owner, in the light theme, at 1440 and 390 px; seven of them as a
member in the dark theme; the signed-out pages at 1440 px. The code of the main screens was read. Not covered:
Safari and Firefox, a real screen reader, a share link that opens, and a webhook's own page.

**Size:** S = the page only, M = several parts, L = needs the API too.

**Done so far:** E1–E7, P1–P9, P11–P15, P19, P20, P23 and P24.

## On every page

| # | Finding | Change | Size |
| --- | --- | --- | --- |
| E1 | Two looks. The dashboard has white cards and 15px titles; other pages draw outlines on the bare background, with three corner sizes. | One card, one list and one table, used everywhere. | M |
| E2 | Menus, checkboxes and date fields are the browser's own, and names and choices are in the code font. | Our own select and checkbox. The code font only for values, codes and counts. | M |
| E3 | Field labels are small spaced capitals ("VAULTS THEY CAN OPEN WHEN THEY JOIN"). | Plain labels. | S |
| E4 | Ten links in one flat list in the sidebar. Expiring secrets isn't there at all. | Groups: secrets, sharing and access, review. Add Secrets and Expiring. | S |
| E5 | People are bare email addresses, some cut off. | Initials and a name, with the address under it. | M |
| E6 | Tabs look like buttons, and look different from page to page. | One set of tabs, kept in the address. | S |
| E7 | On a phone, Access is 8 px and Workspace settings 13 px wider than the screen. | Fix both. | S |

## Secrets

| # | Page | Finding | Change | Size |
| --- | --- | --- | --- | --- |
| P1 | *Missing* | No page lists secrets from every vault. You have to know the vault, or search. | A Secrets page: all you can open, with the same filters, sorting and favorites. | L |
| P2 | Vaults | A name, a count and a creation date. Nothing says which vault matters. | People who can open it, what's expiring, last activity; sort by those; pin vaults. | L |
| P3 | Vault | Seven controls in one row squeeze the search. Access is below every secret, so 200 secrets hide it. | Tabs: Secrets, Access, Activity. One main button, the rest in a menu. | M |
| P4 | Vault | Rows can only be opened. Copying a password takes a page load. | Copy, favorite and share from the row. | M |
| P5 | Secret | One narrow column; facts run together in a line; nothing says who opened it or who can. | Values on the left; details, who can open it and recent activity on the right. | L |
| P6 | Secret | Version history always shows a search with three fields, even for one version. | Show it once there are enough versions to search. | S |
| P7 | Secret | "OTHER" is shown as if it were an environment. | Show nothing. | S |
| P8 | New, edit | Box titles sit on the border. Save is at the end of a long page. | Cards, and a bar with Save that stays in view. | M |
| P9 | Import | The label says ".ENV FILE FILE", help text shows raw backticks, and the button offers "Import 0 secrets". | Correct them, and take a file dropped on the page. | S |

## Sharing and access

| # | Page | Finding | Change | Size |
| --- | --- | --- | --- | --- |
| P10 | Share links | The button says "Open vaults". You can't make a link here, search, or see who made one. | "New link" that asks for the secret; search; who made it; views at a glance. | M |
| P11 | Access | A list of single grants. "What can Jonas open?" and "who opens Production?" both need a filter. | By person and by vault, each opening to its grants. | L |
| P12 | Access | You can't grant from here, and permanent access offers "Extend". | "Grant access" for several people and vaults at once; "Change" instead of "Extend". | M |
| P13 | Access requests | Once decided, a request is gone for the people who decide. | A list of decisions: who, when, and why. | M |

## Review

| # | Page | Finding | Change | Size |
| --- | --- | --- | --- | --- |
| P14 | Audit log | Six columns, the last cut off at 1280 px; on a phone only two fit. Full dates repeat on each row. | A sentence per entry, grouped by day: "Jonas Weber opened Postgres primary, 11:10". The rest in a side panel. | M |
| P15 | Audit log | Raw words: `secret_request`, "1 views". No quick periods; can't follow one secret. | Plain words; today, 7 and 30 days; filter by secret, vault or person. | M |
| P16 | Health | A list with no way to act on it, and no idea how bad it is overall. | Counts at the top, by kind; "Change it" on each row; filter by vault. | M |
| P17 | Expiring | Only 7 days or expired. No action. | 7, 30 and 90 days; extend or change from the row, one or several. | M |
| P18 | Trash | No search, one at a time, and nothing can be deleted before its time. | Search; restore several; delete for good, for owners and admins, with the name typed. | L |
| P19 | What someone knows | Good, but reached by one quiet link in the audit log. | Link it from the person everywhere; let them be picked by name. | S |

## Settings and admin

| # | Page | Finding | Change | Size |
| --- | --- | --- | --- | --- |
| P20 | All settings | Every page is titled "Settings", above eight unsorted sections. On a phone the strip hides the current one. | Each page its own title; "Your account" and "Workspace" apart; scroll to the current one. | S |
| P21 | Members | The invitation form takes the top half every time. | An "Invite" dialog for several addresses at once; people first. | M |
| P22 | Members | Doesn't say who is active or which groups they're in. | Last active, groups, and a filter for people without two-factor. | L |
| P23 | Service accounts | Vaults can't be granted on its own page, though a new account needs that first. | Grant and revoke there. | M |
| P24 | Profile | The theme is only in the user menu. | An Appearance section. | S |
| P25 | Workspaces | Doesn't say your role or how many people are in each. | Both, and cards in place of the table. | L |
| P26 | Instance admin | Five lines per account: 100 accounts is a very long page. Jobs show codes such as `0 2 * * *`. | One row each, opening to the rest; "every night at 02:00". | M |

## Signed-out pages

| # | Page | Finding | Change | Size |
| --- | --- | --- | --- | --- |
| P27 | Sign in, sign up | Clear and complete. Slogans in capitals wrap onto a second line. | The new labels, and one plain line. | S |
| P28 | Shared and sent secrets | Share the old card. | The new card. | S |

## What stays

The colors, the calm look, the reveal and its countdown, the wording of confirmations, and Security and
Notifications settings apart from their controls.

## Order

Each is one pull request, or two where the API changes a lot.

1. **The base:** E1–E7, P20, P24.
2. **Secrets page and vaults:** P1, P2.
3. **Vault page:** P3, P4.
4. **Secret page and forms:** P5–P9.
5. **Audit log:** P14, P15, P19.
6. **Access and requests:** P11–P13, P23.
7. **Share links, health, expiring, trash:** P10, P16–P18.
8. **Members, workspaces, admin, signed-out pages:** P21, P22, P25–P28.
