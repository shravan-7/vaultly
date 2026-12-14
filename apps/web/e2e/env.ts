/** Shared E2E stack constants (used by playwright.config.ts and the specs). */

export const API_PORT = 18080;
export const WEB_PORT = 13000;
export const API_ORIGIN = `http://localhost:${API_PORT}`;
export const API_BASE = `${API_ORIGIN}/api/v1`;
export const WEB_ORIGIN = `http://localhost:${WEB_PORT}`;

/**
 * Mailpit, where the E2E worker delivers email (docker compose `mailpit`
 * locally, a service container in CI). Specs read links from its API.
 */
export const MAILPIT_SMTP = process.env.MAILPIT_SMTP ?? "localhost:1025";
export const MAILPIT_API = process.env.MAILPIT_API ?? "http://localhost:8025/api/v1";

/** Access-token lifetime the E2E API issues (JWT_ACCESS_TOKEN_TTL_SECONDS). */
export const ACCESS_TTL_SECONDS = 8;

/**
 * The fake Google (Slice 4.6): cmd/fakeoidc, an OpenID provider whose
 * sign-in page is a form. The API's GOOGLE_ISSUER_URL points here.
 */
export const FAKE_OIDC_PORT = 18090;
export const FAKE_OIDC_ORIGIN = `http://localhost:${FAKE_OIDC_PORT}`;
export const GOOGLE_CLIENT_ID = "vaultly-e2e";
// Not a secret: it only works with the fake provider above.
export const GOOGLE_CLIENT_SECRET = "e2e-client-secret";

/** The fake GitHub (Slice 4.7): cmd/fakegithub. GITHUB_URL points here. */
export const FAKE_GITHUB_PORT = 18091;
export const FAKE_GITHUB_ORIGIN = `http://localhost:${FAKE_GITHUB_PORT}`;
export const GITHUB_CLIENT_ID = "vaultly-e2e-github";
// Not a secret: it only works with the fake GitHub above.
export const GITHUB_CLIENT_SECRET = "e2e-github-secret";

/**
 * The web server's SOURCE_URL (Slice 6.2): an operator's fork, read at run
 * time, so the footer and user menu link there instead of upstream.
 */
export const E2E_SOURCE_URL = "https://git.example.com/acme/vaultly";
