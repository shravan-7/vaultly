# ADR 104 — The web app is files, built by Vite, not a Next.js server

**Status:** Accepted
**Date:** 2026-12-26
**Context:** Web
**Supersedes:** ADR-004 (Next.js over Vite)
**Builds on:** ADR-012 (the session module), ADR-056 (the source link), ADR-057 (the images)

## Context

ADR-004 chose Next.js for a hosted product: a marketing page that search engines read, share links rendered on
the server, OAuth through its API routes. Vaultly is now something people run themselves. It has no marketing
page, crawlers are turned away, and the API runs OAuth. No page loads data on the server: the browser fetches
everything, because only it has the access token.

What was left of Next.js was a Node.js server that sent the same page to everyone, looked whether a cookie was
there, and made a nonce. Every operator ran it, and took its security updates.

## Decision

1. **Vite builds the app to files.** `app/main.tsx` starts it, and `app/router.tsx` lists every page, with
   TanStack Router. The components stayed as they were: they reach the router only through
   `components/link.tsx` and `lib/navigation.ts`.
2. **The web image stays, and serves them with Caddy** as user 1000, on port 3000, with the same name. Compose,
   the Helm chart and any reverse proxy work as before.
3. **One Content-Security-Policy for every page, without a nonce**: `script-src 'self'; style-src 'self'`. All
   scripts and styles are files of the app, so nothing inline is allowed, styles included. It's stricter than
   the policy with nonces, and it's written in one place, `apps/web/Caddyfile`.
4. **The browser asks whether there's a session.** No script can see the session cookie, so before an app page
   opens, the API is asked to renew the session. Every page load did that already. Without one, the reader goes
   to `/signin?next=…`; what follows a `#` is never put there, since it can be a token.
5. **`/config.json` carries `SOURCE_URL`**, read when the server starts. One image still serves any fork.
6. **A script that isn't there is a 404**, never the page, so a tab left open during an upgrade reloads instead
   of failing on HTML. Scripts are kept by browsers for a year, under names that change with their content, and
   the page itself is always asked for again.

## Consequences

Measured against the 0.8.0 image, which was built from the same pages:

| | 0.8.0 (Next.js) | Files |
|---|---|---|
| Image, and to download | 212 MB, 83 MB | 62 MB, 26 MB |
| Memory: idle, after use | 58 MB, 105 MB | 15 MB, 50 MB |
| Scripts: sign-in, a vault | 341 KB, 472 KB | 272 KB, 308 KB |
| Slow connection: sign-in can be used | 2.6 s | 2.2 s |
| Slow connection: a vault's data is asked for | 3.3 s | 2.8 s |

(Slow: 1.6 Mbit/s, 150 ms a round trip, a processor four times slower. Medians, on one computer.)

- Nothing of a page can be read before its scripts run. On a slow connection the logo shows first, where the
  sign-in form used to; the form could not be used until the scripts had loaded either.
- An address that leads nowhere is answered with 200, and the page says there's nothing there. Only crawlers
  would mind, and `robots.txt` turns them away.
- Whoever builds their own image for an API on another origin sets `VITE_API_URL` (it was
  `NEXT_PUBLIC_API_URL`) and runs it with `CONNECT_SRC`.
- Until 0.8.0, `docker-compose.yml` checked the web container's health with `node`. The image has a two-line
  stand-in, so a deployment that keeps its old file still starts.

- Code that many pages share is bundled into three files. Left to itself Vite made 179 small ones, and the
  vault page then took 4.8 s on that slow connection.

## Why not put the files in the Go API

One image less. But the API and the web app would then be released, scaled and restarted together, and the API
would have to be built after the web app. It stays possible: the files are the same.

## Why not nginx

Caddy is already the project's web server, so there is one configuration language and one set of updates.

## Why not TanStack Start, or another framework with a server

The server is what we didn't need.
