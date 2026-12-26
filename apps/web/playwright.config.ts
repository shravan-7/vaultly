import { defineConfig, devices } from "@playwright/test";
import {
  ACCESS_TTL_SECONDS,
  API_BASE,
  API_ORIGIN,
  API_PORT,
  FAKE_GITHUB_ORIGIN,
  FAKE_GITHUB_PORT,
  FAKE_OIDC_ORIGIN,
  FAKE_OIDC_PORT,
  GITHUB_CLIENT_ID,
  GITHUB_CLIENT_SECRET,
  GOOGLE_CLIENT_ID,
  GOOGLE_CLIENT_SECRET,
  MAILPIT_SMTP,
  WEB_ORIGIN,
  WEB_PORT,
  E2E_SOURCE_URL,
} from "./e2e/env";

/**
 * E2E suite (#56): the web app's auth layer against the real API stack.
 *
 * Playwright boots both servers on dedicated ports, so a developer's own
 * `make dev-api` (:8080) and `make dev-web` (:3000) keep running untouched:
 *
 * - API (:18080): `cmd/e2edb` recreates a throwaway `<db>_e2e` database on the
 *   developer's Postgres (DATABASE_URL from apps/api/.env or the environment)
 *   and applies the embedded migrations, and `cmd/e2edb -redis` flushes and
 *   hands over Redis DB 15, so E2E rate-limit counters never touch the dev
 *   API's. `cmd/api` then serves it with a short, development-only
 *   access-token TTL so real expiry happens in seconds. A worker runs beside
 *   it on the same database and Redis, sending email over SMTP to Mailpit,
 *   where specs read the links (ADR-040). It's started in the background of
 *   the same shell, so Playwright's process-group kill stops it with the API.
 * - Fake Google (:18090): `cmd/fakeoidc`, an OpenID provider for "Continue
 *   with Google" (Slice 4.6), started in the API's shell like the worker.
 * - Fake GitHub (:18091): `cmd/fakegithub`, for "Continue with GitHub"
 *   (Slice 4.7), started the same way.
 * - Web (:13000): the built app in `dist-e2e`, pointed at the E2E API and
 *   served as the image serves it (scripts/serve.sh, which needs Docker).
 *
 * Prerequisite: `docker compose up -d postgres redis mailpit`.
 */

const BROWSERS = {
  chromium: { name: "chromium", use: { ...devices["Desktop Chrome"] } },
  firefox: { name: "firefox", use: { ...devices["Desktop Firefox"] } },
  webkit: { name: "webkit", use: { ...devices["Desktop Safari"] } },
};

