# Review of the web app

**Date:** 2026-12-24, on `2176007`
**Since then:** every fault below is fixed and every missing feature is built, in the pull requests named.

How it was done: 23 pages opened as owner, member and viewer, in dark and light at desktop size and
in light at phone width, with axe's accessibility rules; the main tasks tried in a real browser; 130 extra
vaults added to see what breaks with size; and the code of the main screens read. Not covered:
Safari and Firefox, a real screen reader, printing, and every settings screen line by line.

**Priority:** 1 = wrong, lost work, or a security promise not kept; 2 = a standard practice missing;
3 = polish. **How it's known:** *seen* = happened in the running app; *code* = read in the source.

## Faults

| # | P | Finding | Known | Fix | Fixed in |
| --- | --- | --- | --- | --- | --- |
| F1 | 1 | Deleting a vault says "its secrets are gone". They stay in the database, encrypted, for good: the nightly purge only takes secrets that were trashed one by one. Nobody can restore them either. The same goes for a workspace's vaults. | code | Put the vault in the trash for `TRASH_RETENTION_DAYS`, let admins restore it, then purge it. | #266 |
| F2 | 1 | Sign-up says the password is "encrypted under this instance's key before it leaves the form". It isn't: it goes over HTTPS and is hashed on the server. | seen | Say what happens: "Stored only as a hash." | #265 |
| F3 | 1 | Unsaved work is lost without a question when you leave the secret form by the sidebar, search, the browser's Back, or "Change type". Only Cancel and the link at the top ask. | seen (sidebar, Change type) | One guard for every way out. | #265 |
| F4 | 1 | A click outside "Share link ready" closes it, and the link can't be shown again. | seen | Close only with Done or X until it's copied. Check the token and webhook-secret dialogs too. | #265 |
| F5 | 1 | Past 100 vaults, search (Ctrl+K) and the Access page's filter don't know the rest. With 133, searching "Production" found nothing. | seen | Search vaults on the server; a searchable picker. | #265 |
| F6 | 1 | Members, share links and access requests stop at one page of 100 with no way to the next. The people you can grant a vault to come from the same 100 members. | code | Paging, and search by name. | #267 |
| F7 | 1 | "Export CSV" on a vault makes an encrypted ZIP or a `.env` file, never a CSV. | seen | Call it "Export". | #265 |
| F8 | 2 | On a phone, Members and Workspaces are wider than the screen (73 and 162 px); the role menus are too narrow to read; a person's name on a vault's access list is cut to one letter. | seen | Cards instead of tables on small screens. | #267 |
| F9 | 2 | In the light theme the calendar icon on the secret's Expires field, and on the audit log's dates, is white on white. | seen (Expires) | Remove the fixed `color-scheme: dark`. | #265 |
| F10 | 2 | Arrow keys in search move the selection out of sight. | seen | Scroll it into view. | #265 |
| F11 | 2 | With no connection, Reveal says "Decrypting…" and nothing else. | seen | An offline message; fail instead of waiting. | #265 |
| F12 | 3 | Tabs for most settings and some admin pages say "Members", without "Vaultly". | seen | Keep the title template in those layouts. | #265 |
| F13 | 3 | Every page logs two warnings: `bluetooth` and `browsing-topics` aren't recognized in the Permissions-Policy header. | seen | Remove them. | #265 |

## Security habits

| # | P | Finding | Known | Fix | Fixed in |
| --- | --- | --- | --- | --- | --- |
| S1 | 1 | Opening a secret hides it again after 60 seconds. Editing it shows keys and notes in the clear for as long as the page is open. | seen | Mask long values until asked; hide them after some idle time. | #265 |
| S2 | 2 | Reveal shows every field at once, even to copy one, and with someone looking on. | seen | Copy without showing; reveal one field. | #269 |
| S3 | 2 | A copied secret stays on the clipboard. | code | Clear it after a while where the browser allows, and say so. | #269 |
| S4 | 2 | An unattended tab stays signed in; there's no idle lock. | code | An optional lock, set by the instance or workspace. | #269 |
| S5 | 2 | "Grant access" picks the first person and "Permanent" by default. | code | Nobody picked, and 7 days. | #265 |
| S6 | 2 | Password fields for stored secrets don't tell browsers and password managers to keep out, so they may offer to save them. | code | `new-password` and the managers' ignore attributes. | #265 |
| S7 | 2 | A share link carries its token in the path, so a reverse proxy's log can record it. The email links use the `#` part, which never leaves the browser. | code | Use `#` for new links; keep old ones working. | #269 |

