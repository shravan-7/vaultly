/**
 * The API's base URL. The container image builds with "/api/v1": the browser
 * calls the API on its own origin, through the reverse proxy, so one image
 * serves any domain (Slice 6.3). Development points it at the API's port.
 * Its own module so the proxy can read it (for the CSP's connect-src)
 * without pulling in the HTTP client.
 */
export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1";
