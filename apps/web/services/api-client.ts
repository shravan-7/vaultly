import axios from "axios";
import { API_BASE_URL } from "@/lib/api-base-url";

export { API_BASE_URL };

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
