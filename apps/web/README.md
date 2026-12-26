# Vaultly Web

The web app: vaults and their secrets, access requests, the audit log, and settings. React and TypeScript, built to
static files by Vite ([ADR 104](../../docs/adr/104-the-web-app-as-files.md)).

[CONTEXT.md](CONTEXT.md) says how it works; this page says how to work on it.

## Setup

Node.js 24 (`.nvmrc`). From the repository's root, `make setup` and `make dev` start everything. For the web app alone,
with an API on http://localhost:8080:

```bash
cd apps/web
npm install
cp .env.local.example .env.local   # the defaults fit a local API
npm run dev                        # http://localhost:3000
```

## Commands

| Command            | What it does                                                          |
| ------------------ | --------------------------------------------------------------------- |
| `npm run dev`      | Development server                                                    |
| `npm run build`    | Build to `dist/`                                                      |
| `npm start`        | Serve `dist/` as the image does: its Caddy and `Caddyfile`, in Docker |
| `npm run validate` | Types, lint and format                                                |
| `npm test`         | Unit tests (Vitest)                                                   |
| `npm run test:e2e` | Browser tests (Playwright) against a real API; needs Docker           |
| `npm run unused`   | Unused files, exports and packages (knip)                             |

## Where things are

```
app/          main.tsx, router.tsx (every page), session.ts, layouts/, pages/, globals.css
components/   app/ has the shared pieces; the rest is one folder per area
hooks/        Hooks more than one area uses
lib/          auth/ is the session; the rest is queries and helpers per area
services/     API calls (Axios)
types/        Types shared with the API's responses
e2e/          Browser tests
public/       Icons, the theme script, robots.txt
Caddyfile     The web server: security headers, caching, /healthz, /config.json
```

## Adding a page

1. Write its component in `components/<area>/`.
2. Add a line to `app/router.tsx`: the address, the title, the component. Under `app` it needs a session.
3. If its first path segment is new and it needs a session, add it to `lib/auth/routes.ts`. A test says so if you forget.

If the address has a parameter, a small file in `app/pages/` reads it with `useParams({ from: … })`; the address is
checked when the app is type-checked.

Link with `<Link href>` from `components/link.tsx`, and go somewhere from code with `useRouter()` from
`lib/navigation.ts`. Nothing inline: the Content-Security-Policy refuses inline scripts and `<style>` elements.
