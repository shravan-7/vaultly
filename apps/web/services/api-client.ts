import axios from "axios";
import { API_BASE_URL } from "@/lib/api-base-url";

export { API_BASE_URL };

/** The API gives up on an answer after 30 seconds; past that, none is coming. */
const TIMEOUT_MS = 35_000;

/** For files, which can take a while to cross a slow connection. */
export const FILE_TIMEOUT_MS = 5 * 60_000;

/**
 * Shared HTTP transport for the app. Deliberately free of auth concerns: the
 * session module (`lib/auth`) attaches the token + 401-recovery interceptors to
 * this instance via `SessionProvider`. Non-auth callers can use it directly.
 */
export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: TIMEOUT_MS,
  headers: {
    "Content-Type": "application/json",
  },
  withCredentials: true,
});
