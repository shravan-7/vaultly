import { execFileSync } from "node:child_process";
import { createHmac, randomUUID } from "node:crypto";
import { resolve } from "node:path";
import {
  expect,
  request as playwrightRequest,
  type APIRequestContext,
  type Page,
} from "@playwright/test";
import { ACCESS_TTL_SECONDS, API_BASE, MAILPIT_API, WEB_ORIGIN } from "./env";

export const PASSWORD = "E2ePassword123!";

/**
 * How far the browser's clock is pinned behind the server's. The client
 * refreshes *proactively* whenever its own clock says the token is inside the
 * 60s skew window (lib/auth/refresh.ts). So the *reactive* path
 * (401 → refresh → retry) only runs when the server rejects a token the client
 * still believes is fresh. In production that is client clock skew, which is
 * modelled here. Five minutes keeps every token outside the skew window from
 * the client's point of view for the length of a test.
 */
const CLIENT_CLOCK_BEHIND_MS = 5 * 60_000;

interface MailpitSearch {
  messages: { ID: string; Subject: string }[];
}

/**
 * Wait for the newest email to `to` whose subject contains `subject`, as
 * delivered by the E2E worker to Mailpit, and return its plain-text body.
 * Recipients are unique per test, so parallel specs never read each other's mail.
 */
export async function readEmail(
  request: APIRequestContext,
  to: string,
  subject: string,
): Promise<string> {
  let id = "";
  await expect
    .poll(
      async () => {
        const res = await request.get(`${MAILPIT_API}/search`, {
          params: { query: `to:"${to}"` },
        });
        if (!res.ok()) return "";
        const found = ((await res.json()) as MailpitSearch).messages.find((m) =>
          m.Subject.includes(subject),
        );
        id = found?.ID ?? "";
        return id;
      },
      {
        message: `an email "${subject}" to ${to} (if none arrives, see apps/api/bin/e2e-worker.log)`,
        timeout: 20_000,
      },
    )
    .not.toBe("");
  const res = await request.get(`${MAILPIT_API}/message/${id}`);
  expect(res.ok()).toBe(true);
  return ((await res.json()) as { Text: string }).Text;
}

/** The first link in `text` that opens `path` on the E2E web app. */
export function linkTo(text: string, path: string): string {
  const link = text.match(new RegExp(`${WEB_ORIGIN}${path}\\S+`))?.[0];
  expect(link, `a ${path} link in:\n${text}`).toBeDefined();
  return link ?? "";
}

/**
 * Verify `email` the way its owner would: read the verification email the
 * worker delivered to Mailpit and spend its token.
 */
export async function verifyByEmail(request: APIRequestContext, email: string): Promise<void> {
  const link = linkTo(await readEmail(request, email, "Verify your email"), "/verify-email#token=");
  const token = new URL(link).hash.replace("#token=", "");
  const res = await request.post(`${API_BASE}/auth/verify-email`, { data: { token } });
  expect(res.status(), await res.text()).toBe(200);
}

/**
 * A user with an authenticator app (Slice 4.5: owners and admins need a
 * second factor). `api` is their own API session, so seeding data refreshes
 * it instead of signing in again; `lastStep` is the newest TOTP step they've
 * spent, since the API accepts each step once.
 */
interface Authenticator {
  secret: string;
  lastStep: number;
  api: APIRequestContext;
}

const authenticators = new Map<string, Authenticator>();

/** Whether `email` was registered with an authenticator app. */
function hasAuthenticator(email: string): boolean {
  return authenticators.has(email);
}

/**
 * The next authenticator code for `email` the API will accept: a step it
 * hasn't spent, within the API's window (the current step, or the next).
 * Waits for the clock when both are spent.
 */
async function nextTotpCode(email: string): Promise<string> {
  const account = authenticators.get(email);
  if (!account) throw new Error(`${email} has no authenticator app`);
  for (;;) {
    const now = Math.floor(Date.now() / 30_000);
    const step = Math.max(now, account.lastStep + 1);
    if (step <= now + 1) {
      account.lastStep = step;
      return totpCode(account.secret, step * 30_000 + 1_000);
    }
    await new Promise((resolve) => setTimeout(resolve, (step - 1) * 30_000 - Date.now() + 250));
  }
}

/**
 * Register a fresh user through the real API, verify their email from
 * Mailpit (workspaces need it, Slice 4.1), and return the email.
 *
 * They get an authenticator app too, since owners and admins must use
 * two-factor (Slice 4.5); signIn and apiToken answer its codes. Pass
 * `{ twoFactor: false }` for a user without one.
 */