export default defineConfig({
  testDir: "./e2e",
  // Each test registers its own user in its own browser context, so tests are
  // isolated. Real-time waits for token expiry dominate, so parallelism helps.
  fullyParallel: true,
  // E2E_WORKERS sets how many specs run at once. CI sets it: Playwright's
  // default is half the CPUs, one worker on a 2-vCPU runner, and the specs
  // mostly wait (on token expiry, emails, background jobs), so several
  // overlap well. Locally the default stands.
  ...(process.env.E2E_WORKERS ? { workers: Number(process.env.E2E_WORKERS) } : {}),
  forbidOnly: !!process.env.CI,
  // No retries: these specs exist to catch nondeterministic auth breakage, so a
  // flake should fail loudly rather than be retried away.
  retries: 0,
  timeout: 90_000,
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: WEB_ORIGIN,
    trace: "retain-on-failure",
  },
  // One browser a run: E2E_BROWSER=firefox or webkit instead of Chromium.
  projects: [BROWSERS[(process.env.E2E_BROWSER ?? "chromium") as keyof typeof BROWSERS]],
  webServer: [
    {
      command:
        "cd ../api && go build -o ./bin/e2edb ./cmd/e2edb" +
        ' && DATABASE_URL="$(./bin/e2edb)" && REDIS_URL="$(./bin/e2edb -redis)"' +
        " && export DATABASE_URL REDIS_URL" +
        // The worker's log goes to apps/api/bin/e2e-worker.log: a spec waiting
        // on an email that never comes should be one look away from why.
        " && go build -o ./bin/e2e-worker ./cmd/worker && { ./bin/e2e-worker > ./bin/e2e-worker.log 2>&1 & }" +
        // The fake Google (Slice 4.6), in the background like the worker.
        " && go build -o ./bin/e2e-fakeoidc ./cmd/fakeoidc && { ./bin/e2e-fakeoidc > ./bin/e2e-fakeoidc.log 2>&1 & }" +
        // And the fake GitHub (Slice 4.7).
        " && go build -o ./bin/e2e-fakegithub ./cmd/fakegithub && { ./bin/e2e-fakegithub > ./bin/e2e-fakegithub.log 2>&1 & }" +
        " && go build -o ./bin/e2e-api ./cmd/api && exec ./bin/e2e-api",
      url: `${API_ORIGIN}/readyz`,
      reuseExistingServer: false,
      timeout: 180_000,
      stdout: "ignore",
      stderr: "pipe",
      env: {
        APP_ENV: "development",
        APP_PORT: String(API_PORT),
        APP_CORS_ORIGINS: WEB_ORIGIN,
        JWT_ACCESS_TOKEN_TTL_SECONDS: String(ACCESS_TTL_SECONDS),
        // Every E2E request comes from 127.0.0.1, so the real 10/min auth
        // limit would throttle repeated local runs. The limiter still runs
        // against the real Redis, just with a budget the suite can't exhaust.
        RATE_LIMIT_AUTH_RPM: "1000",
        RATE_LIMIT_USER_RPM: "1000",
        // Email: links open the E2E web app; the worker sends to Mailpit.
        APP_WEB_URL: WEB_ORIGIN,
        MAIL_DRIVER: "smtp",
        SMTP_ADDR: MAILPIT_SMTP,
        // The grant expiry job (Slice 3.3) every few seconds instead of every
        // minute, so a spec sees a short grant cleaned up and emailed about.
        CRON_VAULT_ACCESS_SCHEDULE: "@every 3s",
        // The secret expiry job, and its warnings (Slice 5.3), likewise.
        CRON_EXPIRY_CHECK_SCHEDULE: "@every 3s",
        // Webhooks (Slice 10.2): the specs' receivers are on the loopback.
        WEBHOOK_ALLOWED_NETWORKS: "127.0.0.0/8",
        // Any free port, so the E2E worker's health check (Slice 6.3) never
        // clashes with a development worker's.
        WORKER_HEALTH_ADDR: "127.0.0.1:0",
        // Vault exports (Slice 6.6): the API and worker share this directory.
        EXPORT_DIR: "./bin/e2e-exports",
        // Sign in with Google against the fake provider (Slice 4.6). The
        // API reaches it lazily, on the first sign-in.
        GOOGLE_CLIENT_ID,
        GOOGLE_CLIENT_SECRET,
        GOOGLE_ISSUER_URL: FAKE_OIDC_ORIGIN,
        GOOGLE_REDIRECT_URL: `${API_BASE}/auth/oauth/google/callback`,
        // Any OpenID Connect provider (Slice 9.4): the same fake, as the
        // instance's single sign-on.
        OIDC_ISSUER_URL: FAKE_OIDC_ORIGIN,
        OIDC_CLIENT_ID: GOOGLE_CLIENT_ID,
        OIDC_CLIENT_SECRET: GOOGLE_CLIENT_SECRET,
        OIDC_DISPLAY_NAME: "Acme SSO",
        OIDC_REDIRECT_URL: `${API_BASE}/auth/oauth/oidc/callback`,
        FAKE_OIDC_ADDR: `127.0.0.1:${FAKE_OIDC_PORT}`,
        FAKE_OIDC_ISSUER: FAKE_OIDC_ORIGIN,
        // Sign in with GitHub against the fake (Slice 4.7).
        GITHUB_CLIENT_ID,
        GITHUB_CLIENT_SECRET,
        GITHUB_URL: FAKE_GITHUB_ORIGIN,
        GITHUB_API_URL: `${FAKE_GITHUB_ORIGIN}/api`,
        GITHUB_REDIRECT_URL: `${API_BASE}/auth/oauth/github/callback`,
        FAKE_GITHUB_ADDR: `127.0.0.1:${FAKE_GITHUB_PORT}`,
        FAKE_GITHUB_URL: FAKE_GITHUB_ORIGIN,
      },
    },
    {
      command: "npx vite build --outDir dist-e2e && exec scripts/serve.sh",
      url: WEB_ORIGIN,
      reuseExistingServer: false,
      timeout: 180_000,
      // Docker removes the container when it's asked to stop, not when killed.
      gracefulShutdown: { signal: "SIGTERM", timeout: 5_000 },
      stdout: "ignore",
      stderr: "ignore",
      env: {
        PORT: String(WEB_PORT),
        WEB_DIST: "dist-e2e",
        VITE_API_URL: API_BASE,
        CONNECT_SRC: API_ORIGIN,
        // Read when the server starts, not when the app is built (Slice 6.2).
        SOURCE_URL: E2E_SOURCE_URL,
      },
    },
  ],
});
