import axios from "axios";

/**
 * The API's base URL. The container image builds with "/api/v1": the browser
 * calls the API on its own origin, through the reverse proxy, so one image
 * serves any domain (Slice 6.3). Development points it at the API's port.
 */
export const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1";

/**
 * Shared HTTP transport for the app. Deliberately free of auth concerns: the
 * session module (`lib/auth`) attaches the token + 401-recovery interceptors to
 * this instance via `SessionProvider`. Non-auth callers can use it directly.
 */
export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    "Content-Type": "application/json",
  },
  withCredentials: true,
});