export async function registerUser(
  request: APIRequestContext,
  { twoFactor = true }: { twoFactor?: boolean } = {},
): Promise<string> {
  const email = await registerUnverifiedUser(request);
  await verifyByEmail(request, email);
  if (twoFactor) await enableAuthenticator(email);
  return email;
}

/** Turn on an authenticator app for `email` through the API, as Settings would. */
async function enableAuthenticator(email: string): Promise<void> {
  const api = await playwrightRequest.newContext();
  const login = await api.post(`${API_BASE}/auth/login`, { data: { email, password: PASSWORD } });
  expect(login.status(), await login.text()).toBe(200);
  const token = ((await login.json()) as { data: { accessToken: string } }).data.accessToken;
  const headers = { Authorization: `Bearer ${token}` };
  const setup = await api.post(`${API_BASE}/auth/2fa/totp/setup`, {
    data: { password: PASSWORD },
    headers,
  });
  expect(setup.status(), await setup.text()).toBe(200);
  const { secret } = ((await setup.json()) as { data: { secret: string } }).data;
  authenticators.set(email, { secret, lastStep: 0, api });
  // Turning it on ends every session and hands back a new one (its
  // refresh cookie stays in `api`).
  const enable = await api.post(`${API_BASE}/auth/2fa/totp/enable`, {
    data: { code: await nextTotpCode(email) },
    headers,
  });
  expect(enable.status(), await enable.text()).toBe(200);
}

/** Register a fresh user who hasn't verified their email yet. */
export async function registerUnverifiedUser(request: APIRequestContext): Promise<string> {
  const email = `e2e-${randomUUID().slice(0, 12)}@example.com`;
  const res = await request.post(`${API_BASE}/auth/register`, {
    data: { email, password: PASSWORD, fullName: "E2E User" },
  });
  expect(res.status(), await res.text()).toBe(201);
  return email;
}

/**
 * Sign in through the API (not the browser) and return an access token, for
 * seeding data. E2E tokens live ACCESS_TTL_SECONDS, so use it right away.
 */
export async function apiToken(request: APIRequestContext, email: string): Promise<string> {
  const account = authenticators.get(email);
  if (account) return authenticatorToken(email, account);
  const res = await request.post(`${API_BASE}/auth/login`, {
    data: { email, password: PASSWORD },
  });
  expect(res.status(), await res.text()).toBe(200);
  return ((await res.json()) as { data: { accessToken: string } }).data.accessToken;
}

/**
 * An access token for a user with an authenticator: refresh their API
 * session, or if it ended, sign in again with a code.
 */
async function authenticatorToken(email: string, account: Authenticator): Promise<string> {
  const refreshed = await account.api.post(`${API_BASE}/auth/refresh`);
  if (refreshed.ok()) {
    return ((await refreshed.json()) as { data: { accessToken: string } }).data.accessToken;
  }
  const login = await account.api.post(`${API_BASE}/auth/login`, {
    data: { email, password: PASSWORD },
  });
  expect(login.status(), await login.text()).toBe(200);
  const { mfaToken } = ((await login.json()) as { data: { mfaToken: string } }).data;
  const verify = await account.api.post(`${API_BASE}/auth/2fa/verify`, {
    data: { mfaToken, code: await nextTotpCode(email) },
  });
  expect(verify.status(), await verify.text()).toBe(200);
  return ((await verify.json()) as { data: { accessToken: string } }).data.accessToken;
}

/** Create a workspace through the API and return its id. */
export async function seedWorkspace(
  request: APIRequestContext,
  email: string,
  name: string,
): Promise<string> {
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/workspaces`, {
    data: { name },
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(res.status(), await res.text()).toBe(201);
  return ((await res.json()) as { data: { id: string } }).data.id;
}

/**
 * A fresh, verified user who joined workspace `ws` with `role` through the
 * real invitation flow (the owner invites, the worker emails the link, the
 * invitee accepts). Returns their email.
 */
export async function joinWorkspace(
  request: APIRequestContext,
  ownerEmail: string,
  ws: string,
  role: "admin" | "member" | "viewer",
  { twoFactor = true }: { twoFactor?: boolean } = {},
): Promise<string> {
  const email = await registerUser(request, { twoFactor });
  const invite = await request.post(`${API_BASE}/workspaces/${ws}/invites`, {
    data: { email, role },
    headers: { Authorization: `Bearer ${await apiToken(request, ownerEmail)}` },
  });
  expect(invite.status(), await invite.text()).toBe(201);
  const link = linkTo(
    await readEmail(request, email, "invited to a Vaultly workspace"),
    "/invite#token=",
  );
  const accept = await request.post(`${API_BASE}/invites/accept`, {
    data: { token: new URL(link).hash.replace("#token=", "") },
    headers: { Authorization: `Bearer ${await apiToken(request, email)}` },
  });
  expect(accept.status(), await accept.text()).toBe(200);
  return email;
}

/** The user id behind an email, from their own GET /users/me. */
export async function userId(request: APIRequestContext, email: string): Promise<string> {
  const res = await request.get(`${API_BASE}/users/me`, {
    headers: { Authorization: `Bearer ${await apiToken(request, email)}` },
  });
  expect(res.status(), await res.text()).toBe(200);
  return ((await res.json()) as { data: { id: string } }).data.id;
}

/**
 * Grant `grantee` access to a vault through the API (Slice 3.1), as
 * `granter` (an owner or admin). Permanent unless `expiresAt` is given.
 */
export async function grantVaultAccess(
  request: APIRequestContext,
  granter: string,
  workspaceId: string,
  vaultId: string,
  grantee: string,
  expiresAt: string | null = null,
): Promise<void> {
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/access`, {
    data: { userId: await userId(request, grantee), expiresAt },
    headers: {
      Authorization: `Bearer ${await apiToken(request, granter)}`,
      "X-Workspace-ID": workspaceId,
    },
  });
  expect(res.status(), await res.text()).toBe(201);
}

