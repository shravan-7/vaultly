/** Shared E2E stack constants (used by playwright.config.ts and the specs). */

export const API_PORT = 18080;
export const WEB_PORT = 13000;
export const API_ORIGIN = `http://localhost:${API_PORT}`;
export const API_BASE = `${API_ORIGIN}/api/v1`;
export const WEB_ORIGIN = `http://localhost:${WEB_PORT}`;

/** Access-token lifetime the E2E API issues (JWT_ACCESS_TOKEN_TTL_SECONDS). */
export const ACCESS_TTL_SECONDS = 8;
