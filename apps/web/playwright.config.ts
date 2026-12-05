import { defineConfig, devices } from "@playwright/test";
import {
  ACCESS_TTL_SECONDS,
  API_BASE,
  API_ORIGIN,
  API_PORT,
  WEB_ORIGIN,
  WEB_PORT,
} from "./e2e/env";

/**
 * E2E suite (#56): the web app's auth layer against the real API stack.
 *
 * Playwright boots both servers on dedicated ports, so a developer's own
 * `make dev-api` (:8080) and `make dev-web` (:3000) keep running untouched:
 *
 * - API (:18080): `cmd/e2edb` recreates a throwaway `<db>_e2e` database on the
 *   developer's Postgres (DATABASE_URL from apps/api/.env or the environment)
 *   and applies the embedded migrations. `cmd/api` then serves it with a short,
 *   development-only access-token TTL so real expiry happens in seconds.
 * - Web (:13000): a production build (`next build && next start`) into
 *   `.next-e2e`, pointed at the E2E API.
 *
 * Prerequisite: Postgres running (`docker compose up -d postgres redis`).
 */

export default defineConfig({
  testDir: "./e2e",
  // Each test registers its own user in its own browser context, so tests are
  // isolated. Real-time waits for token expiry dominate, so parallelism helps.
  fullyParallel: true,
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
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: [
    {
      command:
        'cd ../api && DATABASE_URL="$(go run ./cmd/e2edb)" && export DATABASE_URL && exec go run ./cmd/api',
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
      },
    },
    {
      command: `npm run build && npm run start -- --port ${WEB_PORT}`,
      url: WEB_ORIGIN,
      reuseExistingServer: false,
      timeout: 300_000,
      stdout: "ignore",
      stderr: "pipe",
      env: {
        NEXT_DIST_DIR: ".next-e2e",
        NEXT_PUBLIC_API_URL: API_BASE,
        NEXT_TELEMETRY_DISABLED: "1",
      },
    },
  ],
});