/** Create a vault in a workspace through the API and return its id. */
export async function seedVault(
  request: APIRequestContext,
  email: string,
  workspaceId: string,
  name: string,
): Promise<string> {
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults`, {
    data: { name },
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": workspaceId },
  });
  expect(res.status(), await res.text()).toBe(201);
  return ((await res.json()) as { data: { id: string } }).data.id;
}

/**
 * Install Playwright's clock in the page, set CLIENT_CLOCK_BEHIND_MS behind
 * real time. Timers run normally; `page.clock.runFor` jumps them forward to
 * fire in-app intervals deterministically.
 */
export async function skewClientClockBehind(page: Page): Promise<void> {
  await page.clock.install({ time: Date.now() - CLIENT_CLOCK_BEHIND_MS });
}

/**
 * For a navigation of a page whose session is gone: the app may send it to
 * /signin first, which cancels the navigation. Chromium reports that in
 * either of two ways and Firefox in its own; anything else is an error.
 */
export function ignoreOwnRedirect(error: unknown): null {
  const own = /interrupted by another navigation|net::ERR_ABORTED|NS_BINDING_ABORTED/;
  if (own.test(String(error))) return null;
  throw error;
}

/** Sign in through the real /signin form and land on /dashboard. */
export async function signIn(page: Page, email: string): Promise<void> {
  await page.goto("/signin");
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  if (hasAuthenticator(email)) {
    await page.getByLabel("Authentication code").fill(await nextTotpCode(email));
    await page.getByRole("button", { name: "Verify" }).click();
  }
  await page.waitForURL("**/dashboard");
}

/** Answer the "Confirm it's you" dialog (Slice 4.4) with an authenticator code. */
export async function confirmItsYou(page: Page, email: string): Promise<void> {
  const dialog = page.getByRole("dialog", { name: "Confirm it's you" });
  await dialog.getByLabel("Code").fill(await nextTotpCode(email));
  await dialog.getByRole("button", { name: "Confirm" }).click();
}

/**
 * Sign in for a feature spec (anything that isn't testing token expiry).
 *
 * The E2E API issues 8-second access tokens, and the client refreshes
 * proactively inside a 60-second skew window, so with a true clock it would
 * refresh before nearly every request. A `page.goto` that lands mid-refresh
 * aborts it after the server has rotated the cookie, and the next refresh
 * presents the old one: reuse detection then signs the user out. Skewing the
 * client clock (as the token-refresh specs do) leaves refreshing to the
 * reactive 401 path, which is rare enough not to race the test's navigation.
 */
export async function signInForFeatureTest(page: Page, email: string): Promise<void> {
  await skewClientClockBehind(page);
  await signIn(page, email);
}

/** Wait (real time) until the server considers the current access token expired. */
export async function waitForServerSideExpiry(page: Page): Promise<void> {
  await page.waitForTimeout(ACCESS_TTL_SECONDS * 1000 + 1500);
}

type DataEndpoint = "workspaces" | "access-requests";

interface DataCall {
  endpoint: DataEndpoint;
  status: number;
  authorization: string | null;
}

/**
 * Records the auth-relevant traffic of one page: every POST /auth/refresh
 * status, and every data call routed by routeDataThroughRealAuth. `mark()` and
 * `since()` scope assertions to one phase of a test.
 */
export class AuthTraffic {
  readonly refreshes: number[] = [];
  readonly data: DataCall[] = [];

  constructor(page: Page) {
    page.on("response", (res) => {
      const req = res.request();
      if (req.method() === "POST" && new URL(res.url()).pathname.endsWith("/auth/refresh")) {
        this.refreshes.push(res.status());
      }
    });
  }

  mark(): { refreshes: number; data: number } {
    return { refreshes: this.refreshes.length, data: this.data.length };
  }

  since(mark: { refreshes: number; data: number }) {
    return {
      refreshes: this.refreshes.slice(mark.refreshes),
      data: this.data.slice(mark.data),
    };
  }

  statuses(endpoint: DataEndpoint, mark = { refreshes: 0, data: 0 }): number[] {
    return this.since(mark)
      .data.filter((call) => call.endpoint === endpoint)
      .map((call) => call.status);
  }
}

const WORKSPACE = {
  id: "00000000-0000-4000-8000-0000000000e2",
  name: "E2E Workspace",
  slug: "e2e",
  type: "org",
  role: "owner",
  ownerId: "00000000-0000-4000-8000-0000000000e3",
  logoUrl: null,
  vaultCount: 0,
  secretCount: 0,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};

/**
 * The app shell's background data queries are GET /workspaces and
 * GET /access-requests. Access requests don't exist in the API until
 * Milestone 3, so on its own that call 404s and never exercises auth.
 * /workspaces is real since Slice 1.2, but these scenarios pin its payload
 * (one known workspace) so the shell renders the same way every run. The
 * shim forwards both, with the browser's real Authorization header, to the
 * real protected GET /users/me.
 *
 * The **real API makes the auth decision** (valid, expired, or revoked token).
 * A 401 is passed back to the app untouched; only a 200 has its body swapped
 * for the payload shape the shell expects. /auth/refresh and the refresh cookie
 * are never intercepted, so rotation is fully real. Drop access-requests from
 * the shim once that endpoint exists.
 */
export async function routeDataThroughRealAuth(page: Page, traffic: AuthTraffic): Promise<void> {
  // The dashboard's workspace-scoped cards (Slice 5.3) ask about the pinned,
  // made-up workspace below, which the real API doesn't know. These scenarios
  // are about auth, so each gets an empty answer and no part in the traffic.
  await page.route(/\/api\/v1\/secrets\/at-hand$/, (route) =>
    route.fulfill({ json: { data: { favorites: [], recent: [] }, meta: null, error: null } }),
  );
  await page.route(/\/api\/v1\/dashboard$/, (route) =>
    route.fulfill({
      json: {
        data: {
          vaults: 0,
          secrets: 0,
          expiringSoon: 0,
          pendingRequests: 0,
          requestsScope: "mine",
          activeShareLinks: 0,
        },
        meta: null,
        error: null,
      },
    }),
  );
  await page.route(/\/api\/v1\/dashboard\/attention$/, (route) =>
    route.fulfill({
      json: {
        data: {
          due: [],
          dueTotal: 0,
          departures: null,
          upkeep: { reminded: 0, overdue: 0, credentials: 0, planned: 0 },
          healthCheckedAt: null,
        },
        meta: null,
        error: null,
      },
    }),
  );
  await page.route(/\/api\/v1\/dashboard\/activity(\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        data: { days: [], previous: { opened: 0, changed: 0, shared: 0 } },
        meta: null,
        error: null,
      },
    }),
  );
  await page.route(/\/api\/v1\/dashboard\/upcoming$/, (route) =>
    route.fulfill({
      json: {
        data: { events: [], totals: { expires: 0, change: 0, accessEnds: 0 } },
        meta: null,
        error: null,
      },
    }),
  );
  await page.route(/\/api\/v1\/dashboard\/insights(\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        data: {
          busyDays: [],
          exports: [],
          firstOpens: [],
          unused: [],
          unusedTotal: 0,
          mostOpened: [],
          vaults: [],
          vaultsTotal: 0,
        },
        meta: null,
        error: null,
      },
    }),
  );
  // The dashboard's other counts (vaults, share links, the audit feed) ask
  // the same made-up workspace; same deal — empty, and out of the traffic.
  await page.route(/\/api\/v1\/vaults(\?.*)?$/, (route) =>
    route.fulfill({ json: { data: [], meta: { page: 1, perPage: 100, total: 0 }, error: null } }),
  );
  await page.route(/\/api\/v1\/share-links(\?.*)?$/, (route) =>
    route.fulfill({ json: { data: [], meta: { page: 1, perPage: 50, total: 0 }, error: null } }),
  );
  await page.route(/\/api\/v1\/audit-logs(\?.*)?$/, (route) =>
    route.fulfill({
      json: { data: [], meta: { nextCursor: "", hasMore: false, limit: 50 }, error: null },
    }),
  );
  // Nor does the live stream (Slice 10.5) know that workspace. It would go on
  // trying, find out about a sign-out by itself and leave for /signin in the
  // middle of a test. A 404 has it wait for over a minute.
  await page.route(/\/api\/v1\/events$/, (route) => route.fulfill({ status: 404 }));
  await page.route(/\/api\/v1\/(workspaces|access-requests)(\?.*)?$/, async (route) => {
    const request = route.request();
    const endpoint: DataEndpoint = new URL(request.url()).pathname.endsWith("/workspaces")
      ? "workspaces"
      : "access-requests";

    const real = await route.fetch({ url: `${API_BASE}/users/me` });
    traffic.data.push({
      endpoint,
      status: real.status(),
      authorization: request.headers()["authorization"] ?? null,
    });

    if (real.status() !== 200) {
      await route.fulfill({ response: real });
      return;
    }
    const json =
      endpoint === "workspaces"
        ? { data: [WORKSPACE], meta: null, error: null }
        : { data: [], meta: { page: 1, perPage: 1, total: 0 }, error: null };
    await route.fulfill({ response: real, json });
  });
  // The dashboard's own list of requests, and the members it counts. Matched
  // before the route above, as the last one added comes first.
  await page.route(
    /\/api\/v1\/(access-requests\?.*perPage=100|workspaces\/[^/]+\/members).*$/,
    (route) =>
      route.fulfill({ json: { data: [], meta: { page: 1, perPage: 100, total: 0 }, error: null } }),
  );
}

/**
 * The authenticator code (RFC 6238: SHA-1, 6 digits, 30 s) for a base32
 * `secret` at `at` (ms), as an app would show it. For the two-factor specs
 * (Slice 4.2).
 */
export function totpCode(secret: string, at = Date.now()): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const ch of secret.replace(/=+$/, "").toUpperCase()) {
    bits += alphabet.indexOf(ch).toString(2).padStart(5, "0");
  }
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((byte) => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)));
  const mac = createHmac("sha1", key).update(counter).digest();
  const offset = (mac[mac.length - 1] ?? 0) & 0x0f;
  const value = (mac.readUInt32BE(offset) & 0x7fffffff) % 1_000_000;
  return value.toString().padStart(6, "0");
}

/**
 * Runs one SQL statement on the E2E database, for setup the app itself won't
 * do: for example a secret whose expiry is moved into the 7-day window
 * without being marked warned (the app arms a date set that close at once,
 * Slice 5.3). It's `cmd/e2edb -exec`, which only ever touches `<db>_e2e`. The
 * binary is built by the webServer command in playwright.config.ts.
 */
export function execE2eSql(sql: string): void {
  const api = resolve(import.meta.dirname, "../../api");
  execFileSync(resolve(api, "bin/e2edb"), ["-exec", sql], { cwd: api, stdio: "pipe" });
}

/**
 * Ticks (or unticks) a checkbox in a secret list's filter panel, opening the
 * panel first if it is closed (Slice 5.4).
 */
export async function toggleFilter(page: Page, label: string): Promise<void> {
  const panel = page.getByRole("group", { name: "Filters", exact: true });
  if (!(await panel.isVisible())) await page.getByRole("button", { name: /^Filters/ }).click();
  await panel.getByRole("checkbox", { name: label, exact: true }).click();
}

/**
 * Lets the page copy, and returns a function that reads what it copied. Only
 * Chromium lets a test read the clipboard: elsewhere what the page wrote is
 * kept, once the browser has let it.
 */
export async function readClipboard(page: Page): Promise<() => Promise<string>> {
  if (page.context().browser()?.browserType().name() === "chromium") {
    await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    return () => page.evaluate(() => navigator.clipboard.readText());
  }
  await page.addInitScript(() => {
    const clipboard = navigator.clipboard;
    const [write, writeText] = [
      clipboard.write.bind(clipboard),
      clipboard.writeText.bind(clipboard),
    ];
    const keep = (text: string) => ((window as { copied?: string }).copied = text);
    clipboard.writeText = async (text) => {
      await writeText(text);
      keep(text);
    };
    clipboard.write = async (items) => {
      await write(items);
      const blob = await items[0]?.getType("text/plain");
      if (blob) keep(await blob.text());
    };
  });
  return () => page.evaluate(() => (window as { copied?: string }).copied ?? "");
}

/** The messages in the corner (components/app/toast.tsx). */
export function messages(page: Page) {
  return page.locator('[aria-label="Messages"] > [data-type]');
}
