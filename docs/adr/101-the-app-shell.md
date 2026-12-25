# ADR-101: A sidebar with the vaults in it, and tabs for the rest

## Status

Accepted (December 2026)

## Context

The sidebar had grown to eleven links in groups, while the vaults, what people
come for, were a page away. The workspace, the notifications and the
collapse button sat in a bar of their own over every page, and each page had
its buttons and its "back" link in a different place.

## Decision

- **The sidebar names the vaults:** the pinned ones and those changed last,
  eight at most, sorted by name so that they stay where they were. "Vaults"
  above them opens the whole list.
- **Pages that belong together are one entry with tabs:** Sharing (share
  links, access, access requests) and Review (expiring, health, audit log,
  trash). An entry shows how much waits behind it. The addresses didn't change.
- **One bar over each page** says where you are, as a trail or as those tabs,
  and holds the page's buttons. It stays while the page scrolls.
- **The workspace, the notifications and search are in the sidebar.** On a
  small screen the same things are in a menu.
- **The window scrolls,** not the sheet the page lies on. The browser's Back
  returns to where you were, and nothing had to be written for it.

## Consequences

- Trash, health and the like are two clicks away instead of one. Search
  (Ctrl K) still opens each of them directly.
- The sidebar asks for one page of vaults on every load.
- The dashboard is called Home. Search finds it by either name.