## Accessibility

| # | P | Finding | Known | Fix | Fixed in |
| --- | --- | --- | --- | --- | --- |
| A1 | 2 | The dashboard's counts are marked up as an invalid list. | axe | Correct the markup. | #268 |
| A2 | 2 | The secret type buttons are announced as list items, not buttons. | axe | Plain buttons in a real list. | #268 |
| A3 | 2 | The secret form's errors aren't tied to their fields. | seen | `aria-describedby`, as sign-in has. | #268 |
| A4 | 2 | Copying, and the wait for a page's data, aren't announced. | code | A status message. | #268 |
| A5 | 2 | "Not available to your role" pages have no main heading; the search button's name doesn't include its visible text; two scrolling tables can't be reached by keyboard. | axe | Fix each. | #268 |
| A6 | 3 | Radio buttons made from plain buttons (share expiry, import format, export format) don't answer to the arrow keys. | code | Real radio inputs. | #268 |
| A7 | 3 | Much text is 11–12 px. | seen | 13 px for anything to be read. | #268 |

axe found no contrast problem in either theme.

## Ease of use

| # | P | Finding | Fix | Fixed in |
| --- | --- | --- | --- | --- |
| U1 | 2 | The app has its own words for ordinary things: "Recent custody", "ledger", "sealed", "surface". The audit log shows codes such as `vault.access_granted`. | "Recent activity", "hidden", and sentences, with the code on hover. | #268 |
| U2 | 2 | "Expiring in 7 days" on the dashboard opens the list of vaults. | A list of the expiring secrets. | #267 |
| U3 | 2 | Inviting someone and giving them vaults are two jobs on two pages. | Choose vaults in the invitation. | #271 |
| U4 | 2 | There's no way to find the trash except a Status filter inside each vault, and nothing says when a secret is deleted for good. | A Trash page with the date. | #266 |
| U5 | 2 | Search doesn't find settings pages: "members" and "webhooks" give nothing. | Add them. | #267 |
| U6 | 2 | The audit log's filters aren't in the address, so a view can't be linked or survive a reload. | Keep them there, as the secret list does. | #267 |
| U7 | 3 | Lists can't be sorted. | Name, updated, expiry. | #267 |
| U8 | 3 | Dates are always American, except one in British style. | One format, the reader's own. | #268 |
| U9 | 3 | A crash page tells people to look in the browser console. | Give the reference to pass on. | #268 |
| U10 | 3 | When email is the only second step, you still have to press "Email me a code". | Send it at once. | #268 |

## Missing features

Worth doing, most useful first. All are built now: 1 in #271 (ADR 087), 2 and 3 in #272 (ADR 088), 4 and 6 in
#273 (ADR 089), 5 with ADR 090, 7 and 8 with ADR 091, 9 with ADR 092, and 10 with this file.

1. **Offboarding report.** When someone leaves: every secret they opened, as a list to change. The audit log already holds the data.
2. **Move or copy a secret to another vault.** Today it's typed again, and its history is lost.
3. **Several at once:** trash, tag, move, extend.
4. **Rotation reminders:** "change every 90 days", with a list of what's overdue.
5. **Groups,** so access goes to a team instead of one person at a time.
6. **Password health:** reused, weak or old values.
7. **One-time codes (TOTP)** stored with a login.
8. **Favorites and recently opened.**
9. **Asking for a secret:** a link for someone outside to send you one.
10. **First steps** for a new workspace: vault, secret, invite.

Bigger, and only if people ask: file attachments, a browser extension, SAML and SCIM, translations.

## What's good already

Values never enter the page cache and hide themselves; every reveal is logged; roles are respected
on every page tried; deletions of vaults and workspaces need the name typed; filters on secrets can
be linked; live updates; clear empty and error states; contrast passes in both themes; a strict
content security policy; a skip link and visible focus.

## Suggested order

1. **Before 1.0:** F1–F7, S1, S5, S6.
2. **Also before 1.0 if there's time:** the other priority 2 rows, mostly small. S4 and S7 are the larger ones.
3. **After 1.0:** priority 3 and the features.
