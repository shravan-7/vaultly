/**
 * The API's base URL. The container image builds with "/api/v1": the browser
 * calls the API on its own origin, through the reverse proxy, so one image
 * serves any domain (Slice 6.3). Development points it at the API's port.
 * Its own module so app/session.ts can ask the API before the HTTP client is set up.
 */
export const API_BASE_URL = import.meta.env.VITE_API_URL || "http://localhost:8080/api/v1";
